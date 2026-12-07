package citeproc_test

import (
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
)

func TestStrictCiteGroupAndYearSuffixDelimiters(t *testing.T) {
	t.Run("cite-group-delimiter defaults to comma-space regardless of layout delimiter", func(t *testing.T) {
		const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>Cite Group Default</title><id>cite-group-default</id></info>
  <citation collapse="year-suffix" disambiguate-add-year-suffix="true">
    <layout prefix="(" suffix=")" delimiter=" | ">
      <group delimiter=" ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
		style, err := citeproc.ParseStyle([]byte(xmlStyle))
		if err != nil {
			t.Fatal(err)
		}
		proc := citeproc.NewProcessor(style)
		proc.AddItems(
			csl.Item{
				ID:    "d1",
				Type:  "book",
				Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}}},
				Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2001, HasYear: true}}},
			},
			csl.Item{
				ID:    "d2",
				Type:  "book",
				Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}}},
				Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2002, HasYear: true}}},
			},
			csl.Item{
				ID:    "s1",
				Type:  "book",
				Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "John"}}},
				Dates: map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 1999, HasYear: true}}},
			},
		)
		out, err := proc.Cite(citeproc.Cluster{
			Items: []citeproc.CiteItem{{ID: "d1"}, {ID: "d2"}, {ID: "s1"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := out.Plain(), "(Doe 2001, 2002 | Smith 1999)"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("year-suffix-delimiter falls back to cite-group-delimiter when omitted", func(t *testing.T) {
		const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>Year Suffix Default</title><id>year-suffix-default</id></info>
  <citation collapse="year-suffix" cite-group-delimiter=", " disambiguate-add-year-suffix="true">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=" ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
		style, err := citeproc.ParseStyle([]byte(xmlStyle))
		if err != nil {
			t.Fatal(err)
		}
		proc := citeproc.NewProcessor(style)
		proc.AddItems(
			csl.Item{
				ID:      "d1",
				Type:    "book",
				Strings: map[csl.Variable]string{csl.VarTitle: "First"},
				Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}}},
				Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
			},
			csl.Item{
				ID:      "d2",
				Type:    "book",
				Strings: map[csl.Variable]string{csl.VarTitle: "Second"},
				Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}}},
				Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
			},
		)
		out, err := proc.Cite(citeproc.Cluster{
			Items: []citeproc.CiteItem{{ID: "d1"}, {ID: "d2"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := out.Plain(), "(Doe 2020a, b)"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestIbidSuppressedAfterMultiCitationNote(t *testing.T) {
	const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0">
  <info><title>Ibid Note</title><id>ibid-note</id></info>
  <citation>
    <layout suffix=".">
      <choose>
        <if position="ibid">
          <text value="Ibid"/>
        </if>
        <else-if position="subsequent">
          <text variable="title"/>
          <text variable="first-reference-note-number" prefix=", n. "/>
        </else-if>
        <else>
          <text variable="title"/>
        </else>
      </choose>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style)
	proc.AddItems(
		csl.Item{ID: "a", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "Alpha"}},
		csl.Item{ID: "b", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "Beta"}},
	)
	if _, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "a"}}},
		{ID: "c2", NoteIndex: 1, Items: []citeproc.CiteItem{{ID: "b"}}},
		{ID: "c3", NoteIndex: 2, Items: []citeproc.CiteItem{{ID: "b"}}},
		{ID: "c4", NoteIndex: 3, Items: []citeproc.CiteItem{{ID: "b"}}},
	}); err != nil {
		t.Fatal(err)
	}
	cits, err := proc.Citations()
	if err != nil {
		t.Fatal(err)
	}
	// Note 1 cited two different sources (a and b), so note 2 must not print an
	// ambiguous "Ibid."; note 3 follows solo note 2 and prints "Ibid.".
	if got, want := cits[2].Plain(), "Beta, n. 1."; got != want {
		t.Fatalf("c3 = %q, want %q", got, want)
	}
	if got, want := cits[3].Plain(), "Ibid."; got != want {
		t.Fatalf("c4 = %q, want %q", got, want)
	}
}

func TestStrictDateInvalidMonths13To16(t *testing.T) {
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"m13","type":"book","issued":{"date-parts":[[1965,13,1]]}},
		{"id":"m16","type":"book","issued":{"date-parts":[[1965,16,1]]}},
		{"id":"m17","type":"book","issued":{"date-parts":[[1965,17,1]]}},
		{"id":"m24","type":"book","issued":{"date-parts":[[1965,24,0]]}}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range []int{0, 1, 2} {
		dv, ok := items[idx].GetDate(csl.VarIssued)
		if !ok || dv.Start == nil {
			t.Fatalf("item %s missing start date", items[idx].ID)
		}
		if dv.Start.Month != 0 || dv.Start.Season != 0 {
			t.Errorf("item %s: got month=%d season=%d, want 0/0 for invalid month", items[idx].ID, dv.Start.Month, dv.Start.Season)
		}
	}
	dv24, ok := items[3].GetDate(csl.VarIssued)
	if !ok || dv24.Start == nil || dv24.Start.Season != 4 {
		t.Errorf("item m24: expected EDTF season 4 (Winter), got %+v", dv24)
	}
}
