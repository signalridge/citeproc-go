package citeproc_test

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func mustLoadLocale(t *testing.T, tag string) *csl.Locale {
	t.Helper()
	loc, err := locales.Load(tag)
	if err != nil {
		t.Fatalf("locales.Load(%q): %v", tag, err)
	}
	return loc
}

func TestIsNumericAndNumberFormatting(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation>
    <layout>
      <choose>
        <if is-numeric="number"><text value="NUM"/></if>
        <else><text value="not"/></else>
      </choose>
      <text variable="number" prefix=" text=[" suffix="]"/>
      <number variable="number" prefix=" number=[" suffix="]"/>
      <label variable="number" form="short" prefix=" label=[" suffix="]"/>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	enUS := mustLoadLocale(t, "en-US")

	cases := []struct {
		input string
		want  string
	}{
		{"2nd edition", "not text=[2nd edition] number=[2nd edition] label=[no.]"},
		{"2nd ed.", "not text=[2nd ed.] number=[2nd ed.] label=[no.]"},
		{"3rd edition", "not text=[3rd edition] number=[3rd edition] label=[no.]"},
		{"Vol. 2", "not text=[Vol. 2] number=[Vol. 2] label=[no.]"},
		{"RFC 2616", "not text=[RFC 2616] number=[RFC 2616] label=[no.]"},
		{"TR-2020-01", "not text=[TR-2020-01] number=[TR-2020-01] label=[no.]"},
		{"GB/T 7714-2015", "not text=[GB/T 7714-2015] number=[GB/T 7714-2015] label=[no.]"},
		{"NIST SP 800-53", "not text=[NIST SP 800-53] number=[NIST SP 800-53] label=[no.]"},
		{"US6285999B1", "not text=[US6285999B1] number=[US6285999B1] label=[no.]"},
		{"ISO 9001:2015", "not text=[ISO 9001:2015] number=[ISO 9001:2015] label=[no.]"},
		{"2020-01", "NUM text=[2020–01] number=[2020–01] label=[nos.]"},
		{"5-8", "NUM text=[5–8] number=[5–8] label=[nos.]"},
		{"5 & 6", "NUM text=[5 & 6] number=[5 & 6] label=[nos.]"},
		{"12a-14b", "NUM text=[12a–14b] number=[12a–14b] label=[nos.]"},
		{"iv-vi", "NUM text=[iv–vi] number=[iv–vi] label=[nos.]"},
		{"2nd", "NUM text=[2nd] number=[2nd] label=[no.]"},
		{"L2d", "NUM text=[L2d] number=[L2d] label=[no.]"},
		{"A1", "NUM text=[A1] number=[A1] label=[no.]"},
	}

	for _, tc := range cases {
		proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
		proc.AddItems(csl.Item{
			ID:      "i1",
			Type:    csl.KindReport,
			Strings: map[csl.Variable]string{csl.VarNumber: tc.input},
		})
		got, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}})
		if err != nil {
			t.Fatalf("input %q: Cite: %v", tc.input, err)
		}
		if got.Plain() != tc.want {
			t.Errorf("input %q:\n  got:  %q\n  want: %q", tc.input, got.Plain(), tc.want)
		}
	}
}

func TestTitleCasePreservesSingleCapitalsAndAllCaps(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text variable="title" text-case="title"/></layout></citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	enUS := mustLoadLocale(t, "en-US")

	cases := []struct {
		title string
		want  string
	}{
		{"The C programming language", "The C Programming Language"},
		{"Vitamin A deficiency in children", "Vitamin A Deficiency in Children"},
		{"Hepatitis C virus infection", "Hepatitis C Virus Infection"},
		{"Type A and type B personalities: a review", "Type A and Type B Personalities: A Review"},
		{"From A to Z", "From A to Z"},
		{"PLOS ONE", "PLOS ONE"},
		{"NASA AND THE USA", "NASA AND THE USA"},
		{"JAMA", "JAMA"},
		{"BMJ", "BMJ"},
		{"PNAS", "PNAS"},
		{"UNIX", "UNIX"},
		{"UK", "UK"},
		{"E=mc2 and relativity", "E=mc2 and Relativity"},
	}

	for _, tc := range cases {
		proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
		proc.AddItems(csl.Item{
			ID:      "i1",
			Type:    csl.KindBook,
			Strings: map[csl.Variable]string{csl.VarTitle: tc.title, csl.VarLanguage: "en"},
		})
		got, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}})
		if err != nil {
			t.Fatalf("title %q: Cite: %v", tc.title, err)
		}
		if got.Plain() != tc.want {
			t.Errorf("title %q:\n  got:  %q\n  want: %q", tc.title, got.Plain(), tc.want)
		}
	}
}

func TestYearSuffixExcludedFromMacroSortKeys(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <macro name="author"><names variable="author"><name form="short"/></names></macro>
  <macro name="issued"><date variable="issued"><date-part name="year"/></date></macro>
  <citation disambiguate-add-year-suffix="true" collapse="year">
    <sort>
      <key macro="author"/>
      <key macro="issued" sort="descending"/>
    </sort>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <text macro="author"/>
        <text macro="issued"/>
      </group>
    </layout>
  </citation>
  <bibliography>
    <sort>
      <key macro="author"/>
      <key macro="issued" sort="descending"/>
      <key variable="title"/>
    </sort>
    <layout suffix=".">
      <group delimiter=", ">
        <text macro="author"/>
        <text macro="issued"/>
        <text variable="title"/>
      </group>
    </layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	enUS := mustLoadLocale(t, "en-US")
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
	proc.AddItems(
		csl.Item{
			ID:      "s1",
			Type:    csl.KindArticleJournal,
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {DateParts: [][]int{{2020}}, Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
			Strings: map[csl.Variable]string{csl.VarTitle: "First paper"},
		},
		csl.Item{
			ID:      "s2",
			Type:    csl.KindArticleJournal,
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {DateParts: [][]int{{2020}}, Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
			Strings: map[csl.Variable]string{csl.VarTitle: "Second paper"},
		},
	)
	if _, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "s1"}, {ID: "s2"}}}); err != nil {
		t.Fatalf("Cite: %v", err)
	}
	cites, err := proc.Citations()
	if err != nil {
		t.Fatalf("Citations: %v", err)
	}
	if got, want := cites[0].Plain(), "(Smith, 2020a, 2020b)"; got != want {
		t.Errorf("citation:\n  got:  %q\n  want: %q", got, want)
	}
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatalf("Bibliography: %v", err)
	}
	if len(bib.Entries) != 2 {
		t.Fatalf("expected 2 bib entries, got %d", len(bib.Entries))
	}
	if got, want := bib.Entries[0].Rendered.Plain(), "Smith, 2020a, First paper."; got != want {
		t.Errorf("bib[0]: got %q, want %q", got, want)
	}
	if got, want := bib.Entries[1].Rendered.Plain(), "Smith, 2020b, Second paper."; got != want {
		t.Errorf("bib[1]: got %q, want %q", got, want)
	}
}

func TestNoteInitialExplicitTextCaseWins(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-GB">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation>
    <layout suffix=".">
      <choose>
        <if position="ibid-with-locator">
          <group delimiter=" ">
            <text term="ibid" strip-periods="true" text-case="lowercase"/>
            <text variable="locator"/>
          </group>
        </if>
        <else-if position="ibid">
          <text term="ibid" strip-periods="true" text-case="lowercase"/>
        </else-if>
        <else>
          <text variable="title"/>
        </else>
      </choose>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	enGB := mustLoadLocale(t, "en-GB")
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enGB))
	proc.AddItems(csl.Item{
		ID:      "k1",
		Type:    csl.KindBook,
		Strings: map[csl.Variable]string{csl.VarTitle: "Literate Programming"},
	})
	if _, err := proc.Cite(citeproc.Cluster{NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "k1", Locator: "99"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.Cite(citeproc.Cluster{NoteIndex: 2, Items: []citeproc.CiteItem{{ID: "k1", Locator: "101"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := proc.Cite(citeproc.Cluster{NoteIndex: 3, Items: []citeproc.CiteItem{{ID: "k1", Locator: "101"}}}); err != nil {
		t.Fatal(err)
	}
	cites, err := proc.Citations()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cites[1].Plain(), "ibid 101."; got != want {
		t.Errorf("cite[1]: got %q, want %q", got, want)
	}
	if got, want := cites[2].Plain(), "ibid."; got != want {
		t.Errorf("cite[2]: got %q, want %q", got, want)
	}
}

func TestSubstituteBranchSuppressesVariableWithinBranch(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <macro name="source">
    <group delimiter=", ">
      <text variable="container-title" font-style="italic"/>
      <group delimiter=" ">
        <number variable="edition" form="ordinal"/>
        <label variable="edition" form="short"/>
      </group>
      <group delimiter=" ">
        <label variable="volume" form="short"/>
        <number variable="volume"/>
      </group>
    </group>
  </macro>
  <macro name="sub-ref">
    <group delimiter=", ">
      <text variable="container-title" font-style="italic"/>
      <text macro="source"/>
    </group>
  </macro>
  <citation>
    <layout suffix=".">
      <group delimiter=", ">
        <names variable="author">
          <name/>
          <substitute>
            <text macro="sub-ref"/>
          </substitute>
        </names>
        <text macro="source"/>
      </group>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	enUS := mustLoadLocale(t, "en-US")
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
	proc.AddItems(csl.Item{
		ID:   "enc",
		Type: csl.KindEntryEncyclopedia,
		Strings: map[csl.Variable]string{
			csl.VarContainerTitle: "Encyclopaedia Britannica",
			csl.VarEdition:        "15",
			csl.VarVolume:         "9",
		},
	})
	got, err := proc.Cite(citeproc.Cluster{NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "enc"}}})
	if err != nil {
		t.Fatalf("Cite: %v", err)
	}
	want := "Encyclopaedia Britannica, 15th ed., vol. 9."
	if got.Plain() != want {
		t.Errorf("got  %q\nwant %q", got.Plain(), want)
	}
}

func TestGroupSuppressionWithElseTerm(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography>
    <layout>
      <text variable="title"/>
      <group prefix=" [" suffix="]" delimiter=" ">
        <choose>
          <if type="book"/>
          <else><text term="accessed"/></else>
        </choose>
        <date form="text" variable="issued"/>
      </group>
    </layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	enUS := mustLoadLocale(t, "en-US")
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
	proc.AddItems(csl.Item{
		ID:      "a1",
		Type:    csl.KindArticleJournal,
		Strings: map[csl.Variable]string{csl.VarTitle: "Undated"},
	})
	if _, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a1"}}}); err != nil {
		t.Fatal(err)
	}
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := bib.Entries[0].Rendered.Plain(), "Undated"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSubsequentAuthorSubstituteUsesStructuredNames(t *testing.T) {
	t.Run("initialized_different_given_names_not_substituted", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-GB">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography subsequent-author-substitute="——">
    <layout>
      <names variable="author">
        <name name-as-sort-order="all" sort-separator=" " initialize-with=""/>
      </names>
      <text variable="title" prefix=", "/>
    </layout>
  </bibliography>
</style>`
		style, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		proc := citeproc.NewProcessor(style, citeproc.WithLocales(mustLoadLocale(t, "en-GB")))
		proc.AddItems(
			csl.Item{ID: "s3", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "Jane"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "A"}},
			csl.Item{ID: "s1", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "B"}},
			csl.Item{ID: "s2", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "C"}},
		)
		if _, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "s3"}, {ID: "s1"}, {ID: "s2"}}}); err != nil {
			t.Fatal(err)
		}
		bib, err := proc.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"Smith J, A", "Smith J, B", "——, C"}
		for i, w := range want {
			if got := bib.Entries[i].Rendered.Plain(); got != w {
				t.Errorf("bib[%d]: got %q, want %q", i, got, w)
			}
		}
	})

	t.Run("disambiguated_et_al_authors_not_substituted", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation disambiguate-add-names="true" et-al-min="3" et-al-use-first="1">
    <layout prefix="(" suffix=")" delimiter="; ">
      <names variable="author"><name form="short" and="text"/></names>
    </layout>
  </citation>
  <bibliography et-al-min="3" et-al-use-first="1" subsequent-author-substitute="———">
    <layout suffix=".">
      <names variable="author"><name name-as-sort-order="first" and="text" delimiter-precedes-last="always"/></names>
      <text variable="title" prefix=". "/>
    </layout>
  </bibliography>
</style>`
		style, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		proc := citeproc.NewProcessor(style, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
		proc.AddItems(
			csl.Item{ID: "same1", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "John"}, {Family: "Roe", Given: "Richard"}, {Family: "Poe", Given: "Edgar"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Alpha"}},
			csl.Item{ID: "same2", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "John"}, {Family: "Roe", Given: "Richard"}, {Family: "Moe", Given: "Maurice"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Beta"}},
		)
		if _, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "same1"}, {ID: "same2"}}}); err != nil {
			t.Fatal(err)
		}
		bib, err := proc.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := bib.Entries[0].Rendered.Plain(), "Doe, John, Richard Roe, and Edgar Poe. Alpha."; got != want {
			t.Errorf("bib[0]: got %q, want %q", got, want)
		}
		if got, want := bib.Entries[1].Rendered.Plain(), "Doe, John, Richard Roe, and Maurice Moe. Beta."; got != want {
			t.Errorf("bib[1]: got %q, want %q", got, want)
		}
	})
}

func TestStringValuedDates(t *testing.T) {
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"d1","type":"article-magazine","author":[{"family":"Lee","given":"Min-jun"}],"title":"String Date","issued":"2020-03-15"},
		{"id":"d2","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Empty Date","issued":""}
	]`))
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}
	dv, ok := items[0].GetDate(csl.VarIssued)
	if !ok || dv.Start == nil || dv.Start.Year != 2020 || dv.Start.Month != 3 || dv.Start.Day != 15 {
		t.Fatalf("expected 2020-03-15, got %+v", dv)
	}
	if _, ok := items[1].GetDate(csl.VarIssued); ok {
		t.Fatalf("expected empty string date not to be stored")
	}
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout prefix="(" suffix=")"><names variable="author"><name form="short"/></names><date variable="issued" prefix=", "><date-part name="year"/></date></layout></citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
	proc.AddItems(items...)
	got, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "d1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "(Lee, 2020)"; got.Plain() != want {
		t.Errorf("got %q, want %q", got.Plain(), want)
	}
}

func TestLiteralDateEmittedOnlyForYearDate(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography>
    <layout suffix=".">
      <group delimiter=". ">
        <date variable="issued"><date-part name="year"/></date>
        <text variable="title"/>
        <date variable="issued"><date-part name="month"/><date-part name="day" prefix=" "/></date>
      </group>
    </layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
	proc.AddItems(csl.Item{
		ID:      "ip",
		Type:    csl.KindArticleJournal,
		Strings: map[csl.Variable]string{csl.VarTitle: "Forthcoming Work"},
		Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "in press"}},
	})
	if _, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "ip"}}}); err != nil {
		t.Fatal(err)
	}
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := bib.Entries[0].Rendered.Plain(), "in press. Forthcoming Work."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEmptyCiteInClusterNoDanglingDelimiter(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation collapse="year-suffix" cite-group-delimiter=", ">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=" ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
	proc.AddItems(
		csl.Item{ID: "a", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}}},
		csl.Item{ID: "empty", Type: csl.KindWebpage, Strings: map[csl.Variable]string{csl.VarTitle: "No Author No Date"}},
	)
	got, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}, {ID: "empty"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "(Smith 2020)"; got.Plain() != want {
		t.Errorf("got %q, want %q", got.Plain(), want)
	}
}

func TestCJKShortNameOption(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	enUS := mustLoadLocale(t, "en-US")
	items := []csl.Item{
		{ID: "jp", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "村上", Given: "春樹"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 1987, HasYear: true}}}},
		{ID: "zh", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "张", Given: "三"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2017, HasYear: true}}}},
	}

	pDefault := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
	pDefault.AddItems(items...)
	gotDef, err := pDefault.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "jp"}, {ID: "zh"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "(村上, 1987; 张, 2017)"; gotDef.Plain() != want {
		t.Errorf("default: got %q, want %q", gotDef.Plain(), want)
	}

	pFull := citeproc.NewProcessor(style, citeproc.WithLocales(enUS), citeproc.WithCJKFullShortName(true))
	pFull.AddItems(items...)
	gotFull, err := pFull.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "jp"}, {ID: "zh"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "(村上春樹, 1987; 张三, 2017)"; gotFull.Plain() != want {
		t.Errorf("WithCJKFullShortName(true): got %q, want %q", gotFull.Plain(), want)
	}
}

func TestNilLocaleAndFSDoesNotPanic(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text variable="title"/></layout></citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	item := csl.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Hello"}}

	// WithLocales(nil) must not panic.
	p1 := citeproc.NewProcessor(style, citeproc.WithLocales(nil))
	p1.AddItems(item)
	got, err := p1.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil {
		t.Fatalf("WithLocales(nil): Cite: %v", err)
	}
	if got.Plain() != "Hello" {
		t.Errorf("WithLocales(nil): got %q, want %q", got.Plain(), "Hello")
	}

	// WithLocaleFS(nil) must not panic in NewProcessor and must surface an error on Cite.
	p2 := citeproc.NewProcessor(style, citeproc.WithLocaleFS(nil))
	p2.AddItems(item)
	if _, err := p2.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}}); err == nil {
		t.Errorf("WithLocaleFS(nil): expected error from Cite, got nil")
	}

	// LoadStyle/LoadLocale/LoadLocales with nil FS must return error, not panic.
	if _, err := citeproc.LoadStyle(nil, "a.csl"); err == nil {
		t.Errorf("LoadStyle(nil): expected error")
	}
	if _, err := citeproc.LoadLocale(nil, "locales-en-US.xml"); err == nil {
		t.Errorf("LoadLocale(nil): expected error")
	}
	if _, err := citeproc.LoadLocales(nil); err == nil {
		t.Errorf("LoadLocales(nil): expected error")
	}
}

func TestIncrementalCiteMatchesSetClusters(t *testing.T) {
	styleXML, err := os.ReadFile("testdata/golden/styles/apa.csl")
	if err != nil {
		t.Fatalf("read apa.csl: %v", err)
	}
	style, err := citeproc.ParseStyle(styleXML)
	if err != nil {
		t.Fatal(err)
	}
	enUS := mustLoadLocale(t, "en-US")

	// Mix of unique items, same-author same-year collisions, same-surname givenname collisions, and repeats.
	items := []csl.Item{
		{ID: "i1", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Alpha", Given: "Alice"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "One"}},
		{ID: "i2", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Beta", Given: "Bob"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2021, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Two"}},
		{ID: "i3", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Alpha", Given: "Alice"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Three"}},
		{ID: "i4", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Beta", Given: "Carol"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2022, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Four"}},
		{ID: "i5", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Gamma", Given: "Grace"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2019, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Five"}},
	}
	clusters := []citeproc.Cluster{
		{NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "i1"}}},
		{NoteIndex: 2, Items: []citeproc.CiteItem{{ID: "i2"}}},
		{NoteIndex: 3, Items: []citeproc.CiteItem{{ID: "i5"}}},
		{NoteIndex: 4, Items: []citeproc.CiteItem{{ID: "i3"}}},
		{NoteIndex: 5, Items: []citeproc.CiteItem{{ID: "i4"}}},
		{NoteIndex: 6, Items: []citeproc.CiteItem{{ID: "i1"}, {ID: "i3"}}},
	}

	pSeq := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
	pSeq.AddItems(items...)
	for _, cl := range clusters {
		// Copy into a mutable slice and mutate after Cite() to verify Cite clones Items.
		callerItems := append([]citeproc.CiteItem(nil), cl.Items...)
		if _, err := pSeq.Cite(citeproc.Cluster{NoteIndex: cl.NoteIndex, Items: callerItems}); err != nil {
			t.Fatalf("Cite: %v", err)
		}
		callerItems[0].ID = "MUTATED"
	}

	pBatch := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
	pBatch.AddItems(items...)
	if _, err := pBatch.SetClusters(clusters); err != nil {
		t.Fatalf("SetClusters: %v", err)
	}

	seqCites, err := pSeq.Citations()
	if err != nil {
		t.Fatal(err)
	}
	batchCites, err := pBatch.Citations()
	if err != nil {
		t.Fatal(err)
	}
	if len(seqCites) != len(batchCites) {
		t.Fatalf("len(seqCites)=%d != len(batchCites)=%d", len(seqCites), len(batchCites))
	}
	for i := range seqCites {
		if seqCites[i].HTML() != batchCites[i].HTML() {
			t.Errorf("cite[%d] mismatch:\n  seq:   %q\n  batch: %q", i, seqCites[i].HTML(), batchCites[i].HTML())
		}
	}
	seqBib, err := pSeq.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	batchBib, err := pBatch.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if seqBib.HTML() != batchBib.HTML() {
		t.Errorf("bib mismatch:\n  seq:   %s\n  batch: %s", seqBib.HTML(), batchBib.HTML())
	}

	// Verify Cite rolls back the appended cluster when an evaluation error occurs.
	dagStyle := &csl.Style{
		Class: csl.ClassInText,
		Macros: map[string]*csl.Macro{
			"loop": {Name: "loop", Elements: []csl.Element{&csl.Text{Macro: "loop"}}},
		},
		Citation: &csl.Citation{Layout: &csl.Layout{Elements: []csl.Element{&csl.Text{Macro: "loop"}}}},
	}
	pErr := citeproc.NewProcessor(dagStyle)
	pErr.AddItems(items[0])
	if _, err := pErr.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}}); err == nil {
		t.Fatal("expected cycle error from Cite")
	}
	citesAfterErr, err := pErr.Citations()
	if err != nil {
		t.Fatalf("Citations after rolled-back Cite: %v", err)
	}
	if len(citesAfterErr) != 0 {
		t.Errorf("expected 0 clusters after failed Cite rollback, got %d", len(citesAfterErr))
	}

	// Verify 200 sequential Cite() calls with heavy surname/year collisions match
	// batch SetClusters() identically across all citations and bibliography.
	t.Run("200_sequential_with_collisions", func(t *testing.T) {
		surnames := []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis"}
		givens := []string{"Alice", "Bob", "Carol", "David", "Eve", "Frank"}
		manyItems := make([]csl.Item, 200)
		manyClusters := make([]citeproc.Cluster, 200)
		for i := 0; i < 200; i++ {
			numA := (i % 4) + 1
			authors := make([]csl.Name, numA)
			for a := 0; a < numA; a++ {
				authors[a] = csl.Name{
					Family: surnames[(i+a*3)%len(surnames)],
					Given:  givens[(i+a*5)%len(givens)],
				}
			}
			id := fmt.Sprintf("m%03d", i)
			manyItems[i] = csl.Item{
				ID:      id,
				Type:    csl.KindArticleJournal,
				Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: authors},
				Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2015 + (i % 6), HasYear: true}}},
				Strings: map[csl.Variable]string{csl.VarTitle: fmt.Sprintf("Title %03d", i)},
			}
			manyClusters[i] = citeproc.Cluster{NoteIndex: i + 1, Items: []citeproc.CiteItem{{ID: id}}}
		}
		pS := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
		pS.AddItems(manyItems...)
		for _, cl := range manyClusters {
			if _, err := pS.Cite(cl); err != nil {
				t.Fatalf("Cite(%s): %v", cl.Items[0].ID, err)
			}
		}
		pB := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
		pB.AddItems(manyItems...)
		if _, err := pB.SetClusters(manyClusters); err != nil {
			t.Fatalf("SetClusters: %v", err)
		}
		cS, _ := pS.Citations()
		cB, _ := pB.Citations()
		for i := range cS {
			if cS[i].HTML() != cB[i].HTML() {
				t.Fatalf("cite[%d] mismatch:\n  seq:   %q\n  batch: %q", i, cS[i].HTML(), cB[i].HTML())
			}
		}
		bS, _ := pS.Bibliography()
		bB, _ := pB.Bibliography()
		if bS.HTML() != bB.HTML() {
			t.Fatalf("bib mismatch between sequential Cite and batch SetClusters")
		}
	})
}

func TestBibliographyEntrySecondFieldAlign(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout prefix="[" suffix="]"><text variable="citation-number"/></layout></citation>
  <bibliography second-field-align="flush">
    <layout suffix=".">
      <text variable="citation-number" prefix="[" suffix="]"/>
      <names variable="author" suffix=", "><name initialize-with=". "/></names>
      <text variable="title"/>
    </layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
	proc.AddItems(csl.Item{
		ID:      "k1",
		Type:    csl.KindBook,
		Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Knuth", Given: "Donald Ervin"}}},
		Strings: map[csl.Variable]string{csl.VarTitle: "Literate Programming"},
	})
	if _, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "k1"}}}); err != nil {
		t.Fatal(err)
	}
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(bib.Entries))
	}
	if got, want := bib.Entries[0].Rendered.Plain(), "[1] D. E. Knuth, Literate Programming."; got != want {
		t.Errorf("entry.Rendered.Plain() = %q, want %q", got, want)
	}
	if got, want := bib.Entries[0].Rendered.Plain(), bib.Plain(); got != want {
		t.Errorf("entry.Rendered.Plain() (%q) != bib.Plain() (%q)", got, want)
	}
	wantHTML := `<div class="csl-left-margin">[1]</div><div class="csl-right-inline">D. E. Knuth, Literate Programming.</div>`
	if got := bib.Entries[0].Rendered.HTML(); got != wantHTML {
		t.Errorf("entry.Rendered.HTML() =\n  %q\nwant:\n  %q", got, wantHTML)
	}
}

func TestUndefinedMacroAndUnknownItemErrors(t *testing.T) {
	t.Run("undefined_macro_in_layout", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text macro="missing"/></layout></citation>
</style>`
		_, err := citeproc.ParseStyle([]byte(xml))
		if !errors.Is(err, citeproc.ErrUndefinedMacro) {
			t.Fatalf("expected ErrUndefinedMacro, got %v", err)
		}
	})

	t.Run("undefined_macro_in_sort_key", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><sort><key macro="nope"/></sort><layout><text variable="title"/></layout></citation>
</style>`
		_, err := citeproc.ParseStyle([]byte(xml))
		if !errors.Is(err, citeproc.ErrUndefinedMacro) {
			t.Fatalf("expected ErrUndefinedMacro for sort key, got %v", err)
		}
	})

	t.Run("unknown_item_id_in_cluster", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text variable="title"/></layout></citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(csl.Item{ID: "known", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Known"}})

		if _, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "missing"}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
			t.Fatalf("Cite: expected ErrUnknownItem, got %v", err)
		}
		if _, err := p.SetClusters([]citeproc.Cluster{{ID: "c1", Items: []citeproc.CiteItem{{ID: "missing"}}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
			t.Fatalf("SetClusters: expected ErrUnknownItem, got %v", err)
		}
		if _, err := p.PreviewCluster(0, citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "missing"}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
			t.Fatalf("PreviewCluster: expected ErrUnknownItem, got %v", err)
		}
		// Failed Cite must not leave a cluster appended.
		cits, err := p.Citations()
		if err != nil {
			t.Fatal(err)
		}
		if len(cits) != 0 {
			t.Errorf("expected 0 clusters after ErrUnknownItem, got %d", len(cits))
		}
	})
}

func TestCheapNitsSuffixRomanApostropheAndPtPT(t *testing.T) {
	t.Run("strip_suffix_period_when_initialize_with_has_no_period", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-GB">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><names variable="author"><name initialize-with="" name-as-sort-order="all" sort-separator=" "/></names></layout></citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(mustLoadLocale(t, "en-GB")))
		p.AddItems(csl.Item{ID: "k", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "King", Given: "Martin Luther", Suffix: "Jr."}}}})
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "k"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "King ML Jr"; got.Plain() != want {
			t.Errorf("got %q, want %q", got.Plain(), want)
		}
	})

	t.Run("roman_numeral_locator_range_en_dashed", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><group delimiter=" "><label variable="locator" form="short"/><text variable="locator"/></group></layout></citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
		p.AddItems(csl.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "T"}})
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a", Locator: "iv-vi", LocatorType: csl.LocatorPage}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "pp. iv–vi"; got.Plain() != want {
			t.Errorf("got %q, want %q", got.Plain(), want)
		}
	})

	t.Run("curl_apostrophe_in_locale_term", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="fr-FR">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><text term="from"/></layout></citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(mustLoadLocale(t, "fr-FR")))
		p.AddItems(csl.Item{ID: "a", Type: csl.KindBook})
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "à l’adresse"; got.Plain() != want {
			t.Errorf("got %q, want %q", got.Plain(), want)
		}
	})

	t.Run("pt_PT_ordinal_does_not_leak_pt_BR", func(t *testing.T) {
		xml := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="pt-PT">
  <info><title>t</title><id>t</id><updated>2020-01-01T00:00:00+00:00</updated></info>
  <citation><layout><number variable="edition" form="ordinal"/></layout></citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		all, err := locales.All()
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(all...), citeproc.WithDefaultLocale("pt-PT"))
		p.AddItems(csl.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarEdition: "2"}})
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "2.ª"; got.Plain() != want {
			t.Errorf("pt-PT ordinal: got %q, want %q", got.Plain(), want)
		}
	})
}

func TestCitationSortTieBreakingGroupedAuthorOrder(t *testing.T) {
	enUS := mustLoadLocale(t, "en-US")
	itemsJSON := `[
		{"id":"z18","type":"book","author":[{"family":"Zeta","given":"Zed"}],"title":"Z book","publisher":"P","issued":{"date-parts":[[2018]]}},
		{"id":"a21","type":"book","author":[{"family":"Alpha","given":"Al"}],"title":"A book","publisher":"P","issued":{"date-parts":[[2021]]}},
		{"id":"b20","type":"book","author":[{"family":"Beta","given":"Bo"}],"title":"B book","publisher":"P","issued":{"date-parts":[[2020]]}},
		{"id":"ad20","type":"book","author":[{"family":"Adams","given":"Ann"}],"title":"Ad book","publisher":"P","issued":{"date-parts":[[2020]]}},
		{"id":"ad18","type":"book","author":[{"family":"Adams","given":"Ann"}],"title":"Ad early","publisher":"P","issued":{"date-parts":[[2018]]}},
		{"id":"ad21","type":"book","author":[{"family":"Adams","given":"Ann"}],"title":"Ad late","publisher":"P","issued":{"date-parts":[[2021]]}},
		{"id":"s1","type":"book","author":[{"family":"Smith","given":"John"}],"title":"First","publisher":"P","issued":{"date-parts":[[2020]]}},
		{"id":"s3","type":"book","author":[{"family":"Smith","given":"Jane"}],"title":"Third","publisher":"P","issued":{"date-parts":[[2020]]}}
	]`
	items, err := citeproc.ParseItems([]byte(itemsJSON))
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}

	t.Run("year_sort_ties_break_by_author", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>YearSort</title><id>year-sort</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation disambiguate-add-givenname="true" disambiguate-add-year-suffix="true" collapse="year">
    <sort><key variable="issued"/></sort>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
		p.AddItems(items...)
		clusters := []citeproc.Cluster{
			{Items: []citeproc.CiteItem{{ID: "b20"}, {ID: "ad20"}}},
			{Items: []citeproc.CiteItem{{ID: "s1"}, {ID: "s3"}}},
			{Items: []citeproc.CiteItem{{ID: "b20"}, {ID: "ad20"}, {ID: "z18"}, {ID: "a21"}}},
			{Items: []citeproc.CiteItem{{ID: "b20"}, {ID: "ad21"}, {ID: "ad18"}}},
		}
		if _, err := p.SetClusters(clusters); err != nil {
			t.Fatal(err)
		}
		cites, err := p.Citations()
		if err != nil {
			t.Fatal(err)
		}
		wants := []string{
			"(Adams, 2020; Beta, 2020)",
			"(Jane Smith, 2020; John Smith, 2020)",
			"(Zeta, 2018; Adams, 2020; Beta, 2020; Alpha, 2021)",
			"(Adams, 2018, 2021; Beta, 2020)",
		}
		for i, want := range wants {
			if got := cites[i].Plain(); got != want {
				t.Errorf("cluster %d: got %q, want %q", i, got, want)
			}
		}
	})

	t.Run("initialized_author_sort_ties_break_by_disambiguated_given_name", func(t *testing.T) {
		styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>InitAuthorSort</title><id>init-author-sort</id><updated>2020-01-01T00:00:00Z</updated></info>
  <macro name="author"><names variable="author"><name name-as-sort-order="all" initialize-with="."/></names></macro>
  <citation disambiguate-add-givenname="true" disambiguate-add-year-suffix="true" collapse="year">
    <sort><key macro="author"/><key variable="issued" sort="descending"/></sort>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
		p.AddItems(items...)
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "s1"}, {ID: "s3"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "(Jane Smith, 2020; John Smith, 2020)"; got.Plain() != want {
			t.Errorf("got %q, want %q", got.Plain(), want)
		}
	})
}

func TestNoteStyleMixedInTextAndFootnoteIbidStreams(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-US">
  <info><title>IbidStreams</title><id>ibid-streams</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation>
    <layout suffix=".">
      <choose>
        <if position="ibid"><text term="ibid"/></if>
        <else>
          <group delimiter=" ">
            <names variable="author"><name form="short"/></names>
            <text variable="title" quotes="true"/>
          </group>
        </else>
      </choose>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	enUS := mustLoadLocale(t, "en-US")
	items := []csl.Item{
		{ID: "i1", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Appleton", Given: "Victor"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Book One"}},
		{ID: "i2", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Bloggs", Given: "Joe"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Book Two"}},
	}
	clusters := []citeproc.Cluster{
		{NoteIndex: 0, Items: []citeproc.CiteItem{{ID: "i1"}}},
		{NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "i2"}}},
		{NoteIndex: 0, Items: []citeproc.CiteItem{{ID: "i1"}}},
	}

	for _, seq := range []bool{false, true} {
		p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
		p.AddItems(items...)
		if seq {
			for _, cl := range clusters {
				if _, err := p.Cite(cl); err != nil {
					t.Fatal(err)
				}
			}
		} else {
			if _, err := p.SetClusters(clusters); err != nil {
				t.Fatal(err)
			}
		}
		cites, err := p.Citations()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := cites[2].Plain(), "Ibid."; got != want {
			t.Errorf("seq=%v cluster[2]: got %q, want %q", seq, got, want)
		}
	}
}

func TestNoteStyleYearCollapseUsesLayoutDelimiter(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-US">
  <info><title>NoteCollapse</title><id>note-collapse</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation disambiguate-add-year-suffix="true" collapse="year">
    <layout delimiter="; " prefix="(" suffix=")">
      <group delimiter=" ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	enUS := mustLoadLocale(t, "en-US")
	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(
		csl.Item{ID: "a", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2000, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Book A"}},
		csl.Item{ID: "b", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}}, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2000, HasYear: true}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Book B"}},
	)
	got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}, {ID: "b"}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "(Smith 2000a; 2000b)"; got.Plain() != want {
		t.Errorf("got %q, want %q", got.Plain(), want)
	}
}

func TestPortugueseLongOrdinals(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>ord</title><id>ord</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation><layout><number variable="edition" form="ordinal"/><text value=" | "/><number variable="edition" form="long-ordinal"/></layout></citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	all, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		lang string
		ed   string
		want string
	}{
		{"pt-PT", "1", "1.ª | primeira"},
		{"pt-PT", "2", "2.ª | segunda"},
		{"pt-PT", "23", "23.ª | 23.ª"},
		{"pt-BR", "1", "1º | primeira"},
		{"pt-BR", "2", "2º | segunda"},
		{"pt-BR", "23", "23º | 23º"},
	}
	for _, tc := range cases {
		p := citeproc.NewProcessor(st, citeproc.WithLocales(all...), citeproc.WithDefaultLocale(tc.lang))
		p.AddItems(csl.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarEdition: tc.ed}})
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
		if err != nil {
			t.Fatalf("%s ed=%s: %v", tc.lang, tc.ed, err)
		}
		if got.Plain() != tc.want {
			t.Errorf("%s ed=%s: got %q, want %q", tc.lang, tc.ed, got.Plain(), tc.want)
		}
	}
}

func TestFloatYearsInDateParts(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>d</title><id>d</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation><layout><date variable="issued"><date-part name="year"/><date-part name="month" prefix="-"/><date-part name="day" prefix="-"/></date></layout></citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	enUS := mustLoadLocale(t, "en-US")
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"a","type":"book","issued":{"date-parts":[[2020.0, 5.0, 15.0]]}},
		{"id":"b","type":"book","issued":{"date-parts":[[2020.5]]}},
		{"id":"c","type":"book","issued":{"date-parts":[["2020.0"]]}},
		{"id":"d","type":"book","issued":{"date-parts":[[-44.0]]}}
	]`))
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(items...)
	wants := map[string]string{
		"a": "2020-May-15",
		"b": "2020",
		"c": "2020",
		"d": "44 BC",
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: id}}})
		if err != nil {
			t.Fatalf("Cite(%s): %v", id, err)
		}
		if got.Plain() != wants[id] {
			t.Errorf("id=%s: got %q, want %q", id, got.Plain(), wants[id])
		}
	}
}

func TestTopLevelMixedDoubleAndSingleQuoteSpan(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>q</title><id>q</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation><layout><text variable="title" suffix="."/></layout></citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	all, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		lang  string
		title string
		want  string
	}{
		{"en-US", `An undated "quoted" article about the 'Internet'`, "An undated “quoted” article about the ‘Internet.’"},
		{"de-DE", `An undated "quoted" article about the 'Internet'`, "An undated „quoted“ article about the ‚Internet‘."},
		{"en-GB", `An undated "quoted" article about the 'Internet'`, "An undated ‘quoted’ article about the “Internet”."},
		{"en-US", `A 'solo' quote`, "A “solo” quote."},
	}
	for _, tc := range cases {
		p := citeproc.NewProcessor(st, citeproc.WithLocales(all...), citeproc.WithDefaultLocale(tc.lang))
		p.AddItems(csl.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: tc.title}})
		got, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Plain() != tc.want {
			t.Errorf("lang=%s title=%q:\n  got:  %q\n  want: %q", tc.lang, tc.title, got.Plain(), tc.want)
		}
	}
}

func TestBibliographyWithoutBibSectionReturnsEmpty(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>cit-only</title><id>cit-only</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation><layout><text variable="title"/></layout></citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(mustLoadLocale(t, "en-US")))
	p.AddItems(csl.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Hello"}})
	if _, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	bib, err := p.Bibliography()
	if err != nil {
		t.Fatalf("Bibliography() on citation-only style returned error: %v", err)
	}
	if len(bib.Entries) != 0 || bib.Plain() != "" {
		t.Errorf("expected empty Bibliography, got entries=%d plain=%q", len(bib.Entries), bib.Plain())
	}
}

func TestAddAndSetUncitedItems(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>uncited</title><id>uncited</id><updated>2020-01-01T00:00:00Z</updated></info>
  <citation>
    <layout prefix="(" suffix=")" delimiter="; "><names variable="author"><name form="short"/></names></layout>
  </citation>
  <bibliography>
    <sort><key variable="author"/><key variable="title"/></sort>
    <layout suffix="."><names variable="author" suffix=", "><name form="short"/></names><text variable="title"/></layout>
  </bibliography>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	enUS := mustLoadLocale(t, "en-US")
	items := []csl.Item{
		{ID: "c", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Clark"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Gamma"}},
		{ID: "a", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Adams"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Alpha"}},
		{ID: "b", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Baker"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "Beta"}},
	}

	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(items...)
	if _, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "c"}}}); err != nil {
		t.Fatal(err)
	}
	p.AddUncitedItems("a", "a", "missing")
	bib, err := p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 2 || bib.Entries[0].ID != "a" || bib.Entries[1].ID != "c" {
		t.Fatalf("expected sorted [a, c], got %+v", bib.Entries)
	}

	// Promoting an uncited item to cited must not duplicate it in Bibliography().
	if _, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	bib, err = p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 2 || bib.Entries[0].ID != "a" || bib.Entries[1].ID != "c" {
		t.Fatalf("after citing uncited item a, expected [a, c], got %+v", bib.Entries)
	}

	// SetUncitedItems replaces the uncited list; empty call clears it.
	p.SetUncitedItems("b")
	bib, err = p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 3 || bib.Entries[1].ID != "b" {
		t.Fatalf("expected [a, b, c], got %+v", bib.Entries)
	}
	p.SetUncitedItems()
	bib, err = p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 2 {
		t.Fatalf("after clearing uncited items, expected 2 entries, got %d", len(bib.Entries))
	}

	// Session forwarding.
	sess := citeproc.NewSession(st, citeproc.WithLocales(enUS))
	sess.AddItems(items...)
	sess.AddUncitedItems("b")
	sbib, err := sess.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(sbib.Entries) != 1 || sbib.Entries[0].ID != "b" {
		t.Fatalf("Session uncited expected [b], got %+v", sbib.Entries)
	}
}

func TestInternalRenderedAndNodeFieldsUnexported(t *testing.T) {
	rt := reflect.TypeOf(citeproc.Rendered{})
	if f, ok := rt.FieldByName("PunctInQ"); ok && f.IsExported() {
		t.Errorf("Rendered.PunctInQ should be unexported")
	}
	nt := reflect.TypeOf(citeproc.Node{})
	for _, name := range []string{"QuoteFromInline", "NoDecor", "FromAffix"} {
		if f, ok := nt.FieldByName(name); ok && f.IsExported() {
			t.Errorf("Node.%s should be unexported", name)
		}
	}
}
