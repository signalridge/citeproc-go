package citeproc

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/signalridge/citeproc-go/csl"
)

const maxRenderMacroSteps = 4096

// renderMode distinguishes citation, bibliography, and sort-key rendering.
type renderMode int

const (
	modeCitation renderMode = iota
	modeBibliography
	modeSort
)

// disambParams holds per-item disambiguation overrides determined by the driver.
type disambParams struct {
	// extraNames is the number of additional names to show beyond et-al-use-first.
	extraNames int
	// nameForms maps normalized name key -> expansion level:
	//   0 = default (style rules)
	//   1 = expand to initials (if short form)
	//   2 = expand to full given name
	givenNameExpansion map[string]int
	// primaryOnly restricts givenNameExpansion to the first author (index 0).
	primaryOnly bool
	// standaloneGiven is a shared read-only map of document-wide author name
	// expansions (all-names / primary-name rules) avoiding per-item map clones.
	standaloneGiven       map[string]int
	standalonePrimaryOnly bool
	// yearSuffix is the 1-based suffix index (1 -> "a", 2 -> "b", ...; 0 = none).
	yearSuffix int
	// disambiguateLevel counts how many <if disambiguate="true"> branches may fire incrementally.
	disambiguateLevel int
}

// itemPosition holds citation position state for a single cited item instance.
type itemPosition struct {
	isFirst               bool
	isSubsequent          bool
	isIbid                bool
	isIbidWithLocator     bool
	isNearNote            bool
	firstReferenceNoteNum int
}

// renderContext carries all state for rendering a single item in a citation,
// bibliography entry, or sort key.
type renderContext struct {
	sc          *styleContext
	item        *csl.Item
	mode        renderMode
	nameOpts    csl.InheritableNameOptions
	pos         itemPosition
	citeNum     int
	citeLabel   string
	locator     string
	locatorType csl.Locator
	suppressAut bool
	authorOnly  bool
	disamb      disambParams

	// Style-level info: whether style explicitly references variable="year-suffix".
	hasExplicitYearSuffix bool
	yearSuffixEmitted     bool

	// Per-item variable suppression from <substitute> and suppress-author (inline to avoid map allocs).
	suppressedVars     [4]csl.Variable
	suppressedOverflow []csl.Variable
	suppressedCount    int
	subBaseSuppressed  int
	firstNameDone      bool
	inSubstitute       bool
	substituteParent   *csl.Names
	subVarBuf          [8]csl.Variable
	subVarOverflow     []csl.Variable
	subVarLen          int
	subVarTrack        bool

	// Optional node slab for NodeGroup.Children allocation (avoids per-group heap allocs).
	groupSlab *[]Node

	// Sort-key overrides for names.
	sortNamesMin      *int
	sortNamesUseFirst *int
	sortNamesUseLast  *bool

	// Group variable tracking stack (fixed inline array with overflow slice to avoid self-referential heap escape).
	groupStack    [16]groupTracker
	groupOverflow []groupTracker
	groupDepth    int

	// Macro recursion & evaluation budget guards.
	macroDepth    int
	macroSteps    int
	elemDepth     int
	macroStack    [16]string
	macroOverflow []string
	evalErr       error

	// Recorded names rendered in this item (used by disambiguation & subsequent-author-substitute).
	renderedNames []renderedNameGroup

	// Used by disambiguate condition tracking.
	checkedDisambiguate bool
	disambCheckCount    int
}

type groupTracker struct {
	attemptedVar bool
	renderedVar  bool
}

type renderedNameGroup struct {
	names     []csl.Name
	truncated bool
	shown     int
	etAlMin   int
	useFirst  int
}

func initRenderContext(rc *renderContext, sc *styleContext, item *csl.Item, mode renderMode) {
	var opts csl.InheritableNameOptions
	switch mode {
	case modeCitation:
		opts = sc.citNameOpts
	case modeBibliography:
		opts = sc.bibNameOpts
	default:
		opts = sc.style.NameOptions
	}
	rc.sc = sc
	rc.item = item
	rc.mode = mode
	rc.nameOpts = opts
	rc.pos = itemPosition{}
	rc.citeNum = 0
	rc.citeLabel = ""
	rc.locator = ""
	rc.locatorType = ""
	rc.suppressAut = false
	rc.authorOnly = false
	rc.disamb = disambParams{}
	rc.hasExplicitYearSuffix = sc.hasExplicitYearSuffix
	rc.yearSuffixEmitted = false
	rc.suppressedCount = 0
	rc.subBaseSuppressed = 0
	if len(rc.suppressedOverflow) > 0 {
		rc.suppressedOverflow = rc.suppressedOverflow[:0]
	}
	rc.firstNameDone = false
	rc.inSubstitute = false
	rc.substituteParent = nil
	rc.subVarLen = 0
	if len(rc.subVarOverflow) > 0 {
		rc.subVarOverflow = rc.subVarOverflow[:0]
	}
	rc.subVarTrack = false
	rc.sortNamesMin = nil
	rc.sortNamesUseFirst = nil
	rc.sortNamesUseLast = nil
	rc.groupDepth = 0
	if len(rc.groupOverflow) > 0 {
		rc.groupOverflow = rc.groupOverflow[:0]
	}
	rc.macroDepth = 0
	rc.macroSteps = 0
	rc.elemDepth = 0
	if len(rc.macroOverflow) > 0 {
		rc.macroOverflow = rc.macroOverflow[:0]
	}
	rc.evalErr = nil
	rc.renderedNames = nil
	rc.checkedDisambiguate = false
	rc.disambCheckCount = 0
}

func (rc *renderContext) isSuppressed(v csl.Variable) bool {
	return rc.isSuppressedInPrefix(v, rc.suppressedCount)
}

func (rc *renderContext) isSuppressedBeforeSubstitute(v csl.Variable) bool {
	if !rc.inSubstitute {
		return rc.isSuppressed(v)
	}
	return rc.isSuppressedInPrefix(v, rc.subBaseSuppressed)
}

func (rc *renderContext) isSuppressedInPrefix(v csl.Variable, n int) bool {
	if n == 0 {
		return false
	}
	lim := n
	if lim > len(rc.suppressedVars) {
		lim = len(rc.suppressedVars)
	}
	for i := 0; i < lim; i++ {
		if rc.suppressedVars[i] == v {
			return true
		}
	}
	overflowN := n - len(rc.suppressedVars)
	for i := 0; i < overflowN && i < len(rc.suppressedOverflow); i++ {
		if rc.suppressedOverflow[i] == v {
			return true
		}
	}
	return false
}

func (rc *renderContext) suppressVar(v csl.Variable) {
	if rc.isSuppressed(v) {
		return
	}
	if rc.suppressedCount < len(rc.suppressedVars) {
		rc.suppressedVars[rc.suppressedCount] = v
	} else {
		rc.suppressedOverflow = append(rc.suppressedOverflow, v)
	}
	rc.suppressedCount++
}

func (rc *renderContext) restoreSuppressed(count int) {
	rc.suppressedCount = count
	if count <= len(rc.suppressedVars) {
		if len(rc.suppressedOverflow) > 0 {
			rc.suppressedOverflow = rc.suppressedOverflow[:0]
		}
	} else {
		rc.suppressedOverflow = rc.suppressedOverflow[:count-len(rc.suppressedVars)]
	}
}

func (rc *renderContext) recordSubVar(v csl.Variable) {
	if rc.subVarLen < len(rc.subVarBuf) {
		rc.subVarBuf[rc.subVarLen] = v
	} else {
		rc.subVarOverflow = append(rc.subVarOverflow, v)
	}
	rc.subVarLen++
}

func (rc *renderContext) subVarAt(idx int) csl.Variable {
	if idx < len(rc.subVarBuf) {
		return rc.subVarBuf[idx]
	}
	return rc.subVarOverflow[idx-len(rc.subVarBuf)]
}

func (rc *renderContext) allocNodes(n int) []Node {
	if rc.groupSlab != nil {
		slab := *rc.groupSlab
		start := len(slab)
		if cap(slab)-start < n {
			newCap := cap(slab) * 2
			if newCap < n+8 {
				newCap = n + 8
			}
			// Allocate a fresh slab so previously returned sub-slices remain untouched.
			slab = make([]Node, 0, newCap)
			start = 0
		}
		slab = slab[:start+n]
		*rc.groupSlab = slab
		return slab[start : start+n : start+n]
	}
	return make([]Node, n)
}

func (rc *renderContext) pushGroup() {
	if rc.groupDepth < len(rc.groupStack) {
		rc.groupStack[rc.groupDepth] = groupTracker{}
	} else {
		rc.groupOverflow = append(rc.groupOverflow, groupTracker{})
	}
	rc.groupDepth++
}

func (rc *renderContext) popGroup() groupTracker {
	rc.groupDepth--
	if rc.groupDepth < len(rc.groupStack) {
		return rc.groupStack[rc.groupDepth]
	}
	idx := rc.groupDepth - len(rc.groupStack)
	t := rc.groupOverflow[idx]
	rc.groupOverflow = rc.groupOverflow[:idx]
	return t
}

func (rc *renderContext) topGroup() *groupTracker {
	if rc.groupDepth == 0 {
		return nil
	}
	idx := rc.groupDepth - 1
	if idx < len(rc.groupStack) {
		return &rc.groupStack[idx]
	}
	return &rc.groupOverflow[idx-len(rc.groupStack)]
}

func (rc *renderContext) isMacroActive(name string) bool {
	n := rc.macroDepth
	if n > len(rc.macroStack) {
		n = len(rc.macroStack)
	}
	for i := 0; i < n; i++ {
		if rc.macroStack[i] == name {
			return true
		}
	}
	for _, m := range rc.macroOverflow {
		if m == name {
			return true
		}
	}
	return false
}

func (rc *renderContext) pushMacro(name string) {
	if rc.macroDepth < len(rc.macroStack) {
		rc.macroStack[rc.macroDepth] = name
	} else {
		rc.macroOverflow = append(rc.macroOverflow, name)
	}
	rc.macroDepth++
}

func (rc *renderContext) popMacro() {
	rc.macroDepth--
	if rc.macroDepth >= len(rc.macroStack) {
		rc.macroOverflow = rc.macroOverflow[:rc.macroDepth-len(rc.macroStack)]
	}
}

func (rc *renderContext) itemLang() string {
	if lang, ok := rc.item.GetString(csl.VarLanguage); ok && lang != "" {
		return lang
	}
	return rc.sc.lang
}

func (rc *renderContext) isEnglishItem() bool {
	if lang, ok := rc.item.GetString(csl.VarLanguage); ok && lang != "" {
		return baseLanguage(lang) == "en"
	}
	return rc.sc.isEnglish()
}

func (rc *renderContext) markVariableAttempted() {
	// Mark only the innermost enclosing <group>/macro tracker so a self-suppressing
	// inner <group> does not leak attemptedVar past its own boundary and kill sibling terms
	// (e.g. Chicago 18 arXiv "Preprint").
	if g := rc.topGroup(); g != nil {
		g.attemptedVar = true
	}
}

func (rc *renderContext) markVariableUsed(v csl.Variable) {
	if g := rc.topGroup(); g != nil {
		g.attemptedVar = true
		g.renderedVar = true
	}
	if rc.subVarTrack && v != "" {
		rc.recordSubVar(v)
		// Immediately suppress the variable within the active <substitute> branch
		// so later elements in the same branch (e.g. a macro referencing the same
		// variable twice) do not render it a second time. Rolled back if the branch
		// produces empty output.
		if rc.mode != modeSort {
			if v == csl.VarEditorTranslator {
				rc.suppressVar(csl.VarEditor)
				rc.suppressVar(csl.VarTranslator)
			} else {
				rc.suppressVar(v)
			}
		}
	}
}

func (rc *renderContext) shouldInjectImplicitYearSuffix() bool {
	return rc.disamb.yearSuffix > 0 && !rc.hasExplicitYearSuffix && !rc.yearSuffixEmitted
}

func (rc *renderContext) renderImplicitYearSuffixNode() Node {
	rc.yearSuffixEmitted = true
	return Node{
		Kind: NodeText,
		Text: formatYearSuffix(rc.disamb.yearSuffix),
		Meta: MetaYearSuffix,
	}
}

// formatYearSuffix converts 1-based suffix index to CSL alphabetic suffix:
// 1 -> "a", ..., 26 -> "z", 27 -> "aa", 28 -> "ab", ...
func formatYearSuffix(n int) string {
	if n <= 0 {
		return ""
	}
	var buf []byte
	for n > 0 {
		n--
		buf = append(buf, byte('a'+(n%26)))
		n /= 26
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}

func (rc *renderContext) appendLayoutElements(dst []Node, layout *csl.Layout) []Node {
	if layout == nil {
		return dst
	}
	for _, el := range layout.Elements {
		dst = rc.appendElement(dst, el)
	}
	return dst
}

const maxRenderElementDepth = 256

func (rc *renderContext) appendElements(dst []Node, elems []csl.Element, delimiter string) []Node {
	if rc.evalErr != nil {
		return dst
	}
	rc.elemDepth++
	if rc.elemDepth > maxRenderElementDepth {
		rc.elemDepth--
		rc.evalErr = ErrMaxDepthExceeded
		return dst
	}
	start := len(dst)
	hasPrev := false
	for _, el := range elems {
		if rc.evalErr != nil {
			rc.elemDepth--
			return dst[:start]
		}
		delimIdx := len(dst)
		if hasPrev && delimiter != "" {
			dst = append(dst, Node{Kind: NodeText, Text: delimiter, fromAffix: true, Meta: MetaDelimiter})
		}
		elStart := len(dst)
		if ch, ok := el.(*csl.Choose); ok {
			dst = rc.appendChoose(dst, ch, delimiter)
		} else {
			dst = rc.appendElement(dst, el)
		}
		if nodesEmpty(dst[elStart:]) {
			dst = dst[:delimIdx]
			continue
		}
		hasPrev = true
	}
	rc.elemDepth--
	if !hasPrev {
		return dst[:start]
	}
	return dst
}

func (rc *renderContext) appendElement(dst []Node, el csl.Element) []Node {
	if rc.evalErr != nil {
		return dst
	}
	rc.elemDepth++
	if rc.elemDepth > maxRenderElementDepth {
		rc.elemDepth--
		rc.evalErr = ErrMaxDepthExceeded
		return dst
	}
	var out []Node
	switch e := el.(type) {
	case *csl.Text:
		out = rc.appendText(dst, e)
	case *csl.Date:
		out = rc.appendDate(dst, e)
	case *csl.Number:
		out = rc.appendNumber(dst, e)
	case *csl.Names:
		out = rc.appendNames(dst, e, nil)
	case *csl.Label:
		out = rc.appendLabel(dst, e)
	case *csl.Group:
		out = rc.appendGroup(dst, e)
	case *csl.Choose:
		out = rc.appendChoose(dst, e, "")
	default:
		out = dst
	}
	rc.elemDepth--
	return out
}

func (rc *renderContext) appendText(dst []Node, t *csl.Text) []Node {
	start := len(dst)
	meta := MetaNone

	switch {
	case t.Macro != "":
		if rc.evalErr != nil {
			return dst
		}
		if rc.isMacroActive(t.Macro) {
			rc.evalErr = fmt.Errorf("%w: %q", ErrMacroCycle, t.Macro)
			return dst
		}
		rc.macroSteps++
		if rc.macroSteps > maxRenderMacroSteps || rc.macroDepth >= 64 {
			rc.evalErr = fmt.Errorf("%w: macro %q (%d evaluations)", ErrMacroBudgetExceeded, t.Macro, rc.macroSteps)
			return dst
		}
		m := t.ResolvedMacro()
		if m == nil {
			m = rc.sc.style.Macros[t.Macro]
		}
		if m == nil {
			return dst
		}
		rc.pushMacro(t.Macro)
		prevSubParent := rc.substituteParent
		rc.substituteParent = nil
		rc.pushGroup()
		dst = rc.appendElements(dst, m.Elements, "")
		tracker := rc.popGroup()
		rc.substituteParent = prevSubParent
		rc.popMacro()
		if rc.evalErr != nil {
			return dst[:start]
		}
		if tracker.attemptedVar && !tracker.renderedVar {
			// Propagate attemptedVar to enclosing group (e.g. APA date-original-year).
			if g := rc.topGroup(); g != nil {
				g.attemptedVar = true
			}
			return dst[:start]
		}
		if !nodesEmpty(dst[start:]) {
			if g := rc.topGroup(); g != nil {
				// A macro that produced non-empty output (even from a term/value such as
				// Chicago 18 "Preprint") counts as rendered content for its enclosing <group>.
				g.renderedVar = true
				if tracker.attemptedVar {
					g.attemptedVar = true
				}
			}
		}
	case t.Variable != "":
		if t.Variable != csl.VarYearSuffix {
			rc.markVariableAttempted()
		}
		if rc.isSuppressed(t.Variable) {
			return dst
		}
		val, ok := rc.resolveTextVariable(t.Variable, t.Form)
		if !ok || val == "" {
			return dst
		}
		rc.markVariableUsed(t.Variable)
		switch t.Variable {
		case csl.VarYearSuffix:
			meta = MetaYearSuffix
			rc.yearSuffixEmitted = true
		case csl.VarCitationNumber:
			meta = MetaCitationNumber
		case csl.VarCitationLabel:
			meta = MetaCitationLabel
		case csl.VarLocator:
			meta = MetaLocator
		}
		if t.Variable == csl.VarPage {
			val = formatPageRange(rc.sc, val)
		} else if t.Variable == csl.VarLocator {
			if stripped, emb := hasEmbeddedLocatorLabel(val); emb {
				val = stripped
			}
			effLoc := rc.locatorType
			if effLoc == "" {
				effLoc = csl.LocatorPage
			}
			if effLoc == csl.LocatorPage && rc.sc.style.PageRangeFormat != "" {
				val = formatPageRange(rc.sc, val)
			} else {
				val = formatLocatorValue(rc.sc, val)
			}
		} else if t.Variable.IsNumber() && isNumericValue(val) {
			val = formatNumberValue(rc.sc, val, "numeric", t.Variable)
		}
		if t.StripPeriods {
			val = strings.ReplaceAll(val, ".", "")
		}
		// Zero-copy path for rich-text values that will be wrapped in a NodeGroup
		// (avoids appending thousands of nodes onto citeScratch/bibScratch only to
		// immediately copy them into groupSlab in wrapRange).
		if hasRichTextTrigger(val) && !(t.Variable == csl.VarCitationLabel && rc.shouldInjectImplicitYearSuffix()) {
			parsed := parseRichTextRecursive(val, false)
			if len(parsed) > 1 && (!t.Formatting.IsEmpty() || t.Quotes || meta != MetaNone) {
				if nodesEmpty(parsed) {
					return dst
				}
				return rc.wrapOwnedNodes(dst, parsed, t.Formatting, t.Affixes, t.Display, t.TextCase, t.Quotes, meta)
			}
			dst = append(dst, parsed...)
		} else {
			dst = appendRichText(dst, val)
		}
		if t.Variable == csl.VarCitationLabel && rc.shouldInjectImplicitYearSuffix() {
			dst = append(dst, rc.renderImplicitYearSuffixNode())
		}
	case t.Term != "":
		form := t.Form
		if form == "" {
			form = csl.TermFormLong
		}
		val, ok := rc.sc.lookupTerm(t.Term, form, t.Plural)
		if !ok || val == "" {
			return dst
		}
		if t.StripPeriods {
			val = strings.ReplaceAll(val, ".", "")
		}
		val = replaceApostrophe(val)
		meta = MetaTerm
		dst = append(dst, Node{Kind: NodeText, Text: val, Meta: MetaTerm})
	default:
		if t.Value == "" {
			return dst
		}
		val := t.Value
		if t.StripPeriods {
			val = strings.ReplaceAll(val, ".", "")
		}
		dst = appendRichText(dst, val)
	}

	if nodesEmpty(dst[start:]) {
		return dst[:start]
	}
	if t.StripPeriods && t.Macro != "" {
		stripPeriodsInNodes(dst[start:])
	}
	// Per CSL 1.0.2 (Non-English Items): item language suppresses title-case only on item
	// variables, never on localized terms (<text term="...">).
	if t.Term != "" && t.TextCase != "" {
		applyTextCase(dst[start:], t.TextCase, rc.sc.isEnglish(), rc.sc.lang)
		return rc.wrapRange(dst, start, t.Formatting, t.Affixes, t.Display, "", t.Quotes, MetaNone)
	}
	return rc.wrapRange(dst, start, t.Formatting, t.Affixes, t.Display, t.TextCase, t.Quotes, meta)
}

func (rc *renderContext) resolveTextVariable(v csl.Variable, form csl.TermForm) (string, bool) {
	switch v {
	case csl.VarCitationNumber:
		if rc.citeNum > 0 {
			return strconv.Itoa(rc.citeNum), true
		}
		if s, ok := rc.item.GetString(v); ok {
			return s, true
		}
		return "", false
	case csl.VarCitationLabel:
		if s, ok := rc.item.GetString(v); ok {
			return s, true
		}
		if rc.citeLabel != "" {
			return rc.citeLabel, true
		}
		return "", false
	case csl.VarFirstReferenceNoteNumber:
		if rc.pos.firstReferenceNoteNum > 0 {
			return strconv.Itoa(rc.pos.firstReferenceNoteNum), true
		}
		return "", false
	case csl.VarLocator:
		if rc.locator != "" {
			return rc.locator, true
		}
		return "", false
	case csl.VarYearSuffix:
		if rc.disamb.yearSuffix > 0 {
			return formatYearSuffix(rc.disamb.yearSuffix), true
		}
		if s, ok := rc.item.GetString(v); ok {
			return s, true
		}
		return "", false
	}

	if form == csl.TermFormShort {
		switch v {
		case csl.VarTitle:
			if s, ok := rc.item.GetString(csl.VarTitleShort); ok {
				return s, true
			}
		case csl.VarContainerTitle:
			if s, ok := rc.item.GetString(csl.VarContainerTitleShort); ok {
				return s, true
			}
		}
	}
	return rc.item.GetString(v)
}

func (rc *renderContext) appendNumber(dst []Node, n *csl.Number) []Node {
	rc.markVariableAttempted()
	if rc.isSuppressed(n.Variable) {
		return dst
	}
	val, ok := rc.resolveTextVariable(n.Variable, "")
	if !ok || val == "" {
		return dst
	}
	rc.markVariableUsed(n.Variable)

	formatted := formatNumberValue(rc.sc, val, n.Form, n.Variable)
	if formatted == "" {
		return dst
	}
	start := len(dst)
	dst = append(dst, Node{Kind: NodeText, Text: formatted})
	meta := MetaNone
	if n.Variable == csl.VarCitationNumber {
		meta = MetaCitationNumber
	} else if n.Variable == csl.VarLocator {
		meta = MetaLocator
	}
	return rc.wrapRange(dst, start, n.Formatting, n.Affixes, n.Display, n.TextCase, false, meta)
}

func (rc *renderContext) appendLabel(dst []Node, l *csl.Label) []Node {
	rc.markVariableAttempted()
	if rc.isSuppressedBeforeSubstitute(l.Variable) {
		return dst
	}
	val, ok := rc.resolveTextVariable(l.Variable, "")
	if !ok || val == "" {
		return dst
	}
	// Mark the enclosing group as having rendered a variable without suppressing
	// l.Variable itself (a <label> pairs with <number>/<text> for the same variable).
	if g := rc.topGroup(); g != nil {
		g.attemptedVar = true
		g.renderedVar = true
	}

	var termName csl.Term
	if l.Variable == csl.VarLocator {
		// Suppress <label variable="locator"/> if locator value already starts with an embedded label!
		if _, emb := hasEmbeddedLocatorLabel(val); emb {
			return dst
		}
		locType := rc.locatorType
		if locType == "" {
			locType = csl.LocatorPage
		}
		termName = csl.Term(locType)
	} else {
		termName = csl.Term(l.Variable)
	}

	plural := false
	switch l.Plural {
	case "always":
		plural = true
	case "never":
		plural = false
	default: // "contextual"
		plural = isPluralValue(rc.sc, l.Variable, val)
	}

	form := l.Form
	if form == "" {
		form = csl.TermFormLong
	}
	txt, ok := rc.sc.lookupTerm(termName, form, plural)
	if !ok || txt == "" {
		return dst
	}
	if l.StripPeriods {
		txt = strings.ReplaceAll(txt, ".", "")
	}
	txt = replaceApostrophe(txt)
	start := len(dst)
	dst = append(dst, Node{Kind: NodeText, Text: txt})
	// Per CSL 1.0.2: <label> text is in the active locale, so text-case uses rc.sc.isEnglish().
	if l.TextCase != "" {
		applyTextCase(dst[start:], l.TextCase, rc.sc.isEnglish(), rc.sc.lang)
	}
	return rc.wrapRange(dst, start, l.Formatting, l.Affixes, "", "", false, MetaNone)
}

func (rc *renderContext) appendGroup(dst []Node, g *csl.Group) []Node {
	start := len(dst)
	rc.pushGroup()
	dst = rc.appendElements(dst, g.Elements, g.Delimiter)
	tracker := rc.popGroup()

	// CSL 1.0.2 group suppression rule: if any descendant attempted a variable,
	// and NO variable produced output, suppress the entire group and propagate
	// attemptedVar upward so enclosing groups with only bare terms also suppress
	// (e.g. APA 7 "(Original work published)").
	if tracker.attemptedVar && !tracker.renderedVar {
		if pg := rc.topGroup(); pg != nil {
			pg.attemptedVar = true
		}
		return dst[:start]
	}
	if nodesEmpty(dst[start:]) {
		if tracker.attemptedVar {
			if pg := rc.topGroup(); pg != nil {
				pg.attemptedVar = true
			}
		}
		return dst[:start]
	}
	// Propagate rendered content upward: an inner <group> that produced non-empty
	// output counts as rendered content for its enclosing <group> (per CSL 1.0.2).
	if pg := rc.topGroup(); pg != nil {
		if tracker.attemptedVar {
			pg.attemptedVar = true
		}
		pg.renderedVar = true
	}
	return rc.wrapRange(dst, start, g.Formatting, g.Affixes, g.Display, "", false, MetaNone)
}

func (rc *renderContext) appendChoose(dst []Node, ch *csl.Choose, delimiter string) []Node {
	if rc.evalChooseBranch(ch.If) {
		return rc.appendElements(dst, ch.If.Elements, delimiter)
	}
	for _, br := range ch.ElseIf {
		if rc.evalChooseBranch(br) {
			return rc.appendElements(dst, br.Elements, delimiter)
		}
	}
	if len(ch.Else) > 0 {
		return rc.appendElements(dst, ch.Else, delimiter)
	}
	return dst
}

func (rc *renderContext) evalChooseBranch(br csl.ChooseBranch) bool {
	// match mode: "any" (true on first true), "none" (false on first true), "all" (false on first false).
	mode := 0 // 0=all, 1=any, 2=none
	switch br.Match {
	case "any":
		mode = 1
	case "none":
		mode = 2
	}

	hasCond := false
	// Evaluate br.Disambiguate first so rc.checkedDisambiguate / rc.disambCheckCount
	// side-effects match the full evaluation order.
	if br.Disambiguate != nil {
		hasCond = true
		rc.checkedDisambiguate = true
		rc.disambCheckCount++
		active := rc.disamb.disambiguateLevel >= rc.disambCheckCount
		v := active == *br.Disambiguate
		if mode == 1 && v {
			return true
		}
		if mode == 2 && v {
			return false
		}
		if mode == 0 && !v {
			return false
		}
	}
	for _, tp := range br.Type {
		hasCond = true
		v := rc.item.Type == tp
		if mode == 1 && v {
			return true
		}
		if mode == 2 && v {
			return false
		}
		if mode == 0 && !v {
			return false
		}
	}
	for _, vr := range br.Variable {
		hasCond = true
		v := rc.hasVariableForCondition(vr)
		if mode == 1 && v {
			return true
		}
		if mode == 2 && v {
			return false
		}
		if mode == 0 && !v {
			return false
		}
	}
	for _, vr := range br.IsNumeric {
		hasCond = true
		val, ok := rc.resolveTextVariable(vr, "")
		v := ok && isNumericValue(val)
		if mode == 1 && v {
			return true
		}
		if mode == 2 && v {
			return false
		}
		if mode == 0 && !v {
			return false
		}
	}
	for _, vr := range br.IsUncertainDate {
		hasCond = true
		dv, ok := rc.item.GetDate(vr)
		v := ok && dv.Circa
		if mode == 1 && v {
			return true
		}
		if mode == 2 && v {
			return false
		}
		if mode == 0 && !v {
			return false
		}
	}
	if len(br.Locator) > 0 {
		effLoc := rc.locatorType
		if effLoc == "" {
			effLoc = csl.LocatorPage
		}
		hasLoc := rc.locator != ""
		for _, loc := range br.Locator {
			hasCond = true
			v := hasLoc && effLoc == loc
			if mode == 1 && v {
				return true
			}
			if mode == 2 && v {
				return false
			}
			if mode == 0 && !v {
				return false
			}
		}
	}
	for _, pos := range br.Position {
		hasCond = true
		v := rc.matchesPosition(pos)
		if mode == 1 && v {
			return true
		}
		if mode == 2 && v {
			return false
		}
		if mode == 0 && !v {
			return false
		}
	}

	if !hasCond {
		return false
	}
	return mode != 1
}

func (rc *renderContext) hasVariableForCondition(v csl.Variable) bool {
	// Per CSL 1.0.2 (cs:substitute): substituted variables are suppressed from subsequent
	// rendering, NOT erased from <choose><if variable="..."> conditionals.
	switch v {
	case csl.VarLocator:
		return rc.locator != ""
	case csl.VarCitationNumber:
		return rc.citeNum > 0 || rc.item.HasVariable(v)
	case csl.VarCitationLabel:
		return rc.citeLabel != "" || rc.item.HasVariable(v)
	case csl.VarFirstReferenceNoteNumber:
		return rc.pos.firstReferenceNoteNum > 0
	case csl.VarYearSuffix:
		return rc.disamb.yearSuffix > 0 || rc.item.HasVariable(v)
	}
	return rc.item.HasVariable(v)
}

func (rc *renderContext) matchesPosition(pos string) bool {
	if rc.mode != modeCitation {
		return false
	}
	switch pos {
	case "first":
		return rc.pos.isFirst
	case "subsequent":
		// Per CSL 1.0.2: ibid and ibid-with-locator also match "subsequent"!
		return rc.pos.isSubsequent || rc.pos.isIbid || rc.pos.isIbidWithLocator
	case "ibid":
		// Per CSL 1.0.2: ibid-with-locator ALSO matches "ibid"!
		return rc.pos.isIbid || rc.pos.isIbidWithLocator
	case "ibid-with-locator":
		return rc.pos.isIbidWithLocator
	case "near-note":
		return rc.pos.isNearNote
	}
	return false
}

// wrapElement applies text-case, quotes, formatting, affixes, and display around inner nodes.
// Note CSL 1.0.2 order:
//  1. text-case applies to inner content (NOT affixes!)
//  2. quotes wrap formatted inner content (NOT affixes!)
//  3. formatting applies to inner content (NOT affixes! In CSL 1.0.2, affixes are outside formatting,
//     except when formatting is on <layout> or <group> — wait: on <text>, prefix/suffix are OUTSIDE
//     italic/bold/quotes! Let's respect that cleanly!)
//
// wrapRange applies text-case, quotes, formatting, affixes, and display around dst[start:]
// in place when no NodeGroup container is needed, avoiding intermediate slice allocations.
// wrapOwnedNodes wraps a freshly allocated, caller-owned []Node slice (such as
// the output of parseRichTextRecursive) without copying it through dst or groupSlab.
func (rc *renderContext) wrapOwnedNodes(dst []Node, inner []Node, fm csl.Formatting, aff csl.Affixes, disp csl.Display, tc csl.TextCase, quotes bool, meta ElemMeta) []Node {
	if len(inner) == 0 || nodesEmpty(inner) {
		return dst
	}
	if tc != "" {
		applyTextCase(inner, tc, rc.isEnglishItem(), rc.itemLang())
		if meta == MetaTerm {
			meta = MetaNone
		}
	}
	hasPrefix := aff.Prefix != ""
	hasSuffix := aff.Suffix != ""
	needCoreWrap := !fm.IsEmpty() || quotes || (meta != MetaNone && (len(inner) > 1 || (len(inner) == 1 && inner[0].Meta != MetaNone && inner[0].Meta != meta)))
	needOuterWrap := disp != "" || (meta != MetaNone && (hasPrefix || hasSuffix))

	if !needCoreWrap && !needOuterWrap {
		if hasPrefix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix})
		}
		dst = append(dst, inner...)
		if hasSuffix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix})
		}
		return dst
	}
	if !needOuterWrap {
		if hasPrefix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix})
		}
		dst = append(dst, Node{
			Kind:       NodeGroup,
			Children:   inner,
			Formatting: fm,
			Quotes:     quotes,
			Meta:       meta,
		})
		if hasSuffix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix})
		}
		return dst
	}
	coreMeta := meta
	if needOuterWrap && meta != MetaNone {
		coreMeta = MetaNone
	}
	var outerChildren []Node
	if needCoreWrap {
		outerLen := 1
		if hasPrefix {
			outerLen++
		}
		if hasSuffix {
			outerLen++
		}
		outerChildren = rc.allocNodes(outerLen)
		idx := 0
		if hasPrefix {
			outerChildren[idx] = Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix}
			idx++
		}
		outerChildren[idx] = Node{
			Kind:       NodeGroup,
			Children:   inner,
			Formatting: fm,
			Quotes:     quotes,
			Meta:       coreMeta,
		}
		idx++
		if hasSuffix {
			outerChildren[idx] = Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix}
		}
	} else {
		outerLen := len(inner)
		if hasPrefix {
			outerLen++
		}
		if hasSuffix {
			outerLen++
		}
		outerChildren = rc.allocNodes(outerLen)
		idx := 0
		if hasPrefix {
			outerChildren[idx] = Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix}
			idx++
		}
		copy(outerChildren[idx:], inner)
		idx += len(inner)
		if hasSuffix {
			outerChildren[idx] = Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix}
		}
	}
	return append(dst, Node{
		Kind:     NodeGroup,
		Children: outerChildren,
		Display:  disp,
		Meta:     meta,
	})
}

func (rc *renderContext) wrapRange(dst []Node, start int, fm csl.Formatting, aff csl.Affixes, disp csl.Display, tc csl.TextCase, quotes bool, meta ElemMeta) []Node {
	n := len(dst) - start
	if n <= 0 || nodesEmpty(dst[start:]) {
		return dst[:start]
	}
	if tc != "" {
		applyTextCase(dst[start:], tc, rc.isEnglishItem(), rc.itemLang())
		if meta == MetaTerm {
			meta = MetaNone
		}
	}

	hasPrefix := aff.Prefix != ""
	hasSuffix := aff.Suffix != ""
	needCoreWrap := !fm.IsEmpty() || quotes || (meta != MetaNone && (n > 1 || (n == 1 && dst[start].Meta != MetaNone && dst[start].Meta != meta)))
	needOuterWrap := disp != "" || (meta != MetaNone && (hasPrefix || hasSuffix))

	// Fast path (most elements): no NodeGroup wrapper needed at all!
	if !needCoreWrap && !needOuterWrap {
		if meta != MetaNone && n == 1 && dst[start].Meta == MetaNone {
			dst[start].Meta = meta
		}
		if hasPrefix {
			dst = append(dst, Node{})
			copy(dst[start+1:], dst[start:start+n])
			dst[start] = Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix}
		}
		if hasSuffix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix})
		}
		return dst
	}

	// Copy inner slice into slab-allocated (or exact-sized) backing array for the NodeGroup.
	inner := rc.allocNodes(n)
	copy(inner, dst[start:])
	dst = dst[:start]

	if !needOuterWrap {
		// needCoreWrap is true, no outer display/meta wrapper needed.
		if hasPrefix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix})
		}
		dst = append(dst, Node{
			Kind:       NodeGroup,
			Children:   inner,
			Formatting: fm,
			Quotes:     quotes,
			Meta:       meta,
		})
		if hasSuffix {
			dst = append(dst, Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix})
		}
		return dst
	}

	// Outer wrapper needed (display or meta with affixes).
	var outerChildren []Node
	if !hasPrefix && !hasSuffix {
		if needCoreWrap {
			outerChildren = rc.allocNodes(1)
			outerChildren[0] = Node{
				Kind:       NodeGroup,
				Children:   inner,
				Formatting: fm,
				Quotes:     quotes,
				Meta:       meta,
			}
		} else {
			if meta != MetaNone && len(inner) == 1 && inner[0].Meta == MetaNone {
				inner[0].Meta = meta
			}
			outerChildren = inner
		}
	} else {
		extra := 0
		if hasPrefix {
			extra++
		}
		if hasSuffix {
			extra++
		}
		if needCoreWrap {
			outerChildren = rc.allocNodes(1 + extra)
			idx := 0
			if hasPrefix {
				outerChildren[idx] = Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix}
				idx++
			}
			outerChildren[idx] = Node{
				Kind:       NodeGroup,
				Children:   inner,
				Formatting: fm,
				Quotes:     quotes,
				Meta:       meta,
			}
			idx++
			if hasSuffix {
				outerChildren[idx] = Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix}
			}
		} else {
			if meta != MetaNone && len(inner) == 1 && inner[0].Meta == MetaNone {
				inner[0].Meta = meta
			}
			outerChildren = rc.allocNodes(len(inner) + extra)
			idx := 0
			if hasPrefix {
				outerChildren[idx] = Node{Kind: NodeText, Text: aff.Prefix, fromAffix: true, Meta: MetaPrefix}
				idx++
			}
			idx += copy(outerChildren[idx:], inner)
			if hasSuffix {
				outerChildren[idx] = Node{Kind: NodeText, Text: aff.Suffix, fromAffix: true, Meta: MetaSuffix}
			}
		}
	}
	return append(dst, Node{
		Kind:     NodeGroup,
		Children: outerChildren,
		Display:  disp,
		Meta:     meta,
	})
}

func stripPeriodsInNodes(nodes []Node) {
	for i := range nodes {
		if nodes[i].Kind == NodeGroup {
			stripPeriodsInNodes(nodes[i].Children)
		} else {
			nodes[i].Text = strings.ReplaceAll(nodes[i].Text, ".", "")
		}
	}
}
