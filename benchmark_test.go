package citeproc_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

const benchAuthorDateStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id>bench</id><title>Bench Author-Date</title><updated>2026-01-01T00:00:00Z</updated></info>
  <macro name="author">
    <names variable="author">
      <name name-as-sort-order="first" and="symbol" delimiter=", " initialize-with=". " et-al-min="6" et-al-use-first="3"/>
    </names>
  </macro>
  <macro name="author-short">
    <names variable="author">
      <name form="short" and="symbol" delimiter=", " et-al-min="3" et-al-use-first="1"/>
    </names>
  </macro>
  <citation disambiguate-add-year-suffix="true" disambiguate-add-names="true" disambiguate-add-givenname="true" givenname-disambiguation-rule="primary-name" collapse="year-suffix-ranged">
    <sort>
      <key macro="author"/>
      <key variable="issued"/>
    </sort>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <text macro="author-short"/>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography hanging-indent="true">
    <sort>
      <key macro="author"/>
      <key variable="issued"/>
      <key variable="title"/>
    </sort>
    <layout suffix=".">
      <group delimiter=". ">
        <text macro="author"/>
        <date variable="issued" prefix="(" suffix=")"><date-part name="year"/></date>
        <text variable="title" text-case="title"/>
        <group delimiter=", ">
          <text variable="container-title" font-style="italic"/>
          <text variable="volume"/>
          <text variable="page"/>
        </group>
      </group>
    </layout>
  </bibliography>
</style>`

const benchNumericStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id>bench-num</id><title>Bench Numeric</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation collapse="citation-number">
    <sort><key variable="citation-number"/></sort>
    <layout prefix="[" suffix="]" delimiter=", ">
      <text variable="citation-number"/>
    </layout>
  </citation>
  <bibliography second-field-align="flush">
    <layout suffix=".">
      <text variable="citation-number" prefix="[" suffix="] "/>
      <names variable="author" suffix=", ">
        <name initialize-with=". " delimiter=", " and="text"/>
      </names>
      <text variable="title" quotes="true" suffix=", "/>
      <text variable="container-title" font-style="italic" suffix=", "/>
      <text variable="volume" prefix="vol. " suffix=", "/>
      <text variable="page" prefix="pp. " suffix=", "/>
      <date variable="issued"><date-part name="year"/></date>
    </layout>
  </bibliography>
</style>`

func generateBenchItems(n int) []citeproc.Item {
	surnames := []string{
		"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis",
		"Rodriguez", "Martinez", "Hernandez", "Lopez", "Gonzalez", "Wilson", "Anderson",
		"Thomas", "Taylor", "Moore", "Jackson", "Martin", "Lee", "Perez", "Thompson", "White",
	}
	givens := []string{
		"Alice", "Bob", "Carol", "David", "Eve", "Frank", "Grace", "Henry",
		"Irene", "Jack", "Karen", "Leo", "Mona", "Nathan", "Olivia", "Paul",
	}
	items := make([]citeproc.Item, n)
	for i := 0; i < n; i++ {
		numAuthors := (i % 4) + 1
		authors := make([]citeproc.Name, numAuthors)
		for a := 0; a < numAuthors; a++ {
			authors[a] = citeproc.Name{
				Family: surnames[(i+a*3)%len(surnames)],
				Given:  givens[(i+a*5)%len(givens)],
			}
		}
		year := 1990 + (i % 36)
		items[i] = citeproc.Item{
			ID:   fmt.Sprintf("item-%04d", i),
			Type: csl.KindArticleJournal,
			Strings: map[csl.Variable]string{
				csl.VarTitle:          fmt.Sprintf("A study of citation formatting algorithm variant %d in pure Go", i),
				csl.VarContainerTitle: fmt.Sprintf("Journal of Bibliographic Computing %d", i%12),
				csl.VarVolume:         fmt.Sprintf("%d", (i%50)+1),
				csl.VarPage:           fmt.Sprintf("%d-%d", (i%200)+1, (i%200)+15),
			},
			Names: map[csl.Variable][]citeproc.Name{
				csl.VarAuthor: authors,
			},
			Dates: map[csl.Variable]*citeproc.DateValue{
				csl.VarIssued: {
					Start: &csl.DateComponents{Year: year, HasYear: true, Month: (i % 12) + 1, Day: (i % 28) + 1},
				},
			},
		}
	}
	return items
}

// BenchmarkBibliography1000AuthorDate benchmarks sorting, disambiguating, and formatting
// a 1,000-item author-date bibliography (with HTML serialization).
func BenchmarkBibliography1000AuthorDate(b *testing.B) {
	style, err := citeproc.ParseStyle([]byte(benchAuthorDateStyle))
	if err != nil {
		b.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		b.Fatal(err)
	}
	items := generateBenchItems(1000)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
		proc.AddItems(items...)
		bib, err := proc.Bibliography()
		if err != nil {
			b.Fatal(err)
		}
		if len(bib.Entries) != 1000 {
			b.Fatalf("expected 1000 entries, got %d", len(bib.Entries))
		}
		_ = bib.HTML()
	}
}

// BenchmarkBibliography1000Numeric benchmarks citing and formatting a 1,000-item
// IEEE-like numeric bibliography with citation-number collapsing.
func BenchmarkBibliography1000Numeric(b *testing.B) {
	style, err := citeproc.ParseStyle([]byte(benchNumericStyle))
	if err != nil {
		b.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		b.Fatal(err)
	}
	items := generateBenchItems(1000)
	citeItems := make([]citeproc.CiteItem, len(items))
	for i, it := range items {
		citeItems[i] = citeproc.CiteItem{ID: it.ID}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
		proc.AddItems(items...)
		if _, err := proc.Cite(citeproc.Cluster{Items: citeItems}); err != nil {
			b.Fatal(err)
		}
		bib, err := proc.Bibliography()
		if err != nil {
			b.Fatal(err)
		}
		if len(bib.Entries) != 1000 {
			b.Fatalf("expected 1000 entries, got %d", len(bib.Entries))
		}
		_ = bib.HTML()
	}
}

// --- Real-style and disambiguation benchmarks ---

type benchCSLName struct {
	Family string `json:"family"`
	Given  string `json:"given"`
}

type benchCSLDate struct {
	DateParts [][]int `json:"date-parts"`
}

type benchCSLItem struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	Title          string         `json:"title"`
	Author         []benchCSLName `json:"author"`
	Issued         benchCSLDate   `json:"issued"`
	ContainerTitle string         `json:"container-title,omitempty"`
	Volume         string         `json:"volume,omitempty"`
	Issue          string         `json:"issue,omitempty"`
	Page           string         `json:"page,omitempty"`
	DOI            string         `json:"DOI,omitempty"`
	Publisher      string         `json:"publisher,omitempty"`
	PublisherPlace string         `json:"publisher-place,omitempty"`
	Language       string         `json:"language,omitempty"`
}

func generateBenchCSLJSON(n int, disambig bool) []byte {
	surnames := []string{
		"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis",
		"Rodriguez", "Martinez", "Hernandez", "Lopez", "Gonzalez", "Wilson", "Anderson",
		"Thomas", "Taylor", "Moore", "Jackson", "Martin", "Lee", "Perez", "Thompson", "White",
	}
	givens := []string{
		"Alice", "Bob", "Carol", "David", "Eve", "Frank", "Grace", "Henry",
		"Irene", "Jack", "Karen", "Leo", "Mona", "Nathan", "Olivia", "Paul",
	}
	cjkSurnames := []string{"张", "李", "王", "刘", "陈", "杨", "黄", "赵"}
	cjkGivens := []string{"伟", "娜", "强", "洋", "明", "芳", "磊", "静"}

	out := make([]benchCSLItem, n)
	if disambig {
		// Disambiguation-heavy set: 5 surnames x 4 years = 20 buckets, 5 items per bucket.
		// Within each bucket: 2 identical authors (year-suffix), 1 different given name
		// (given-name disambiguation), and 2 multi-author items sharing primary author
		// (add-names disambiguation).
		disambigSurnames := []string{"Smith", "Johnson", "Williams", "Brown", "Garcia"}
		for i := 0; i < n; i++ {
			bucket := i / 5
			slot := i % 5
			fam := disambigSurnames[bucket%len(disambigSurnames)]
			year := 2020 + (bucket/len(disambigSurnames))%4
			var authors []benchCSLName
			switch slot {
			case 0, 1:
				authors = []benchCSLName{{Family: fam, Given: "Alice"}}
			case 2:
				authors = []benchCSLName{{Family: fam, Given: "Bob"}}
			case 3:
				authors = []benchCSLName{
					{Family: fam, Given: "Alice"},
					{Family: "Davis", Given: "Carol"},
					{Family: "Miller", Given: "David"},
				}
			case 4:
				authors = []benchCSLName{
					{Family: fam, Given: "Alice"},
					{Family: "Davis", Given: "Carol"},
					{Family: "Wilson", Given: "Eve"},
				}
			}
			out[i] = benchCSLItem{
				ID:             fmt.Sprintf("disambig-%04d", i),
				Type:           "article-journal",
				Title:          fmt.Sprintf("Disambiguation stress test study %d on citation processing", i),
				Author:         authors,
				Issued:         benchCSLDate{DateParts: [][]int{{year, (i % 12) + 1, (i % 28) + 1}}},
				ContainerTitle: fmt.Sprintf("Journal of Citation Studies %d", (i%6)+1),
				Volume:         fmt.Sprintf("%d", (i%40)+1),
				Issue:          fmt.Sprintf("%d", (i%4)+1),
				Page:           fmt.Sprintf("%d-%d", (i%200)+1, (i%200)+18),
				DOI:            fmt.Sprintf("10.1000/jcs.%d.%04d", year, i),
				Language:       "en",
			}
		}
	} else {
		for i := 0; i < n; i++ {
			year := 1990 + (i % 36)
			month := (i % 12) + 1
			day := (i % 28) + 1
			isCJK := i%5 == 4
			numAuthors := (i % 4) + 1
			authors := make([]benchCSLName, numAuthors)
			if isCJK {
				for a := 0; a < numAuthors; a++ {
					authors[a] = benchCSLName{
						Family: cjkSurnames[(i+a*3)%len(cjkSurnames)],
						Given:  cjkGivens[(i+a*5)%len(cjkGivens)],
					}
				}
			} else {
				for a := 0; a < numAuthors; a++ {
					authors[a] = benchCSLName{
						Family: surnames[(i+a*3)%len(surnames)],
						Given:  givens[(i+a*5)%len(givens)],
					}
				}
			}

			var typ string
			switch i % 20 {
			case 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11:
				typ = "article-journal"
			case 12, 13, 14, 15:
				typ = "paper-conference"
			case 16, 17, 18:
				typ = "book"
			default:
				typ = "chapter"
			}

			item := benchCSLItem{
				ID:     fmt.Sprintf("item-%04d", i),
				Type:   typ,
				Author: authors,
				Issued: benchCSLDate{DateParts: [][]int{{year, month, day}}},
			}
			if isCJK {
				item.Language = "zh-CN"
				item.Title = fmt.Sprintf("面向大规模学术文献的引文格式化算法研究（实验 %d）", i)
				switch typ {
				case "book":
					item.Publisher = "科学出版社"
					item.PublisherPlace = "北京"
				default:
					item.ContainerTitle = fmt.Sprintf("计算机学报第%d辑", (i%12)+1)
					item.Volume = fmt.Sprintf("%d", (i%50)+1)
					item.Issue = fmt.Sprintf("%d", (i%6)+1)
					item.Page = fmt.Sprintf("%d-%d", (i%200)+1, (i%200)+15)
					item.DOI = fmt.Sprintf("10.11897/SP.J.1016.%d.%04d", year, i)
				}
			} else {
				item.Language = "en"
				item.Title = fmt.Sprintf("A study of citation formatting algorithm variant %d in scholarly publishing", i)
				switch typ {
				case "book":
					item.Publisher = "Academic Press"
					item.PublisherPlace = "New York, NY"
				case "paper-conference":
					item.ContainerTitle = fmt.Sprintf("Proceedings of the International Conference on Bibliometrics %d", (i%10)+1)
					item.Page = fmt.Sprintf("%d-%d", (i%300)+1, (i%300)+12)
					item.Publisher = "ACM"
					item.PublisherPlace = "New York, NY"
				case "chapter":
					item.ContainerTitle = fmt.Sprintf("Handbook of Scholarly Metadata Volume %d", (i%8)+1)
					item.Page = fmt.Sprintf("%d-%d", (i%400)+1, (i%400)+24)
					item.Publisher = "MIT Press"
					item.PublisherPlace = "Cambridge, MA"
				default:
					item.ContainerTitle = fmt.Sprintf("Journal of Bibliographic Computing %d", (i%12)+1)
					item.Volume = fmt.Sprintf("%d", (i%50)+1)
					item.Issue = fmt.Sprintf("%d", (i%6)+1)
					item.Page = fmt.Sprintf("%d-%d", (i%200)+1, (i%200)+15)
					item.DOI = fmt.Sprintf("10.1000/jbc.%d.%04d", year, i)
				}
			}
			out[i] = item
		}
	}

	raw, err := json.Marshal(out)
	if err != nil {
		panic(err)
	}
	return raw
}

// TestExportBenchFixtures exports the deterministic CSL-JSON datasets used by
// the Go benchmarks when CITEPROC_EXPORT_BENCH_FIXTURES is set.
func TestExportBenchFixtures(t *testing.T) {
	dir := os.Getenv("CITEPROC_EXPORT_BENCH_FIXTURES")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	files := []struct {
		name     string
		n        int
		disambig bool
	}{
		{"items-10.json", 10, false},
		{"items-100.json", 100, false},
		{"items-1000.json", 1000, false},
		{"items-disambig-100.json", 100, true},
	}
	for _, f := range files {
		data := generateBenchCSLJSON(f.n, f.disambig)
		if err := os.WriteFile(filepath.Join(dir, f.name), data, 0o644); err != nil {
			t.Fatalf("write %s: %v", f.name, err)
		}
	}
}

type benchStyleSpec struct {
	name       string
	styleFile  string
	localeFile string
}

var benchRealStyles = []benchStyleSpec{
	{"APA", "testdata/golden/styles/apa.csl", "locales-en-US.xml"},
	{"Chicago", "testdata/golden/styles/chicago-author-date.csl", "locales-en-US.xml"},
	{"IEEE", "testdata/golden/styles/ieee.csl", "locales-en-US.xml"},
	{"GBT7714", "testdata/golden/styles/china-national-standard-gb-t-7714-2015-numeric.csl", "locales-zh-CN.xml"},
}

func mustLoadBenchStyleAndLocale(b *testing.B, spec benchStyleSpec) ([]byte, []byte, *citeproc.Style, *citeproc.Locale) {
	b.Helper()
	styleBytes, err := os.ReadFile(spec.styleFile)
	if err != nil {
		b.Fatalf("read %s: %v", spec.styleFile, err)
	}
	localeBytes, err := fs.ReadFile(locales.FS, spec.localeFile)
	if err != nil {
		b.Fatalf("read %s: %v", spec.localeFile, err)
	}
	st, err := citeproc.ParseStyle(styleBytes)
	if err != nil {
		b.Fatalf("parse %s: %v", spec.styleFile, err)
	}
	loc, err := citeproc.ParseLocale(localeBytes)
	if err != nil {
		b.Fatalf("parse %s: %v", spec.localeFile, err)
	}
	return styleBytes, localeBytes, st, loc
}

func mustParseBenchItems(b *testing.B, n int, disambig bool) []citeproc.Item {
	b.Helper()
	items, err := citeproc.ParseItems(generateBenchCSLJSON(n, disambig))
	if err != nil {
		b.Fatalf("parse bench items: %v", err)
	}
	return items
}

var benchSink int

func BenchmarkParseStyleLocale(b *testing.B) {
	for _, spec := range benchRealStyles {
		styleBytes, localeBytes, _, _ := mustLoadBenchStyleAndLocale(b, spec)
		b.Run(spec.name, func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				st, err := citeproc.ParseStyle(styleBytes)
				if err != nil {
					b.Fatal(err)
				}
				loc, err := citeproc.ParseLocale(localeBytes)
				if err != nil {
					b.Fatal(err)
				}
				benchSink = len(st.Macros) + len(loc.Terms)
			}
		})
	}
}

func BenchmarkSingleCiteCold(b *testing.B) {
	spec := benchRealStyles[0] // APA
	styleBytes, localeBytes, _, _ := mustLoadBenchStyleAndLocale(b, spec)
	items := mustParseBenchItems(b, 10, false)[:1]
	cluster := citeproc.Cluster{Items: []citeproc.CiteItem{{ID: items[0].ID}}}

	b.Run("APA", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			st, err := citeproc.ParseStyle(styleBytes)
			if err != nil {
				b.Fatal(err)
			}
			loc, err := citeproc.ParseLocale(localeBytes)
			if err != nil {
				b.Fatal(err)
			}
			proc := citeproc.NewProcessor(st, citeproc.WithLocales(loc))
			proc.AddItems(items...)
			cit, err := proc.Cite(cluster)
			if err != nil {
				b.Fatal(err)
			}
			benchSink = len(cit.HTML())
		}
	})
}

func BenchmarkSingleCiteWarm(b *testing.B) {
	items := mustParseBenchItems(b, 10, false)[:1]
	cluster := citeproc.Cluster{Items: []citeproc.CiteItem{{ID: items[0].ID}}}

	for _, spec := range []benchStyleSpec{benchRealStyles[0], benchRealStyles[2]} { // APA, IEEE
		_, _, st, loc := mustLoadBenchStyleAndLocale(b, spec)
		b.Run(spec.name, func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				proc := citeproc.NewProcessor(st, citeproc.WithLocales(loc))
				proc.AddItems(items...)
				cit, err := proc.Cite(cluster)
				if err != nil {
					b.Fatal(err)
				}
				benchSink = len(cit.HTML())
			}
		})
	}
}

func BenchmarkCluster5(b *testing.B) {
	items10 := mustParseBenchItems(b, 10, false)[:5]
	cite5 := make([]citeproc.CiteItem, 5)
	for i, it := range items10 {
		cite5[i] = citeproc.CiteItem{ID: it.ID}
	}
	cluster5 := citeproc.Cluster{Items: cite5}

	for _, spec := range benchRealStyles {
		_, _, st, loc := mustLoadBenchStyleAndLocale(b, spec)
		b.Run(spec.name, func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				proc := citeproc.NewProcessor(st, citeproc.WithLocales(loc))
				proc.AddItems(items10...)
				cit, err := proc.Cite(cluster5)
				if err != nil {
					b.Fatal(err)
				}
				benchSink = len(cit.HTML())
			}
		})
	}

	// Disambiguation-heavy cluster of 5 same-author-same-year items (APA)
	disambig5 := mustParseBenchItems(b, 100, true)[:5]
	disambigCite5 := make([]citeproc.CiteItem, 5)
	for i, it := range disambig5 {
		disambigCite5[i] = citeproc.CiteItem{ID: it.ID}
	}
	disambigCluster := citeproc.Cluster{Items: disambigCite5}
	_, _, apaSt, enUSLoc := mustLoadBenchStyleAndLocale(b, benchRealStyles[0])
	b.Run("APA-Disambig", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			proc := citeproc.NewProcessor(apaSt, citeproc.WithLocales(enUSLoc))
			proc.AddItems(disambig5...)
			cit, err := proc.Cite(disambigCluster)
			if err != nil {
				b.Fatal(err)
			}
			benchSink = len(cit.HTML())
		}
	})
}

func runBibBench(b *testing.B, st *citeproc.Style, loc *citeproc.Locale, items []citeproc.Item) {
	citeItems := make([]citeproc.CiteItem, len(items))
	for i, it := range items {
		citeItems[i] = citeproc.CiteItem{ID: it.ID}
	}
	cluster := citeproc.Cluster{Items: citeItems}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proc := citeproc.NewProcessor(st, citeproc.WithLocales(loc))
		proc.AddItems(items...)
		if _, err := proc.Cite(cluster); err != nil {
			b.Fatal(err)
		}
		bib, err := proc.Bibliography()
		if err != nil {
			b.Fatal(err)
		}
		if len(bib.Entries) != len(items) {
			b.Fatalf("expected %d entries, got %d", len(items), len(bib.Entries))
		}
		benchSink = len(bib.HTML())
	}
}

func BenchmarkBib100(b *testing.B) {
	items100 := mustParseBenchItems(b, 100, false)
	for _, spec := range benchRealStyles {
		_, _, st, loc := mustLoadBenchStyleAndLocale(b, spec)
		b.Run(spec.name, func(b *testing.B) {
			runBibBench(b, st, loc, items100)
		})
	}

	disambig100 := mustParseBenchItems(b, 100, true)
	_, _, apaSt, enUSLoc := mustLoadBenchStyleAndLocale(b, benchRealStyles[0])
	b.Run("APA-Disambig", func(b *testing.B) {
		runBibBench(b, apaSt, enUSLoc, disambig100)
	})
}

func BenchmarkBib1000(b *testing.B) {
	items1000 := mustParseBenchItems(b, 1000, false)
	for _, spec := range benchRealStyles {
		_, _, st, loc := mustLoadBenchStyleAndLocale(b, spec)
		b.Run(spec.name, func(b *testing.B) {
			runBibBench(b, st, loc, items1000)
		})
	}
}

func BenchmarkSequentialCite1000(b *testing.B) {
	items1000 := mustParseBenchItems(b, 1000, false)
	_, _, apaSt, enUSLoc := mustLoadBenchStyleAndLocale(b, benchRealStyles[0])
	clusters := make([]citeproc.Cluster, len(items1000))
	for i, it := range items1000 {
		clusters[i] = citeproc.Cluster{NoteIndex: i + 1, Items: []citeproc.CiteItem{{ID: it.ID}}}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		proc := citeproc.NewProcessor(apaSt, citeproc.WithLocales(enUSLoc))
		proc.AddItems(items1000...)
		total := 0
		for _, cl := range clusters {
			r, err := proc.Cite(cl)
			if err != nil {
				b.Fatal(err)
			}
			total += len(r.Plain())
		}
		benchSink = total
	}
}
