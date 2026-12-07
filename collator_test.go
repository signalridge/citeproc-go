package citeproc_test

import (
	"strings"
	"testing"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
)

func xTextCollator(locale, a, b string) int {
	tag, err := language.Parse(locale)
	if err != nil {
		tag = language.Und
	}
	return collate.New(tag).CompareString(a, b)
}

func TestWithCollatorSortQuotes(t *testing.T) {
	// Matches the official CSL 1.0.2 sort_Quotes scenario:
	// quotes="true", inline straight quotes, and commas must be stripped before
	// invoking WithCollator so standard UCA collators order [a, b, c].
	const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>Sort Quotes</title><id>sort-quotes</id></info>
  <macro name="title">
    <choose>
      <if type="article-journal">
        <text variable="title" quotes="true"/>
      </if>
      <else>
        <text variable="title"/>
      </else>
    </choose>
  </macro>
  <citation><layout><text macro="title"/></layout></citation>
  <bibliography>
    <sort><key macro="title"/></sort>
    <layout><text macro="title"/></layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}

	var seenInputs []string
	wrappedCollator := func(locale, a, b string) int {
		seenInputs = append(seenInputs, a, b)
		return xTextCollator(locale, a, b)
	}

	proc := citeproc.NewProcessor(style, citeproc.WithCollator(wrappedCollator))
	proc.AddItems(
		csl.Item{ID: "c", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "Simple 'title' here C"}},
		csl.Item{ID: "b", Type: "article-journal", Strings: map[csl.Variable]string{csl.VarTitle: "Simple title here B"}},
		csl.Item{ID: "a", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "Simple title, here A"}},
	)
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"a", "b", "c"}
	if len(bib.Entries) != len(wantOrder) {
		t.Fatalf("got %d entries, want %d", len(bib.Entries), len(wantOrder))
	}
	for i, w := range wantOrder {
		if bib.Entries[i].ID != w {
			t.Fatalf("entry[%d] = %q (order %v), want %v", i, bib.Entries[i].ID,
				[]string{bib.Entries[0].ID, bib.Entries[1].ID, bib.Entries[2].ID}, wantOrder)
		}
	}
	for _, s := range seenInputs {
		if strings.ContainsAny(s, `“”‘",()[];:.`) {
			t.Errorf("collator received un-stripped sort punctuation/quotes: %q", s)
		}
	}
}

func TestWithCollatorChinesePinyinAndStrokeAndSwedish(t *testing.T) {
	const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><title>Author Sort</title><id>author-sort-x-text</id></info>
  <citation><layout><names variable="author"/></layout></citation>
  <bibliography>
    <sort><key variable="author"/></sort>
    <layout><names variable="author"/></layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}

	zhItems := []csl.Item{
		{ID: "zhang", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "张", Given: "伟"}}}},
		{ID: "li", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "李", Given: "娜"}}}},
		{ID: "wang", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "王", Given: "强"}}}},
		{ID: "liu", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "刘", Given: "洋"}}}},
		{ID: "chen", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "陈", Given: "明"}}}},
		{ID: "zhao", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "赵", Given: "敏"}}}},
	}

	t.Run("zh-CN-u-co-pinyin", func(t *testing.T) {
		p := citeproc.NewProcessor(style,
			citeproc.WithDefaultLocale("zh-CN-u-co-pinyin"),
			citeproc.WithCollator(xTextCollator),
		)
		p.AddItems(zhItems...)
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"chen", "li", "liu", "wang", "zhang", "zhao"}
		for i, w := range want {
			if bib.Entries[i].ID != w {
				t.Fatalf("pinyin[%d] = %q, want %q", i, bib.Entries[i].ID, w)
			}
		}
	})

	t.Run("zh-CN-u-co-stroke", func(t *testing.T) {
		p := citeproc.NewProcessor(style,
			citeproc.WithDefaultLocale("zh-CN-u-co-stroke"),
			citeproc.WithCollator(xTextCollator),
		)
		p.AddItems(zhItems...)
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		// Stroke counts: 王(4) < 刘(6) < 陈/李/张(7) < 赵(9)
		if bib.Entries[0].ID != "wang" || bib.Entries[1].ID != "liu" || bib.Entries[5].ID != "zhao" {
			got := make([]string, len(bib.Entries))
			for i, e := range bib.Entries {
				got[i] = e.ID
			}
			t.Fatalf("stroke order = %v, expected wang(4), liu(6), ..., zhao(9)", got)
		}
	})

	t.Run("sv-SE vs de-DE diacritics preserved", func(t *testing.T) {
		euItems := []csl.Item{
			{ID: "ozil", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Özil"}}}},
			{ID: "ozz", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Ozz"}}}},
			{ID: "zeta", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Zeta"}}}},
		}
		pSV := citeproc.NewProcessor(style,
			citeproc.WithDefaultLocale("sv-SE"),
			citeproc.WithCollator(xTextCollator),
		)
		pSV.AddItems(euItems...)
		bSV, err := pSV.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		wantSV := []string{"ozz", "zeta", "ozil"}
		for i, w := range wantSV {
			if bSV.Entries[i].ID != w {
				t.Fatalf("sv-SE[%d] = %q, want %q", i, bSV.Entries[i].ID, w)
			}
		}

		pDE := citeproc.NewProcessor(style,
			citeproc.WithDefaultLocale("de-DE"),
			citeproc.WithCollator(xTextCollator),
		)
		pDE.AddItems(euItems...)
		bDE, err := pDE.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		wantDE := []string{"ozil", "ozz", "zeta"}
		for i, w := range wantDE {
			if bDE.Entries[i].ID != w {
				t.Fatalf("de-DE[%d] = %q, want %q", i, bDE.Entries[i].ID, w)
			}
		}
	})
}
