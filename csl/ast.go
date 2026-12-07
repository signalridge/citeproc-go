package csl

// StyleClass indicates whether a style formats citations in-text or as notes.
type StyleClass string

const (
	ClassInText StyleClass = "in-text"
	ClassNote   StyleClass = "note"
)

// PageRangeFormat controls how page ranges are abbreviated.
type PageRangeFormat string

const (
	PageRangeExpanded   PageRangeFormat = "expanded"
	PageRangeMinimal    PageRangeFormat = "minimal"
	PageRangeMinimalTwo PageRangeFormat = "minimal-two"
	PageRangeChicago    PageRangeFormat = "chicago"
	PageRangeChicago15  PageRangeFormat = "chicago-15"
	PageRangeChicago16  PageRangeFormat = "chicago-16"
)

// DemoteNonDroppingParticle controls how non-dropping particles are handled.
type DemoteNonDroppingParticle string

const (
	DemoteNever          DemoteNonDroppingParticle = "never"
	DemoteSortOnly       DemoteNonDroppingParticle = "sort-only"
	DemoteDisplayAndSort DemoteNonDroppingParticle = "display-and-sort"
)

// DisambiguationRule controls how given names are expanded to disambiguate.
type DisambiguationRule string

const (
	DisambAllNames                DisambiguationRule = "all-names"
	DisambAllNamesWithInitials    DisambiguationRule = "all-names-with-initials"
	DisambPrimaryName             DisambiguationRule = "primary-name"
	DisambPrimaryNameWithInitials DisambiguationRule = "primary-name-with-initials"
	DisambByCite                  DisambiguationRule = "by-cite"
)

// Collapse controls how items within a citation cluster are collapsed.
type Collapse string

const (
	CollapseCitationNumber   Collapse = "citation-number"
	CollapseYear             Collapse = "year"
	CollapseYearSuffix       Collapse = "year-suffix"
	CollapseYearSuffixRanged Collapse = "year-suffix-ranged"
)

// SecondFieldAlign controls alignment of the first and subsequent fields in bibliography entries.
type SecondFieldAlign string

const (
	SecondFieldAlignFlush  SecondFieldAlign = "flush"
	SecondFieldAlignMargin SecondFieldAlign = "margin"
)

// SubsequentAuthorSubstituteRule controls when subsequent-author-substitute applies.
type SubsequentAuthorSubstituteRule string

const (
	SubAuthorCompleteAll  SubsequentAuthorSubstituteRule = "complete-all"
	SubAuthorCompleteEach SubsequentAuthorSubstituteRule = "complete-each"
	SubAuthorPartialEach  SubsequentAuthorSubstituteRule = "partial-each"
	SubAuthorPartialFirst SubsequentAuthorSubstituteRule = "partial-first"
)

// SortDirection specifies ascending or descending sort order.
type SortDirection string

const (
	SortAscending  SortDirection = "ascending"
	SortDescending SortDirection = "descending"
)

// Formatting holds CSL formatting attributes.
type Formatting struct {
	FontStyle      string // normal, italic, oblique
	FontVariant    string // normal, small-caps
	FontWeight     string // normal, bold, light
	TextDecoration string // none, underline
	VerticalAlign  string // baseline, sup, sub
}

// IsEmpty reports whether no formatting attributes are set.
func (f Formatting) IsEmpty() bool {
	return f.FontStyle == "" && f.FontVariant == "" && f.FontWeight == "" &&
		f.TextDecoration == "" && f.VerticalAlign == ""
}

// Merge overlays non-empty fields from other onto f.
func (f Formatting) Merge(other Formatting) Formatting {
	if other.FontStyle != "" {
		f.FontStyle = other.FontStyle
	}
	if other.FontVariant != "" {
		f.FontVariant = other.FontVariant
	}
	if other.FontWeight != "" {
		f.FontWeight = other.FontWeight
	}
	if other.TextDecoration != "" {
		f.TextDecoration = other.TextDecoration
	}
	if other.VerticalAlign != "" {
		f.VerticalAlign = other.VerticalAlign
	}
	return f
}

// Affixes holds prefix and suffix strings.
type Affixes struct {
	Prefix string
	Suffix string
}

// Display controls block/inline display role of a rendered element.
type Display string

const (
	DisplayBlock       Display = "block"
	DisplayLeftMargin  Display = "left-margin"
	DisplayRightInline Display = "right-inline"
	DisplayIndent      Display = "indent"
)

// ParseDisplay validates and returns a closed CSL 1.0.2 Display enum value.
// Empty string is valid and represents no display role. Unknown values return ("", false).
func ParseDisplay(s string) (Display, bool) {
	switch Display(s) {
	case "", DisplayBlock, DisplayLeftMargin, DisplayRightInline, DisplayIndent:
		return Display(s), true
	default:
		return "", false
	}
}

// TextCase specifies CSL text-case transformation.
type TextCase string

const (
	TextCaseLowercase       TextCase = "lowercase"
	TextCaseUppercase       TextCase = "uppercase"
	TextCaseCapitalizeAll   TextCase = "capitalize-all"
	TextCaseCapitalizeFirst TextCase = "capitalize-first"
	TextCaseSentence        TextCase = "sentence"
	TextCaseTitle           TextCase = "title"
)

// TermForm specifies the form of a CSL term.
type TermForm string

const (
	TermFormLong      TermForm = "long"
	TermFormShort     TermForm = "short"
	TermFormVerb      TermForm = "verb"
	TermFormVerbShort TermForm = "verb-short"
	TermFormSymbol    TermForm = "symbol"
)

// InheritableNameOptions holds name options that can be set on style, citation,
// bibliography, names, or name and cascade down.
type InheritableNameOptions struct {
	And                    string // "text" | "symbol"
	NameDelimiter          *string
	NamesDelimiter         *string
	DelimiterPrecedesEtAl  string // "contextual" | "after-inverted-name" | "always" | "never"
	DelimiterPrecedesLast  string // "contextual" | "after-inverted-name" | "always" | "never"
	EtAlMin                *int
	EtAlUseFirst           *int
	EtAlSubsequentMin      *int
	EtAlSubsequentUseFirst *int
	EtAlUseLast            *bool
	NameForm               string // "long" | "short" | "count"
	Initialize             *bool
	InitializeWith         *string
	NameAsSortOrder        string // "first" | "all"
	SortSeparator          *string
}

// Merge overlays non-nil/non-empty options from child onto parent.
func (o InheritableNameOptions) Merge(child InheritableNameOptions) InheritableNameOptions {
	if child.And != "" {
		o.And = child.And
	}
	if child.NameDelimiter != nil {
		o.NameDelimiter = child.NameDelimiter
	}
	if child.NamesDelimiter != nil {
		o.NamesDelimiter = child.NamesDelimiter
	}
	if child.DelimiterPrecedesEtAl != "" {
		o.DelimiterPrecedesEtAl = child.DelimiterPrecedesEtAl
	}
	if child.DelimiterPrecedesLast != "" {
		o.DelimiterPrecedesLast = child.DelimiterPrecedesLast
	}
	if child.EtAlMin != nil {
		o.EtAlMin = child.EtAlMin
	}
	if child.EtAlUseFirst != nil {
		o.EtAlUseFirst = child.EtAlUseFirst
	}
	if child.EtAlSubsequentMin != nil {
		o.EtAlSubsequentMin = child.EtAlSubsequentMin
	}
	if child.EtAlSubsequentUseFirst != nil {
		o.EtAlSubsequentUseFirst = child.EtAlSubsequentUseFirst
	}
	if child.EtAlUseLast != nil {
		o.EtAlUseLast = child.EtAlUseLast
	}
	if child.NameForm != "" {
		o.NameForm = child.NameForm
	}
	if child.Initialize != nil {
		o.Initialize = child.Initialize
	}
	if child.InitializeWith != nil {
		o.InitializeWith = child.InitializeWith
	}
	if child.NameAsSortOrder != "" {
		o.NameAsSortOrder = child.NameAsSortOrder
	}
	if child.SortSeparator != nil {
		o.SortSeparator = child.SortSeparator
	}
	return o
}

// Style represents a parsed CSL 1.0.2 independent (or dependent) style.
// A parsed Style is immutable after ParseStyle/ParseStyleStrict returns and safe
// for concurrent reuse across multiple goroutines and Processors.
type Style struct {
	Info          StyleInfo
	DefaultLocale string
	Version       string
	Class         StyleClass

	// DependentParent is set if this is a dependent style referencing an independent-parent href.
	DependentParent string

	// Global settings on <style>.
	InitializeWithHyphen      bool
	PageRangeFormat           PageRangeFormat
	DemoteNonDroppingParticle DemoteNonDroppingParticle
	NameOptions               InheritableNameOptions

	Locales      []*Locale
	Macros       map[string]*Macro
	MacroList    []*Macro
	Citation     *Citation
	Bibliography *Bibliography

	featuresComputed bool
	features         StyleFeatures
}

// StyleFeatures holds precomputed immutable analysis flags for a parsed Style.
type StyleFeatures struct {
	HasExplicitYearSuffix bool
	UsesCitationLabel     bool
	UsesDisambiguateCond  bool
	UsesPositionCond      bool
	UsesEtAlSubsequent    bool
	BibUsesCitationNumber bool
	UsesCitationNumber    bool
	UsesFirstRefNoteNum   bool
	HasLocalizedLayouts   bool
}

// Features returns precomputed analysis flags for s. If s was constructed
// programmatically without ParseStyle, features are computed on the fly.
func (s *Style) Features() StyleFeatures {
	if s == nil {
		return StyleFeatures{}
	}
	if s.featuresComputed {
		return s.features
	}
	return analyzeStyleFeatures(s)
}

// computeFeatures populates s.features once at the end of parsing.
func (st *Style) computeFeatures() {
	st.features = analyzeStyleFeatures(st)
	st.featuresComputed = true
	resolveStyleMacros(st)
}

func resolveStyleMacros(st *Style) {
	if st == nil || len(st.Macros) == 0 {
		return
	}
	if st.Citation != nil && st.Citation.Sort != nil {
		for i := range st.Citation.Sort.Keys {
			if m := st.Citation.Sort.Keys[i].Macro; m != "" {
				st.Citation.Sort.Keys[i].macroPtr = st.Macros[m]
			}
		}
	}
	if st.Bibliography != nil && st.Bibliography.Sort != nil {
		for i := range st.Bibliography.Sort.Keys {
			if m := st.Bibliography.Sort.Keys[i].Macro; m != "" {
				st.Bibliography.Sort.Keys[i].macroPtr = st.Macros[m]
			}
		}
	}
	var walk func(elems []Element, depth int)
	walk = func(elems []Element, depth int) {
		if depth > maxStyleNestingDepth {
			return
		}
		for _, el := range elems {
			switch e := el.(type) {
			case *Text:
				if e.Macro != "" {
					e.macroPtr = st.Macros[e.Macro]
				}
			case *Group:
				walk(e.Elements, depth+1)
			case *Choose:
				walk(e.If.Elements, depth+1)
				for _, br := range e.ElseIf {
					walk(br.Elements, depth+1)
				}
				walk(e.Else, depth+1)
			case *Names:
				if e.Substitute != nil {
					walk(e.Substitute.Elements, depth+1)
				}
			}
		}
	}
	for _, m := range st.MacroList {
		walk(m.Elements, 0)
	}
	if st.Citation != nil {
		if len(st.Citation.Layouts) > 0 {
			for _, l := range st.Citation.Layouts {
				walk(l.Elements, 0)
			}
		} else if st.Citation.Layout != nil {
			walk(st.Citation.Layout.Elements, 0)
		}
	}
	if st.Bibliography != nil {
		if len(st.Bibliography.Layouts) > 0 {
			for _, l := range st.Bibliography.Layouts {
				walk(l.Elements, 0)
			}
		} else if st.Bibliography.Layout != nil {
			walk(st.Bibliography.Layout.Elements, 0)
		}
	}
}

func analyzeStyleFeatures(st *Style) StyleFeatures {
	var f StyleFeatures
	if st == nil {
		return f
	}
	checkNameOpts := func(opts InheritableNameOptions) {
		if opts.EtAlSubsequentMin != nil || opts.EtAlSubsequentUseFirst != nil {
			f.UsesEtAlSubsequent = true
		}
	}
	checkNameOpts(st.NameOptions)
	if st.Citation != nil {
		checkNameOpts(st.Citation.NameOptions)
		if st.Citation.Sort != nil {
			for _, k := range st.Citation.Sort.Keys {
				if k.Variable == VarCitationLabel {
					f.UsesCitationLabel = true
				}
			}
		}
	}
	if st.Bibliography != nil {
		checkNameOpts(st.Bibliography.NameOptions)
		if st.Bibliography.Sort != nil {
			for _, k := range st.Bibliography.Sort.Keys {
				if k.Variable == VarCitationLabel {
					f.UsesCitationLabel = true
				}
			}
		}
	}
	var walk func(elems []Element, depth int)
	walk = func(elems []Element, depth int) {
		if depth > maxStyleNestingDepth {
			return
		}
		for _, el := range elems {
			switch e := el.(type) {
			case *Text:
				if e.Variable == VarYearSuffix {
					f.HasExplicitYearSuffix = true
				} else if e.Variable == VarCitationLabel {
					f.UsesCitationLabel = true
				} else if e.Variable == VarFirstReferenceNoteNumber {
					f.UsesFirstRefNoteNum = true
				} else if e.Variable == VarCitationNumber {
					f.UsesCitationNumber = true
				}
			case *Number:
				if e.Variable == VarCitationNumber {
					f.UsesCitationNumber = true
				}
			case *Group:
				walk(e.Elements, depth+1)
			case *Choose:
				checkBranch := func(br ChooseBranch) {
					if br.Disambiguate != nil {
						f.UsesDisambiguateCond = true
					}
					if len(br.Position) > 0 {
						f.UsesPositionCond = true
					}
					for _, v := range br.Variable {
						if v == VarCitationLabel {
							f.UsesCitationLabel = true
						}
					}
					walk(br.Elements, depth+1)
				}
				checkBranch(e.If)
				for _, br := range e.ElseIf {
					checkBranch(br)
				}
				walk(e.Else, depth+1)
			case *Names:
				if e.Name != nil {
					checkNameOpts(e.Name.Options)
				}
				if e.Substitute != nil {
					walk(e.Substitute.Elements, depth+1)
				}
			}
		}
	}
	for _, m := range st.MacroList {
		walk(m.Elements, 0)
	}
	if st.Citation != nil {
		if len(st.Citation.Layouts) > 0 {
			for _, l := range st.Citation.Layouts {
				if l.Locale != "" {
					f.HasLocalizedLayouts = true
				}
				walk(l.Elements, 0)
			}
		} else if st.Citation.Layout != nil {
			if st.Citation.Layout.Locale != "" {
				f.HasLocalizedLayouts = true
			}
			walk(st.Citation.Layout.Elements, 0)
		}
	}
	if st.Bibliography != nil && (st.Bibliography.Layout != nil || len(st.Bibliography.Layouts) > 0) {
		visited := make(map[string]bool)
		var walkBib func(elems []Element, depth int)
		walkBib = func(elems []Element, depth int) {
			if depth > maxStyleNestingDepth {
				return
			}
			for _, el := range elems {
				switch e := el.(type) {
				case *Text:
					if e.Variable == VarCitationNumber {
						f.BibUsesCitationNumber = true
					} else if e.Macro != "" && !visited[e.Macro] {
						visited[e.Macro] = true
						if m := st.Macros[e.Macro]; m != nil {
							walkBib(m.Elements, depth+1)
						}
					}
				case *Number:
					if e.Variable == VarCitationNumber {
						f.BibUsesCitationNumber = true
					}
				case *Group:
					walkBib(e.Elements, depth+1)
				case *Choose:
					walkBib(e.If.Elements, depth+1)
					for _, br := range e.ElseIf {
						walkBib(br.Elements, depth+1)
					}
					walkBib(e.Else, depth+1)
				}
			}
		}
		if len(st.Bibliography.Layouts) > 0 {
			for _, l := range st.Bibliography.Layouts {
				if l.Locale != "" {
					f.HasLocalizedLayouts = true
				}
				walk(l.Elements, 0)
				walkBib(l.Elements, 0)
			}
		} else if st.Bibliography.Layout != nil {
			if st.Bibliography.Layout.Locale != "" {
				f.HasLocalizedLayouts = true
			}
			walk(st.Bibliography.Layout.Elements, 0)
			walkBib(st.Bibliography.Layout.Elements, 0)
		}
	}
	return f
}

// StyleInfo holds metadata from <info>.
type StyleInfo struct {
	ID             string
	Title          string
	ShortTitle     string
	CitationFormat string
	Authors        []string
	Contributors   []string
	Rights         string
	License        string
	Updated        string
	Links          []InfoLink
}

// InfoLink represents a <link> element inside <info>.
type InfoLink struct {
	Href string
	Rel  string
}

// Citation represents the <citation> section of a CSL style.
type Citation struct {
	Sort                        *Sort
	Layout                      *Layout
	Layouts                     []*Layout
	DisambiguateAddGivenname    bool
	GivennameDisambiguationRule DisambiguationRule
	DisambiguateAddNames        bool
	DisambiguateAddYearSuffix   bool
	CiteGroupDelimiter          *string
	Collapse                    Collapse
	YearSuffixDelimiter         *string
	AfterCollapseDelimiter      *string
	NearNoteDistance            int
	NameOptions                 InheritableNameOptions
}

// Bibliography represents the <bibliography> section of a CSL style.
type Bibliography struct {
	Sort                           *Sort
	Layout                         *Layout
	Layouts                        []*Layout
	HangingIndent                  bool
	SecondFieldAlign               SecondFieldAlign
	LineSpacing                    int
	EntrySpacing                   int
	SubsequentAuthorSubstitute     *string
	SubsequentAuthorSubstituteRule SubsequentAuthorSubstituteRule
	NameOptions                    InheritableNameOptions
}

// Sort holds <sort> keys.
type Sort struct {
	Keys []SortKey
}

// SortKey represents a <key> inside <sort>.
type SortKey struct {
	Variable      Variable
	Macro         string
	NamesMin      *int
	NamesUseFirst *int
	NamesUseLast  *bool
	Direction     SortDirection

	macroPtr *Macro
}

// ResolvedMacro returns the pre-resolved *Macro for k.Macro (if parsed via ParseStyle).
func (k SortKey) ResolvedMacro() *Macro { return k.macroPtr }

// Layout represents <layout>.
type Layout struct {
	Locale     string
	Formatting Formatting
	Affixes    Affixes
	Delimiter  string
	Elements   []Element
}

// Macro represents a <macro name="...">.
type Macro struct {
	Name     string
	Elements []Element
}

// Element is a rendering element within a layout, group, macro, choose branch, or substitute.
type Element interface {
	isElement()
}

// Text represents <text>.
type Text struct {
	Variable     Variable
	Macro        string
	Term         Term
	Value        string
	Form         TermForm // "long" | "short" (also used for title-short etc.)
	Plural       bool
	Formatting   Formatting
	Affixes      Affixes
	Display      Display
	Quotes       bool
	StripPeriods bool
	TextCase     TextCase

	macroPtr *Macro
}

// ResolvedMacro returns the pre-resolved *Macro for t.Macro (if parsed via ParseStyle).
func (t *Text) ResolvedMacro() *Macro { return t.macroPtr }

func (*Text) isElement() {}

// Date represents <date> (both in styles and in locales).
type Date struct {
	Variable   Variable
	Form       string // "text" | "numeric"
	DateParts  string // "year-month-day" | "year-month" | "year"
	Parts      []DatePart
	Formatting Formatting
	Affixes    Affixes
	Delimiter  string
	Display    Display
	TextCase   TextCase
}

func (*Date) isElement() {}

// DatePart represents <date-part>.
type DatePart struct {
	Name           string // "year" | "month" | "day"
	Form           string // year: long|short; month: long|short|numeric|numeric-leading-zeros; day: numeric|numeric-leading-zeros|ordinal
	RangeDelimiter *string
	Formatting     Formatting
	Affixes        Affixes
	StripPeriods   bool
	TextCase       TextCase
}

// Number represents <number>.
type Number struct {
	Variable   Variable
	Form       string // "numeric" | "ordinal" | "long-ordinal" | "roman"
	Formatting Formatting
	Affixes    Affixes
	Display    Display
	TextCase   TextCase
}

func (*Number) isElement() {}

// Names represents <names>.
type Names struct {
	Variables   []Variable
	Delimiter   *string
	Formatting  Formatting
	Affixes     Affixes
	Display     Display
	NameOptions InheritableNameOptions
	Name        *NameElem
	EtAl        *EtAl
	Label       *Label
	LabelBefore bool // true if <label> appears before <name> in XML
	Substitute  *Substitute
	HasName     bool
}

func (*Names) isElement() {}

// NameElem represents <name> inside <names>.
type NameElem struct {
	Delimiter  *string
	Form       string
	Parts      []NamePart
	Options    InheritableNameOptions
	Formatting Formatting
	Affixes    Affixes
}

// NamePart represents <name-part> inside <name>.
type NamePart struct {
	Name       string // "family" | "given"
	Formatting Formatting
	Affixes    Affixes
	TextCase   TextCase
}

// EtAl represents <et-al> inside <names>.
type EtAl struct {
	Term       Term // "et-al" | "and others"
	Formatting Formatting
}

// Substitute represents <substitute> inside <names>.
type Substitute struct {
	Elements []Element
}

// Label represents <label> (standalone or inside <names>).
type Label struct {
	Variable     Variable
	Form         TermForm // "long" | "short" | "symbol" | "verb" | "verb-short"
	Plural       string   // "contextual" | "always" | "never"
	StripPeriods bool
	TextCase     TextCase
	Formatting   Formatting
	Affixes      Affixes
}

func (*Label) isElement() {}

// Group represents <group>.
type Group struct {
	Formatting Formatting
	Affixes    Affixes
	Delimiter  string
	Display    Display
	Elements   []Element
}

func (*Group) isElement() {}

// Choose represents <choose>.
type Choose struct {
	If     ChooseBranch
	ElseIf []ChooseBranch
	Else   []Element
}

func (*Choose) isElement() {}

// ChooseBranch represents <if> or <else-if>.
type ChooseBranch struct {
	Disambiguate    *bool
	IsNumeric       []Variable
	IsUncertainDate []Variable
	Locator         []Locator
	Position        []string // "first" | "subsequent" | "ibid" | "ibid-with-locator" | "near-note"
	Type            []Kind
	Variable        []Variable
	Match           string // "all" | "any" | "none" (default "all")
	Elements        []Element
}

type localeTermKey struct {
	name Term
	form TermForm
}

// Locale represents a CSL locale (either standalone <locale> file or inline in <style>).
// A parsed Locale is immutable after ParseLocale returns and safe for concurrent reuse.
type Locale struct {
	Lang         string
	Version      string
	Info         LocaleInfo
	StyleOptions LocaleOptions
	Dates        map[string]*Date // "text", "numeric"
	Terms        []LocalizedTerm

	termIndex   map[localeTermKey]LocalizedTerm
	genderIndex map[Term]string
}

func (l *Locale) buildIndex() {
	if len(l.Terms) == 0 {
		return
	}
	tm := make(map[localeTermKey]LocalizedTerm, len(l.Terms))
	var gm map[Term]string
	for _, t := range l.Terms {
		if t.GenderForm == "" {
			tm[localeTermKey{name: t.Name, form: t.Form}] = t
		}
		if t.Gender != "" {
			if gm == nil {
				gm = make(map[Term]string, 16)
			}
			gm[t.Name] = t.Gender
		}
	}
	l.termIndex = tm
	l.genderIndex = gm
}

// LookupTerm returns the non-gender-form term matching (name, form) in l.
func (l *Locale) LookupTerm(name Term, form TermForm) (LocalizedTerm, bool) {
	if l.termIndex != nil {
		t, ok := l.termIndex[localeTermKey{name: name, form: form}]
		return t, ok
	}
	for i := len(l.Terms) - 1; i >= 0; i-- {
		t := l.Terms[i]
		if t.GenderForm == "" && t.Name == name && t.Form == form {
			return t, true
		}
	}
	return LocalizedTerm{}, false
}

// LookupTermGender returns the grammatical gender defined for name in l.
func (l *Locale) LookupTermGender(name Term) (string, bool) {
	if l.termIndex != nil {
		if l.genderIndex == nil {
			return "", false
		}
		g, ok := l.genderIndex[name]
		return g, ok
	}
	for i := len(l.Terms) - 1; i >= 0; i-- {
		t := l.Terms[i]
		if t.Name == name && t.Gender != "" {
			return t.Gender, true
		}
	}
	return "", false
}

// LocaleInfo holds attribution and licensing metadata from a locale's <info> element.
type LocaleInfo struct {
	Translators []string
	Rights      string
	License     string
	Updated     string
}

// LocaleOptions holds <style-options> attributes in a locale.
type LocaleOptions struct {
	LimitDayOrdinalsToDay1 *bool
	PunctuationInQuote     *bool
}

// LocalizedTerm represents a <term> entry in a locale.
type LocalizedTerm struct {
	Name       Term
	Form       TermForm // default "long"
	Match      string   // "last-digit" | "last-two-digits" | "whole-number"
	Gender     string   // "feminine" | "masculine" | "neuter"
	GenderForm string   // "feminine" | "masculine" | "neuter"
	Single     string
	Multiple   string
	HasSplit   bool // true if <single>/<multiple> elements were present
}
