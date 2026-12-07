package csl_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func TestParseAllOfficialLocales(t *testing.T) {
	locs, err := locales.All()
	if err != nil {
		t.Fatalf("locales.All() failed: %v", err)
	}
	if len(locs) < 60 {
		t.Fatalf("expected >=60 locales, got %d", len(locs))
	}
	var enUS *csl.Locale
	for _, l := range locs {
		if l.Lang == "en-US" {
			enUS = l
		}
		if l.Lang == "" {
			t.Errorf("locale missing xml:lang")
		}
	}
	if enUS == nil {
		t.Fatal("en-US locale not found")
	}
	if len(enUS.Terms) < 100 {
		t.Errorf("expected >=100 terms in en-US, got %d", len(enUS.Terms))
	}
	if enUS.Dates["text"] == nil || enUS.Dates["numeric"] == nil {
		t.Errorf("expected text and numeric dates in en-US")
	}
	if enUS.StyleOptions.PunctuationInQuote == nil || !*enUS.StyleOptions.PunctuationInQuote {
		t.Errorf("expected en-US punctuation-in-quote=true")
	}
}

func TestParseStyleAndJSON(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" demote-non-dropping-particle="sort-only" default-locale="en-US">
  <info>
    <title>Test Style</title>
    <id>http://example.org/test</id>
    <updated>2026-01-01T00:00:00Z</updated>
  </info>
  <macro name="author">
    <names variable="author">
      <label form="short" suffix=" "/>
      <name and="symbol" initialize-with=". " delimiter=", "/>
      <et-al font-style="italic"/>
      <substitute>
        <names variable="editor"/>
        <text variable="title"/>
      </substitute>
    </names>
  </macro>
  <citation disambiguate-add-year-suffix="true" collapse="year-suffix-ranged">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <text macro="author"/>
        <date variable="issued">
          <date-part name="year"/>
        </date>
      </group>
    </layout>
  </citation>
  <bibliography hanging-indent="true" second-field-align="flush">
    <sort>
      <key macro="author"/>
      <key variable="issued" sort="descending"/>
    </sort>
    <layout suffix=".">
      <text macro="author" suffix=". "/>
      <text variable="title" font-style="italic"/>
    </layout>
  </bibliography>
</style>`
	st, err := csl.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle failed: %v", err)
	}
	if st.Class != csl.ClassInText || st.DefaultLocale != "en-US" {
		t.Fatalf("unexpected style header: %+v", st)
	}
	if st.DemoteNonDroppingParticle != csl.DemoteSortOnly {
		t.Fatalf("unexpected demote: %v", st.DemoteNonDroppingParticle)
	}
	if !st.InitializeWithHyphen {
		t.Fatalf("expected InitializeWithHyphen default true")
	}
	m := st.Macros["author"]
	if m == nil || len(m.Elements) != 1 {
		t.Fatalf("unexpected macro: %+v", m)
	}
	ns := m.Elements[0].(*csl.Names)
	if !ns.LabelBefore || ns.EtAl == nil || ns.EtAl.Formatting.FontStyle != "italic" || ns.Substitute == nil {
		t.Fatalf("unexpected names element: %+v", ns)
	}
	if st.Citation == nil || !st.Citation.DisambiguateAddYearSuffix || st.Citation.Collapse != csl.CollapseYearSuffixRanged {
		t.Fatalf("unexpected citation: %+v", st.Citation)
	}
	if st.Bibliography == nil || !st.Bibliography.HangingIndent || st.Bibliography.SecondFieldAlign != csl.SecondFieldAlignFlush {
		t.Fatalf("unexpected bibliography: %+v", st.Bibliography)
	}

	jsonInput := `[
		{
			"id": 1,
			"type": "article-journal",
			"title": "Deep Analysis",
			"author": [{"family": "Doe", "given": "John", "comma-suffix": "true", "suffix": "Jr."}],
			"issued": {"date-parts": [[2024, 5, 12]]},
			"page": "123-145",
			"note": "{:original-date: 1999}\nExtra note"
		}
	]`
	items, err := csl.ParseItems([]byte(jsonInput))
	if err != nil {
		t.Fatalf("ParseItems failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	it := items[0]
	if it.ID != "1" || it.Type != csl.KindArticleJournal {
		t.Fatalf("unexpected id/type: %q %q", it.ID, it.Type)
	}
	if pf, _ := it.GetString(csl.VarPageFirst); pf != "123" {
		t.Errorf("expected page-first 123, got %q", pf)
	}
	if od, ok := it.GetDate(csl.VarOriginalDate); !ok || od.Start == nil || od.Start.Year != 1999 {
		t.Errorf("expected original-date 1999 from note cheater syntax, got %+v", od)
	}
	if note, _ := it.GetString(csl.VarNote); note != "Extra note" {
		t.Errorf("expected remaining note 'Extra note', got %q", note)
	}
}

func TestAttributionMetadataProgrammatic(t *testing.T) {
	// Verify every embedded official locale exposes CC BY-SA rights/license programmatically.
	locs, err := locales.All()
	if err != nil {
		t.Fatalf("locales.All(): %v", err)
	}
	var zhCN, enUS *csl.Locale
	for _, loc := range locs {
		if !strings.Contains(loc.Info.License, "creativecommons.org/licenses/by-sa/3.0") {
			t.Errorf("locale %s missing CC BY-SA 3.0 license URL, got %q", loc.Lang, loc.Info.License)
		}
		if loc.Info.Rights == "" {
			t.Errorf("locale %s missing <rights> text", loc.Lang)
		}
		if loc.Lang == "zh-CN" {
			zhCN = loc
		}
		if loc.Lang == "en-US" {
			enUS = loc
		}
	}
	if enUS == nil || len(enUS.Info.Translators) == 0 {
		t.Fatalf("expected en-US translators, got %+v", enUS)
	}
	if zhCN == nil || len(zhCN.Info.Translators) < 4 {
		t.Fatalf("expected zh-CN translators, got %+v", zhCN)
	}

	// Verify StyleInfo exposes ShortTitle, CitationFormat, Authors, Contributors, Rights, and License.
	apaData, err := os.ReadFile(filepath.Join("..", "testdata", "golden", "styles", "apa.csl"))
	if err != nil {
		t.Fatalf("read apa.csl: %v", err)
	}
	apa, err := csl.ParseStyle(apaData)
	if err != nil {
		t.Fatalf("ParseStyle(apa.csl): %v", err)
	}
	if apa.Info.Title != "APA Style 7th edition" {
		t.Errorf("Title = %q", apa.Info.Title)
	}
	if apa.Info.ShortTitle == "" {
		t.Errorf("expected non-empty ShortTitle on apa.csl")
	}
	if apa.Info.CitationFormat != "author-date" {
		t.Errorf("CitationFormat = %q, want author-date", apa.Info.CitationFormat)
	}
	if !strings.Contains(apa.Info.License, "creativecommons.org/licenses/by-sa/3.0") {
		t.Errorf("License = %q", apa.Info.License)
	}
	if apa.Info.Rights == "" {
		t.Errorf("expected non-empty Rights on apa.csl")
	}
	if len(apa.Info.Authors) == 0 || len(apa.Info.Contributors) == 0 {
		t.Errorf("expected Authors and Contributors on apa.csl, got authors=%v contributors=%v", apa.Info.Authors, apa.Info.Contributors)
	}
}

func TestParseItemsCrossrefSingleObjectAndTypes(t *testing.T) {
	// Single JSON object (direct Crossref response) with Crossref work type.
	single := `{"id":"doi1","type":"journal-article","title":"Attention Is All You Need","author":[{"family":"Vaswani","given":"Ashish"}],"issued":{"date-parts":[[2017]]}}`
	items, err := csl.ParseItems([]byte(single))
	if err != nil {
		t.Fatalf("ParseItems(single object): %v", err)
	}
	if len(items) != 1 || items[0].ID != "doi1" || items[0].Type != csl.KindArticleJournal {
		t.Fatalf("unexpected single item: %+v", items)
	}

	// Array with all 4 Crossref type aliases.
	arr := `[
		{"id":"a","type":"journal-article"},
		{"id":"b","type":"proceedings-article"},
		{"id":"c","type":"book-chapter"},
		{"id":"d","type":"dissertation"}
	]`
	many, err := csl.ParseItems([]byte(arr))
	if err != nil {
		t.Fatalf("ParseItems(crossref types): %v", err)
	}
	want := []csl.Kind{csl.KindArticleJournal, csl.KindPaperConference, csl.KindChapter, csl.KindThesis}
	for i, w := range want {
		if many[i].Type != w {
			t.Errorf("item[%d].Type = %q, want %q", i, many[i].Type, w)
		}
	}
}
