package citeproc

import (
	"strconv"
	"strings"

	"github.com/signalridge/citeproc-go/csl"
)

// styleContext resolves locale fallback chains, terms, localized dates, and style options.
type styleContext struct {
	style                 *csl.Style
	locales               []*csl.Locale // prioritized fallback chain (highest priority first)
	extLocales            []*csl.Locale // external locales pool for CSL-M per-item locale contexts
	lang                  string
	english               bool
	punctInQuote          bool
	limitDayOrd1          bool
	openQuote             string
	closeQuote            string
	openInnerQ            string
	closeInnerQ           string
	pageRangeDelim        string
	citationRangeDelim    string
	hasExplicitYearSuffix bool
	usesCitationLabel     bool
	usesDisambiguateCond  bool
	usesPositionCond      bool
	usesEtAlSubsequent    bool
	bibUsesCitationNumber bool
	usesCitationNumber    bool
	usesFirstRefNoteNum   bool
	hasLocalizedLayouts   bool
	citNameOpts           csl.InheritableNameOptions
	bibNameOpts           csl.InheritableNameOptions
	collator              StringCollator
	cjkFullShortName      bool
	quotesCfg             *localeQuotes
}

func (sc *styleContext) quotesConfig() *localeQuotes {
	if sc.quotesCfg == nil {
		sc.quotesCfg = &localeQuotes{
			punctInQuote: sc.punctInQuote,
			openQuote:    sc.openQuote,
			closeQuote:   sc.closeQuote,
			openInnerQ:   sc.openInnerQ,
			closeInnerQ:  sc.closeInnerQ,
		}
	}
	return sc.quotesCfg
}

// Primary dialect fallbacks per CSL 1.0.2 specification.
var primaryDialects = map[string]string{
	"af": "af-ZA", "ar": "ar", "bg": "bg-BG", "ca": "ca-AD", "cs": "cs-CZ",
	"cy": "cy-GB", "da": "da-DK", "de": "de-DE", "el": "el-GR", "en": "en-US",
	"es": "es-ES", "et": "et-EE", "eu": "eu", "fa": "fa-IR", "fi": "fi-FI",
	"fr": "fr-FR", "gl": "gl-ES", "he": "he-IL", "hi": "hi-IN", "hr": "hr-HR",
	"hu": "hu-HU", "hy": "hy-AM", "id": "id-ID", "is": "is-IS", "it": "it-IT",
	"ja": "ja-JP", "km": "km-KH", "ko": "ko-KR", "la": "la", "lt": "lt-LT",
	"lv": "lv-LV", "mn": "mn-MN", "ms": "ms-MY", "nb": "nb-NO", "nl": "nl-NL",
	"nn": "nn-NO", "pl": "pl-PL", "pt": "pt-PT", "ro": "ro-RO", "ru": "ru-RU",
	"sk": "sk-SK", "sl": "sl-SI", "sr": "sr-Cyrl-RS", "sv": "sv-SE", "th": "th-TH",
	"tl": "tl-PH", "tr": "tr-TR", "uk": "uk-UA", "vi": "vi-VN", "zh": "zh-CN",
}

// resolveEffectiveLocale determines the normalized BCP 47 locale tag from an
// explicit override, the style's default-locale, or the CSL fallback "en-US".
func resolveEffectiveLocale(style *csl.Style, overrideLang string) string {
	lang := overrideLang
	if lang == "" && style != nil {
		lang = style.DefaultLocale
	}
	if lang == "" {
		lang = "en-US"
	}
	return strings.ReplaceAll(lang, "_", "-")
}

// newStyleContext builds the CSL 1.0.2 locale fallback chain:
//  1. Inline style <locale xml:lang="exact">
//  2. Inline style <locale xml:lang="base">
//  3. Inline style <locale> (no xml:lang)
//  4. External locale matching exact lang (or primary dialect)
//  5. External locale matching base language primary dialect
//  6. External en-US fallback
func newStyleContext(style *csl.Style, extLocales []*csl.Locale, overrideLang string, collator StringCollator) *styleContext {
	lang := resolveEffectiveLocale(style, overrideLang)
	baseLang := baseLanguage(lang)
	primary := primaryDialects[baseLang]
	if primary == "" {
		primary = lang
	}

	var chain []*csl.Locale
	// 1. Style inline locales matching exact lang (last wins in CSL if multiple? Actually reverse order or in order;
	// in CSL a style usually has at most one per lang, if multiple later overrides earlier so prepend or walk reverse).
	for i := len(style.Locales) - 1; i >= 0; i-- {
		if style.Locales[i] != nil && strings.EqualFold(style.Locales[i].Lang, lang) && style.Locales[i].Lang != "" {
			chain = append(chain, style.Locales[i])
		}
	}
	// 2. Style inline locales matching base language (if different from exact lang).
	if !strings.EqualFold(baseLang, lang) {
		for i := len(style.Locales) - 1; i >= 0; i-- {
			if style.Locales[i] != nil && strings.EqualFold(style.Locales[i].Lang, baseLang) {
				chain = append(chain, style.Locales[i])
			}
		}
	}
	// 3. Style inline locales with no xml:lang (applies to all locales).
	for i := len(style.Locales) - 1; i >= 0; i-- {
		if style.Locales[i] != nil && style.Locales[i].Lang == "" {
			chain = append(chain, style.Locales[i])
		}
	}
	// 4. External locale exact match.
	foundBaseDialect := false
	for _, l := range extLocales {
		if l != nil && strings.EqualFold(l.Lang, lang) {
			chain = append(chain, l)
			foundBaseDialect = true
		}
	}
	// 5. External locale matching primary dialect for baseLang.
	if !strings.EqualFold(primary, lang) {
		for _, l := range extLocales {
			if l != nil && strings.EqualFold(l.Lang, primary) {
				chain = append(chain, l)
				foundBaseDialect = true
			}
		}
	}
	// 6. External locale matching baseLang prefix (only when neither exact nor primary dialect was found).
	if !foundBaseDialect {
		for _, l := range extLocales {
			if l != nil && strings.EqualFold(baseLanguage(l.Lang), baseLang) &&
				!strings.EqualFold(l.Lang, lang) && !strings.EqualFold(l.Lang, primary) {
				chain = append(chain, l)
				break
			}
		}
	}
	// 7. External en-US fallback.
	if !strings.EqualFold(lang, "en-US") && !strings.EqualFold(primary, "en-US") {
		for _, l := range extLocales {
			if l != nil && strings.EqualFold(l.Lang, "en-US") {
				chain = append(chain, l)
				break
			}
		}
	}

	feat := style.Features()
	citOpts := style.NameOptions
	if style.Citation != nil {
		citOpts = citOpts.Merge(style.Citation.NameOptions)
	}
	bibOpts := style.NameOptions
	if style.Bibliography != nil {
		bibOpts = bibOpts.Merge(style.Bibliography.NameOptions)
	}

	sc := &styleContext{
		style:                 style,
		locales:               chain,
		extLocales:            extLocales,
		lang:                  lang,
		english:               baseLang == "en",
		hasExplicitYearSuffix: feat.HasExplicitYearSuffix,
		usesCitationLabel:     feat.UsesCitationLabel,
		usesDisambiguateCond:  feat.UsesDisambiguateCond,
		usesPositionCond:      feat.UsesPositionCond,
		usesEtAlSubsequent:    feat.UsesEtAlSubsequent,
		bibUsesCitationNumber: feat.BibUsesCitationNumber,
		usesCitationNumber:    feat.UsesCitationNumber,
		usesFirstRefNoteNum:   feat.UsesFirstRefNoteNum,
		hasLocalizedLayouts:   feat.HasLocalizedLayouts,
		citNameOpts:           citOpts,
		bibNameOpts:           bibOpts,
		collator:              collator,
	}

	// Resolve style options from locale chain.
	for _, l := range chain {
		if l.StyleOptions.PunctuationInQuote != nil {
			sc.punctInQuote = *l.StyleOptions.PunctuationInQuote
			break
		}
	}
	for _, l := range chain {
		if l.StyleOptions.LimitDayOrdinalsToDay1 != nil {
			sc.limitDayOrd1 = *l.StyleOptions.LimitDayOrdinalsToDay1
			break
		}
	}

	sc.openQuote = sc.lookupTermOr(csl.TermOpenQuote, csl.TermFormLong, false, "“")
	sc.closeQuote = sc.lookupTermOr(csl.TermCloseQuote, csl.TermFormLong, false, "”")
	sc.openInnerQ = sc.lookupTermOr(csl.TermOpenInnerQuote, csl.TermFormLong, false, "‘")
	sc.closeInnerQ = sc.lookupTermOr(csl.TermCloseInnerQuote, csl.TermFormLong, false, "’")
	sc.pageRangeDelim = sc.lookupTermOr(csl.TermPageRangeDelimiter, csl.TermFormLong, false, "–")
	sc.citationRangeDelim = sc.lookupTermOr(csl.TermCitationRangeDelimiter, csl.TermFormLong, false, "–")

	return sc
}

func baseLanguage(lang string) string {
	lang = strings.ReplaceAll(lang, "_", "-")
	if idx := strings.IndexByte(lang, '-'); idx > 0 {
		return strings.ToLower(lang[:idx])
	}
	return strings.ToLower(lang)
}

// selectLayoutByLanguage resolves a CSL-M localized <layout locale="..."> matching
// item.Language with precedence:
//  1. exact tag match (e.g. "en-GB" matches locale="en-GB")
//  2. same-language primary dialect ONLY when item.Language has no region (e.g. "en" -> "en-US";
//     "en-GB" does NOT match "en-US", and "zh-TW" does NOT match "zh-CN")
//  3. base language match (e.g. "en-GB" matches locale="en")
//  4. default fallback layout and defaultLang
//
// First match in document order wins at each precedence tier.
// Activated only when a style declares localized <layout locale="..."> elements.
func selectLayoutByLanguage(defaultLayout *csl.Layout, layouts []*csl.Layout, item *csl.Item, defaultLang string) (*csl.Layout, string) {
	if item == nil || len(layouts) == 0 {
		return defaultLayout, defaultLang
	}
	rawLang, _ := item.GetString(csl.VarLanguage)
	entryLang := strings.ReplaceAll(strings.TrimSpace(rawLang), "_", "-")
	if entryLang == "" {
		return defaultLayout, defaultLang
	}
	baseLang := baseLanguage(entryLang)
	hasNoRegion := strings.EqualFold(entryLang, baseLang)
	primary := ""
	if hasNoRegion {
		primary = primaryDialects[baseLang]
	}

	var exactMatch, primaryMatch, baseMatch *csl.Layout
	for _, l := range layouts {
		if l.Locale == "" {
			continue
		}
		for _, tok := range strings.Fields(l.Locale) {
			tok = strings.ReplaceAll(tok, "_", "-")
			if strings.EqualFold(tok, entryLang) {
				if exactMatch == nil {
					exactMatch = l
				}
			} else if primary != "" && strings.EqualFold(tok, primary) {
				if primaryMatch == nil {
					primaryMatch = l
				}
			} else if strings.EqualFold(tok, baseLang) {
				if baseMatch == nil {
					baseMatch = l
				}
			}
		}
	}
	if exactMatch != nil {
		return exactMatch, entryLang
	}
	if primaryMatch != nil {
		return primaryMatch, entryLang
	}
	if baseMatch != nil {
		return baseMatch, entryLang
	}
	return defaultLayout, defaultLang
}

func (sc *styleContext) isEnglish() bool {
	return sc.english
}

func (sc *styleContext) lookupTermOr(name csl.Term, form csl.TermForm, plural bool, fallback string) string {
	if s, ok := sc.lookupTerm(name, form, plural); ok {
		return s
	}
	return fallback
}

// lookupTerm resolves a CSL term using the CSL 1.0.2 form fallback rules:
//   - verb-short -> verb -> long
//   - symbol -> short -> long
//   - short -> long
func (sc *styleContext) lookupTerm(name csl.Term, form csl.TermForm, plural bool) (string, bool) {
	if form == "" {
		form = csl.TermFormLong
	}
	// Handle editor-translator / editortranslator and sub-verbo / sub verbo aliases.
	var alias csl.Term
	switch name {
	case csl.TermEditorTransHyp:
		alias = csl.TermEditorTrans
	case csl.TermEditorTrans:
		alias = csl.TermEditorTransHyp
	case csl.Term("sub verbo"):
		alias = csl.TermSubVerbo
	case csl.TermSubVerbo:
		alias = csl.Term("sub verbo")
	}

	forms := termFormFallback(form)
	for _, f := range forms {
		for _, loc := range sc.locales {
			if t, ok := loc.LookupTerm(name, f); ok {
				if plural {
					return t.Multiple, true
				}
				return t.Single, true
			}
			if alias != "" {
				if t, ok := loc.LookupTerm(alias, f); ok {
					if plural {
						return t.Multiple, true
					}
					return t.Single, true
				}
			}
		}
	}
	return "", false
}

// lookupTermGender returns the grammatical gender defined for a term (e.g. "month-01" or "edition").
func (sc *styleContext) lookupTermGender(name csl.Term) string {
	for _, loc := range sc.locales {
		if g, ok := loc.LookupTermGender(name); ok {
			return g
		}
	}
	return ""
}

// lookupOrdinal resolves the ordinal suffix for integer n with optional grammatical gender
// per the CSL 1.0.2 ordinal matching algorithm.
func (sc *styleContext) lookupOrdinal(n int, gender string, longForm bool) string {
	absN := n
	if absN < 0 {
		absN = -absN
	}
	if longForm && absN >= 1 && absN <= 10 {
		termName := csl.LongOrdinalTerm(absN)
		for _, loc := range sc.locales {
			if gender != "" {
				if s, ok := findGenderedTermInLocale(loc, termName, gender); ok && s != "" {
					return s
				}
			}
			if t, ok := loc.LookupTerm(termName, csl.TermFormLong); ok && t.Single != "" {
				return t.Single
			}
			// If a locale defines only gendered long-ordinal terms (e.g. pt-PT, pt-BR)
			// with no neutral form, prefer feminine then masculine before falling back
			// to a lower-priority locale (matching citeproc-js).
			if s, ok := findGenderedTermInLocale(loc, termName, "feminine"); ok && s != "" {
				return s
			}
			if s, ok := findGenderedTermInLocale(loc, termName, "masculine"); ok && s != "" {
				return s
			}
		}
	}

	// Build candidate ordinal terms in priority order per CSL 1.0.2:
	// 1. Exact whole-number match (ordinal-00..99 with match="whole-number" or default for 10..99)
	// 2. Last-two-digits match (ordinal-NN with match="last-two-digits" or default for 10..99)
	// 3. Last-digit match (ordinal-0N with match="last-digit" or default for 01..09)
	// 4. Generic "ordinal" fallback
	last2 := absN % 100
	last1 := absN % 10

	// Search each locale in priority order; within the first locale that defines any ordinal,
	// apply CSL 1.0.2 matching rules!
	for _, loc := range sc.locales {
		if !localeHasOrdinals(loc) {
			continue
		}
		if s, ok := matchOrdinalInLocale(loc, absN, last2, last1, gender); ok {
			return strconv.Itoa(n) + s
		}
	}
	return strconv.Itoa(n)
}

func localeHasOrdinals(loc *csl.Locale) bool {
	for _, t := range loc.Terms {
		if t.Name == csl.TermOrdinal || strings.HasPrefix(string(t.Name), "ordinal-") {
			return true
		}
	}
	return false
}

func matchOrdinalInLocale(loc *csl.Locale, n, last2, last1 int, gender string) (string, bool) {
	// Collect matching terms with gender preference (exact gender > neuter/unspecified).
	tryMatch := func(target csl.Term, wantGender string, allowMatch func(m string, ordNum int) bool, ordNum int) (string, bool) {
		for i := len(loc.Terms) - 1; i >= 0; i-- {
			t := loc.Terms[i]
			if t.Name != target {
				continue
			}
			if wantGender != "" {
				if t.GenderForm != wantGender {
					continue
				}
			} else if t.GenderForm != "" && t.GenderForm != "neuter" {
				continue
			}
			if allowMatch(t.Match, ordNum) {
				return t.Single, true
			}
		}
		return "", false
	}

	genders := []string{""}
	if gender != "" {
		genders = []string{gender, ""}
	}

	// Priority 1: ordinal-NN matching n (whole-number or last-two-digits).
	if n >= 0 && n <= 99 {
		tExact := csl.OrdinalTerm(n)
		for _, g := range genders {
			if s, ok := tryMatch(tExact, g, func(m string, ordNum int) bool {
				return m == "whole-number" || (m == "" && ordNum >= 10) || m == "last-two-digits" || (m == "" && ordNum <= 9)
			}, n); ok {
				return s, true
			}
		}
	}

	// Priority 2: ordinal-NN matching last-two-digits (when n > 99).
	if n > 99 {
		tLast2 := csl.OrdinalTerm(last2)
		for _, g := range genders {
			if s, ok := tryMatch(tLast2, g, func(m string, ordNum int) bool {
				if m == "whole-number" {
					return false
				}
				return m == "last-two-digits" || (m == "" && ordNum >= 10)
			}, last2); ok {
				return s, true
			}
		}
	}

	// Priority 3: ordinal-0N matching last-digit (for 0..9).
	tLast1 := csl.OrdinalTerm(last1)
	for _, g := range genders {
		if s, ok := tryMatch(tLast1, g, func(m string, ordNum int) bool {
			if m == "whole-number" {
				return n == ordNum
			}
			if m == "last-two-digits" {
				return last2 == ordNum
			}
			return m == "last-digit" || (m == "" && ordNum >= 1 && ordNum <= 9)
		}, last1); ok {
			return s, true
		}
	}

	// Priority 4: generic "ordinal" term.
	for _, g := range genders {
		if s, ok := tryMatch(csl.TermOrdinal, g, func(string, int) bool { return true }, 0); ok {
			return s, true
		}
	}
	// If the locale only defines gendered generic ordinal terms (e.g. pt-PT) and
	// the target variable has no gender, fall back to the locale's last generic ordinal.
	if gender == "" {
		for i := len(loc.Terms) - 1; i >= 0; i-- {
			if loc.Terms[i].Name == csl.TermOrdinal {
				return loc.Terms[i].Single, true
			}
		}
	}

	return "", false
}

func findGenderedTermInLocale(loc *csl.Locale, name csl.Term, gender string) (string, bool) {
	for i := len(loc.Terms) - 1; i >= 0; i-- {
		t := loc.Terms[i]
		if t.Name == name && t.GenderForm == gender {
			return t.Single, true
		}
	}
	return "", false
}

// lookupDate returns the localized <date form="text|numeric"> definition from the locale chain.
func (sc *styleContext) lookupDate(form string) *csl.Date {
	for _, loc := range sc.locales {
		if d, ok := loc.Dates[form]; ok && d != nil {
			return d
		}
	}
	return nil
}

var (
	termFormsVerbShort = []csl.TermForm{csl.TermFormVerbShort, csl.TermFormVerb, csl.TermFormLong}
	termFormsVerb      = []csl.TermForm{csl.TermFormVerb, csl.TermFormLong}
	termFormsSymbol    = []csl.TermForm{csl.TermFormSymbol, csl.TermFormShort, csl.TermFormLong}
	termFormsShort     = []csl.TermForm{csl.TermFormShort, csl.TermFormLong}
	termFormsLong      = []csl.TermForm{csl.TermFormLong}
)

func termFormFallback(f csl.TermForm) []csl.TermForm {
	switch f {
	case csl.TermFormVerbShort:
		return termFormsVerbShort
	case csl.TermFormVerb:
		return termFormsVerb
	case csl.TermFormSymbol:
		return termFormsSymbol
	case csl.TermFormShort:
		return termFormsShort
	default:
		return termFormsLong
	}
}
