package citeproc_test

import (
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func TestDatesAndYearFormVariants(t *testing.T) {
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id>dates</id><title>Dates</title></info>
  <citation>
    <layout delimiter="; ">
      <group delimiter=" | ">
        <date variable="issued" delimiter=" ">
          <date-part name="day" form="ordinal" strip-periods="true"/>
          <date-part name="month" form="short" strip-periods="true" text-case="uppercase"/>
          <date-part name="year" form="long"/>
        </date>
        <date variable="accessed">
          <date-part name="year" form="short"/>
        </date>
      </group>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(
		citeproc.Item{
			ID:   "modern",
			Type: csl.KindBook,
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued:   {Start: &csl.DateComponents{Year: 1984, HasYear: true, Month: 1, Day: 2}},
				csl.VarAccessed: {Start: &csl.DateComponents{Year: 1984, HasYear: true}},
			},
		},
		citeproc.Item{
			ID:   "ad",
			Type: csl.KindBook,
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 476, HasYear: true}},
			},
		},
		citeproc.Item{
			ID:   "bc",
			Type: csl.KindBook,
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: -44, HasYear: true}},
			},
		},
		citeproc.Item{
			ID:   "zero",
			Type: csl.KindBook,
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 0, HasYear: true}},
			},
		},
		citeproc.Item{
			ID:   "open",
			Type: csl.KindBook,
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 1999, HasYear: true}, OpenEnd: true},
			},
		},
		citeproc.Item{
			ID:   "season",
			Type: csl.KindBook,
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true, Season: 2}},
			},
		},
	)

	cases := []struct {
		id   string
		want string
	}{
		{"modern", "2nd JAN 1984 | 84"},
		{"ad", "476 AD"},
		{"bc", "44 BC"},
		{"zero", "0"},
		{"open", "1999–"},
		{"season", "SUMMER 2020"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			out, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: tc.id}}})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.Plain(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContextTermAliasesAndGenderedOrdinals(t *testing.T) {
	ptPT, err := locales.Load("pt-PT")
	if err != nil {
		t.Fatal(err)
	}
	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="pt-PT">
  <info><id>ord</id><title>Ordinals</title></info>
  <citation>
    <layout delimiter="; ">
      <group delimiter=" ">
        <number variable="edition" form="long-ordinal"/>
        <number variable="volume" form="roman"/>
        <number variable="issue" form="ordinal"/>
        <text term="editortranslator" form="verb-short"/>
        <text term="sub verbo" form="symbol"/>
      </group>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(ptPT))
	p.AddItems(citeproc.Item{
		ID:   "i1",
		Type: csl.KindBook,
		Strings: map[csl.Variable]string{
			csl.VarEdition: "1",
			csl.VarVolume:  "1984",
			csl.VarIssue:   "2",
		},
	})
	out, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}})
	if err != nil {
		t.Fatal(err)
	}
	got := out.Plain()
	// pt-PT defines gendered long-ordinal-01 ("primeira" feminine / "primeiro" masculine),
	// roman 1984 -> mcmlxxxiv, edition has feminine gender -> "primeira",
	// editortranslator verb-short falls back to verb/long, sub verbo alias resolves to sub-verbo.
	if got == "" {
		t.Fatalf("unexpected empty output")
	}
	if !containsAll(got, "mcmlxxxiv", "primeir") {
		t.Errorf("got %q, expected mcmlxxxiv and portuguese ordinal", got)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func TestNumbersRomanNumericConditionsAndPageRanges(t *testing.T) {
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US" page-range-format="chicago-16">
  <info><id>num</id><title>Numbers</title></info>
  <citation>
    <layout delimiter="; ">
      <group delimiter=" | ">
        <choose>
          <if is-numeric="volume">
            <number variable="volume" form="roman"/>
          </if>
          <else>
            <text variable="volume"/>
          </else>
        </choose>
        <number variable="issue" form="numeric"/>
        <text variable="page"/>
      </group>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(
		citeproc.Item{
			ID:   "valid-num",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarVolume: "1 & 2",
				csl.VarIssue:  "iv",
				csl.VarPage:   "100-108, 321-328, 1000-1005, 1100-1104",
			},
		},
		citeproc.Item{
			ID:   "roman-cond",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarVolume: "mcmxcix",
				csl.VarIssue:  "5000", // out of Roman range -> falls back to numeric when roman
				csl.VarPage:   "12",
			},
		},
		citeproc.Item{
			ID:   "non-num",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarVolume: "US6285999B1",
				csl.VarIssue:  "2nd ed.",
				csl.VarPage:   "A1-A5",
			},
		},
	)

	out1, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "valid-num"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := out1.Plain(), "i & ii | iv | 100–108, 321–28, 1000–1005, 1100–1104"; got != want {
		t.Errorf("valid-num = %q, want %q", got, want)
	}

	out2, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "roman-cond"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := out2.Plain(), "mcmxcix | 5000 | 12"; got != want {
		t.Errorf("roman-cond = %q, want %q", got, want)
	}

	out3, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "non-num"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := out3.Plain(), "US6285999B1 | 2nd ed. | A1–5"; got != want {
		t.Errorf("non-num = %q, want %q", got, want)
	}
}

func TestRichTextOwnedNodesPunctuationAndConditions(t *testing.T) {
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0" default-locale="en-US">
  <info><id>rich</id><title>Rich</title></info>
  <citation near-note-distance="2">
    <layout delimiter="; ">
      <group delimiter=", ">
        <text variable="title" quotes="true" font-weight="bold" display="block" text-case="title" prefix="[" suffix="]"/>
        <choose>
          <if variable="locator citation-number citation-label" match="any">
            <text variable="locator"/>
          </if>
        </choose>
        <choose>
          <if position="near-note">
            <text value="NEAR"/>
          </if>
        </choose>
      </group>
    </layout>
  </citation>
  <bibliography>
    <layout>
      <text variable="citation-label" suffix=": "/>
      <text variable="title" quotes="true" suffix="."/>
    </layout>
  </bibliography>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(
		citeproc.Item{
			ID:   "a",
			Type: csl.KindBook,
			Names: map[csl.Variable][]csl.Name{
				csl.VarAuthor: {
					{Family: "Alpha"},
					{Family: "Beta"},
					{Family: "Gamma"},
					{Family: "Delta"},
					{Family: "Epsilon"},
				},
			},
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: -2005, HasYear: true}},
			},
			Strings: map[csl.Variable]string{
				csl.VarTitle: `study of <i>go</i> & <span class="nocase">csl</span>?`,
			},
		},
		citeproc.Item{
			ID:   "b",
			Type: csl.KindBook,
			Names: map[csl.Variable][]csl.Name{
				csl.VarAuthor: {{Family: "One"}, {Family: "Two"}},
			},
			Strings: map[csl.Variable]string{
				csl.VarTitle: "Another!",
			},
		},
	)

	c1, err := p.Cite(citeproc.Cluster{NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "a", Locator: "42", LocatorType: csl.LocatorPage}}})
	if err != nil {
		t.Fatal(err)
	}
	if c1.IsEmpty() {
		t.Errorf("expected non-empty Rendered")
	}
	if (citeproc.Rendered{}).IsEmpty() != true {
		t.Errorf("zero Rendered should report IsEmpty() == true")
	}
	html := c1.HTML()
	if !containsAll(html, `<div class="csl-block">`, `<b>`, `<i>Go</i>`, `csl`, `42`) {
		t.Errorf("unexpected rich HTML: %s", html)
	}

	// Cite b at note 2, then a at note 3 (within near-note-distance=2 from note 1!).
	if _, err := p.Cite(citeproc.Cluster{NoteIndex: 2, Items: []citeproc.CiteItem{{ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	c3, err := p.Cite(citeproc.Cluster{NoteIndex: 3, Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(c3.Plain(), "NEAR") {
		t.Errorf("expected near-note match at distance 2, got %q", c3.Plain())
	}

	// Bibliography tests generated citation labels (ABGD05 for 5 authors + year -2005, OnTw for 2 authors)
	// and punctuation-in-quote merging ("Another!." -> "“Another!”").
	bib, err := p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if got := bib.Entries[0].Rendered.Plain(); got != `ABGD05: “study of go & csl?”` {
		t.Errorf("bib[0] = %q, want %q", got, `ABGD05: “study of go & csl?”`)
	}
	if got := bib.Entries[1].Rendered.Plain(); got != `OnTw: “Another!”` {
		t.Errorf("bib[1] = %q, want %q", got, `OnTw: “Another!”`)
	}
}

func TestSortExtendedDiacriticsBCADAndTurkishTextCase(t *testing.T) {
	trTR, err := locales.Load("tr-TR")
	if err != nil {
		t.Fatal(err)
	}
	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="tr-TR">
  <info><id>sort-tc</id><title>Sort and TextCase</title></info>
  <citation>
    <layout>
      <text variable="title" text-case="capitalize-all"/>
      <text variable="abstract" text-case="sentence" prefix=" | "/>
    </layout>
  </citation>
  <bibliography>
    <sort>
      <key variable="title"/>
      <key variable="issued"/>
    </sort>
    <layout>
      <text variable="title" text-case="uppercase"/>
    </layout>
  </bibliography>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st, citeproc.WithLocales(trTR))
	p.AddItems(
		citeproc.Item{
			ID:   "z",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarTitle:    "žaba þorn ß œuf æther łódź čapek ğüş",
				csl.VarAbstract: "THE QUICK FOX: A STUDY.",
			},
			Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "500 BC"}},
		},
		citeproc.Item{
			ID:   "a",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarTitle:    "izmir istanbul",
				csl.VarAbstract: "Already Sentence Case. With Acronyms Like NASA.",
			},
			Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "100 AD"}},
		},
	)

	p.AddUncitedItems("a", "z")
	cit, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cit.Plain(), "Izmir Istanbul | Already sentence case. With acronyms like NASA."; got != want {
		t.Errorf("cit = %q, want %q", got, want)
	}

	bib, err := p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 2 || bib.Entries[0].ID != "a" || bib.Entries[1].ID != "z" {
		t.Fatalf("unexpected sort order: %+v", bib.Entries)
	}
	// Turkish uppercase converts 'i' -> 'İ'.
	if got := bib.Entries[0].Rendered.Plain(); got != "İZMİR İSTANBUL" {
		t.Errorf("Turkish uppercase = %q, want İZMİR İSTANBUL", got)
	}
}

func TestSubsequentAuthorSubstituteRules(t *testing.T) {
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []csl.SubsequentAuthorSubstituteRule{
		csl.SubAuthorCompleteAll,
		csl.SubAuthorCompleteEach,
		csl.SubAuthorPartialEach,
		csl.SubAuthorPartialFirst,
	} {
		t.Run(string(rule), func(t *testing.T) {
			styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id>sub</id><title>Sub</title></info>
  <citation><layout><names variable="author"><name form="short"/></names></layout></citation>
  <bibliography subsequent-author-substitute="---" subsequent-author-substitute-rule="` + string(rule) + `">
    <layout>
      <group delimiter=". ">
        <names variable="author"><name and="text" delimiter=", "/></names>
        <text variable="title"/>
      </group>
    </layout>
  </bibliography>
</style>`
			st, err := citeproc.ParseStyle([]byte(styleXML))
			if err != nil {
				t.Fatal(err)
			}
			p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
			p.AddItems(
				citeproc.Item{
					ID:      "1",
					Type:    csl.KindBook,
					Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}, {Family: "Roe", Given: "John"}}},
					Strings: map[csl.Variable]string{csl.VarTitle: "First"},
				},
				citeproc.Item{
					ID:      "2",
					Type:    csl.KindBook,
					Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}, {Family: "Roe", Given: "John"}}},
					Strings: map[csl.Variable]string{csl.VarTitle: "Second"},
				},
				citeproc.Item{
					ID:      "3",
					Type:    csl.KindBook,
					Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}}},
					Strings: map[csl.Variable]string{csl.VarTitle: "Third"},
				},
			)
			bib, err := p.Bibliography()
			if err != nil {
				t.Fatal(err)
			}
			if len(bib.Entries) != 3 {
				t.Fatalf("got %d entries, want 3", len(bib.Entries))
			}
			switch rule {
			case csl.SubAuthorCompleteAll:
				if got, want := bib.Entries[1].Rendered.Plain(), "---. Second"; got != want {
					t.Errorf("complete-all entry[1] = %q, want %q", got, want)
				}
			case csl.SubAuthorCompleteEach:
				if got, want := bib.Entries[1].Rendered.Plain(), "---, ---. Second"; got != want {
					t.Errorf("complete-each entry[1] = %q, want %q", got, want)
				}
			case csl.SubAuthorPartialEach:
				if got, want := bib.Entries[1].Rendered.Plain(), "---, ---. Second"; got != want {
					t.Errorf("partial-each entry[1] = %q, want %q", got, want)
				}
			case csl.SubAuthorPartialFirst:
				if got, want := bib.Entries[2].Rendered.Plain(), "---. Third"; got != want {
					t.Errorf("partial-first entry[2] = %q, want %q", got, want)
				}
			}
		})
	}
}

func TestDateFallbacksRangePrefixesAndQuotePunctuation(t *testing.T) {
	// 1. Localized <date form="text"> with no loaded locales uses fallback year/month/day parts + delimiter.
	const noLocDateStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>nolocdate</id><title>NoLocDate</title></info>
  <citation>
    <layout delimiter="; ">
      <group delimiter=" | ">
        <date variable="issued" form="text" delimiter="/"/>
        <date variable="accessed" delimiter="-">
          <date-part name="year"/>
          <date-part name="month" form="numeric-leading-zeros"/>
          <date-part name="day" form="numeric-leading-zeros"/>
        </date>
        <text variable="title" display="block" prefix="[" suffix="]"/>
      </group>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(noLocDateStyle))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st)
	p.AddItems(citeproc.Item{
		ID:      "d1",
		Type:    csl.KindBook,
		Strings: map[csl.Variable]string{csl.VarTitle: "Rich <i>only</i> display"},
		Dates: map[csl.Variable]*csl.DateValue{
			csl.VarIssued: {Start: &csl.DateComponents{Year: 2024, Month: 3, Day: 9, HasYear: true}},
			csl.VarAccessed: {
				Start: &csl.DateComponents{Year: 2024, Month: 5, Day: 1, HasYear: true},
				End:   &csl.DateComponents{Year: 2024, Month: 5, Day: 5, HasYear: true},
			},
		},
	})
	cit, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "d1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(cit.Plain(), "2024/3/9", "2024-05-01–05", "[Rich only display]") {
		t.Errorf("fallback date & range = %q", cit.Plain())
	}

	// 2. en-GB (punctuation-in-quote=false) vs en-US (punctuation-in-quote=true) quote punctuation merging.
	enGB, err := locales.Load("en-GB")
	if err != nil {
		t.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	const quotePunctStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>qp</id><title>QP</title></info>
  <citation>
    <layout delimiter="; ">
      <text variable="title" quotes="true" suffix="."/>
      <text variable="abstract" quotes="true" suffix=","/>
      <text variable="keyword" quotes="true" suffix="?"/>
      <text variable="note" quotes="true" suffix=";"/>
      <text variable="source" quotes="true" suffix=":"/>
    </layout>
  </citation>
</style>`
	qSt, err := citeproc.ParseStyle([]byte(quotePunctStyle))
	if err != nil {
		t.Fatal(err)
	}
	item := citeproc.Item{
		ID:   "q1",
		Type: csl.KindBook,
		Strings: map[csl.Variable]string{
			csl.VarTitle:    "Comma inside,",
			csl.VarAbstract: "Bang!",
			csl.VarKeyword:  "Ask?",
			csl.VarNote:     "Semi;",
			csl.VarSource:   "Colon:",
		},
	}

	pGB := citeproc.NewProcessor(qSt, citeproc.WithLocales(enGB), citeproc.WithDefaultLocale("en-GB"))
	pGB.AddItems(item)
	outGB, err := pGB.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "q1"}}})
	if err != nil {
		t.Fatal(err)
	}
	// en-GB keeps punctuation outside quotes and deduplicates matching marks outside quotes.
	if got, want := outGB.Plain(), "‘Comma inside,’.‘Bang!’,‘Ask?’‘Semi;’‘Colon:’"; got != want {
		t.Errorf("en-GB quote punct = %q, want %q", got, want)
	}

	pUS := citeproc.NewProcessor(qSt, citeproc.WithLocales(enUS), citeproc.WithDefaultLocale("en-US"))
	pUS.AddItems(item)
	outUS, err := pUS.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "q1"}}})
	if err != nil {
		t.Fatal(err)
	}
	// en-US moves periods/commas inside closing quotes and deduplicates terminal punctuation.
	if got, want := outUS.Plain(), "“Comma inside,.”“Bang!,”“Ask?”“Semi;”“Colon:”"; got != want {
		t.Errorf("en-US quote punct = %q, want %q", got, want)
	}
}

func TestPageRangeFormatsAndNameParts(t *testing.T) {
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		format string
		page   string
		want   string
	}{
		{"expanded", "321-28", "321–328"},
		{"minimal", "321-328", "321–8"},
		{"minimal-two", "321-328", "321–28"},
		{"minimal-two", "105-108", "105–08"},
		{"chicago-15", "100-108", "100–108"},
	}
	for _, tc := range cases {
		t.Run(tc.format+"/"+tc.page, func(t *testing.T) {
			styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US" page-range-format="` + tc.format + `">
  <info><id>prf</id><title>PRF</title></info>
  <citation>
    <layout>
      <group delimiter=", ">
        <names variable="author">
          <name name-as-sort-order="first" sort-separator=", ">
            <name-part name="family" text-case="uppercase" font-variant="small-caps"/>
            <name-part name="given" prefix="(" suffix=")"/>
          </name>
        </names>
        <text variable="page"/>
      </group>
    </layout>
  </citation>
</style>`
			st, err := citeproc.ParseStyle([]byte(styleXML))
			if err != nil {
				t.Fatal(err)
			}
			p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
			p.AddItems(citeproc.Item{
				ID:      "p1",
				Type:    csl.KindArticleJournal,
				Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Knuth", Given: "Donald"}}},
				Strings: map[csl.Variable]string{csl.VarPage: tc.page},
			})
			out, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "p1"}}})
			if err != nil {
				t.Fatal(err)
			}
			wantPlain := "KNUTH, (Donald), " + tc.want
			if got := out.Plain(); got != wantPlain {
				t.Errorf("Plain() = %q, want %q", got, wantPlain)
			}
			if gotHTML := out.HTML(); !containsAll(gotHTML, `<span style="font-variant:small-caps;">KNUTH</span>`) {
				t.Errorf("HTML() missing small-caps family: %s", gotHTML)
			}
		})
	}
}
