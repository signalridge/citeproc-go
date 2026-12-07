// Package tarfs provides a read-only io/fs.FS, fs.ReadFileFS, and fs.ReadDirFS
// backed by in-memory .tar.gz archive bytes.
package tarfs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"time"
)

// New returns an fs.FS (also implementing fs.ReadFileFS and fs.ReadDirFS)
// reading regular entries lazily from archive.
func New(archive []byte) fs.FS {
	return archiveFS{archive: archive}
}

// ReadEntry decompresses and returns the contents of a single regular file entry.
func ReadEntry(archive []byte, target string) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fs.ErrNotExist
		}
		if err != nil {
			return nil, err
		}
		if hdr.Name == target && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
}

// ListRegular returns the names of all regular file entries in archive order.
func ListRegular(archive []byte) ([]string, error) {
	entries, err := listEntries(archive)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.name
	}
	return out, nil
}

type entryMeta struct {
	name string
	size int64
}

func listEntries(archive []byte) ([]entryMeta, error) {
	gr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	var out []entryMeta
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg {
			out = append(out, entryMeta{name: hdr.Name, size: hdr.Size})
		}
	}
	return out, nil
}

type archiveFS struct {
	archive []byte
}

func (a archiveFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == "." {
		entries, err := listEntries(a.archive)
		if err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}
		return &archiveDir{entries: entries}, nil
	}
	data, err := ReadEntry(a.archive, name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &archiveFile{name: name, data: data, r: bytes.NewReader(data)}, nil
}

func (a archiveFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) || name == "." {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}
	data, err := ReadEntry(a.archive, name)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}
	return data, nil
}

func (a archiveFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	if name != "." {
		if _, err := ReadEntry(a.archive, name); err == nil {
			return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
		}
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	entries, err := listEntries(a.archive)
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	out := make([]fs.DirEntry, len(entries))
	for i, e := range entries {
		out[i] = fileInfo{name: e.name, size: e.size}
	}
	return out, nil
}

type archiveFile struct {
	name string
	data []byte
	r    *bytes.Reader
}

func (f *archiveFile) Stat() (fs.FileInfo, error) {
	return fileInfo{name: f.name, size: int64(len(f.data))}, nil
}

func (f *archiveFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *archiveFile) Close() error               { return nil }

type archiveDir struct {
	entries []entryMeta
	offset  int
}

func (d *archiveDir) Stat() (fs.FileInfo, error) {
	return fileInfo{name: ".", isDir: true}, nil
}

func (d *archiveDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: fs.ErrInvalid}
}

func (d *archiveDir) Close() error { return nil }

func (d *archiveDir) ReadDir(n int) ([]fs.DirEntry, error) {
	rem := len(d.entries) - d.offset
	if n > 0 && rem == 0 {
		return nil, io.EOF
	}
	if n <= 0 || n > rem {
		n = rem
	}
	out := make([]fs.DirEntry, n)
	for i := 0; i < n; i++ {
		e := d.entries[d.offset+i]
		out[i] = fileInfo{name: e.name, size: e.size}
	}
	d.offset += n
	return out, nil
}

type fileInfo struct {
	name  string
	size  int64
	isDir bool
}

func (fi fileInfo) Name() string { return fi.name }
func (fi fileInfo) Size() int64  { return fi.size }
func (fi fileInfo) Mode() fs.FileMode {
	if fi.isDir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (fi fileInfo) ModTime() time.Time         { return time.Time{} }
func (fi fileInfo) IsDir() bool                { return fi.isDir }
func (fi fileInfo) Sys() any                   { return nil }
func (fi fileInfo) Type() fs.FileMode          { return fi.Mode().Type() }
func (fi fileInfo) Info() (fs.FileInfo, error) { return fi, nil }
