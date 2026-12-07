package csl_test

import (
	"testing"

	"github.com/signalridge/citeproc-go/csl"
)

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }
func boolPtr(b bool) *bool    { return &b }

func TestFormattingIsEmptyAndMerge(t *testing.T) {
	var empty csl.Formatting
	if !empty.IsEmpty() {
		t.Fatal("zero Formatting should report IsEmpty() == true")
	}

	base := csl.Formatting{FontStyle: "italic", FontWeight: "bold"}
	if base.IsEmpty() {
		t.Fatal("non-zero Formatting should report IsEmpty() == false")
	}

	overlay := csl.Formatting{
		FontStyle:      "normal",
		FontVariant:    "small-caps",
		TextDecoration: "underline",
		VerticalAlign:  "sup",
	}
	got := base.Merge(overlay)
	want := csl.Formatting{
		FontStyle:      "normal",
		FontVariant:    "small-caps",
		FontWeight:     "bold",
		TextDecoration: "underline",
		VerticalAlign:  "sup",
	}
	if got != want {
		t.Errorf("Merge = %+v, want %+v", got, want)
	}
	// Verify FontWeight-only also reports non-empty and empty overlay preserves base.
	if got.Merge(csl.Formatting{}) != want {
		t.Errorf("Merge with empty Formatting altered fields")
	}
}

func TestParseDisplay(t *testing.T) {
	cases := []struct {
		in     string
		want   csl.Display
		wantOK bool
	}{
		{"", "", true},
		{"block", csl.DisplayBlock, true},
		{"left-margin", csl.DisplayLeftMargin, true},
		{"right-inline", csl.DisplayRightInline, true},
		{"indent", csl.DisplayIndent, true},
		{"inline", "", false},
		{"block\"><script>", "", false},
	}
	for _, tc := range cases {
		got, ok := csl.ParseDisplay(tc.in)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("ParseDisplay(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestInheritableNameOptionsMerge(t *testing.T) {
	parent := csl.InheritableNameOptions{
		And:                    "text",
		NameDelimiter:          strPtr(", "),
		NamesDelimiter:         strPtr("; "),
		DelimiterPrecedesEtAl:  "contextual",
		DelimiterPrecedesLast:  "never",
		EtAlMin:                intPtr(4),
		EtAlUseFirst:           intPtr(1),
		EtAlSubsequentMin:      intPtr(3),
		EtAlSubsequentUseFirst: intPtr(1),
		EtAlUseLast:            boolPtr(false),
		NameForm:               "long",
		Initialize:             boolPtr(true),
		InitializeWith:         strPtr(". "),
		NameAsSortOrder:        "first",
		SortSeparator:          strPtr(", "),
	}

	// Empty child must preserve all parent values.
	if got := parent.Merge(csl.InheritableNameOptions{}); *got.EtAlMin != 4 || *got.NameDelimiter != ", " || got.And != "text" {
		t.Fatalf("empty child merge altered parent: %+v", got)
	}

	// Non-empty child overrides every field.
	child := csl.InheritableNameOptions{
		And:                    "symbol",
		NameDelimiter:          strPtr(" & "),
		NamesDelimiter:         strPtr(" | "),
		DelimiterPrecedesEtAl:  "always",
		DelimiterPrecedesLast:  "always",
		EtAlMin:                intPtr(6),
		EtAlUseFirst:           intPtr(3),
		EtAlSubsequentMin:      intPtr(5),
		EtAlSubsequentUseFirst: intPtr(2),
		EtAlUseLast:            boolPtr(true),
		NameForm:               "short",
		Initialize:             boolPtr(false),
		InitializeWith:         strPtr("."),
		NameAsSortOrder:        "all",
		SortSeparator:          strPtr(" "),
	}
	got := parent.Merge(child)
	if got.And != "symbol" || *got.NameDelimiter != " & " || *got.NamesDelimiter != " | " ||
		got.DelimiterPrecedesEtAl != "always" || got.DelimiterPrecedesLast != "always" ||
		*got.EtAlMin != 6 || *got.EtAlUseFirst != 3 || *got.EtAlSubsequentMin != 5 ||
		*got.EtAlSubsequentUseFirst != 2 || !*got.EtAlUseLast ||
		got.NameForm != "short" || *got.Initialize || *got.InitializeWith != "." ||
		got.NameAsSortOrder != "all" || *got.SortSeparator != " " {
		t.Errorf("Merge with full child did not override all fields: %+v", got)
	}
}

func TestStyleFeaturesAndResolvedMacro(t *testing.T) {
	var nilStyle *csl.Style
	if got := nilStyle.Features(); got != (csl.StyleFeatures{}) {
		t.Errorf("nil Style.Features() = %+v, want zero", got)
	}

	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>feat</id><title>Features</title></info>
  <macro name="bib-num"><number variable="citation-number"/></macro>
  <macro name="author-sort"><names variable="author"><name et-al-subsequent-min="3"/></names></macro>
  <macro name="conds">
    <choose>
      <if disambiguate="true" position="first" variable="citation-label">
        <text variable="year-suffix"/>
      </if>
      <else-if variable="first-reference-note-number">
        <text variable="first-reference-note-number"/>
      </else-if>
      <else>
        <text variable="citation-label"/>
      </else>
    </choose>
  </macro>
  <citation>
    <sort><key macro="author-sort"/><key variable="citation-label"/></sort>
    <layout locale="fr"><text macro="conds"/></layout>
    <layout><text macro="conds"/></layout>
  </citation>
  <bibliography>
    <sort><key variable="citation-label"/></sort>
    <layout locale="fr"><group><text macro="bib-num"/></group></layout>
    <layout><group><text macro="bib-num"/></group></layout>
  </bibliography>
</style>`

	st, err := csl.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatalf("ParseStyle: %v", err)
	}
	f := st.Features()
	if !f.HasExplicitYearSuffix || !f.UsesCitationLabel || !f.UsesDisambiguateCond ||
		!f.UsesPositionCond || !f.UsesEtAlSubsequent || !f.BibUsesCitationNumber ||
		!f.UsesCitationNumber || !f.UsesFirstRefNoteNum || !f.HasLocalizedLayouts {
		t.Errorf("unexpected StyleFeatures from ParseStyle: %+v", f)
	}

	// Verify ResolvedMacro on SortKey and Text.
	if st.Citation.Sort.Keys[0].ResolvedMacro() != st.Macros["author-sort"] {
		t.Errorf("SortKey.ResolvedMacro() did not resolve author-sort")
	}
	if st.Citation.Sort.Keys[1].ResolvedMacro() != nil {
		t.Errorf("variable SortKey.ResolvedMacro() should be nil")
	}
	txtNode := st.Citation.Layouts[0].Elements[0].(*csl.Text)
	if txtNode.ResolvedMacro() != st.Macros["conds"] {
		t.Errorf("Text.ResolvedMacro() did not resolve conds")
	}

	// Programmatically constructed Style without ParseStyle computes features on the fly.
	prog := &csl.Style{
		Class: csl.ClassInText,
		Macros: map[string]*csl.Macro{
			"m": {
				Name:     "m",
				Elements: []csl.Element{&csl.Text{Variable: csl.VarCitationNumber}},
			},
		},
		MacroList: []*csl.Macro{
			{
				Name:     "m",
				Elements: []csl.Element{&csl.Text{Variable: csl.VarCitationNumber}},
			},
		},
		Bibliography: &csl.Bibliography{
			Layout: &csl.Layout{
				Locale: "de",
				Elements: []csl.Element{
					&csl.Choose{
						If: csl.ChooseBranch{Elements: []csl.Element{&csl.Text{Macro: "m"}}},
					},
				},
			},
		},
	}
	pf := prog.Features()
	if !pf.BibUsesCitationNumber || !pf.UsesCitationNumber || !pf.HasLocalizedLayouts {
		t.Errorf("programmatic Style.Features() = %+v", pf)
	}
}

func TestLocaleLookupTermAndGender(t *testing.T) {
	// Indexed locale via ParseLocale.
	const locXML = `<?xml version="1.0" encoding="utf-8"?>
<locale xmlns="http://purl.org/net/xbiblio/csl" xml:lang="fr-FR">
  <terms>
    <term name="month-01" gender="masculine">janvier</term>
    <term name="edition" gender="feminine">édition</term>
    <term name="ordinal-01" gender-form="feminine">re</term>
    <term name="ordinal-01" gender-form="masculine">er</term>
    <term name="page" form="short"><single>p.</single><multiple>pp.</multiple></term>
  </terms>
</locale>`
	loc, err := csl.ParseLocale([]byte(locXML))
	if err != nil {
		t.Fatalf("ParseLocale: %v", err)
	}
	if term, ok := loc.LookupTerm(csl.TermPage, csl.TermFormShort); !ok || term.Single != "p." || term.Multiple != "pp." {
		t.Errorf("LookupTerm(page, short) = (%+v, %v)", term, ok)
	}
	// Gender-form terms are excluded by LookupTerm.
	if _, ok := loc.LookupTerm("ordinal-01", csl.TermFormLong); ok {
		t.Errorf("LookupTerm should not return gender-form entries")
	}
	if g, ok := loc.LookupTermGender("month-01"); !ok || g != "masculine" {
		t.Errorf("LookupTermGender(month-01) = (%q, %v), want masculine", g, ok)
	}
	if _, ok := loc.LookupTermGender("nonexistent"); ok {
		t.Errorf("LookupTermGender(nonexistent) should be false")
	}

	// Empty locale returns false for gender and term.
	emptyLoc, err := csl.ParseLocale([]byte(`<locale xmlns="http://purl.org/net/xbiblio/csl" xml:lang="en-US"/>`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := emptyLoc.LookupTerm(csl.TermAnd, csl.TermFormLong); ok {
		t.Errorf("empty locale should not match term")
	}
	if _, ok := emptyLoc.LookupTermGender(csl.Term("edition")); ok {
		t.Errorf("empty locale should not match term gender")
	}

	// Unindexed programmatic Locale falls back to reverse linear scan (last wins).
	manual := &csl.Locale{
		Terms: []csl.LocalizedTerm{
			{Name: csl.TermAnd, Form: csl.TermFormLong, Single: "and1", Multiple: "and1"},
			{Name: csl.TermAnd, Form: csl.TermFormLong, Single: "and2", Multiple: "and2"},
			{Name: csl.Term("edition"), Gender: "feminine", Single: "ed"},
		},
	}
	if term, ok := manual.LookupTerm(csl.TermAnd, csl.TermFormLong); !ok || term.Single != "and2" {
		t.Errorf("unindexed LookupTerm = (%+v, %v), want and2", term, ok)
	}
	if g, ok := manual.LookupTermGender(csl.Term("edition")); !ok || g != "feminine" {
		t.Errorf("unindexed LookupTermGender = (%q, %v), want feminine", g, ok)
	}
	if _, ok := manual.LookupTerm(csl.Term("missing"), csl.TermFormLong); ok {
		t.Errorf("unindexed LookupTerm(missing) should be false")
	}
	if _, ok := manual.LookupTermGender(csl.Term("missing")); ok {
		t.Errorf("unindexed LookupTermGender(missing) should be false")
	}
}

func TestTaxonomyHelpers(t *testing.T) {
	for _, v := range []csl.Variable{csl.VarPage, csl.VarVolume, csl.VarNumberOfPages, csl.VarNumberOfVolumes, csl.VarLocator} {
		if !v.IsNumber() {
			t.Errorf("%q.IsNumber() = false, want true", v)
		}
	}
	for _, v := range []csl.Variable{csl.VarTitle, csl.VarAuthor, csl.VarIssued} {
		if v.IsNumber() {
			t.Errorf("%q.IsNumber() = true, want false", v)
		}
	}
	if !csl.VarNumberOfPages.IsNumberOf() || !csl.VarNumberOfVolumes.IsNumberOf() || csl.VarVolume.IsNumberOf() {
		t.Errorf("unexpected IsNumberOf results")
	}

	if got := csl.NormalizeLocator("sub verbo"); got != csl.LocatorSubVerbo {
		t.Errorf("NormalizeLocator(sub verbo) = %q, want %q", got, csl.LocatorSubVerbo)
	}
	if got := csl.NormalizeLocator("chapter"); got != csl.LocatorChapter {
		t.Errorf("NormalizeLocator(chapter) = %q, want %q", got, csl.LocatorChapter)
	}

	monthCases := []struct {
		m    int
		want csl.Term
	}{
		{0, ""}, {1, "month-01"}, {9, "month-09"}, {12, "month-12"}, {13, ""},
	}
	for _, tc := range monthCases {
		if got := csl.MonthTerm(tc.m); got != tc.want {
			t.Errorf("MonthTerm(%d) = %q, want %q", tc.m, got, tc.want)
		}
	}

	seasonCases := []struct {
		s    int
		want csl.Term
	}{
		{0, ""}, {1, "season-01"}, {4, "season-04"}, {5, ""},
	}
	for _, tc := range seasonCases {
		if got := csl.SeasonTerm(tc.s); got != tc.want {
			t.Errorf("SeasonTerm(%d) = %q, want %q", tc.s, got, tc.want)
		}
	}

	ordCases := []struct {
		n    int
		want csl.Term
	}{
		{-1, csl.TermOrdinal}, {0, "ordinal-00"}, {1, "ordinal-01"}, {42, "ordinal-42"}, {99, "ordinal-99"}, {100, csl.TermOrdinal},
	}
	for _, tc := range ordCases {
		if got := csl.OrdinalTerm(tc.n); got != tc.want {
			t.Errorf("OrdinalTerm(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}

	longOrdCases := []struct {
		n    int
		want csl.Term
	}{
		{0, ""}, {1, "long-ordinal-01"}, {10, "long-ordinal-10"}, {11, ""},
	}
	for _, tc := range longOrdCases {
		if got := csl.LongOrdinalTerm(tc.n); got != tc.want {
			t.Errorf("LongOrdinalTerm(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}
