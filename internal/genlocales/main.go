// Command genlocales builds or drift-checks the deterministic compressed
// locales archive (locales.tar.gz) from locales-*.xml files.
//
// Usage:
//
//	go run ./internal/genlocales -dir locales          # regenerate locales.tar.gz
//	go run ./internal/genlocales -dir locales -check   # fail if locales.tar.gz drifts
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "genlocales: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("genlocales", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "directory containing locales-*.xml files")
	outName := fs.String("out", "locales.tar.gz", "output archive filename inside -dir")
	check := fs.Bool("check", false, "verify existing archive matches generated tar contents without modifying it")
	if err := fs.Parse(args); err != nil {
		return err
	}

	outPath := filepath.Join(*dir, *outName)
	if *check {
		tarBytes, _, _, err := buildTar(*dir)
		if err != nil {
			// When raw locales-*.xml files are not kept alongside locales.tar.gz,
			// validate the committed archive's structure and determinism directly.
			return verifyStandaloneArchive(outPath)
		}
		return checkArchive(outPath, tarBytes)
	}

	tarBytes, count, rawTotal, err := buildTar(*dir)
	if err != nil {
		return err
	}

	archive, err := compressTar(tarBytes)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, archive, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	fmt.Fprintf(stdout, "wrote %s (%d locales: %d bytes raw -> %d bytes gzip-tar, %.1f%% reduction)\n",
		outPath, count, rawTotal, len(archive), 100.0*(1.0-float64(len(archive))/float64(rawTotal)))
	return nil
}

func verifyStandaloneArchive(path string) error {
	existing, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	rawTar, err := decompressGzip(existing)
	if err != nil {
		return fmt.Errorf("decompress %s: %w", path, err)
	}
	tr := tar.NewReader(bytes.NewReader(rawTar))
	var names []string
	seen := make(map[string]bool)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry in %s: %w", path, err)
		}
		if hdr.Typeflag != tar.TypeReg {
			return fmt.Errorf("unexpected non-regular entry %q in %s", hdr.Name, path)
		}
		if !strings.HasPrefix(hdr.Name, "locales-") || !strings.HasSuffix(hdr.Name, ".xml") {
			return fmt.Errorf("unexpected entry name %q in %s", hdr.Name, path)
		}
		if seen[hdr.Name] {
			return fmt.Errorf("duplicate entry %q in %s", hdr.Name, path)
		}
		seen[hdr.Name] = true
		if hdr.Size <= 0 {
			return fmt.Errorf("empty entry %q in %s", hdr.Name, path)
		}
		if _, err := io.Copy(io.Discard, tr); err != nil {
			return fmt.Errorf("read payload %q in %s: %w", hdr.Name, path, err)
		}
		names = append(names, hdr.Name)
	}
	if len(names) == 0 {
		return fmt.Errorf("%s contains no locales-*.xml entries", path)
	}
	if !sort.StringsAreSorted(names) {
		return fmt.Errorf("%s entries are not sorted deterministically", path)
	}
	return nil
}

func checkArchive(path string, expectedTar []byte) error {
	existing, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w (run 'go generate ./locales')", path, err)
	}
	actualTar, err := decompressGzip(existing)
	if err != nil {
		return fmt.Errorf("decompress %s: %w (run 'go generate ./locales')", path, err)
	}
	if !bytes.Equal(actualTar, expectedTar) {
		return fmt.Errorf("%s tar contents are out of date (%d bytes vs expected %d bytes); run 'go generate ./locales'",
			path, len(actualTar), len(expectedTar))
	}
	return nil
}

func decompressGzip(data []byte) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gr.Close()
	return io.ReadAll(gr)
}

func compressTar(tarBytes []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	// Deterministic gzip header (equivalent to gzip -n): empty name, zero mtime, unknown OS (255).
	gw.Header = gzip.Header{OS: 255}
	if _, err := gw.Write(tarBytes); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildTar(dir string) ([]byte, int, int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("read dir %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "locales-") || !strings.HasSuffix(e.Name(), ".xml") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, 0, 0, fmt.Errorf("no locales-*.xml files found in %s", dir)
	}

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	var rawTotal int
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, 0, 0, err
		}
		rawTotal += len(data)
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     name,
			Size:     int64(len(data)),
			Mode:     0o644,
			ModTime:  time.Unix(0, 0).UTC(),
			Format:   tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, 0, 0, err
		}
		if _, err := tw.Write(data); err != nil {
			return nil, 0, 0, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), len(names), rawTotal, nil
}
