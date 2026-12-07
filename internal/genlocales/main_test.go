package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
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
