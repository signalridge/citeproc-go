package tarfs_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/signalridge/citeproc-go/internal/tarfs"
)

func buildTestArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for _, name := range []string{"a.xml", "b.xml"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg,
			Name:     name,
			Size:     int64(len(body)),
			Mode:     0o644,
			ModTime:  time.Unix(0, 0).UTC(),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFSComplianceAndErrors(t *testing.T) {
	archive := buildTestArchive(t, map[string]string{
		"a.xml": "<locale xml:lang=\"en-US\"/>",
		"b.xml": "<locale xml:lang=\"zh-CN\"/>",
	})
	fsys := tarfs.New(archive)

	if err := fstest.TestFS(fsys, "a.xml", "b.xml"); err != nil {
		t.Fatalf("fstest.TestFS: %v", err)
	}

	names, err := tarfs.ListRegular(archive)
	if err != nil {
		t.Fatalf("ListRegular: %v", err)
	}
	if len(names) != 2 || names[0] != "a.xml" || names[1] != "b.xml" {
		t.Fatalf("ListRegular = %v, want [a.xml b.xml]", names)
	}

	data, err := tarfs.ReadEntry(archive, "b.xml")
	if err != nil || string(data) != "<locale xml:lang=\"zh-CN\"/>" {
		t.Fatalf("ReadEntry(b.xml) = %q, %v", string(data), err)
	}

	if _, err := tarfs.ReadEntry(archive, "missing.xml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadEntry(missing.xml) err = %v, want fs.ErrNotExist", err)
	}
	if _, err := fs.ReadFile(fsys, "../escape"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("ReadFile(../escape) err = %v, want fs.ErrInvalid", err)
	}
	if _, err := fs.ReadDir(fsys, "a.xml"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("ReadDir(a.xml) err = %v, want fs.ErrInvalid", err)
	}
	if _, err := fs.ReadDir(fsys, "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadDir(missing) err = %v, want fs.ErrNotExist", err)
	}
	if _, err := fs.ReadFile(fsys, "."); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("ReadFile(.) err = %v, want fs.ErrInvalid", err)
	}
	if _, err := fsys.Open("../escape"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Open(../escape) err = %v, want fs.ErrInvalid", err)
	}
	if _, err := fsys.(fs.ReadDirFS).ReadDir("../escape"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("ReadDir(../escape) err = %v, want fs.ErrInvalid", err)
	}
}

func TestArchiveDirectoryAndCorruptErrors(t *testing.T) {
	archive := buildTestArchive(t, map[string]string{
		"a.xml": "<locale xml:lang=\"en-US\"/>",
		"b.xml": "<locale xml:lang=\"zh-CN\"/>",
	})
	fsys := tarfs.New(archive)

	dirFile, err := fsys.Open(".")
	if err != nil {
		t.Fatalf("Open(.): %v", err)
	}
	defer dirFile.Close()

	info, err := dirFile.Stat()
	if err != nil {
		t.Fatalf("dir Stat(): %v", err)
	}
	if !info.IsDir() || info.Name() != "." || info.Mode() != (fs.ModeDir|0o555) || info.Sys() != nil {
		t.Errorf("unexpected dir FileInfo: name=%q isDir=%v mode=%v sys=%v", info.Name(), info.IsDir(), info.Mode(), info.Sys())
	}

	var buf [4]byte
	if _, err := dirFile.Read(buf[:]); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("dir.Read() err = %v, want fs.ErrInvalid", err)
	}

	rdf := dirFile.(fs.ReadDirFile)
	batch1, err := rdf.ReadDir(1)
	if err != nil || len(batch1) != 1 || batch1[0].Name() != "a.xml" {
		t.Fatalf("ReadDir(1) #1 = (%v, %v), want [a.xml]", batch1, err)
	}
	batch2, err := rdf.ReadDir(1)
	if err != nil || len(batch2) != 1 || batch2[0].Name() != "b.xml" {
		t.Fatalf("ReadDir(1) #2 = (%v, %v), want [b.xml]", batch2, err)
	}
	if _, err := rdf.ReadDir(1); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadDir(1) #3 err = %v, want io.EOF", err)
	}

	// Corrupt gzip and corrupt tar error paths.
	corruptGzip := []byte("not-gzip")
	if _, err := tarfs.ReadEntry(corruptGzip, "a.xml"); err == nil {
		t.Error("expected ReadEntry error on invalid gzip")
	}
	if _, err := tarfs.ListRegular(corruptGzip); err == nil {
		t.Error("expected ListRegular error on invalid gzip")
	}
	corruptFS := tarfs.New(corruptGzip)
	if _, err := corruptFS.Open("."); err == nil {
		t.Error("expected Open(.) error on invalid gzip")
	}
	if _, err := fs.ReadDir(corruptFS, "."); err == nil {
		t.Error("expected ReadDir(.) error on invalid gzip")
	}

	var badTarGzip bytes.Buffer
	gw := gzip.NewWriter(&badTarGzip)
	_, _ = gw.Write([]byte("not-a-valid-tar-header-block-truncated"))
	_ = gw.Close()
	if _, err := tarfs.ReadEntry(badTarGzip.Bytes(), "a.xml"); err == nil {
		t.Error("expected ReadEntry error on invalid tar stream")
	}
	if _, err := tarfs.ListRegular(badTarGzip.Bytes()); err == nil {
		t.Error("expected ListRegular error on invalid tar stream")
	}
}
