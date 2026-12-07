package csl_test

import (
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go/csl"
)

func TestParseItemsErrorsAndEdgeCases(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantErr string
	}{
		{name: "empty", input: "", wantErr: "parse items"},
		{name: "invalid json", input: "{bad", wantErr: "parse item:"},
		{name: "invalid array element", input: `[{"id":"1"}, "not-an-object"]`, wantErr: "parse item[1]"},
		{name: "not array or object", input: `123`, wantErr: "parse items"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := csl.ParseItems([]byte(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("ParseItems err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestItemJSONAliasesGettersAndVariables(t *testing.T) {
	input := `[{
		"id": 42,
		"type": "book",
		"null-field": null,
		"empty-field": "",
		"shortTitle": "Short",
		"journalAbbreviation": "J. Abbr.",
		"archive-location": "Box 1",
		"archive-collection": "Coll A",
		"archive_place": "London",
		"event-title": "Conf 2024",
		"volume": 3,
		"custom-date": {"date-parts": [[2021, 7, 4]]},
		"author": [{"family": "Doe", "given": "Jane", "comma-suffix": 1, "static-ordering": "true", "parse-names": "1", "isInstitution": 0}],
		"editor": [{"family": "Ed", "given": "A."}],
		"translator": [{"family": "Ed", "given": "A."}]
	}]`
	items, err := csl.ParseItems([]byte(input))
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}
	it := items[0]

	if it.ID != "42" {
		t.Errorf("ID = %q, want 42", it.ID)
	}
	for _, tc := range []struct {
		v    csl.Variable
		want string
	}{
		{csl.VarTitleShort, "Short"},
		{csl.VarContainerTitleShort, "J. Abbr."},
		{csl.VarArchiveLocation, "Box 1"},
		{csl.VarArchiveCollection, "Coll A"},
		{csl.VarArchivePlace, "London"},
		{csl.VarVolume, "3"},
		{csl.VarEvent, "Conf 2024"}, // alias fallback from event-title
		{csl.VarEventTitle, "Conf 2024"},
	} {
		if got, ok := it.GetString(tc.v); !ok || got != tc.want {
			t.Errorf("GetString(%q) = (%q, %v), want (%q, true)", tc.v, got, ok, tc.want)
		}
	}
	if _, ok := it.GetString(csl.Variable("empty-field")); ok {
		t.Errorf("empty-field should not be stored")
	}
	if _, ok := it.GetString(csl.VarDOI); ok {
		t.Errorf("missing DOI should return false")
	}

	// Bidirectional event <-> event-title fallback.
	evItems, err := csl.ParseItems([]byte(`[{"id":"ev","event":"Only Event"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := evItems[0].GetString(csl.VarEventTitle); !ok || got != "Only Event" {
		t.Errorf("GetString(event-title) from event = (%q, %v)", got, ok)
	}

	// Custom date key decoded as DateValue.
	if dv, ok := it.GetDate(csl.Variable("custom-date")); !ok || dv.Start == nil || dv.Start.Year != 2021 || dv.Start.Month != 7 || dv.Start.Day != 4 {
		t.Errorf("GetDate(custom-date) = (%+v, %v)", dv, ok)
	}
	if _, ok := it.GetDate(csl.VarIssued); ok {
		t.Errorf("missing issued date should return false")
	}

	// Names and flex bool decoding.
	authors, ok := it.GetNames(csl.VarAuthor)
	if !ok || len(authors) != 1 || !authors[0].CommaSuffix || !authors[0].StaticOrdering || !authors[0].ParseNames || authors[0].IsInstitution {
		t.Errorf("unexpected authors: %+v, ok=%v", authors, ok)
	}
	if _, ok := it.GetNames(csl.VarChair); ok {
		t.Errorf("missing chair should return false")
	}

	// HasVariable checks including VarEditorTranslator.
	if !it.HasVariable(csl.VarAuthor) || !it.HasVariable(csl.VarTitleShort) || !it.HasVariable(csl.VarEditorTranslator) {
		t.Errorf("expected HasVariable true for author, title-short, editor-translator")
	}
	if it.HasVariable(csl.VarIssued) || it.HasVariable(csl.VarDOI) {
		t.Errorf("expected HasVariable false for missing issued/DOI")
	}

	// Different editor vs translator => HasVariable(editor-translator) == false.
	diffItems, err := csl.ParseItems([]byte(`[
		{"id":"d1","editor":[{"family":"A"}],"translator":[{"family":"B"}]},
		{"id":"d2","editor":[{"family":"A"},{"family":"C"}],"translator":[{"family":"A"}]}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, di := range diffItems {
		if di.HasVariable(csl.VarEditorTranslator) {
			t.Errorf("%s: HasVariable(editor-translator) = true, want false", di.ID)
		}
	}
}

func TestDateValueParsingVariants(t *testing.T) {
	cases := []struct {
		name      string
		jsonDate  string
		wantYear  int
		wantMonth int
		wantDay   int
		wantSeas  int
		wantCirca bool
		wantOpen  bool
		wantEndY  int
		wantLit   string
		wantEmpty bool
	}{
		{name: "direct ISO string", jsonDate: `"2020-03-15"`, wantYear: 2020, wantMonth: 3, wantDay: 15},
		{name: "direct negative BC year", jsonDate: `"-0499"`, wantYear: -499},
		{name: "direct EDTF season", jsonDate: `"2021-22"`, wantYear: 2021, wantSeas: 2},
		{name: "empty string", jsonDate: `"   "`, wantEmpty: true},
		{name: "date-parts floats and strings", jsonDate: `{"date-parts":[[2020.0,"5",9]]}`, wantYear: 2020, wantMonth: 5, wantDay: 9},
		{name: "date-parts open end zero", jsonDate: `{"date-parts":[[1999],[0]]}`, wantYear: 1999, wantOpen: true},
		{name: "date-parts open end empty", jsonDate: `{"date-parts":[[1999],[]]}`, wantYear: 1999, wantOpen: true},
		{name: "date-parts season string fall", jsonDate: `{"date-parts":[[2005]],"season":"fall","circa":"true"}`, wantYear: 2005, wantSeas: 3, wantCirca: true},
		{name: "date-parts season 04", jsonDate: `{"date-parts":[[2005]],"season":"04"}`, wantYear: 2005, wantSeas: 4},
		{name: "date-parts season 21", jsonDate: `{"date-parts":[[2005]],"season":"21"}`, wantYear: 2005, wantSeas: 1},
		{name: "date-parts season summer", jsonDate: `{"date-parts":[[2005]],"season":"summer"}`, wantYear: 2005, wantSeas: 2},
		{name: "edtf range", jsonDate: `{"edtf":"1998-01-02/2000-03-04"}`, wantYear: 1998, wantMonth: 1, wantDay: 2, wantEndY: 2000},
		{name: "edtf open slash", jsonDate: `{"edtf":"1999/.."}`, wantYear: 1999, wantOpen: true},
		{name: "edtf circa tilde", jsonDate: `{"edtf":"1999~/2001?"}`, wantYear: 1999, wantEndY: 2001, wantCirca: true},
		{name: "raw circa prefix", jsonDate: `{"raw":"c. 1999"}`, wantYear: 1999, wantCirca: true},
		{name: "raw ca prefix", jsonDate: `{"raw":"ca. 1999"}`, wantYear: 1999, wantCirca: true},
		{name: "raw circa word", jsonDate: `{"raw":"circa 1999"}`, wantYear: 1999, wantCirca: true},
		{name: "raw natural May 24, 1999", jsonDate: `{"raw":"May 24, 1999"}`, wantYear: 1999, wantMonth: 5, wantDay: 24},
		{name: "raw natural 1st May 2020", jsonDate: `{"raw":"1st May 2020"}`, wantYear: 2020, wantMonth: 5, wantDay: 1},
		{name: "raw natural 44 BC", jsonDate: `{"raw":"44 BC"}`, wantYear: -44},
		{name: "raw natural 1066 AD", jsonDate: `{"raw":"1066 AD"}`, wantYear: 1066},
		{name: "raw natural Spring 1999", jsonDate: `{"raw":"Spring 1999"}`, wantYear: 1999, wantSeas: 1},
		{name: "raw natural range dash", jsonDate: `{"raw":"May 1999 - June 2000"}`, wantYear: 1999, wantMonth: 5, wantEndY: 2000},
		{name: "raw natural range YYYY-YYYY", jsonDate: `{"raw":"1998-2000"}`, wantYear: 1998, wantEndY: 2000},
		{name: "raw natural open range", jsonDate: `{"raw":"1998-"}`, wantYear: 1998, wantOpen: true},
		{name: "raw unparseable fallback to literal", jsonDate: `{"raw":"forthcoming","season":"spring"}`, wantLit: "forthcoming"},
		{name: "literal only", jsonDate: `{"literal":"n.d."}`, wantLit: "n.d."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items, err := csl.ParseItems([]byte(`[{"id":"x","issued":` + tc.jsonDate + `}]`))
			if err != nil {
				t.Fatalf("ParseItems: %v", err)
			}
			dv, ok := items[0].GetDate(csl.VarIssued)
			if tc.wantEmpty {
				if ok {
					t.Fatalf("expected empty date, got %+v", dv)
				}
				return
			}
			if !ok {
				t.Fatalf("expected non-empty date")
			}
			if tc.wantLit != "" {
				if dv.Literal != tc.wantLit {
					t.Errorf("Literal = %q, want %q", dv.Literal, tc.wantLit)
				}
				return
			}
			if dv.Start == nil {
				t.Fatalf("Start is nil: %+v", dv)
			}
			if dv.Start.Year != tc.wantYear || dv.Start.Month != tc.wantMonth ||
				dv.Start.Day != tc.wantDay || dv.Start.Season != tc.wantSeas {
				t.Errorf("Start = %+v, want Y=%d M=%d D=%d S=%d", dv.Start, tc.wantYear, tc.wantMonth, tc.wantDay, tc.wantSeas)
			}
			if dv.Circa != tc.wantCirca || dv.OpenEnd != tc.wantOpen {
				t.Errorf("Circa=%v OpenEnd=%v, want Circa=%v OpenEnd=%v", dv.Circa, dv.OpenEnd, tc.wantCirca, tc.wantOpen)
			}
			if tc.wantEndY != 0 {
				if dv.End == nil || dv.End.Year != tc.wantEndY {
					t.Errorf("End = %+v, want Year=%d", dv.End, tc.wantEndY)
				}
			}
		})
	}

	var nilDate *csl.DateValue
	if !nilDate.IsEmpty() {
		t.Errorf("nil DateValue should report IsEmpty() == true")
	}
	var dv csl.DateValue
	if err := dv.UnmarshalJSON([]byte(`123`)); err == nil {
		t.Errorf("expected DateValue.UnmarshalJSON(123) to fail")
	}
	var nm csl.Name
	if err := nm.UnmarshalJSON([]byte(`"not-obj"`)); err == nil {
		t.Errorf("expected Name.UnmarshalJSON to fail on string")
	}
}

func TestNoteCheaterFieldsAndFirstPage(t *testing.T) {
	input := `[{
		"id": "cheat",
		"title": "Existing Title",
		"page": "123–145",
		"note": "{:original-date: 1995}\n{:author: Smith || Alice}\n{:editor: Corporate Org}\n{:title: Should Not Override}\nDOI: 10.1000/xyz\nISBN: 978-0-13-110362-7\nISSN: 1234-5678\nPMCID: PMC123456\nPMID: 987654\nURL: https://example.org/doc\nUnknown Line: keep me"
	},{
		"id": "cheat-only",
		"page": "99",
		"note": "{:archive-location: Shelf B}"
	},{
		"id": "json-lower",
		"doi": "10.1000/json",
		"isbn": "978-1-23-456789-7",
		"issn": "2049-3630",
		"pmcid": "PMC654321",
		"pmid": "112233",
		"url": "https://example.org/json"
	}]`
	items, err := csl.ParseItems([]byte(input))
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}
	it := items[0]
	if got, _ := it.GetString(csl.VarTitle); got != "Existing Title" {
		t.Errorf("title overwritten by cheater: %q", got)
	}
	for _, tc := range []struct {
		v    csl.Variable
		want string
	}{
		{csl.VarDOI, "10.1000/xyz"},
		{csl.VarISBN, "978-0-13-110362-7"},
		{csl.VarISSN, "1234-5678"},
		{csl.VarPMCID, "PMC123456"},
		{csl.VarPMID, "987654"},
		{csl.VarURL, "https://example.org/doc"},
	} {
		if got, ok := it.GetString(tc.v); !ok || got != tc.want {
			t.Errorf("note cheater GetString(%q) = (%q, %v), want (%q, true)", tc.v, got, ok, tc.want)
		}
	}
	if got, _ := it.GetString(csl.VarNote); got != "Unknown Line: keep me" {
		t.Errorf("remaining note = %q, want 'Unknown Line: keep me'", got)
	}
	if got, _ := it.GetString(csl.VarPageFirst); got != "123" {
		t.Errorf("page-first = %q, want 123", got)
	}
	authors, ok := it.GetNames(csl.VarAuthor)
	if !ok || len(authors) != 1 || authors[0].Family != "Smith" || authors[0].Given != "Alice" {
		t.Errorf("cheater author = %+v", authors)
	}
	editors, ok := it.GetNames(csl.VarEditor)
	if !ok || len(editors) != 1 || editors[0].Literal != "Corporate Org" {
		t.Errorf("cheater editor = %+v", editors)
	}

	// When note only held cheater fields, VarNote is deleted.
	it2 := items[1]
	if it2.HasVariable(csl.VarNote) {
		t.Errorf("expected empty remaining note to be deleted")
	}
	if got, _ := it2.GetString(csl.VarArchiveLocation); got != "Shelf B" {
		t.Errorf("archive-location = %q, want Shelf B", got)
	}
	if got, _ := it2.GetString(csl.VarPageFirst); got != "99" {
		t.Errorf("single page-first = %q, want 99", got)
	}

	// Top-level lowercase CSL-JSON keys map to canonical uppercase variables.
	it3 := items[2]
	for _, tc := range []struct {
		v    csl.Variable
		want string
	}{
		{csl.VarDOI, "10.1000/json"},
		{csl.VarISBN, "978-1-23-456789-7"},
		{csl.VarISSN, "2049-3630"},
		{csl.VarPMCID, "PMC654321"},
		{csl.VarPMID, "112233"},
		{csl.VarURL, "https://example.org/json"},
	} {
		if got, ok := it3.GetString(tc.v); !ok || got != tc.want {
			t.Errorf("top-level GetString(%q) = (%q, %v), want (%q, true)", tc.v, got, ok, tc.want)
		}
	}
}

func FuzzParseItemsCSL(f *testing.F) {
	f.Add([]byte(`[{"id":1,"type":"journal-article","issued":"2020-03-15","note":"{:original-date: 1999}"}]`))
	f.Add([]byte(`{"id":"x","author":[{"family":"Doe","comma-suffix":"1"}],"issued":{"raw":"May 24, 1999"}}`))
	f.Add([]byte(`[{"id":"y","issued":{"edtf":"1999~/2001?"}},{"id":"z","issued":{"raw":"1998-2000"}}]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		items, err := csl.ParseItems(data)
		if err != nil {
			return
		}
		for _, it := range items {
			_ = it.HasVariable(csl.VarEditorTranslator)
			_, _ = it.GetString(csl.VarEvent)
			_, _ = it.GetDate(csl.VarIssued)
			_, _ = it.GetNames(csl.VarAuthor)
		}
	})
}

func TestCanonicalJSONKeyPrecedenceOverAlias(t *testing.T) {
	cases := []struct {
		name      string
		payload   string
		variable  csl.Variable
		wantValue string
	}{
		{
			name:      "DOI over doi",
			payload:   `{"id":"1","DOI":"10.1000/canonical","doi":"10.1000/alias"}`,
			variable:  csl.VarDOI,
			wantValue: "10.1000/canonical",
		},
		{
			name:      "title-short over shortTitle",
			payload:   `{"id":"1","title-short":"Canonical Short","shortTitle":"Alias Short"}`,
			variable:  csl.VarTitleShort,
			wantValue: "Canonical Short",
		},
		{
			name:      "container-title-short over journalAbbreviation",
			payload:   `{"id":"1","container-title-short":"J. Canon.","journalAbbreviation":"J. Alias."}`,
			variable:  csl.VarContainerTitleShort,
			wantValue: "J. Canon.",
		},
		{
			name:      "archive_location over archive-location",
			payload:   `{"id":"1","archive_location":"Canon Loc","archive-location":"Alias Loc"}`,
			variable:  csl.VarArchiveLocation,
			wantValue: "Canon Loc",
		},
		{
			name:      "archive_collection over archive-collection",
			payload:   `{"id":"1","archive_collection":"Canon Coll","archive-collection":"Alias Coll"}`,
			variable:  csl.VarArchiveCollection,
			wantValue: "Canon Coll",
		},
		{
			name:      "archive-place over archive_place",
			payload:   `{"id":"1","archive-place":"Canon Place","archive_place":"Alias Place"}`,
			variable:  csl.VarArchivePlace,
			wantValue: "Canon Place",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for i := 0; i < 64; i++ {
				items, err := csl.ParseItems([]byte(tc.payload))
				if err != nil {
					t.Fatalf("ParseItems iter %d: %v", i, err)
				}
				if got, ok := items[0].GetString(tc.variable); !ok || got != tc.wantValue {
					t.Fatalf("iter %d: GetString(%q) = (%q, %v), want (%q, true)", i, tc.variable, got, ok, tc.wantValue)
				}
			}
		})
	}
}
