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
	t.Run("pt-PT exact rendering", func(t *testing.T) {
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
		// locales-pt-PT.xml defines <term name="edition"> without a gender attribute, so
		// lookupOrdinal falls back to the feminine long-ordinal ("primeira"), formats
		// volume 1984 in Roman numerals ("mcmlxxxiv"), issue 2 with generic ordinal
		// ("2.ª"), editortranslator verb-short ("ed. & trad. por"), and sub verbo -> "s.v.".
		if got, want := out.Plain(), "primeira mcmlxxxiv 2.ª ed. & trad. por s.v."; got != want {
			t.Errorf("pt-PT output = %q, want %q", got, want)
		}
	})

	t.Run("gendered ordinals and editor-translator form fallback", func(t *testing.T) {
		const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="xx-TEST">
  <info><id>ord-gender</id><title>Gendered Ordinals</title></info>
  <locale xml:lang="xx-TEST">
    <terms>
      <term name="edition" gender="feminine">ed</term>
      <term name="volume" gender="masculine">vol</term>
      <term name="long-ordinal-01" gender-form="feminine">prima</term>
      <term name="long-ordinal-01" gender-form="masculine">primo</term>
      <term name="ordinal-02" gender-form="feminine">da</term>
      <term name="ordinal-02" gender-form="masculine">do</term>
      <term name="editortranslator" form="long">editor and translator</term>
      <term name="sub-verbo" form="short">sub-v.</term>
    </terms>
  </locale>
  <citation>
    <layout delimiter="; ">
      <group delimiter=" | ">
        <number variable="edition" form="long-ordinal"/>
        <number variable="volume" form="long-ordinal"/>
        <number variable="chapter-number" form="ordinal"/>
        <text term="editor-translator" form="verb-short"/>
        <text term="sub verbo" form="symbol"/>
      </group>
    </layout>
  </citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(citeproc.Item{
			ID:   "g1",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarEdition:       "1",
				csl.VarVolume:        "1",
				csl.VarChapterNumber: "2",
			},
		})
		// g1: edition (feminine) -> "prima", volume (masculine) -> "primo",
		// chapter-number (no gender, only gendered ordinal-02 exists) -> "2",
		// editor-translator verb-short -> alias editortranslator long ("editor and translator"),
		// sub verbo symbol -> alias sub-verbo short ("sub-v.").
		out1, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "g1"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := out1.Plain(), "prima | primo | 2 | editor and translator | sub-v."; got != want {
			t.Errorf("g1 gendered & alias fallback = %q, want %q", got, want)
		}

		// g2 with form="ordinal" on edition/volume? Here style uses long-ordinal for edition/volume,
		// so let's also assert ordinal on feminine/masculine variables via a dedicated ordinal style:
		const ordStyleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="xx-TEST">
  <info><id>ord-gender-2</id><title>Gendered Ordinals 2</title></info>
  <locale xml:lang="xx-TEST">
    <terms>
      <term name="edition" gender="feminine">ed</term>
      <term name="volume" gender="masculine">vol</term>
      <term name="ordinal-02" gender-form="feminine">da</term>
      <term name="ordinal-02" gender-form="masculine">do</term>
    </terms>
  </locale>
  <citation>
    <layout>
      <group delimiter=" | ">
        <number variable="edition" form="ordinal"/>
        <number variable="volume" form="ordinal"/>
        <number variable="collection-number" form="ordinal"/>
      </group>
    </layout>
  </citation>
</style>`
		ordSt, err := citeproc.ParseStyle([]byte(ordStyleXML))
		if err != nil {
			t.Fatal(err)
		}
		p2 := citeproc.NewProcessor(ordSt)
		p2.AddItems(citeproc.Item{
			ID:   "g2",
			Type: csl.KindBook,
			Strings: map[csl.Variable]string{
				csl.VarEdition:          "2",
				csl.VarVolume:           "2",
				csl.VarCollectionNumber: "2",
			},
		})
		out2, err := p2.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "g2"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := out2.Plain(), "2da | 2do | 2"; got != want {
			t.Errorf("g2 gendered ordinal = %q, want %q", got, want)
		}
	})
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
	if got, want := c1.HTML(), `<div class="csl-block">[<b>“Study of <i>Go</i> &amp; csl?”</b>]</div>, 42`; got != want {
		t.Errorf("rich HTML = %q, want %q", got, want)
	}

	// Cite b at note 2, then a at note 3 (within near-note-distance=2 from note 1!).
	if _, err := p.Cite(citeproc.Cluster{NoteIndex: 2, Items: []citeproc.CiteItem{{ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	c3, err := p.Cite(citeproc.Cluster{NoteIndex: 3, Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := c3.Plain(), "[“Study of Go & csl?”], NEAR"; got != want {
		t.Errorf("near-note Plain() = %q, want %q", got, want)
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
	t.Run("BC/AD literal dates sort chronologically", func(t *testing.T) {
		const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>sort-bcad</id><title>Sort BC/AD</title></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography>
    <sort><key variable="issued"/></sort>
    <layout><date variable="issued"><date-part name="year"/></date></layout>
  </bibliography>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(
			citeproc.Item{ID: "ad100", Type: csl.KindBook, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "100 AD"}}},
			citeproc.Item{ID: "bce44", Type: csl.KindBook, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "44 BCE"}}},
			citeproc.Item{ID: "ad54", Type: csl.KindBook, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "AD 54"}}},
			citeproc.Item{ID: "bc500", Type: csl.KindBook, Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Literal: "500 BC"}}},
		)
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		wantIDs := []string{"bc500", "bce44", "ad54", "ad100"}
		wantText := []string{"500 BC", "44 BCE", "AD 54", "100 AD"}
		if len(bib.Entries) != len(wantIDs) {
			t.Fatalf("got %d entries, want %d", len(bib.Entries), len(wantIDs))
		}
		for i, wantID := range wantIDs {
			if bib.Entries[i].ID != wantID || bib.Entries[i].Rendered.Plain() != wantText[i] {
				t.Errorf("entry[%d] = (%q, %q), want (%q, %q)", i, bib.Entries[i].ID, bib.Entries[i].Rendered.Plain(), wantID, wantText[i])
			}
		}
	})

	t.Run("extended Latin diacritics and ligatures fold against ASCII neighbors", func(t *testing.T) {
		const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>sort-fold</id><title>Sort Fold</title></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography>
    <sort><key variable="title"/></sort>
    <layout><text variable="title"/></layout>
  </bibliography>
</style>`
		st, err := citeproc.ParseStyle([]byte(styleXML))
		if err != nil {
			t.Fatal(err)
		}
		// Each non-ASCII word is bracketed by ASCII neighbors that would fail under raw
		// UTF-8 codepoint comparison unless writeFoldedSortRune folds it properly.
		ordered := []string{
			"ad", "æther", "af",
			"ca", "čapek", "cb",
			"dn", "ðorn", "dp",
			"gu", "ğüş", "gv",
			"ha", "ħab", "hb",
			"il", "ım", "in",
			"jn", "ĵo", "jp",
			"kn", "ķo", "kp",
			"lod", "łódź", "lof",
			"nn", "ńo", "np",
			"od", "œuf", "of",
			"rn", "řo", "rp",
			"sa", "šar", "sb",
			"strasa", "straße", "strat",
			"tg", "þorn", "ti",
			"tn", "ťo", "tp",
			"wn", "ŵo", "wp",
			"yn", "ŷo", "yp",
			"za", "žaba", "zb",
		}
		p := citeproc.NewProcessor(st)
		// Insert in reverse order so sorting must reorder every item.
		for i := len(ordered) - 1; i >= 0; i-- {
			w := ordered[i]
			p.AddItems(citeproc.Item{
				ID:      w,
				Type:    csl.KindBook,
				Strings: map[csl.Variable]string{csl.VarTitle: w},
			})
		}
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if len(bib.Entries) != len(ordered) {
			t.Fatalf("got %d entries, want %d", len(bib.Entries), len(ordered))
		}
		for i, want := range ordered {
			if bib.Entries[i].ID != want || bib.Entries[i].Rendered.Plain() != want {
				t.Fatalf("entry[%d] = (%q, %q), want %q", i, bib.Entries[i].ID, bib.Entries[i].Rendered.Plain(), want)
			}
		}
	})

	t.Run("Turkish capitalize-all, sentence, and uppercase", func(t *testing.T) {
		trTR, err := locales.Load("tr-TR")
		if err != nil {
			t.Fatal(err)
		}
		const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="tr-TR">
  <info><id>tr-tc</id><title>Turkish TextCase</title></info>
  <citation>
    <layout>
      <text variable="title" text-case="capitalize-all"/>
      <text variable="abstract" text-case="sentence" prefix=" | "/>
    </layout>
  </citation>
  <bibliography>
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
				ID:   "a",
				Type: csl.KindBook,
				Strings: map[csl.Variable]string{
					csl.VarTitle:    "izmir istanbul",
					csl.VarAbstract: "Already Sentence Case. With Acronyms Like NASA.",
				},
			},
			citeproc.Item{
				ID:   "b",
				Type: csl.KindBook,
				Strings: map[csl.Variable]string{
					csl.VarTitle:    "ankara",
					csl.VarAbstract: "THE QUICK FOX: A STUDY.",
				},
			},
		)

		c1, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := c1.Plain(), "Izmir Istanbul | Already sentence case. With acronyms like NASA."; got != want {
			t.Errorf("c1 = %q, want %q", got, want)
		}
		c2, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "b"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := c2.Plain(), "Ankara | The quick fox: A study."; got != want {
			t.Errorf("c2 = %q, want %q", got, want)
		}

		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if len(bib.Entries) != 2 {
			t.Fatalf("got %d entries, want 2", len(bib.Entries))
		}
		if got, want := bib.Entries[0].Rendered.Plain(), "İZMİR İSTANBUL"; got != want {
			t.Errorf("Turkish uppercase[0] = %q, want %q", got, want)
		}
		if got, want := bib.Entries[1].Rendered.Plain(), "ANKARA"; got != want {
			t.Errorf("Turkish uppercase[1] = %q, want %q", got, want)
		}
	})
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
			var want [3]string
			switch rule {
			case csl.SubAuthorCompleteAll:
				want = [3]string{
					"Jane Doe and John Roe. First",
					"---. Second",
					"Jane Doe. Third",
				}
			case csl.SubAuthorCompleteEach:
				want = [3]string{
					"Jane Doe and John Roe. First",
					"---, ---. Second",
					"Jane Doe. Third",
				}
			case csl.SubAuthorPartialEach:
				// Current driver implementation substitutes only when allMatch holds.
				want = [3]string{
					"Jane Doe and John Roe. First",
					"---, ---. Second",
					"Jane Doe. Third",
				}
			case csl.SubAuthorPartialFirst:
				// Current driver implementation substitutes single-name lists matching prevNames[0].
				want = [3]string{
					"Jane Doe and John Roe. First",
					"Jane Doe and John Roe. Second",
					"---. Third",
				}
			}
			for i, w := range want {
				if got := bib.Entries[i].Rendered.Plain(); got != w {
					t.Errorf("%s entry[%d] = %q, want %q", rule, i, got, w)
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
	if got, want := cit.Plain(), "2024/3/9 | 2024-05-01–05 | [Rich only display]"; got != want {
		t.Errorf("fallback date & range = %q, want %q", got, want)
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
			wantHTML := `<span style="font-variant:small-caps;">KNUTH</span>, (Donald), ` + tc.want
			if gotHTML := out.HTML(); gotHTML != wantHTML {
				t.Errorf("HTML() = %q, want %q", gotHTML, wantHTML)
			}
		})
	}
}
