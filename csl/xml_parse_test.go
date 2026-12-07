package csl_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go/csl"
)

func TestParseStyleStrictAndDisplayValidation(t *testing.T) {
	elems := []struct {
		name string
		body string
	}{
		{"text", `<text variable="title" display="bogus"/>`},
		{"date", `<date variable="issued" display="bogus"><date-part name="year"/></date>`},
		{"number", `<number variable="volume" display="bogus"/>`},
		{"names", `<names variable="author" display="bogus"><name/></names>`},
		{"group", `<group display="bogus"><text variable="title"/></group>`},
	}

	for _, tc := range elems {
		t.Run(tc.name, func(t *testing.T) {
			xmlDoc := []byte(`<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>s</id><title>S</title></info>
  <citation><layout>` + tc.body + `</layout></citation>
</style>`)
			if _, err := csl.ParseStyleStrict(xmlDoc); err == nil || !strings.Contains(err.Error(), "invalid display attribute") {
				t.Errorf("ParseStyleStrict(%s) err = %v, want invalid display attribute", tc.name, err)
			}
			// Non-strict ParseStyle succeeds and strips unknown display.
			if _, err := csl.ParseStyle(xmlDoc); err != nil {
				t.Errorf("ParseStyle(%s) failed unexpectedly: %v", tc.name, err)
			}
		})
	}
}

func TestParseStyleFullAttributesAndElements(t *testing.T) {
	const xmlDoc = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl"
       class="note"
       version="1.0"
       default-locale="en-GB"
       initialize-with-hyphen="false"
       page-range-format="chicago-16"
       demote-non-dropping-particle="never"
       and="text"
       name-delimiter="; "
       names-delimiter=" | "
       delimiter-precedes-et-al="always"
       delimiter-precedes-last="after-inverted-name"
       et-al-min="5"
       et-al-use-first="2"
       et-al-subsequent-min="3"
       et-al-subsequent-use-first="1"
       et-al-use-last="true"
       name-form="short"
       initialize="false"
       initialize-with="."
       name-as-sort-order="all"
       sort-separator=" : ">
  <info>
    <id>http://example.org/full</id>
    <title>Full Style</title>
    <title-short>Full</title-short>
    <category citation-format="note"/>
    <author><name>Author One</name><email>ignored@example.org</email></author>
    <contributor><name>Contrib One</name></contributor>
    <rights license="http://creativecommons.org/licenses/by-sa/3.0/">CC BY-SA</rights>
    <updated>2026-01-01T00:00:00Z</updated>
    <link href="http://example.org/parent" rel="independent-parent"/>
    <summary>Ignored summary</summary>
  </info>
  <unknown-top-level><child/></unknown-top-level>
  <locale xml:lang="en-GB" version="1.0">
    <info>
      <translator><name>Trans One</name><uri>ignored</uri></translator>
      <rights license="https://example.org/lic">Rights</rights>
      <updated>2026-01-01T00:00:00Z</updated>
      <unknown-info/>
    </info>
    <style-options limit-day-ordinals-to-day-1="true" punctuation-in-quote="false"/>
    <date form="text" delimiter=" ">
      <date-part name="day" form="ordinal" strip-periods="true" text-case="lowercase" font-style="normal" prefix="(" suffix=")"/>
      <date-part name="month" range-delimiter="–"/>
      <date-part name="year"/>
    </date>
    <terms>
      <term name="et-al" gender="neuter">et al.</term>
      <term name="ordinal-01" gender-form="feminine" match="last-digit">st</term>
      <term name="page" form="short">
        <single>
</single>
        <multiple>pp.</multiple>
      </term>
      <ignored-term-child/>
    </terms>
    <unknown-locale-child/>
  </locale>
  <macro name="m">
    <choose>
      <if match="any" disambiguate="true" is-numeric="volume" is-uncertain-date="issued" locator="sub-verbo" position="near-note" type="book" variable="title">
        <group delimiter=", " display="block" font-variant="small-caps" font-weight="bold" text-decoration="underline" vertical-align="sup" prefix="[" suffix="]">
          <number variable="volume" form="ordinal" display="indent" text-case="uppercase"/>
          <label variable="volume" form="short" plural="always" strip-periods="true" text-case="capitalize-first"/>
        </group>
      </if>
      <else-if variable="edition">
        <date variable="issued" form="numeric" date-parts="year-month" display="left-margin" text-case="sentence"/>
      </else-if>
      <else>
        <text value="fallback" quotes="true" strip-periods="true" text-case="capitalize-all" display="right-inline"/>
      </else>
      <ignored-choose-child/>
    </choose>
    <names variable="author editor" delimiter="; " display="block">
      <label form="short" suffix=" "/>
      <name delimiter=", " form="long">
        <name-part name="family" text-case="uppercase" font-variant="small-caps" prefix="{" suffix="}"/>
      </name>
      <et-al term="and others" font-style="italic"/>
      <substitute>
        <names variable="translator"><label form="short"/></names>
      </substitute>
    </names>
    <ignored-elem/>
  </macro>
  <citation disambiguate-add-givenname="true"
            givenname-disambiguation-rule="all-names"
            disambiguate-add-names="true"
            disambiguate-add-year-suffix="true"
            cite-group-delimiter=", "
            collapse="year-suffix"
            year-suffix-delimiter="-"
            after-collapse-delimiter="; "
            near-note-distance="3">
    <sort>
      <key macro="m" names-min="3" names-use-first="1" names-use-last="true" sort="descending"/>
    </sort>
    <layout locale="fr" delimiter=" | " prefix="(" suffix=")"><text macro="m"/></layout>
    <layout delimiter="; "><text macro="m"/></layout>
    <ignored-citation-child/>
  </citation>
  <bibliography hanging-indent="true"
                second-field-align="margin"
                line-spacing="2"
                entry-spacing="0"
                subsequent-author-substitute="---"
                subsequent-author-substitute-rule="partial-each">
    <sort><key variable="title"/></sort>
    <layout locale="fr"><text macro="m"/></layout>
    <layout><text macro="m"/></layout>
    <ignored-bib-child/>
  </bibliography>
</style>`

	st, err := csl.ParseStyleStrict([]byte(xmlDoc))
	if err != nil {
		t.Fatalf("ParseStyleStrict: %v", err)
	}
	if st.Class != csl.ClassNote || st.InitializeWithHyphen || st.PageRangeFormat != csl.PageRangeChicago16 || st.DemoteNonDroppingParticle != csl.DemoteNever {
		t.Errorf("unexpected style options: %+v", st)
	}
	if st.DependentParent != "http://example.org/parent" || len(st.Info.Links) != 1 || st.Info.Authors[0] != "Author One" {
		t.Errorf("unexpected style info/dependent parent: %+v dep=%q", st.Info, st.DependentParent)
	}
	if st.NameOptions.And != "text" || *st.NameOptions.EtAlMin != 5 || !*st.NameOptions.EtAlUseLast || *st.NameOptions.Initialize {
		t.Errorf("unexpected NameOptions: %+v", st.NameOptions)
	}
	if len(st.Locales) != 1 {
		t.Fatalf("expected 1 inline locale, got %d", len(st.Locales))
	}
	loc := st.Locales[0]
	if loc.StyleOptions.LimitDayOrdinalsToDay1 == nil || !*loc.StyleOptions.LimitDayOrdinalsToDay1 ||
		loc.StyleOptions.PunctuationInQuote == nil || *loc.StyleOptions.PunctuationInQuote {
		t.Errorf("unexpected locale style-options: %+v", loc.StyleOptions)
	}
	if len(loc.Info.Translators) != 1 || loc.Info.Translators[0] != "Trans One" {
		t.Errorf("unexpected locale translators: %v", loc.Info.Translators)
	}
	if term, ok := loc.LookupTerm(csl.TermPage, csl.TermFormShort); !ok || term.Single != "" || term.Multiple != "pp." {
		t.Errorf("unexpected whitespace-only <single> term: %+v, ok=%v", term, ok)
	}

	cit := st.Citation
	if !cit.DisambiguateAddGivenname || cit.GivennameDisambiguationRule != csl.DisambAllNames ||
		!cit.DisambiguateAddNames || *cit.CiteGroupDelimiter != ", " || *cit.YearSuffixDelimiter != "-" ||
		*cit.AfterCollapseDelimiter != "; " || cit.NearNoteDistance != 3 || len(cit.Layouts) != 2 {
		t.Errorf("unexpected Citation: %+v", cit)
	}
	if sk := cit.Sort.Keys[0]; *sk.NamesMin != 3 || *sk.NamesUseFirst != 1 || !*sk.NamesUseLast || sk.Direction != csl.SortDescending {
		t.Errorf("unexpected SortKey: %+v", sk)
	}
	bib := st.Bibliography
	if bib.LineSpacing != 2 || bib.EntrySpacing != 0 || *bib.SubsequentAuthorSubstitute != "---" ||
		bib.SubsequentAuthorSubstituteRule != csl.SubAuthorPartialEach || len(bib.Layouts) != 2 {
		t.Errorf("unexpected Bibliography: %+v", bib)
	}

	m := st.Macros["m"]
	ch := m.Elements[0].(*csl.Choose)
	if ch.If.Match != "any" || !*ch.If.Disambiguate || len(ch.If.Locator) != 1 || ch.If.Locator[0] != csl.LocatorSubVerbo ||
		len(ch.If.IsNumeric) != 1 || ch.If.IsNumeric[0] != csl.VarVolume ||
		len(ch.If.IsUncertainDate) != 1 || ch.If.IsUncertainDate[0] != csl.VarIssued ||
		len(ch.If.Position) != 1 || ch.If.Position[0] != "near-note" ||
		len(ch.If.Type) != 1 || ch.If.Type[0] != csl.KindBook ||
		len(ch.If.Variable) != 1 || ch.If.Variable[0] != csl.VarTitle {
		t.Errorf("unexpected ChooseBranch: %+v", ch.If)
	}
	if len(ch.ElseIf) != 1 || len(ch.Else) != 1 {
		t.Fatalf("expected 1 ElseIf and 1 Else, got %d / %d", len(ch.ElseIf), len(ch.Else))
	}
	grp := ch.If.Elements[0].(*csl.Group)
	if grp.Delimiter != ", " || grp.Display != csl.DisplayBlock || grp.Formatting.FontVariant != "small-caps" ||
		grp.Formatting.FontWeight != "bold" || grp.Formatting.TextDecoration != "underline" ||
		grp.Formatting.VerticalAlign != "sup" || grp.Affixes.Prefix != "[" || grp.Affixes.Suffix != "]" {
		t.Errorf("unexpected Group: %+v", grp)
	}
	numEl := grp.Elements[0].(*csl.Number)
	if numEl.Variable != csl.VarVolume || numEl.Form != "ordinal" || numEl.Display != csl.DisplayIndent || numEl.TextCase != csl.TextCaseUppercase {
		t.Errorf("unexpected Number: %+v", numEl)
	}
	lblEl := grp.Elements[1].(*csl.Label)
	if lblEl.Variable != csl.VarVolume || lblEl.Form != csl.TermFormShort || lblEl.Plural != "always" || !lblEl.StripPeriods || lblEl.TextCase != csl.TextCaseCapitalizeFirst {
		t.Errorf("unexpected Label: %+v", lblEl)
	}
	dateEl := ch.ElseIf[0].Elements[0].(*csl.Date)
	if dateEl.Variable != csl.VarIssued || dateEl.Form != "numeric" || dateEl.DateParts != "year-month" || dateEl.Display != csl.DisplayLeftMargin || dateEl.TextCase != csl.TextCaseSentence {
		t.Errorf("unexpected Date: %+v", dateEl)
	}
	txtEl := ch.Else[0].(*csl.Text)
	if txtEl.Value != "fallback" || !txtEl.Quotes || !txtEl.StripPeriods || txtEl.TextCase != csl.TextCaseCapitalizeAll || txtEl.Display != csl.DisplayRightInline {
		t.Errorf("unexpected Text: %+v", txtEl)
	}
	ns := m.Elements[1].(*csl.Names)
	if !ns.LabelBefore || *ns.Delimiter != "; " || ns.Display != csl.DisplayBlock ||
		len(ns.Name.Parts) != 1 || ns.Name.Parts[0].Name != "family" ||
		ns.Name.Parts[0].TextCase != csl.TextCaseUppercase || ns.Name.Parts[0].Formatting.FontVariant != "small-caps" ||
		ns.Name.Parts[0].Affixes.Prefix != "{" || ns.Name.Parts[0].Affixes.Suffix != "}" ||
		ns.EtAl.Term != csl.TermAndOthers || ns.EtAl.Formatting.FontStyle != "italic" {
		t.Errorf("unexpected Names: %+v", ns)
	}
	subNames := ns.Substitute.Elements[0].(*csl.Names)
	if subNames.LabelBefore {
		t.Errorf("Names without <name> should have LabelBefore == false per CSL 1.0.2")
	}
}

func TestParseStyleAndLocaleErrors(t *testing.T) {
	styleCases := []struct {
		name    string
		xml     string
		wantErr error
		wantSub string
	}{
		{name: "empty", xml: "", wantSub: "parse style"},
		{name: "wrong root", xml: `<locale xml:lang="en-US"/>`, wantSub: "expected <style> root element"},
		{name: "undefined macro in layout", xml: `<style class="in-text"><citation><layout><text macro="missing"/></layout></citation></style>`, wantErr: csl.ErrUndefinedMacro},
		{name: "undefined macro in macro", xml: `<style class="in-text"><macro name="a"><text macro="missing"/></macro><citation><layout><text macro="a"/></layout></citation></style>`, wantErr: csl.ErrUndefinedMacro},
		{name: "undefined macro in citation sort", xml: `<style class="in-text"><citation><sort><key macro="missing"/></sort><layout><text value="x"/></layout></citation></style>`, wantErr: csl.ErrUndefinedMacro},
		{name: "undefined macro in bibliography sort", xml: `<style class="in-text"><bibliography><sort><key macro="missing"/></sort><layout><text value="x"/></layout></bibliography></style>`, wantErr: csl.ErrUndefinedMacro},
		{name: "undefined macro in localized bib layout", xml: `<style class="in-text"><bibliography><layout locale="fr"><text macro="missing"/></layout></bibliography></style>`, wantErr: csl.ErrUndefinedMacro},
		{name: "macro chain exceeds max depth", xml: func() string {
			var sb strings.Builder
			sb.WriteString(`<style class="in-text">`)
			for i := 0; i < 140; i++ {
				fmt.Fprintf(&sb, `<macro name="m%d"><text macro="m%d"/></macro>`, i, i+1)
			}
			sb.WriteString(`<macro name="m140"><text value="ok"/></macro><citation><layout><text macro="m0"/></layout></citation></style>`)
			return sb.String()
		}(), wantErr: csl.ErrMaxDepthExceeded},
		{name: "unclosed citation", xml: `<style class="in-text"><citation><layout>`, wantSub: "EOF"},
	}

	for _, tc := range styleCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := csl.ParseStyle([]byte(tc.xml))
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want errors.Is(_, %v)", err, tc.wantErr)
			}
			if tc.wantSub != "" && !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("err = %v, want substring %q", err, tc.wantSub)
			}
		})
	}

	localeCases := []struct {
		name    string
		xml     string
		wantSub string
	}{
		{name: "empty", xml: "", wantSub: "parse locale"},
		{name: "wrong root", xml: `<style class="in-text"/>`, wantSub: "expected <locale> root element"},
		{name: "unclosed terms", xml: `<locale xml:lang="en-US"><terms><term name="a">x</term>`, wantSub: "EOF"},
	}
	for _, tc := range localeCases {
		t.Run("locale/"+tc.name, func(t *testing.T) {
			_, err := csl.ParseLocale([]byte(tc.xml))
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("ParseLocale err = %v, want substring %q", err, tc.wantSub)
			}
		})
	}
}

func FuzzParseStyleAndLocaleCSL(f *testing.F) {
	f.Add([]byte(`<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0"><macro name="a"><text variable="title"/></macro><citation><layout><text macro="a"/></layout></citation></style>`))
	f.Add([]byte(`<style xmlns="http://purl.org/net/xbiblio/csl" class="note"><citation><layout><text variable="title" display="block"/></layout></citation></style>`))
	f.Add([]byte(`<locale xmlns="http://purl.org/net/xbiblio/csl" xml:lang="en-US"><style-options punctuation-in-quote="true"/><terms><term name="page"><single>p.</single><multiple>pp.</multiple></term></terms></locale>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if loc, err := csl.ParseLocale(data); err == nil {
			_, _ = loc.LookupTerm(csl.TermPage, csl.TermFormLong)
			_, _ = loc.LookupTermGender(csl.Term("month-01"))
		}
		if st, err := csl.ParseStyle(data); err == nil {
			_ = st.Features()
		}
		_, _ = csl.ParseStyleStrict(data)
	})
}
