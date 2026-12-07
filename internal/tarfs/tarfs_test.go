package tarfs_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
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
}
