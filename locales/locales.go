// Package locales provides the official CSL 1.0.2 locale XML files embedded as
// a single deterministic compressed archive (locales.tar.gz) and decompressed
// lazily per requested locale with a small in-memory cache.
//
// The embedded locale files originate from https://github.com/citation-style-language/locales
// and are licensed under CC-BY-SA-3.0 (see THIRD_PARTY_LICENSES). Importing this package is optional;
// users may instead supply their own locale files to citeproc.
//
//go:generate go run ../internal/genlocales -dir .
package locales

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"

	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/internal/tarfs"
)

//go:embed locales.tar.gz
var archiveBytes []byte

// FS exposes the embedded official CSL locale XML files (locales-*.xml) as an
// io/fs.FS (also implementing fs.ReadFileFS and fs.ReadDirFS). Files are
// decompressed lazily from the embedded locales.tar.gz archive on demand.
var FS fs.FS = tarfs.New(archiveBytes)

var (
	cacheMu sync.RWMutex
	cache   = make(map[string]*csl.Locale)

	allOnce sync.Once
	allList []*csl.Locale
	allErr  error
)

// Load lazily decompresses, parses, and caches the locale for lang
// (e.g. "en-US", "zh-CN", "de-DE"). Only the requested locale is parsed.
func Load(lang string) (*csl.Locale, error) {
	if lang == "" || strings.ContainsAny(lang, "/\\") {
		return nil, fmt.Errorf("locales: load %q: %w", lang, fs.ErrNotExist)
	}
	cacheMu.RLock()
	loc, ok := cache[lang]
	cacheMu.RUnlock()
	if ok {
		return loc, nil
	}

	name := "locales-" + lang + ".xml"
	data, err := tarfs.ReadEntry(archiveBytes, name)
	if err != nil {
		return nil, fmt.Errorf("locales: load %q: %w", lang, err)
	}
	parsed, err := csl.ParseLocale(data)
	if err != nil {
		return nil, fmt.Errorf("locales: parse %q: %w", lang, err)
	}

	cacheMu.Lock()
	if existing, exists := cache[lang]; exists {
		cacheMu.Unlock()
		return existing, nil
	}
	cache[lang] = parsed
	cacheMu.Unlock()
	return parsed, nil
}

// List returns the sorted BCP 47 language tags of all embedded CSL locales.
func List() ([]string, error) {
	names, err := tarfs.ListRegular(archiveBytes)
	if err != nil {
		return nil, fmt.Errorf("locales: list: %w", err)
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		tag := strings.TrimSuffix(strings.TrimPrefix(name, "locales-"), ".xml")
		out = append(out, tag)
	}
	return out, nil
}

// All decompresses and parses all embedded CSL locales in a single archive pass.
// Results are cached after the first call and also populate the per-locale Load cache.
func All() ([]*csl.Locale, error) {
	allOnce.Do(func() {
		gr, err := gzip.NewReader(bytes.NewReader(archiveBytes))
		if err != nil {
			allErr = fmt.Errorf("locales: open archive: %w", err)
			return
		}
		defer gr.Close()

		tr := tar.NewReader(gr)
		var list []*csl.Locale
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				allErr = fmt.Errorf("locales: read archive: %w", err)
				return
			}
			if hdr.Typeflag != tar.TypeReg || !strings.HasPrefix(hdr.Name, "locales-") || !strings.HasSuffix(hdr.Name, ".xml") {
				continue
			}
			data, err := io.ReadAll(tr)
			if err != nil {
				allErr = fmt.Errorf("locales: read %s: %w", hdr.Name, err)
				return
			}
			loc, err := csl.ParseLocale(data)
			if err != nil {
				allErr = fmt.Errorf("locales: parse %s: %w", hdr.Name, err)
				return
			}
			list = append(list, loc)
		}

		cacheMu.Lock()
		for i, loc := range list {
			if loc.Lang != "" {
				if existing, exists := cache[loc.Lang]; exists {
					list[i] = existing
				} else {
					cache[loc.Lang] = loc
				}
			}
		}
		cacheMu.Unlock()
		allList = list
	})
	return allList, allErr
}
