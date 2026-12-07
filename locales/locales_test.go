package locales_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func TestLazyLoadAndCache(t *testing.T) {
	en1, err := locales.Load("en-US")
	if err != nil {
		t.Fatalf("Load(en-US): %v", err)
	}
	en2, err := locales.Load("en-US")
	if err != nil {
		t.Fatalf("second Load(en-US): %v", err)
	}
	if en1 != en2 {
		t.Errorf("expected cached pointer reuse from Load(en-US)")
	}
	if en1.Lang != "en-US" || len(en1.Terms) < 100 {
		t.Errorf("unexpected en-US locale: lang=%q terms=%d", en1.Lang, len(en1.Terms))
	}

	zh, err := locales.Load("zh-CN")
	if err != nil {
		t.Fatalf("Load(zh-CN): %v", err)
	}
	if zh.Lang != "zh-CN" || len(zh.Info.Translators) == 0 {
		t.Errorf("unexpected zh-CN locale: lang=%q translators=%v", zh.Lang, zh.Info.Translators)
	}

	for _, tc := range []struct {
		name string
		lang string
	}{
		{name: "missing locale", lang: "xx-MISSING"},
		{name: "empty locale", lang: ""},
		{name: "forward slash traversal", lang: "../etc/passwd"},
		{name: "backslash traversal", lang: `en\US`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := locales.Load(tc.lang)
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Load(%q) err = %v, want fs.ErrNotExist", tc.lang, err)
			}
		})
	}
}

func TestAllCachesAllLocales(t *testing.T) {
	all1, err := locales.All()
	if err != nil {
		t.Fatalf("locales.All(): %v", err)
	}
	if len(all1) != 63 {
		t.Fatalf("len(All()) = %d, want 63", len(all1))
	}
	all2, err := locales.All()
	if err != nil {
		t.Fatalf("second locales.All(): %v", err)
	}
	if len(all2) != len(all1) || all1[0] != all2[0] {
		t.Errorf("expected cached slice/pointers from second All() call")
	}

	byLang := make(map[string]*csl.Locale, len(all1))
	for _, loc := range all1 {
		if loc.Lang == "" {
			t.Errorf("locale in All() has empty Lang")
		}
		byLang[loc.Lang] = loc
	}

	// Verify All() includes every tag from List() and Load() returns matching locale data.
	tags, err := locales.List()
	if err != nil {
		t.Fatalf("List(): %v", err)
	}
	for _, tag := range tags {
		fromAll, ok := byLang[tag]
		if !ok {
			t.Errorf("List() tag %q missing from All()", tag)
			continue
		}
		fromLoad, err := locales.Load(tag)
		if err != nil {
			t.Errorf("Load(%q) after All() failed: %v", tag, err)
			continue
		}
		if fromLoad.Lang != fromAll.Lang || len(fromLoad.Terms) != len(fromAll.Terms) {
			t.Errorf("Load(%q) = (lang=%q terms=%d), want (lang=%q terms=%d)",
				tag, fromLoad.Lang, len(fromLoad.Terms), fromAll.Lang, len(fromAll.Terms))
		}
	}
}

func TestListAndFSCompliance(t *testing.T) {
	tags, err := locales.List()
	if err != nil {
		t.Fatalf("List(): %v", err)
	}
	if len(tags) != 63 {
		t.Fatalf("expected 63 embedded locales, got %d", len(tags))
	}
	if !sort.StringsAreSorted(tags) {
		t.Errorf("List() tags not sorted")
	}

	if err := fstest.TestFS(locales.FS, "locales-en-US.xml", "locales-zh-CN.xml", "locales-de-DE.xml"); err != nil {
		t.Fatalf("fstest.TestFS(locales.FS): %v", err)
	}

	data, err := fs.ReadFile(locales.FS, "locales-en-US.xml")
	if err != nil {
		t.Fatalf("fs.ReadFile(locales-en-US.xml): %v", err)
	}
	if !bytes.Contains(data, []byte(`xml:lang="en-US"`)) {
		t.Errorf("decompressed locales-en-US.xml missing xml:lang attribute")
	}
}

func TestLocalesArchiveUpToDate(t *testing.T) {
	committed, err := os.ReadFile("locales.tar.gz")
	if err != nil {
		t.Fatalf("read locales.tar.gz: %v", err)
	}
	gr, err := gzip.NewReader(bytes.NewReader(committed))
	if err != nil {
		t.Fatalf("gunzip locales.tar.gz: %v", err)
	}
	actualTar, err := io.ReadAll(gr)
	if err != nil {
		_ = gr.Close()
		t.Fatalf("read decompressed locales.tar.gz: %v", err)
	}
	if err := gr.Close(); err != nil {
		t.Fatalf("close gzip reader: %v", err)
	}

	// Verify archive entries are sorted, non-empty, valid regular locales-*.xml files.
	tr := tar.NewReader(bytes.NewReader(actualTar))
	var archiveNames []string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read tar entry: %v", err)
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasPrefix(hdr.Name, "locales-") || !strings.HasSuffix(hdr.Name, ".xml") {
			t.Fatalf("unexpected tar entry %q (type=%v)", hdr.Name, hdr.Typeflag)
		}
		if hdr.Size <= 0 {
			t.Fatalf("empty tar entry %q", hdr.Name)
		}
		archiveNames = append(archiveNames, hdr.Name)
	}
	if len(archiveNames) != 63 {
		t.Fatalf("expected 63 locales in archive, got %d", len(archiveNames))
	}
	if !sort.StringsAreSorted(archiveNames) {
		t.Fatalf("archive entries are not sorted")
	}

	// When raw locales-*.xml files are present locally (e.g. during locale refreshes),
	// also enforce byte-for-byte tar parity against them.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "locales-") && strings.HasSuffix(e.Name(), ".xml") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return
	}
	sort.Strings(names)

	var expectedTar bytes.Buffer
	tw := tar.NewWriter(&expectedTar)
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := tw.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg,
			Name:     name,
			Size:     int64(len(data)),
			Mode:     0o644,
			ModTime:  time.Unix(0, 0).UTC(),
			Format:   tar.FormatUSTAR,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actualTar, expectedTar.Bytes()) {
		t.Fatalf("locales.tar.gz tar contents have drifted from locales-*.xml (%d vs %d bytes); run 'go generate ./locales'", len(actualTar), expectedTar.Len())
	}
}

func TestConcurrentLoadRace(t *testing.T) {
	langs := []string{"en-US", "zh-CN", "de-DE", "fr-FR", "ja-JP", "es-ES"}
	var wg sync.WaitGroup
	errs := make(chan error, len(langs)*4)
	for i := 0; i < 4; i++ {
		for _, lang := range langs {
			wg.Add(1)
			go func(l string) {
				defer wg.Done()
				loc, err := locales.Load(l)
				if err != nil {
					errs <- err
					return
				}
				if loc.Lang != l {
					errs <- fs.ErrInvalid
				}
			}(lang)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
