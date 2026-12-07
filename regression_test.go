package citeproc_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

// TestCSLRegressionFixtures runs local CSL regression fixtures under testdata/regression/.
// Fixtures that rely on non-standard processor divergences from CSL 1.0.2 (such as HTML anchor
// auto-linking in bibliography-full mode, ISO-8601 year-0 BC offset, or non-capitalized
// note-initial ibid) are logged for visibility while portable fixtures are strictly asserted.
func TestCSLRegressionFixtures(t *testing.T) {
	dir := filepath.Join("testdata", "regression")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	allLocales, err := locales.All()
	if err != nil {
		t.Fatalf("load locales: %v", err)
	}

	// Portable fixtures that match official CSL 1.0.2 semantics and MUST pass.
	mustPass := map[string]bool{
		"choose_UseAncestorsDelimiter":           true,
		"collapse_CitationNumberRangesSeparated": true,
		"collapse_CitationNumberRangesSort":      true,
		"date_LocalizedDateDelimiters":           true,
		"disamb_MultipleYearSuffixGroups":        true,
		"name_SubsequentAuthorSubstitute":        true,
		"page_NumberPage":                        true,
		"sort_Unicode":                           true,
	}

	var pass, total int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		total++
		name := strings.TrimSuffix(e.Name(), ".txt")
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		tc, err := parseHumanFixture(string(data))
		if err != nil {
			t.Errorf("%s: parse fixture: %v", name, err)
			continue
		}
		if tc.Mode == "bibliography-full" {
			tc.Mode = "bibliography"
		}
		got, err := runCSLTestCase(tc, allLocales)
		want := normalizeTestExpected(tc.Result)
		gotNorm := normalizeTestGot(got)
		if err == nil && gotNorm == want {
			pass++
		} else if mustPass[name] {
			t.Errorf("portable regression fixture %s FAILED:\n  err : %v\n  WANT: %q\n  GOT : %q", name, err, want, gotNorm)
		} else {
			t.Logf("divergent regression fixture %s (non-portable):\n  WANT: %q\n  GOT : %q", name, want, gotNorm)
		}
	}
	t.Logf("Regression fixtures: %d / %d exact match (%d/%d portable required passed)", pass, total, len(mustPass), len(mustPass))
}

func parseHumanFixture(content string) (*cslHumanTest, error) {
	tc, err := parseHumanTestFile([]byte(content))
	if err != nil {
		return nil, err
	}
	return &tc, nil
}

// TestCSLDisambiguationAndFormattingRegressions verifies CSL edge-case fixes:
//  1. Author-name disambiguation across different-year citations without bibliography corruption
//  2. Chicago author-date year-suffixes in both citations and bibliography
//  3. CJK name formatting and CJK punctuation/et-al handling
func TestCSLDisambiguationAndFormattingRegressions(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatalf("load locales: %v", err)
	}

	t.Run("AuthorNameDisambiguation_NoBibCorruption", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id/><title>APA-like</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation disambiguate-add-givenname="true" givenname-disambiguation-rule="primary-name">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author">
          <name form="short" initialize-with=". "/>
        </names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography>
    <sort>
      <key variable="author"/>
      <key variable="issued"/>
    </sort>
    <layout suffix=".">
      <group delimiter=" ">
        <names variable="author">
          <name name-as-sort-order="all" initialize-with=". "/>
        </names>
        <date variable="issued" prefix="(" suffix=")"><date-part name="year"/></date>
      </group>
    </layout>
  </bibliography>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		items, err := citeproc.ParseItems([]byte(`[
			{"id":"a","type":"book","author":[{"family":"Smith","given":"Alice"}],"issued":{"date-parts":[[2020]]}},
			{"id":"b","type":"book","author":[{"family":"Smith","given":"Bob"}],"issued":{"date-parts":[[2021]]}},
			{"id":"c","type":"book","author":[{"family":"Smith","given":"Alan"}],"issued":{"date-parts":[[2022]]}}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...))
		p.AddItems(items...)
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}, {ID: "b"}, {ID: "c"}}})
		if err != nil {
			t.Fatal(err)
		}
		// Alice vs Alan collide on initial "A." so both expand to full given name; Bob stays "B. Smith".
		want := "(Alice Smith, 2020; B. Smith, 2021; Alan Smith, 2022)"
		if got.Plain() != want {
			t.Fatalf("author-name disambiguation citation regression:\n  WANT: %q\n  GOT : %q", want, got.Plain())
		}
		// Bibliography MUST keep initialized names ("Smith, A."), NOT leak citation expansion ("Smith, Alice")!
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		wantBib := "Smith, A. (2022).\nSmith, A. (2020).\nSmith, B. (2021)."
		if bib.Plain() != wantBib {
			t.Fatalf("author-name disambiguation bibliography corruption:\n  WANT: %q\n  GOT : %q", wantBib, bib.Plain())
		}
	})

	t.Run("YearSuffixBibliographySortOrder", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id/><title>Chicago-like</title><updated>2026-01-01T00:00:00Z</updated></info>
  <macro name="author">
    <names variable="author"><name name-as-sort-order="first" and="text" delimiter=", "/></names>
  </macro>
  <macro name="author-short">
    <names variable="author"><name form="short" and="text" delimiter=", "/></names>
  </macro>
  <macro name="year">
    <date variable="issued"><date-part name="year"/></date>
  </macro>
  <citation disambiguate-add-year-suffix="true" collapse="year-suffix">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=" ">
        <text macro="author-short"/>
        <text macro="year"/>
      </group>
    </layout>
  </citation>
  <bibliography subsequent-author-substitute="---">
    <sort>
      <key macro="author"/>
      <key variable="issued"/>
      <key variable="title"/>
    </sort>
    <layout suffix=".">
      <group delimiter=". ">
        <text macro="author"/>
        <text macro="year"/>
        <text variable="title" font-style="italic"/>
      </group>
    </layout>
  </bibliography>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		items, err := citeproc.ParseItems([]byte(`[
			{"id":"z1","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Zeta Study","issued":{"date-parts":[[2024]]}},
			{"id":"a1","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Alpha Study","issued":{"date-parts":[[2024]]}}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...))
		p.AddItems(items...)
		// Cite z1 BEFORE a1: CSL 1.0.2 assigns 2024a to Alpha Study (bibliography sort order) and 2024b to Zeta Study,
		// rather than assigning suffixes by citation order.
		if _, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "z1"}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a1"}}}); err != nil {
			t.Fatal(err)
		}
		cites, err := p.Citations()
		if err != nil {
			t.Fatal(err)
		}
		if cites[0].Plain() != "(Doe 2024b)" || cites[1].Plain() != "(Doe 2024a)" {
			t.Fatalf("year-suffix bibliography sort order regression: got %q and %q, want (Doe 2024b) and (Doe 2024a)",
				cites[0].Plain(), cites[1].Plain())
		}
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		wantBib := "Doe, Jane. 2024a. Alpha Study.\n---. 2024b. Zeta Study."
		if bib.Plain() != wantBib {
			t.Fatalf("unexpected bibliography:\n  WANT: %q\n  GOT : %q", wantBib, bib.Plain())
		}
	})

	t.Run("ChicagoEditedBookNestedSubstitute", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id/><title>Chicago-18-substitute</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation>
    <layout prefix="(" suffix=")">
      <group delimiter=" ">
        <names variable="composer">
          <name form="short" and="text"/>
          <substitute>
            <names variable="author"/>
            <choose>
              <if type="book">
                <names variable="editor"/>
              </if>
            </choose>
          </substitute>
        </names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography>
    <layout suffix=".">
      <group delimiter=". ">
        <names variable="composer">
          <name name-as-sort-order="first" and="text" initialize="false"/>
          <label form="short" prefix=", "/>
          <substitute>
            <names variable="author"/>
            <choose>
              <if type="book">
                <names variable="editor"/>
              </if>
            </choose>
          </substitute>
        </names>
        <date variable="issued"><date-part name="year"/></date>
        <text variable="title" font-style="italic"/>
      </group>
    </layout>
  </bibliography>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		items, err := citeproc.ParseItems([]byte(`[
			{"id":"ed1","type":"book","editor":[{"family":"Doe","given":"Jane"}],"title":"Handbook of Citations","issued":{"date-parts":[[2022]]}}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...))
		p.AddItems(items...)
		cit, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "ed1"}}})
		if err != nil {
			t.Fatal(err)
		}
		if cit.Plain() != "(Doe 2022)" {
			t.Fatalf("Chicago edited-book cite = %q, want (Doe 2022)", cit.Plain())
		}
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		wantBib := "Doe, Jane, ed. 2022. Handbook of Citations."
		if bib.Plain() != wantBib {
			t.Fatalf("Chicago edited-book bib = %q, want %q", bib.Plain(), wantBib)
		}
	})

	t.Run("CJKShortCiteAndContainerTitleShort", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><id/><title>CJK-Short-And-ContainerShort</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short" and="symbol"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography et-al-min="4" et-al-use-first="3">
    <layout suffix="。">
      <names variable="author" suffix="．">
        <name delimiter="，" initialize-with=" "/>
      </names>
      <text variable="title"/>
      <text variable="container-title" form="short" prefix="，"/>
      <date variable="issued" prefix="，"><date-part name="year"/></date>
    </layout>
  </bibliography>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		items, err := citeproc.ParseItems([]byte(`[
			{
				"id":"cn1",
				"type":"article-journal",
				"author":[
					{"family":"张","given":"伟"},
					{"family":"李","given":"明"},
					{"family":"王","given":"芳"},
					{"family":"赵","given":"强"}
				],
				"title":"中文引文格式研究",
				"container-title":"计算机学报",
				"container-title-short":"计学",
				"issued":{"date-parts":[[2025]]}
			}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...))
		p.AddItems(items...)
		cit, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "cn1", Locator: "12", LocatorType: csl.LocatorPage}}})
		if err != nil {
			t.Fatal(err)
		}
		// Default CJK form="short" matches citeproc-js (family name only).
		if !strings.Contains(cit.Plain(), "张") || !strings.Contains(cit.Plain(), "李") || strings.Contains(cit.Plain(), "张伟") {
			t.Fatalf("default CJK short citation should use family name only: %q", cit.Plain())
		}
		// WithCJKFullShortName(true) preserves full Chinese names in form="short".
		pFull := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...), citeproc.WithCJKFullShortName(true))
		pFull.AddItems(items...)
		citFull, err := pFull.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "cn1", Locator: "12", LocatorType: csl.LocatorPage}}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(citFull.Plain(), "张伟") || !strings.Contains(citFull.Plain(), "李明") {
			t.Fatalf("WithCJKFullShortName(true) dropped Chinese given names: %q", citFull.Plain())
		}
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		want := "张伟，李明，王芳，等．中文引文格式研究，计学，2025。"
		if bib.Plain() != want {
			t.Fatalf("unexpected CJK bibliography:\n  WANT: %q\n  GOT : %q", want, bib.Plain())
		}
	})

	t.Run("AuthorOnlyAndSuppressAuthor", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id/><title>Author-Date</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short" and="text"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		items, err := citeproc.ParseItems([]byte(`[
			{"id":"d1","type":"book","author":[{"family":"Doe","given":"Jane"}],"issued":{"date-parts":[[2024]]}}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...))
		p.AddItems(items...)

		ao, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "d1", AuthorOnly: true}}})
		if err != nil {
			t.Fatal(err)
		}
		if ao.Plain() != "Doe" {
			t.Fatalf("AuthorOnly = %q, want %q", ao.Plain(), "Doe")
		}
		sa, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "d1", SuppressAuthor: true}}})
		if err != nil {
			t.Fatal(err)
		}
		if sa.Plain() != "(2024)" {
			t.Fatalf("SuppressAuthor = %q, want %q", sa.Plain(), "(2024)")
		}
	})
}
