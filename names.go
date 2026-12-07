package citeproc

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/signalridge/citeproc-go/csl"
)

// parsedName holds a CSL name after embedded particle/suffix extraction.
type parsedName struct {
	literal             string
	family              string
	given               string
	droppingParticle    string
	nonDroppingParticle string
	ndpHadTrailingSpace bool
	suffix              string
	commaSuffix         bool
	staticOrdering      bool
	isCJK               bool
	raw                 csl.Name
}

// nameIdentityKey returns a canonical key for a person used by author-name disambiguation
// and subsequent-author-substitute. Unifies family-only names with literal names and
// normalizes spacing in dotted initials ("J. J." == "J.J.").
func nameIdentityKey(n csl.Name) string {
	return parsedNameIdentityKey(parseNameParts(n))
}

func parsedNameIdentityKey(pn parsedName) string {
	if pn.literal != "" {
		return "L:" + strings.ToLower(pn.literal)
	}
	if pn.given == "" && pn.droppingParticle == "" && pn.nonDroppingParticle == "" && pn.suffix == "" {
		return "L:" + strings.ToLower(pn.family)
	}
	var sb strings.Builder
	sb.Grow(len(pn.nonDroppingParticle) + len(pn.family) + len(pn.given) + len(pn.droppingParticle) + len(pn.suffix) + 4)
	writeLowerASCIIOrUnicode(&sb, pn.nonDroppingParticle)
	sb.WriteByte('|')
	writeLowerASCIIOrUnicode(&sb, pn.family)
	sb.WriteByte('|')
	writeNormalizedGivenKey(&sb, pn.given)
	sb.WriteByte('|')
	writeLowerASCIIOrUnicode(&sb, pn.droppingParticle)
	sb.WriteByte('|')
	writeLowerASCIIOrUnicode(&sb, pn.suffix)
	return sb.String()
}

func writeLowerASCIIOrUnicode(sb *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= 0x80 {
			sb.WriteString(strings.ToLower(s[i:]))
			return
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		sb.WriteByte(b)
	}
}

func writeNormalizedGivenKey(sb *strings.Builder, g string) {
	// Normalize dotted initials spacing: "J. J." and "J.J." -> "j.j."
	for i := 0; i < len(g); i++ {
		b := g[i]
		if b >= 0x80 {
			s := strings.ToLower(g[i:])
			if strings.Contains(s, ". ") {
				s = strings.ReplaceAll(s, ". ", ".")
			}
			sb.WriteString(s)
			return
		}
		if b == '.' && i+1 < len(g) && g[i+1] == ' ' {
			sb.WriteByte('.')
			i++ // skip space after '.'
			continue
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		sb.WriteByte(b)
	}
}

// nameFamilyKey returns the surname-only comparison key for detecting colliding family names.
func nameFamilyKey(n csl.Name) string {
	return parsedNameFamilyKey(parseNameParts(n))
}

func parsedNameFamilyKey(pn parsedName) string {
	if pn.literal != "" {
		return "L:" + strings.ToLower(pn.literal)
	}
	var sb strings.Builder
	sb.Grow(len(pn.nonDroppingParticle) + len(pn.family) + 1)
	writeLowerASCIIOrUnicode(&sb, pn.nonDroppingParticle)
	sb.WriteByte('|')
	writeLowerASCIIOrUnicode(&sb, pn.family)
	return sb.String()
}

func trimSpaceFast(s string) string {
	if s == "" {
		return ""
	}
	first, last := s[0], s[len(s)-1]
	if first > ' ' && first < 0x80 && last > ' ' && last < 0x80 {
		return s
	}
	return strings.TrimSpace(s)
}

func hasParticleTrigger(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b <= ' ' || b == '\'' || b == '-' || b >= 0x80 {
			return true
		}
	}
	return false
}

func hasWhitespace(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b <= ' ' || b >= 0x80 {
			return true
		}
	}
	return false
}

// parseNameParts normalizes a CSL-JSON Name by extracting embedded dropping/non-dropping
// particles and comma-separated suffixes per CSL 1.0.2 rules.
func parseNameParts(n csl.Name) parsedName {
	pn := parsedName{
		literal:             trimSpaceFast(n.Literal),
		family:              trimSpaceFast(n.Family),
		given:               trimSpaceFast(n.Given),
		droppingParticle:    trimSpaceFast(n.DroppingParticle),
		nonDroppingParticle: trimSpaceFast(n.NonDroppingParticle),
		ndpHadTrailingSpace: len(n.NonDroppingParticle) > 0 && n.NonDroppingParticle[len(n.NonDroppingParticle)-1] == ' ',
		suffix:              trimSpaceFast(n.Suffix),
		commaSuffix:         n.CommaSuffix,
		staticOrdering:      n.StaticOrdering,
		raw:                 n,
	}
	if n.IsInstitution || (pn.literal != "" && pn.family == "") {
		if pn.literal == "" {
			pn.literal = pn.family
		}
		return pn
	}

	// Detect CJK names (Han/Hiragana/Katakana/Hangul with no Latin letters).
	pn.isCJK = isCJKName(pn.family, pn.given)
	if pn.isCJK {
		return pn
	}

	// Extract comma-separated suffix embedded in Given:
	//   "John, III"  -> suffix="III", commaSuffix=false ("John Doe III")
	//   "John,! Jr." -> suffix="Jr.", commaSuffix=true  ("John Doe, Jr.")
	if pn.suffix == "" && strings.IndexByte(pn.given, ',') >= 0 {
		idx := strings.IndexByte(pn.given, ',')
		left := strings.TrimSpace(pn.given[:idx])
		right := strings.TrimSpace(pn.given[idx+1:])
		if right != "" {
			if strings.HasPrefix(right, "!") {
				pn.suffix = strings.TrimSpace(right[1:])
				pn.commaSuffix = true
			} else {
				pn.suffix = right
				pn.commaSuffix = false
			}
			pn.given = left
		}
	}

	// Parse leading lowercase particles in Family as non-dropping-particle (unless already set
	// or family is explicitly quoted with `"`).
	if pn.nonDroppingParticle == "" && pn.family != "" {
		if strings.HasPrefix(pn.family, `"`) && strings.HasSuffix(pn.family, `"`) && len(pn.family) > 2 {
			pn.family = pn.family[1 : len(pn.family)-1]
		} else {
			ndp, fam, hadSpace := splitLeadingParticles(pn.family)
			if ndp != "" && fam != "" {
				pn.nonDroppingParticle = ndp
				pn.family = fam
				pn.ndpHadTrailingSpace = hadSpace
			}
		}
	}

	// Parse trailing lowercase particles in Given as dropping-particle (unless already set).
	if pn.droppingParticle == "" && pn.given != "" {
		if strings.HasPrefix(pn.given, `"`) && strings.HasSuffix(pn.given, `"`) && len(pn.given) > 2 {
			pn.given = pn.given[1 : len(pn.given)-1]
		} else {
			giv, dp := splitTrailingParticles(pn.given)
			if dp != "" && giv != "" {
				pn.given = giv
				pn.droppingParticle = dp
			}
		}
	}

	return pn
}

func isCJKName(family, given string) bool {
	if family == "" && given == "" {
		return false
	}
	// Fast ASCII reject: if both strings are pure ASCII, they cannot contain CJK runes.
	allASCII := true
	for i := 0; i < len(family); i++ {
		if family[i] >= 0x80 {
			allASCII = false
			break
		}
	}
	if allASCII {
		for i := 0; i < len(given); i++ {
			if given[i] >= 0x80 {
				allASCII = false
				break
			}
		}
	}
	if allASCII {
		return false
	}
	hasCJK := false
	for _, r := range family {
		if isCJKRune(r) {
			hasCJK = true
		} else if unicode.IsLetter(r) {
			return false
		}
	}
	for _, r := range given {
		if isCJKRune(r) {
			hasCJK = true
		} else if unicode.IsLetter(r) {
			return false
		}
	}
	return hasCJK
}

// isCJKRune reports whether r is a CJK ideograph, kana, or Hangul character
// (including CJK Unified Ideographs Extensions A-H and Compatibility Supplement).
func isCJKRune(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || // CJK Unified Ideographs
		(r >= 0x3400 && r <= 0x4DBF) || // CJK Ext A
		(r >= 0x3040 && r <= 0x309F) || // Hiragana
		(r >= 0x30A0 && r <= 0x30FF) || // Katakana
		(r >= 0xAC00 && r <= 0xD7AF) || // Hangul Syllables
		(r >= 0x1100 && r <= 0x11FF) || // Hangul Jamo
		(r >= 0xF900 && r <= 0xFAFF) || // CJK Compatibility Ideographs
		(r >= 0x20000 && r <= 0x2A6DF) || // CJK Ext B
		(r >= 0x2A700 && r <= 0x2B73F) || // CJK Ext C
		(r >= 0x2B740 && r <= 0x2B81F) || // CJK Ext D
		(r >= 0x2B820 && r <= 0x2CEAF) || // CJK Ext E
		(r >= 0x2CEB0 && r <= 0x2EBEF) || // CJK Ext F
		(r >= 0x30000 && r <= 0x323AF) || // CJK Ext G-H
		(r >= 0x2F800 && r <= 0x2FA1F) // CJK Compatibility Ideographs Supplement
}

// splitLeadingParticles extracts leading lowercase particle words from a family name,
// including apostrophe-attached particles like "d'Aubigné" or "van der Waals".
// hadSpace reports whether the extracted particle was separated from rest by whitespace.
func splitLeadingParticles(family string) (particle, rest string, hadSpace bool) {
	// Fast path: single ASCII word with no spaces, apostrophes, or hyphens cannot have particles.
	if !hasParticleTrigger(family) {
		return "", family, false
	}
	// Check apostrophe particle at start without space, e.g. "d'Aubigné" or "l'Étranger".
	words := strings.Fields(family)
	if len(words) == 1 {
		if p, f, ok := splitApostropheParticle(words[0]); ok {
			return p, f, false
		}
		return "", family, false
	}

	var parts []string
	i := 0
	for i < len(words)-1 {
		w := words[i]
		if strings.HasPrefix(w, `"`) {
			break
		}
		if isLowerParticleWord(w) {
			parts = append(parts, w)
			i++
		} else {
			break
		}
	}
	// Check if the first remaining word has a leading apostrophe particle like "d'Aubigné".
	if i < len(words) {
		if p, f, ok := splitApostropheParticle(words[i]); ok {
			parts = append(parts, p)
			rem := append([]string{f}, words[i+1:]...)
			return strings.Join(parts, " "), strings.Join(rem, " "), false
		}
	}
	if len(parts) == 0 {
		return "", family, false
	}
	return strings.Join(parts, " "), strings.Join(words[i:], " "), true
}

func splitApostropheParticle(w string) (particle, rest string, ok bool) {
	for idx, r := range w {
		if r == '\'' || r == '’' || r == '-' {
			left := w[:idx]
			right := w[idx+utf8.RuneLen(r):]
			if left != "" && right != "" && isLowerParticleWord(left) {
				firstR, _ := utf8.DecodeRuneInString(right)
				if unicode.IsUpper(firstR) {
					return w[:idx+utf8.RuneLen(r)], right, true
				}
			}
			break
		}
	}
	return "", "", false
}

// splitTrailingParticles extracts trailing lowercase particle words from a given name
// (e.g., "Jean de la" -> given="Jean", dropping-particle="de la").
func splitTrailingParticles(given string) (rest, particle string) {
	// Fast path: single ASCII word with no whitespace cannot have trailing particles.
	if !hasWhitespace(given) {
		return given, ""
	}
	words := strings.Fields(given)
	if len(words) <= 1 {
		return given, ""
	}
	i := len(words)
	for i > 1 {
		w := words[i-1]
		if strings.HasSuffix(w, `"`) {
			break
		}
		if isLowerParticleWord(w) {
			i--
		} else {
			break
		}
	}
	if i == len(words) {
		return given, ""
	}
	return strings.Join(words[:i], " "), strings.Join(words[i:], " ")
}

func isLowerParticleWord(w string) bool {
	if w == "" {
		return false
	}
	hasLetter := false
	for _, r := range w {
		if unicode.IsLetter(r) {
			hasLetter = true
			if unicode.IsUpper(r) {
				return false
			}
		}
	}
	return hasLetter
}

// effectiveNameOptions resolves the full inheritance cascade:
// style -> citation/bibliography -> names -> name (+ inherited parent in <substitute>).
func (rc *renderContext) effectiveNameOptions(ns *csl.Names, parent *csl.Names) (csl.InheritableNameOptions, *csl.NameElem, *csl.EtAl, *csl.Label, bool) {
	opts := rc.nameOpts
	var nameElem *csl.NameElem
	var etAl *csl.EtAl
	var label *csl.Label
	labelBefore := false

	if parent != nil {
		opts = opts.Merge(parent.NameOptions)
		if parent.Delimiter != nil {
			opts.NamesDelimiter = parent.Delimiter
		}
		if parent.Name != nil {
			opts = opts.Merge(parent.Name.Options)
			nameElem = parent.Name
		}
		etAl = parent.EtAl
		label = parent.Label
		labelBefore = parent.LabelBefore
	}

	opts = opts.Merge(ns.NameOptions)
	if ns.Delimiter != nil {
		opts.NamesDelimiter = ns.Delimiter
	}
	if ns.Name != nil {
		opts = opts.Merge(ns.Name.Options)
		nameElem = ns.Name
	}
	if ns.EtAl != nil {
		etAl = ns.EtAl
	}
	if ns.Label != nil {
		label = ns.Label
		labelBefore = ns.LabelBefore
	}
	return opts, nameElem, etAl, label, labelBefore
}

// appendNames renders a CSL <names> element (including <substitute> fallback) into dst.
func (rc *renderContext) appendNames(dst []Node, ns *csl.Names, inheritFrom *csl.Names) []Node {
	rc.markVariableAttempted()

	// Inherit <name>/<et-al>/<label>/options from enclosing <names> even when nested
	// inside <choose>, <group>, or <macro> inside <substitute> (fixes Chicago 18 edited books!).
	if inheritFrom == nil && rc.substituteParent != nil && rc.substituteParent != ns {
		inheritFrom = rc.substituteParent
	}

	// Suppress-author: suppress the first <names> element encountered in citation mode.
	if rc.suppressAut && !rc.firstNameDone && inheritFrom == nil && rc.mode == modeCitation {
		rc.firstNameDone = true
		return dst
	}

	opts, nameElem, etAl, label, labelBefore := rc.effectiveNameOptions(ns, inheritFrom)

	// Check form="count": returns total count of names across all variables in <names>.
	isCount := opts.NameForm == "count"

	// Collect present variables (handling editor+translator merge rule).
	type varNames struct {
		variable csl.Variable
		termName csl.Term
		names    []csl.Name
	}
	var groupsBuf [4]varNames
	groups := groupsBuf[:0]

	hasEd, hasTr := false, false
	var edNames, trNames []csl.Name
	for _, v := range ns.Variables {
		if rc.isSuppressed(v) {
			continue
		}
		if v == csl.VarEditor {
			if list, ok := rc.item.GetNames(v); ok {
				hasEd = true
				edNames = list
			}
		} else if v == csl.VarTranslator {
			if list, ok := rc.item.GetNames(v); ok {
				hasTr = true
				trNames = list
			}
		}
	}
	// Per CSL 1.0.2: only merge editor & translator when editortranslator term is non-empty!
	mergedEdTr := false
	if hasEd && hasTr && namesSliceEqual(edNames, trNames) {
		edTrForm := csl.TermFormLong
		if label != nil && label.Form != "" {
			edTrForm = label.Form
		}
		if edTrTerm, hasEdTrTerm := rc.sc.lookupTerm(csl.TermEditorTrans, edTrForm, len(edNames) > 1); hasEdTrTerm && edTrTerm != "" {
			mergedEdTr = true
		}
	}

	mergedDone := false
	for _, v := range ns.Variables {
		if rc.isSuppressed(v) {
			continue
		}
		if mergedEdTr && (v == csl.VarEditor || v == csl.VarTranslator) {
			if !mergedDone {
				mergedDone = true
				groups = append(groups, varNames{
					variable: csl.VarEditorTranslator,
					termName: csl.TermEditorTrans,
					names:    edNames,
				})
			}
			continue
		}
		if list, ok := rc.item.GetNames(v); ok && len(list) > 0 {
			groups = append(groups, varNames{
				variable: v,
				termName: csl.Term(v),
				names:    list,
			})
		}
	}

	// If no primary variable had names, try <substitute>.
	if len(groups) == 0 {
		if ns.Substitute != nil {
			for _, subEl := range ns.Substitute.Elements {
				subStart := len(dst)
				prevInSub := rc.inSubstitute
				prevSubParent := rc.substituteParent
				prevSubTrack := rc.subVarTrack
				prevSubLen := rc.subVarLen
				prevSuppressed := rc.suppressedCount
				prevSubBase := rc.subBaseSuppressed
				rc.inSubstitute = true
				rc.substituteParent = ns
				rc.subVarTrack = true
				if !prevInSub {
					rc.subBaseSuppressed = prevSuppressed
				}
				if subNames, ok := subEl.(*csl.Names); ok {
					// Child <names> inside <substitute> inherits <name>/<et-al>/<label> from parent <names>.
					dst = rc.appendNames(dst, subNames, ns)
				} else {
					dst = rc.appendElement(dst, subEl)
				}
				usedEnd := rc.subVarLen
				rc.inSubstitute = prevInSub
				rc.substituteParent = prevSubParent
				rc.subVarTrack = prevSubTrack
				rc.subBaseSuppressed = prevSubBase
				if !nodesEmpty(dst[subStart:]) {
					// Mark primary variable used so enclosing groups/macros don't suppress <substitute> terms like "Anon."!
					if len(ns.Variables) > 0 {
						rc.markVariableUsed(ns.Variables[0])
					}
					// Suppress ONLY variables dynamically rendered by the winning <substitute> branch!
					if rc.mode != modeSort {
						for ui := prevSubLen; ui < usedEnd; ui++ {
							uv := rc.subVarAt(ui)
							if uv == csl.VarEditorTranslator {
								rc.suppressVar(csl.VarEditor)
								rc.suppressVar(csl.VarTranslator)
							} else {
								rc.suppressVar(uv)
							}
						}
					}
					rc.subVarLen = prevSubLen
					if prevSubLen < len(rc.subVarBuf) && len(rc.subVarOverflow) > 0 {
						rc.subVarOverflow = rc.subVarOverflow[:0]
					} else if prevSubLen >= len(rc.subVarBuf) {
						rc.subVarOverflow = rc.subVarOverflow[:prevSubLen-len(rc.subVarBuf)]
					}
					if !rc.firstNameDone && inheritFrom == nil {
						rc.firstNameDone = true
					}
					subMeta := MetaNames
					if ns.Label != nil && containsMeta(dst[subStart:], MetaNames) {
						subMeta = MetaNone
					}
					return rc.wrapRange(dst, subStart, ns.Formatting, ns.Affixes, ns.Display, "", false, subMeta)
				}
				rc.restoreSuppressed(prevSuppressed)
				rc.subVarLen = prevSubLen
				if prevSubLen < len(rc.subVarBuf) && len(rc.subVarOverflow) > 0 {
					rc.subVarOverflow = rc.subVarOverflow[:0]
				} else if prevSubLen >= len(rc.subVarBuf) {
					rc.subVarOverflow = rc.subVarOverflow[:prevSubLen-len(rc.subVarBuf)]
				}
				dst = dst[:subStart]
				// Per CSL 1.0.2: if a <substitute> child is <text term="..."/> whose term is
				// explicitly defined as empty in the locale, substitution still stops here.
				if subText, ok := subEl.(*csl.Text); ok && subText.Term != "" {
					form := subText.Form
					if form == "" {
						form = csl.TermFormLong
					}
					if val, found := rc.sc.lookupTerm(subText.Term, form, subText.Plural); found && val == "" {
						return dst
					}
				}
			}
		}
		return dst
	}

	if !rc.firstNameDone && inheritFrom == nil {
		rc.firstNameDone = true
	}

	for _, g := range groups {
		rc.markVariableUsed(g.variable)
		// Inside <substitute>, immediately suppress rendered name variables so subsequent
		// elements inside the same substitute macro don't re-render the same variable!
		if rc.inSubstitute && rc.mode != modeSort {
			if g.variable == csl.VarEditorTranslator {
				rc.suppressVar(csl.VarEditor)
				rc.suppressVar(csl.VarTranslator)
			} else {
				rc.suppressVar(g.variable)
			}
		}
	}

	if isCount {
		total := 0
		for _, g := range groups {
			etMin, useFirst, hasUF, _ := rc.resolveEtAlLimits(opts)
			count := len(g.names)
			if etMin > 0 && hasUF && count >= etMin && useFirst < count {
				count = useFirst
			}
			total += count
		}
		if total == 0 {
			return dst
		}
		return append(dst, Node{Kind: NodeText, Text: strconv.Itoa(total), Meta: MetaNames})
	}

	namesDelim := ""
	if opts.NamesDelimiter != nil {
		namesDelim = *opts.NamesDelimiter
	}

	start := len(dst)
	for gi, g := range groups {
		if gi > 0 && namesDelim != "" {
			dst = append(dst, Node{Kind: NodeText, Text: namesDelim, fromAffix: true, Meta: MetaDelimiter})
		}
		// Per CSL 1.0.2: suppress <label> inside <names> during sort evaluation!
		if label != nil && rc.mode != modeSort {
			if labelBefore {
				dst = rc.appendNameLabel(dst, label, g.termName, len(g.names) > 1)
				dst = rc.appendSingleNameList(dst, g.names, opts, nameElem, etAl)
			} else {
				dst = rc.appendSingleNameList(dst, g.names, opts, nameElem, etAl)
				dst = rc.appendNameLabel(dst, label, g.termName, len(g.names) > 1)
			}
		} else {
			dst = rc.appendSingleNameList(dst, g.names, opts, nameElem, etAl)
		}
	}

	if nodesEmpty(dst[start:]) {
		return dst[:start]
	}
	// Do not re-tag the entire <names> wrapper with MetaNames when a <label> is present,
	// so subsequent-author-substitute replaces only the names and preserves role labels like "--- ed.".
	outerMeta := MetaNames
	if label != nil {
		outerMeta = MetaNone
	}
	return rc.wrapRange(dst, start, ns.Formatting, ns.Affixes, ns.Display, "", false, outerMeta)
}

func containsMeta(nodes []Node, meta ElemMeta) bool {
	for i := range nodes {
		if nodes[i].Meta == meta {
			return true
		}
		if nodes[i].Kind == NodeGroup && containsMeta(nodes[i].Children, meta) {
			return true
		}
	}
	return false
}

func (rc *renderContext) resolveEtAlLimits(opts csl.InheritableNameOptions) (etAlMin, useFirst int, hasUseFirst bool, useLast bool) {
	if rc.mode == modeSort {
		if rc.sortNamesMin != nil {
			etAlMin = *rc.sortNamesMin
		} else if opts.EtAlMin != nil {
			etAlMin = *opts.EtAlMin
		}
		if rc.sortNamesUseFirst != nil {
			useFirst = *rc.sortNamesUseFirst
			hasUseFirst = true
		} else if opts.EtAlUseFirst != nil {
			useFirst = *opts.EtAlUseFirst
			hasUseFirst = true
		}
		if rc.sortNamesUseLast != nil {
			useLast = *rc.sortNamesUseLast
		} else if opts.EtAlUseLast != nil {
			useLast = *opts.EtAlUseLast
		}
		return
	}

	if rc.mode == modeCitation && (rc.pos.isSubsequent || rc.pos.isIbid || rc.pos.isIbidWithLocator) {
		if opts.EtAlSubsequentMin != nil {
			etAlMin = *opts.EtAlSubsequentMin
		} else if opts.EtAlMin != nil {
			etAlMin = *opts.EtAlMin
		}
		if opts.EtAlSubsequentUseFirst != nil {
			useFirst = *opts.EtAlSubsequentUseFirst
			hasUseFirst = true
		} else if opts.EtAlUseFirst != nil {
			useFirst = *opts.EtAlUseFirst
			hasUseFirst = true
		}
	} else {
		if opts.EtAlMin != nil {
			etAlMin = *opts.EtAlMin
		}
		if opts.EtAlUseFirst != nil {
			useFirst = *opts.EtAlUseFirst
			hasUseFirst = true
		}
	}
	if opts.EtAlUseLast != nil {
		useLast = *opts.EtAlUseLast
	}
	return
}

func andWithTrailingSpace(andStr string) string {
	switch andStr {
	case "&":
		return "& "
	case "and":
		return "and "
	default:
		return andStr + " "
	}
}

func (rc *renderContext) appendSingleNameList(dst []Node, names []csl.Name, opts csl.InheritableNameOptions, nameElem *csl.NameElem, etAl *csl.EtAl) []Node {
	etAlMin, useFirst, hasUseFirst, useLast := rc.resolveEtAlLimits(opts)

	// Determine truncation with disambiguate-add-names support.
	// Per CSL 1.0.2: et-al truncation only activates when BOTH et-al-min AND et-al-use-first are set!
	truncated := false
	shown := len(names)
	if etAlMin > 0 && hasUseFirst && len(names) >= etAlMin && useFirst < len(names) {
		effUseFirst := useFirst + rc.disamb.extraNames
		if effUseFirst >= len(names) {
			shown = len(names)
			truncated = false
		} else if useLast && effUseFirst+1 >= len(names) {
			shown = len(names)
			truncated = false
		} else {
			shown = effUseFirst
			truncated = true
		}
	}

	// Record rendered names for disambiguation & subsequent-author-substitute (not needed in sort mode).
	if rc.mode != modeSort {
		rc.renderedNames = append(rc.renderedNames, renderedNameGroup{
			names:     names,
			truncated: truncated,
			shown:     shown,
			etAlMin:   etAlMin,
			useFirst:  useFirst,
		})
	}

	nameDelim := ", "
	if opts.NameDelimiter != nil {
		nameDelim = *opts.NameDelimiter
	}

	andStr := ""
	if rc.mode != modeSort {
		if opts.And == "text" {
			andStr = rc.sc.lookupTermOr(csl.TermAnd, csl.TermFormLong, false, "and")
		} else if opts.And == "symbol" {
			andStr = rc.sc.lookupTermOr(csl.TermAnd, csl.TermFormSymbol, false, "&")
		}
	}

	var nameFmt csl.Formatting
	var nameAffixes csl.Affixes
	var parts []csl.NamePart
	if nameElem != nil {
		nameFmt = nameElem.Formatting
		nameAffixes = nameElem.Affixes
		parts = nameElem.Parts
	}

	start := len(dst)
	lastWasInverted := false

	for i := 0; i < shown; i++ {
		if i > 0 {
			isLast := !truncated && i == shown-1
			if isLast && andStr != "" {
				// Clitic/punctuation-space "and" terms (e.g. Hebrew "ו\u2008") attach directly without extra ASCII spaces.
				affixAnd := strings.HasSuffix(andStr, "\u2008")
				// Delimiter before "and".
				useDelim := shouldIncludeDelim(opts.DelimiterPrecedesLast, shown >= 3, lastWasInverted)
				if useDelim {
					dst = append(dst, Node{Kind: NodeText, Text: nameDelim, fromAffix: true, Meta: MetaDelimiter})
				} else if !affixAnd {
					dst = append(dst, Node{Kind: NodeText, Text: " ", fromAffix: true, Meta: MetaDelimiter})
				}
				if affixAnd {
					dst = append(dst, Node{Kind: NodeText, Text: andStr, fromAffix: true})
				} else {
					dst = append(dst, Node{Kind: NodeText, Text: andWithTrailingSpace(andStr), fromAffix: true})
				}
			} else {
				dst = append(dst, Node{Kind: NodeText, Text: nameDelim, fromAffix: true, Meta: MetaDelimiter})
			}
		}

		invert := opts.NameAsSortOrder == "all" || (opts.NameAsSortOrder == "first" && i == 0)
		if rc.mode == modeSort {
			invert = true
		}
		var wasInv bool
		dst, wasInv = rc.appendOnePerson(dst, names[i], opts, parts, invert, i)
		lastWasInverted = wasInv
	}

	if truncated {
		if useLast && shown > 0 && len(names) >= shown+2 {
			// Emit ", … LastAuthor" (or just LastAuthor during sort, without ellipsis).
			if rc.mode != modeSort {
				if nameDelim != "" {
					dst = append(dst, Node{Kind: NodeText, Text: nameDelim, fromAffix: true, Meta: MetaDelimiter})
				} else {
					dst = append(dst, Node{Kind: NodeText, Text: " ", fromAffix: true, Meta: MetaDelimiter})
				}
				dst = append(dst, Node{Kind: NodeText, Text: "… ", fromAffix: true, Meta: MetaEtAl})
			} else {
				dst = append(dst, Node{Kind: NodeText, Text: " ", fromAffix: true, Meta: MetaDelimiter})
			}
			invertLast := opts.NameAsSortOrder == "all" || rc.mode == modeSort
			dst, _ = rc.appendOnePerson(dst, names[len(names)-1], opts, parts, invertLast, len(names)-1)
		} else if shown > 0 && rc.mode != modeSort {
			etTerm := csl.TermEtAl
			var etFmt csl.Formatting
			if etAl != nil {
				if etAl.Term != "" {
					etTerm = etAl.Term
				}
				etFmt = etAl.Formatting
			}
			etText := rc.sc.lookupTermOr(etTerm, csl.TermFormLong, false, "et al.")
			if etText != "" {
				useDelim := shouldIncludeDelim(opts.DelimiterPrecedesEtAl, shown >= 2, lastWasInverted)
				if useDelim {
					dst = append(dst, Node{Kind: NodeText, Text: nameDelim, fromAffix: true, Meta: MetaDelimiter})
				} else if strings.HasSuffix(nameDelim, " ") || !startsWithCJKRune(etText) {
					dst = append(dst, Node{Kind: NodeText, Text: " ", fromAffix: true, Meta: MetaDelimiter})
				}
				etNode := Node{Kind: NodeText, Text: etText, Meta: MetaEtAl}
				if !etFmt.IsEmpty() {
					etNode = Node{Kind: NodeGroup, Children: []Node{etNode}, Formatting: etFmt, Meta: MetaEtAl}
				}
				dst = append(dst, etNode)
			}
		}
	}

	if nodesEmpty(dst[start:]) {
		return dst[:start]
	}
	return rc.wrapRange(dst, start, nameFmt, nameAffixes, "", "", false, MetaNames)
}

func shouldIncludeDelim(behavior string, contextual bool, afterInverted bool) bool {
	switch behavior {
	case "always":
		return true
	case "never":
		return false
	case "after-inverted-name":
		return afterInverted
	default: // "contextual"
		return contextual
	}
}

func replaceApostrophe(s string) string {
	if s == "" || strings.IndexByte(s, '\'') < 0 {
		return s
	}
	return strings.ReplaceAll(s, "'", "’")
}

func (rc *renderContext) appendOnePerson(dst []Node, n csl.Name, opts csl.InheritableNameOptions, parts []csl.NamePart, invert bool, authorIdx int) ([]Node, bool) {
	pn := parseNameParts(n)
	rawPN := pn
	if rc.mode != modeSort {
		pn.family = replaceApostrophe(pn.family)
		pn.given = replaceApostrophe(pn.given)
		pn.droppingParticle = replaceApostrophe(pn.droppingParticle)
		pn.nonDroppingParticle = replaceApostrophe(pn.nonDroppingParticle)
		pn.suffix = replaceApostrophe(pn.suffix)
		pn.literal = replaceApostrophe(pn.literal)
	}

	var famPart, givPart *csl.NamePart
	for i := range parts {
		switch parts[i].Name {
		case "family":
			famPart = &parts[i]
		case "given":
			givPart = &parts[i]
		}
	}

	if pn.literal != "" {
		// Institutional/literal names inherit <name-part name="family"> formatting & text-case.
		return rc.appendNamePart(dst, pn.literal, famPart), false
	}

	// Check disambiguation givenname expansion for this specific person!
	form := opts.NameForm
	if form == "" {
		form = "long"
	}
	initWith := opts.InitializeWith
	initialize := true
	if opts.Initialize != nil {
		initialize = *opts.Initialize
	}

	if rc.mode != modeSort && (len(rc.disamb.givenNameExpansion) > 0 || len(rc.disamb.standaloneGiven) > 0) {
		var exp int
		var key string
		if len(rc.disamb.givenNameExpansion) > 0 && (!rc.disamb.primaryOnly || authorIdx == 0) {
			key = parsedNameIdentityKey(rawPN)
			exp = rc.disamb.givenNameExpansion[key]
		}
		if len(rc.disamb.standaloneGiven) > 0 && (!rc.disamb.standalonePrimaryOnly || authorIdx == 0) {
			if key == "" {
				key = parsedNameIdentityKey(rawPN)
			}
			if sExp := rc.disamb.standaloneGiven[key]; sExp > exp {
				exp = sExp
			}
		}
		if exp > 0 {
			form = "long"
			if exp >= 2 {
				// Expand to full given name (disable initialization).
				initWith = nil
				initialize = false
			}
		}
	}

	// CJK names: family + given with no space, never inverted, never initialized.
	// By default form="short" renders only the family name (matching citeproc-js);
	// pass WithCJKFullShortName(true) to preserve full CJK names in short form.
	if pn.isCJK {
		dst = rc.appendNamePart(dst, pn.family, famPart)
		if pn.given != "" && (form != "short" || rc.sc.cjkFullShortName) {
			dst = rc.appendNamePart(dst, pn.given, givPart)
		}
		return dst, false
	}

	// Static ordering (e.g. "Mao Zedong"): family + " " + given, never inverted.
	if pn.staticOrdering {
		dst = rc.appendNamePart(dst, pn.family, famPart)
		if form == "short" || pn.given == "" {
			return dst, false
		}
		dst = append(dst, Node{Kind: NodeText, Text: " "})
		dst = rc.appendNamePart(dst, pn.given, givPart)
		return dst, false
	}

	// Short form: only non-dropping-particle + family.
	if form == "short" {
		famText := joinParticleAndFamily(pn.nonDroppingParticle, pn.family)
		return rc.appendNamePart(dst, famText, famPart), false
	}

	// Format given name (applying initialize-with ONLY when family is also present;
	// mononyms with given-only like "Banksy" stay uninitialized).
	givenText := pn.given
	if givenText != "" && pn.family != "" && initWith != nil {
		givenText = formatInitials(givenText, *initWith, initialize, rc.sc.style.InitializeWithHyphen)
	}
	if pn.suffix != "" && initWith != nil && !strings.Contains(*initWith, ".") {
		pn.suffix = strings.ReplaceAll(pn.suffix, ".", "")
	}

	// If no given name, just emit particle + family (+ suffix).
	if givenText == "" {
		famText := joinParticleAndFamily(pn.nonDroppingParticle, pn.family)
		dst = rc.appendNamePart(dst, famText, famPart)
		if pn.suffix != "" {
			if pn.commaSuffix {
				dst = append(dst, Node{Kind: NodeText, Text: ", " + pn.suffix})
			} else {
				dst = append(dst, Node{Kind: NodeText, Text: " " + pn.suffix})
			}
		}
		return dst, false
	}

	sortSep := ", "
	if opts.SortSeparator != nil {
		sortSep = *opts.SortSeparator
	}

	demote := rc.sc.style.DemoteNonDroppingParticle
	if demote == "" {
		demote = csl.DemoteDisplayAndSort
	}

	start := len(dst)
	if invert {
		// Inverted order: Family, Given
		demoteNDP := demote == csl.DemoteDisplayAndSort || (rc.mode == modeSort && demote == csl.DemoteSortOnly)
		if demoteNDP {
			dst = rc.appendNamePart(dst, pn.family, famPart)
		} else {
			dst = rc.appendFamilyWithParticle(dst, pn.nonDroppingParticle, pn.family, pn.ndpHadTrailingSpace, famPart)
		}
		hasFam := len(dst) > start

		// Build Given section: [given] [dp] [demoted ndp].
		// Per CSL 1.0.2 (Name-part Formatting): <name-part name="family"> formatting applies to
		// non-dropping-particle even when demoted behind given; <name-part name="given"> affixes
		// wrap the entire given section including demoted particles.
		demotedNDP := ""
		if demoteNDP {
			demotedNDP = pn.nonDroppingParticle
		}
		if givenText != "" || pn.droppingParticle != "" || demotedNDP != "" {
			if hasFam {
				dst = append(dst, Node{Kind: NodeText, Text: sortSep, fromAffix: true})
			}
			dst = rc.appendGivenSection(dst, givenText, pn.droppingParticle, demotedNDP, givPart, famPart)
		}
		if pn.suffix != "" {
			if len(dst) > start {
				dst = append(dst, Node{Kind: NodeText, Text: sortSep + pn.suffix})
			} else {
				dst = append(dst, Node{Kind: NodeText, Text: pn.suffix})
			}
		}
		return dst, hasFam
	}

	// Display (non-inverted) order: Given [dp] [ndp] Family [suffix]
	hasFamAffix := famPart != nil && (famPart.Affixes.Prefix != "" || famPart.Affixes.Suffix != "")
	hasGivAffix := givPart != nil && (givPart.Affixes.Prefix != "" || givPart.Affixes.Suffix != "")
	if hasFamAffix || hasGivAffix {
		dst = rc.appendNamePart(dst, givenText, givPart)
		famFull := joinParticleAndFamily(pn.droppingParticle, joinParticleAndFamily(pn.nonDroppingParticle, pn.family))
		if pn.suffix != "" {
			if pn.commaSuffix {
				famFull += ", " + pn.suffix
			} else {
				famFull += " " + pn.suffix
			}
		}
		if famFull != "" {
			givEndsNoSpace := endsWithNoSpaceNeeded(givenText) || (givPart != nil && endsWithNoSpaceNeeded(givPart.Affixes.Suffix))
			if len(dst) > start && !givEndsNoSpace {
				dst = append(dst, Node{Kind: NodeText, Text: " "})
			}
			dst = rc.appendNamePart(dst, famFull, famPart)
		}
		return dst, false
	}

	dst = rc.appendGivenSection(dst, givenText, pn.droppingParticle, "", givPart, nil)
	if pn.nonDroppingParticle != "" || pn.family != "" {
		givTail := pn.droppingParticle
		if givTail == "" {
			givTail = givenText
		}
		if len(dst) > start && !endsWithNoSpaceNeeded(givTail) {
			dst = append(dst, Node{Kind: NodeText, Text: " "})
		}
		dst = rc.appendFamilyWithParticle(dst, pn.nonDroppingParticle, pn.family, pn.ndpHadTrailingSpace, famPart)
	}
	if pn.suffix != "" {
		if pn.commaSuffix {
			dst = append(dst, Node{Kind: NodeText, Text: ", " + pn.suffix})
		} else {
			dst = append(dst, Node{Kind: NodeText, Text: " " + pn.suffix})
		}
	}
	return dst, false
}

// appendNamePartStyle formats text with np's Formatting and TextCase only (without Affixes).
func (rc *renderContext) appendNamePartStyle(dst []Node, text string, np *csl.NamePart) []Node {
	if text == "" {
		return dst
	}
	start := len(dst)
	dst = appendRichText(dst, text)
	if np == nil {
		return dst
	}
	return rc.wrapRange(dst, start, np.Formatting, csl.Affixes{}, "", np.TextCase, false, MetaNone)
}

// appendFamilyWithParticle emits [non-dropping-particle] + [family], applying famPart
// formatting per space-separated sub-part while wrapping the combined family group once
// with famPart's affixes.
func (rc *renderContext) appendFamilyWithParticle(dst []Node, ndp, family string, forceSpace bool, famPart *csl.NamePart) []Node {
	if ndp == "" {
		return rc.appendNamePart(dst, family, famPart)
	}
	if family == "" {
		return rc.appendNamePart(dst, ndp, famPart)
	}
	noSpace := !forceSpace && (strings.HasSuffix(ndp, "'") || strings.HasSuffix(ndp, "’") || strings.HasSuffix(ndp, "-"))
	if noSpace || famPart == nil || (famPart.Formatting.IsEmpty() && famPart.TextCase == "") {
		return rc.appendNamePart(dst, joinParticleAndFamilySpace(ndp, family, forceSpace), famPart)
	}
	start := len(dst)
	dst = rc.appendNamePartStyle(dst, ndp, famPart)
	dst = append(dst, Node{Kind: NodeText, Text: " "})
	dst = rc.appendNamePartStyle(dst, family, famPart)
	if famPart.Affixes.Prefix != "" || famPart.Affixes.Suffix != "" {
		return rc.wrapRange(dst, start, csl.Formatting{}, famPart.Affixes, "", "", false, MetaNone)
	}
	return dst
}

// appendGivenSection emits [given] [dropping-particle] [demoted non-dropping-particle],
// applying givPart formatting to given/dp and famPart formatting to any demoted ndp,
// then wrapping the entire sequence once with givPart's affixes.
func (rc *renderContext) appendGivenSection(dst []Node, given, dp, demotedNDP string, givPart, famPart *csl.NamePart) []Node {
	// Fast path: no formatting/affixes on either part, or single sub-part only.
	if dp == "" && demotedNDP == "" {
		return rc.appendNamePart(dst, given, givPart)
	}
	if givPart == nil && (demotedNDP == "" || famPart == nil) {
		return rc.appendNamePart(dst, joinNonEmpty3(" ", given, dp, demotedNDP), nil)
	}
	start := len(dst)
	emitSub := func(text string, stylePart *csl.NamePart) {
		if text == "" {
			return
		}
		if len(dst) > start {
			dst = append(dst, Node{Kind: NodeText, Text: " "})
		}
		dst = rc.appendNamePartStyle(dst, text, stylePart)
	}
	emitSub(given, givPart)
	emitSub(dp, givPart)
	emitSub(demotedNDP, famPart)
	if len(dst) > start && givPart != nil && (givPart.Affixes.Prefix != "" || givPart.Affixes.Suffix != "") {
		return rc.wrapRange(dst, start, csl.Formatting{}, givPart.Affixes, "", "", false, MetaNone)
	}
	return dst
}

func endsWithNoSpaceNeeded(s string) bool {
	return strings.HasSuffix(s, " ") || strings.HasSuffix(s, "\u00a0") ||
		strings.HasSuffix(s, "'") || strings.HasSuffix(s, "’")
}

func startsWithCJKRune(s string) bool {
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return isCJKRune(r)
}

func joinParticleAndFamily(ndp, family string) string {
	return joinParticleAndFamilySpace(ndp, family, false)
}

func joinParticleAndFamilySpace(ndp, family string, forceSpace bool) string {
	if ndp == "" {
		return family
	}
	if family == "" {
		return ndp
	}
	if !forceSpace && (strings.HasSuffix(ndp, "'") || strings.HasSuffix(ndp, "’") || strings.HasSuffix(ndp, "-")) {
		return ndp + family
	}
	return ndp + " " + family
}

func joinNonEmpty2(sep, a, b string) string {
	if b == "" {
		return a
	}
	if a == "" {
		return b
	}
	return a + sep + b
}

func joinNonEmpty3(sep, a, b, c string) string {
	if b == "" && c == "" {
		return a
	}
	if a == "" {
		return joinNonEmpty2(sep, b, c)
	}
	if b == "" {
		return a + sep + c
	}
	if c == "" {
		return a + sep + b
	}
	return a + sep + b + sep + c
}

func joinNonEmpty(sep string, parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, sep)
}

func (rc *renderContext) appendNamePart(dst []Node, text string, np *csl.NamePart) []Node {
	if text == "" {
		return dst
	}
	start := len(dst)
	dst = appendRichText(dst, text)
	if np == nil {
		return dst
	}
	return rc.wrapRange(dst, start, np.Formatting, np.Affixes, "", np.TextCase, false, MetaNone)
}

var asciiDotInitials = [26]string{
	"A.", "B.", "C.", "D.", "E.", "F.", "G.", "H.", "I.", "J.", "K.", "L.", "M.",
	"N.", "O.", "P.", "Q.", "R.", "S.", "T.", "U.", "V.", "W.", "X.", "Y.", "Z.",
}

func isSimpleASCIICapWord(s string) bool {
	if len(s) == 0 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

// formatInitials abbreviates a given name using initialize-with, initialize,
// and initialize-with-hyphen per CSL 1.0.2 rules.
func formatInitials(given string, initWith string, initialize bool, withHyphen bool) string {
	if given == "" {
		return ""
	}
	// Fast path for a single plain capitalized ASCII given name (e.g. "Alice" -> "A.").
	if initialize && isSimpleASCIICapWord(given) {
		initTrim := strings.TrimRight(initWith, " ")
		if initTrim == "." {
			return asciiDotInitials[given[0]-'A']
		}
		if initTrim == "" {
			return given[:1]
		}
		return given[:1] + initTrim
	}
	rawTokens := tokenizeGivenName(given)
	if len(rawTokens) == 0 {
		return ""
	}
	var sb strings.Builder
	prevWasFullWord := false
	for i, tok := range rawTokens {
		if i > 0 {
			prev := sb.String()
			if !strings.HasSuffix(prev, " ") && !strings.HasSuffix(prev, "-") {
				// Add space if previous token was a non-initialized full word, OR current is a
				// lowercase particle (e.g. "J.B. de C.M."), OR current is a full word under initialize=false.
				curIsLowerParticle := tok.hyphenParts == nil && isLowerParticleWord(strings.TrimSuffix(tok.text, ".")) && !strings.HasSuffix(tok.text, ".")
				if prevWasFullWord || curIsLowerParticle || (!initialize && !tok.isInitial) {
					sb.WriteByte(' ')
				}
			}
		}
		if tok.hyphenParts != nil {
			for hi, hp := range tok.hyphenParts {
				// Per CSL 1.0.2: when initializing, lowercase hyphenated second parts
				// (e.g., romanized Chinese "Guo-ping" -> "G") are dropped rather than kept.
				if hi > 0 && initialize && isLowerParticleWord(strings.TrimSuffix(hp, ".")) {
					continue
				}
				if hi > 0 {
					if withHyphen {
						s := strings.TrimRight(sb.String(), " ")
						sb.Reset()
						sb.WriteString(s)
						sb.WriteByte('-')
					}
				}
				formatted, wasFull := formatSingleGivenToken(hp, initWith, initialize)
				sb.WriteString(formatted)
				prevWasFullWord = wasFull
			}
		} else {
			formatted, wasFull := formatSingleGivenToken(tok.text, initWith, initialize)
			sb.WriteString(formatted)
			prevWasFullWord = wasFull
		}
	}
	return strings.TrimRight(sb.String(), " ")
}

type givenToken struct {
	text        string
	isInitial   bool
	hyphenParts []string
}

func tokenizeGivenName(given string) []givenToken {
	fields := strings.Fields(given)
	var out []givenToken
	for _, f := range fields {
		// Handle hyphenated compound like "Jean-Luc", "J.-L.", or "<b>John</b>-Quincy".
		if strings.Contains(f, "-") && !strings.HasPrefix(f, "-") && !strings.HasSuffix(f, "-") && !isHyphenInsideTag(f) {
			parts := strings.Split(f, "-")
			out = append(out, givenToken{text: f, hyphenParts: parts})
			continue
		}
		// Handle dotted initials like "J.R.", "M.E", "Ph.M.E.".
		if strings.Contains(f, ".") && !strings.Contains(f, "..") && !strings.HasPrefix(f, "<") {
			dotCount := strings.Count(f, ".")
			if dotCount >= 2 || (dotCount == 1 && !strings.HasSuffix(f, ".")) {
				sub := strings.Split(f, ".")
				for si, s := range sub {
					if s == "" {
						continue
					}
					if si < len(sub)-1 || strings.HasSuffix(f, ".") {
						out = append(out, givenToken{text: s + ".", isInitial: true})
					} else {
						out = append(out, givenToken{text: s, isInitial: isExistingInitial(s)})
					}
				}
				continue
			}
		}
		isInit := isExistingInitial(f)
		out = append(out, givenToken{text: f, isInitial: isInit})
	}
	return out
}

func isHyphenInsideTag(f string) bool {
	inTag := false
	for i := 0; i < len(f); i++ {
		if f[i] == '<' {
			inTag = true
		} else if f[i] == '>' {
			inTag = false
		} else if f[i] == '-' && !inTag {
			return false
		}
	}
	return true
}

func isExistingInitial(s string) bool {
	trimmed := strings.TrimSuffix(s, ".")
	if trimmed == "" {
		return false
	}
	// Strip wrapping inline tag if present.
	_, inner, _ := unwrapInlineTagToken(trimmed)
	runes := []rune(inner)
	if len(runes) == 1 && unicode.IsLetter(runes[0]) {
		return true
	}
	if strings.HasSuffix(s, ".") && len(runes) <= 3 && unicode.IsUpper(runes[0]) {
		return true
	}
	return false
}

func unwrapInlineTagToken(tok string) (openTag, inner, closeTag string) {
	if !strings.HasPrefix(tok, "<") {
		return "", tok, ""
	}
	gt := strings.IndexByte(tok, '>')
	lt := strings.LastIndex(tok, "</")
	if gt > 0 && lt > gt && strings.HasSuffix(tok, ">") {
		return tok[:gt+1], tok[gt+1 : lt], tok[lt:]
	}
	return "", tok, ""
}

func formatSingleGivenToken(tok string, initWith string, initialize bool) (string, bool) {
	openTag, inner, closeTag := unwrapInlineTagToken(tok)
	hasTrailingDot := strings.HasSuffix(inner, ".")
	trimmed := strings.TrimSuffix(inner, ".")
	if trimmed == "" {
		return "", false
	}
	runes := []rune(trimmed)
	if !initialize {
		// Under initialize="false", reformat existing initials (1 letter, OR abbreviation ending with '.').
		if (len(runes) == 1 && unicode.IsLetter(runes[0])) || (hasTrailingDot && len(runes) <= 3 && unicode.IsUpper(runes[0])) {
			// Put initWith trailing space outside tag if openTag != "".
			if openTag != "" {
				dotPart := strings.TrimRight(initWith, " ")
				spacePart := initWith[len(dotPart):]
				return openTag + trimmed + dotPart + closeTag + spacePart, false
			}
			return trimmed + initWith, false
		}
		return tok, true
	}
	// Keep lowercase particles unchanged (e.g., "de" in "J.B. de C.M.").
	if isLowerParticleWord(trimmed) && !hasTrailingDot {
		return openTag + trimmed + closeTag + " ", false
	}
	// Preserve multi-letter abbreviation ending in '.' like "Ch.", "Ph.", "Me.", "ME.".
	abbrev := string(runes[0])
	if hasTrailingDot && len(runes) >= 2 && len(runes) <= 3 && unicode.IsUpper(runes[0]) {
		abbrev = trimmed
	} else if len(runes) >= 3 && unicode.IsUpper(runes[0]) && unicode.IsUpper(runes[1]) && unicode.IsLower(runes[2]) {
		// CSL digraph initial convention (e.g., "TSerendorjiin" -> "Ts", "PHilippe" -> "Ph").
		abbrev = string(runes[0]) + string(unicode.ToLower(runes[1]))
	}
	if openTag != "" {
		dotPart := strings.TrimRight(initWith, " ")
		spacePart := initWith[len(dotPart):]
		return openTag + abbrev + dotPart + closeTag + spacePart, false
	}
	return abbrev + initWith, false
}

func (rc *renderContext) appendNameLabel(dst []Node, l *csl.Label, termName csl.Term, plural bool) []Node {
	usePlural := plural
	switch l.Plural {
	case "always":
		usePlural = true
	case "never":
		usePlural = false
	}
	form := l.Form
	if form == "" {
		form = csl.TermFormLong
	}
	txt, ok := rc.sc.lookupTerm(termName, form, usePlural)
	if !ok || txt == "" {
		return dst
	}
	if l.StripPeriods {
		txt = strings.ReplaceAll(txt, ".", "")
	}
	start := len(dst)
	dst = append(dst, Node{Kind: NodeText, Text: txt})
	// Per CSL 1.0.2: <label> inside <names> is in the active locale, so text-case uses rc.sc.isEnglish().
	if l.TextCase != "" {
		applyTextCase(dst[start:], l.TextCase, rc.sc.isEnglish(), rc.sc.lang)
	}
	return rc.wrapRange(dst, start, l.Formatting, l.Affixes, "", "", false, MetaNone)
}

func namesSliceEqual(a, b []csl.Name) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
