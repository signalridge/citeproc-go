package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckArchiveIgnoresGzipEncodingDifferences(t *testing.T) {
	dir := t.TempDir()
	xmlContent := []byte(`<locale xml:lang="en-US"><terms><term name="and">and</term></terms></locale>`)
	if err := os.WriteFile(filepath.Join(dir, "locales-en-US.xml"), xmlContent, 0o644); err != nil {
		t.Fatal(err)
	}

	expectedTar, _, _, err := buildTar(dir)
	if err != nil {
		t.Fatalf("buildTar: %v", err)
	}

	// Compress with a different gzip level (NoCompression vs BestCompression) to
	// simulate toolchain-dependent DEFLATE byte differences across Go versions.
	var diffGzip bytes.Buffer
	gw, err := gzip.NewWriterLevel(&diffGzip, gzip.NoCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gw.Write(expectedTar); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	archivePath := filepath.Join(dir, "locales.tar.gz")
	if err := os.WriteFile(archivePath, diffGzip.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := checkArchive(archivePath, expectedTar); err != nil {
		t.Fatalf("checkArchive rejected identical tar compressed with different gzip settings: %v", err)
	}

	// Mutating an XML file must cause checkArchive to fail.
	if err := os.WriteFile(filepath.Join(dir, "locales-en-US.xml"), append(xmlContent, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	driftedTar, _, _, err := buildTar(dir)
	if err != nil {
		t.Fatalf("buildTar after mutation: %v", err)
	}
	if err := checkArchive(archivePath, driftedTar); err == nil {
		t.Fatalf("expected checkArchive to detect drifted tar contents")
	}
}

func makeRawArchive(t *testing.T, writeEntries func(tw *tar.Writer)) []byte {
	t.Helper()
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	writeEntries(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := compressTar(tarBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRunGenerateAndCheckModes(t *testing.T) {
	dir := t.TempDir()
	// Include ignored files/dirs alongside valid locales-*.xml files.
	if err := os.Mkdir(filepath.Join(dir, "locales-subdir.xml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatal(err)
	}
	enXML := `<locale xml:lang="en-US"><terms><term name="and">and</term></terms></locale>`
	deXML := `<locale xml:lang="de-DE"><terms><term name="and">und</term></terms></locale>`
	if err := os.WriteFile(filepath.Join(dir, "locales-en-US.xml"), []byte(enXML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "locales-de-DE.xml"), []byte(deXML), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-dir", dir, "-out", "custom.tar.gz"}, &stdout, &stderr); err != nil {
		t.Fatalf("run generate: %v", err)
	}
	if !strings.Contains(stdout.String(), "2 locales:") {
		t.Errorf("unexpected stdout: %q", stdout.String())
	}

	// Deterministic output: running again produces byte-for-byte identical archive.
	firstBytes, err := os.ReadFile(filepath.Join(dir, "custom.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if err := run([]string{"-dir", dir, "-out", "custom.tar.gz"}, &stdout, &stderr); err != nil {
		t.Fatalf("run generate #2: %v", err)
	}
	secondBytes, err := os.ReadFile(filepath.Join(dir, "custom.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Errorf("compressTar output is not deterministic across runs")
	}

	// Check mode with raw XML files present succeeds.
	if err := run([]string{"-dir", dir, "-out", "custom.tar.gz", "-check"}, &stdout, &stderr); err != nil {
		t.Fatalf("run -check with XML files: %v", err)
	}

	// Remove raw XML files -> -check falls back to verifyStandaloneArchive.
	_ = os.Remove(filepath.Join(dir, "locales-en-US.xml"))
	_ = os.Remove(filepath.Join(dir, "locales-de-DE.xml"))
	if err := run([]string{"-dir", dir, "-out", "custom.tar.gz", "-check"}, &stdout, &stderr); err != nil {
		t.Fatalf("run -check standalone: %v", err)
	}

	// Generating without raw XML files fails.
	if err := run([]string{"-dir", dir, "-out", "custom.tar.gz"}, &stdout, &stderr); err == nil {
		t.Error("expected error generating from dir without locales-*.xml")
	}

	// Help flag writes usage text to stderr.
	stderr.Reset()
	if err := run([]string{"-h"}, &stdout, &stderr); err == nil || !strings.Contains(stderr.String(), "-check") {
		t.Errorf("run(-h) err=%v stderr=%q, want usage output", err, stderr.String())
	}
}

func TestBuildTarAndCheckArchiveErrors(t *testing.T) {
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	if _, _, _, err := buildTar(missingDir); err == nil || !strings.Contains(err.Error(), "read dir") {
		t.Errorf("buildTar(missingDir) err = %v, want read dir error", err)
	}

	emptyDir := t.TempDir()
	if _, _, _, err := buildTar(emptyDir); err == nil || !strings.Contains(err.Error(), "no locales-*.xml files found") {
		t.Errorf("buildTar(emptyDir) err = %v, want no locales-*.xml error", err)
	}

	missingArchive := filepath.Join(emptyDir, "missing.tar.gz")
	if err := checkArchive(missingArchive, []byte("tar")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("checkArchive(missing) err = %v, want os.ErrNotExist", err)
	}

	badGzip := filepath.Join(emptyDir, "bad.tar.gz")
	if err := os.WriteFile(badGzip, []byte("not-gzip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkArchive(badGzip, []byte("tar")); err == nil || !strings.Contains(err.Error(), "decompress") {
		t.Errorf("checkArchive(badGzip) err = %v, want decompress error", err)
	}
}

func TestVerifyStandaloneArchiveErrors(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	if err := verifyStandaloneArchive(filepath.Join(dir, "nope.tar.gz")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file err = %v, want os.ErrNotExist", err)
	}
	if err := verifyStandaloneArchive(writeFile("bad-gz.tar.gz", []byte("bad"))); err == nil || !strings.Contains(err.Error(), "decompress") {
		t.Errorf("bad gzip err = %v", err)
	}

	badTarBytes, err := compressTar([]byte("truncated-tar-data"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyStandaloneArchive(writeFile("bad-tar.tar.gz", badTarBytes)); err == nil || !strings.Contains(err.Error(), "read tar entry") {
		t.Errorf("bad tar err = %v", err)
	}

	cases := []struct {
		name    string
		wantErr string
		build   func(tw *tar.Writer)
	}{
		{
			name:    "non-regular entry",
			wantErr: "unexpected non-regular entry",
			build: func(tw *tar.Writer) {
				_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "locales-dir.xml", Mode: 0o755, ModTime: time.Unix(0, 0).UTC()})
			},
		},
		{
			name:    "unexpected entry name",
			wantErr: "unexpected entry name",
			build: func(tw *tar.Writer) {
				_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "other.txt", Size: 1, Mode: 0o644, ModTime: time.Unix(0, 0).UTC()})
				_, _ = tw.Write([]byte("x"))
			},
		},
		{
			name:    "duplicate entry",
			wantErr: "duplicate entry",
			build: func(tw *tar.Writer) {
				for range 2 {
					_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "locales-en-US.xml", Size: 1, Mode: 0o644, ModTime: time.Unix(0, 0).UTC()})
					_, _ = tw.Write([]byte("x"))
				}
			},
		},
		{
			name:    "empty entry",
			wantErr: "empty entry",
			build: func(tw *tar.Writer) {
				_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "locales-en-US.xml", Size: 0, Mode: 0o644, ModTime: time.Unix(0, 0).UTC()})
			},
		},
		{
			name:    "no entries",
			wantErr: "contains no locales-*.xml entries",
			build:   func(tw *tar.Writer) {},
		},
		{
			name:    "unsorted entries",
			wantErr: "not sorted deterministically",
			build: func(tw *tar.Writer) {
				for _, n := range []string{"locales-zh-CN.xml", "locales-en-US.xml"} {
					_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: n, Size: 1, Mode: 0o644, ModTime: time.Unix(0, 0).UTC()})
					_, _ = tw.Write([]byte("x"))
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeFile(strings.ReplaceAll(tc.name, " ", "_")+".tar.gz", makeRawArchive(t, tc.build))
			err := verifyStandaloneArchive(p)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("verifyStandaloneArchive(%s) err = %v, want substring %q", tc.name, err, tc.wantErr)
			}
		})
	}
}
