package citeproc

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/signalridge/citeproc-go/csl"
)

// applyTextCase transforms nodes in place according to CSL text-case rules,
// respecting Node.NoCase (<span class="nocase">), implicit no-case tags
// (<sup>, <sub>, small-caps), and item language (including Turkish casing).
func applyTextCase(nodes []Node, tc csl.TextCase, isEnglish bool, lang string) {
	if tc == "" || len(nodes) == 0 {
		return
	}
	if tc == csl.TextCaseTitle && !isEnglish {
		return
	}
	base := baseLanguage(lang)
	isTurkish := base == "tr" || base == "az"

	switch tc {
	case csl.TextCaseLowercase:
		walkTransformText(nodes, func(s string) string {
			if isTurkish {
				return strings.ToLowerSpecial(unicode.TurkishCase, s)
			}
			return strings.ToLower(s)
		})
	case csl.TextCaseUppercase:
		walkTransformText(nodes, func(s string) string {
			if isTurkish {
				return strings.ToUpperSpecial(unicode.TurkishCase, s)
			}
			return strings.ToUpper(s)
		})
	case csl.TextCaseCapitalizeFirst:
		done := false
		walkTransformText(nodes, func(s string) string {
			if done {
				return s
			}
			out, changed := capitalizeFirstWord(s)
			if changed {
				done = true
			}
			return out
		})
	case csl.TextCaseCapitalizeAll:
		walkTransformText(nodes, capitalizeAllWords)
	case csl.TextCaseSentence:
		applySentenceCase(nodes)
	case csl.TextCaseTitle:
		applyTitleCase(nodes)
	}
	// An explicit text-case attribute takes precedence over automatic
	// note-initial term capitalization (e.g. OSCOLA's <text term="ibid" text-case="lowercase"/>).
	clearMetaTerm(nodes)
}

func clearMetaTerm(nodes []Node) {
	for i := range nodes {
		if nodes[i].Meta == MetaTerm {
			nodes[i].Meta = MetaNone
		}
		if nodes[i].Kind == NodeGroup {
			clearMetaTerm(nodes[i].Children)
		}
	}
}

func isImplicitNoCase(n Node) bool {
	return n.NoCase || n.noDecor ||
		n.Formatting.FontVariant == "small-caps" ||
		n.Formatting.VerticalAlign == "sup" ||
		n.Formatting.VerticalAlign == "sub"
}

func walkTransformText(nodes []Node, fn func(string) string) {
	for i := range nodes {
		if isImplicitNoCase(nodes[i]) {
			continue
		}
		if nodes[i].Kind == NodeGroup {
			walkTransformText(nodes[i].Children, fn)
		} else if nodes[i].Text != "" {
			nodes[i].Text = fn(nodes[i].Text)
		}
	}
}

type textRef struct {
	ptr    *string
	noCase bool
}

func collectTextRefs(nodes []Node, out *[]textRef) {
	for i := range nodes {
		if nodes[i].Kind == NodeGroup {
			if isImplicitNoCase(nodes[i]) {
				collectTextRefsNoCase(nodes[i].Children, out)
			} else {
				collectTextRefs(nodes[i].Children, out)
			}
		} else if nodes[i].Text != "" {
			*out = append(*out, textRef{ptr: &nodes[i].Text, noCase: isImplicitNoCase(nodes[i])})
		}
	}
}

func collectTextRefsNoCase(nodes []Node, out *[]textRef) {
	for i := range nodes {
		if nodes[i].Kind == NodeGroup {
			collectTextRefsNoCase(nodes[i].Children, out)
		} else if nodes[i].Text != "" {
			*out = append(*out, textRef{ptr: &nodes[i].Text, noCase: true})
		}
	}
}

func capitalizeFirstWord(s string) (string, bool) {
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsLetter(r) {
			j := i + 1
			for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j])) {
				j++
			}
			if !hasInternalUpper(runes[i:j]) {
				runes[i] = unicode.ToUpper(r)
			}
			return string(runes), true
		}
		if unicode.IsDigit(r) {
			return s, true
		}
	}
	return s, false
}

func capitalizeAllWords(s string) string {
	runes := []rune(s)
	atStart := true
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if unicode.IsLetter(r) {
			if atStart {
				j := i + 1
				for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j])) {
					j++
				}
				if !hasInternalUpper(runes[i:j]) {
					runes[i] = unicode.ToUpper(r)
				}
				atStart = false
			}
		} else if unicode.IsSpace(r) || r == '-' || r == '–' || r == '—' || r == '/' || r == '(' || r == '"' || r == '“' || r == '‘' {
			atStart = true
		} else if r != '\'' && r != '’' && r != '`' {
			atStart = false
		}
	}
	return string(runes)
}

func applySentenceCase(nodes []Node) {
	var refs []textRef
	collectTextRefs(nodes, &refs)
	if len(refs) == 0 {
		return
	}
	// Check if all non-NoCase letters are uppercase.
	allUpper := true
	hasLetter := false
	for _, ref := range refs {
		if ref.noCase {
			continue
		}
		for _, r := range *ref.ptr {
			if unicode.IsLetter(r) {
				hasLetter = true
				if unicode.IsLower(r) {
					allUpper = false
					break
				}
			}
		}
	}
	if !hasLetter {
		return
	}

	firstWord := true
	afterStop := false
	for _, ref := range refs {
		if ref.noCase {
			s := *ref.ptr
			if strings.TrimSpace(s) != "" {
				firstWord = false
				afterStop = endsWithSentenceStop(s)
			}
			continue
		}
		*ref.ptr = transformSentenceSegment(*ref.ptr, allUpper, &firstWord, &afterStop)
	}
}

func transformSentenceSegment(s string, allUpper bool, firstWord *bool, afterStop *bool) string {
	runes := []rune(s)
	var out strings.Builder
	i := 0
	for i < len(runes) {
		if !unicode.IsLetter(runes[i]) {
			r := runes[i]
			out.WriteRune(r)
			if r == '.' || r == '?' || r == '!' || r == ':' {
				*afterStop = true
			} else if !unicode.IsSpace(r) && r != '"' && r != '”' && r != '\'' && r != '’' && r != ')' {
				*afterStop = false
			}
			i++
			continue
		}
		j := i
		for j < len(runes) && (unicode.IsLetter(runes[j]) || unicode.IsDigit(runes[j]) || runes[j] == '\'' || runes[j] == '’' || runes[j] == '`') {
			j++
		}
		word := runes[i:j]
		if allUpper {
			lower := []rune(strings.ToLower(string(word)))
			if *firstWord || *afterStop {
				lower[0] = unicode.ToUpper(lower[0])
			}
			out.WriteString(string(lower))
		} else {
			if *firstWord || *afterStop {
				if !hasInternalUpper(word) {
					word[0] = unicode.ToUpper(word[0])
				}
			} else if isSimpleCapitalizedWord(word) {
				// Lowercase Title-Case words (1 leading upper + lowercase rest), preserving ALL-CAPS acronyms and mixed case!
				word[0] = unicode.ToLower(word[0])
			}
			out.WriteString(string(word))
		}
		*firstWord = false
		*afterStop = false
		i = j
	}
	return out.String()
}

func isSimpleCapitalizedWord(word []rune) bool {
	if len(word) < 2 || !unicode.IsUpper(word[0]) {
		return false
	}
	for i := 1; i < len(word); i++ {
		if unicode.IsUpper(word[i]) {
			return false
		}
	}
	return true
}

// isTitleCaseStopWordRunes matches the official CSL 1.0.2 stop-words.json single-word list.
func isTitleCaseStopWordRunes(rs []rune, followedByDot bool) bool {
	if len(rs) < 1 || len(rs) > 15 {
		return false
	}
	var buf [15]byte
	for i, r := range rs {
		if r == '’' {
			buf[i] = '\''
			continue
		}
		if r >= 0x80 {
			return false
		}
		b := byte(r)
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		buf[i] = b
	}
	w := string(buf[:len(rs)])
	if followedByDot && (w == "v" || w == "vs") {
		return true
	}
	switch w {
	case "a", "across", "afore", "after", "against", "along", "alongside",
		"amid", "amidst", "among", "amongst", "an", "and", "anenst",
		"apropos", "apud", "around", "as", "aside", "astride", "at",
		"athwart", "atop", "barring", "before", "behind", "below",
		"beneath", "beside", "besides", "between", "beyond", "but", "by",
		"c", "ca", "circa", "d'", "de", "despite", "down", "during",
		"et", "except", "for", "forenenst", "from", "given", "in",
		"inside", "into", "lest", "like", "modulo", "near", "next",
		"nor", "notwithstanding", "of", "off", "on", "onto", "or", "out",
		"over", "per", "plus", "pro", "qua", "sans", "since", "so",
		"than", "the", "through", "throughout", "thru", "thruout",
		"till", "to", "toward", "towards", "under", "underneath",
		"until", "unto", "up", "upon", "van", "versus", "via", "von",
		"with", "within", "without", "yet":
		return true
	}
	return false
}

func applyTitleCase(nodes []Node) {
	var refBuf [4]textRef
	var refs []textRef
	if len(nodes) > len(refBuf) {
		refs = make([]textRef, 0, len(nodes))
	} else {
		refs = refBuf[:0]
	}
	collectTextRefs(nodes, &refs)
	if len(refs) == 0 {
		return
	}

	const (
		tokNoCase uint8 = 1 << iota
		tokAfterSub
		tokFollowedByDot
		tokAfterDigitHyph
		tokBeforeHyph
		tokAfterHyph
	)
	type token struct {
		refIdx int32
		start  int32
		end    int32
		flags  uint8
	}

	var refRunesBuf [4][]rune
	var refRunes [][]rune
	var runeSlab []rune
	if len(refs) <= len(refRunesBuf) {
		refRunes = refRunesBuf[:0]
	} else {
		refRunes = make([][]rune, 0, len(refs))
		totalBytes := 0
		for _, ref := range refs {
			totalBytes += len(*ref.ptr)
		}
		runeSlab = make([]rune, 0, totalBytes)
	}
	var tokBuf [32]token
	var tokens []token
	if len(refs) <= 4 {
		tokens = tokBuf[:0]
	} else {
		tokens = make([]token, 0, len(refs)*2)
	}
	afterSub := false
	for ri, ref := range refs {
		var rs []rune
		if runeSlab != nil {
			start := len(runeSlab)
			for _, r := range *ref.ptr {
				runeSlab = append(runeSlab, r)
			}
			rs = runeSlab[start:]
		} else {
			rs = []rune(*ref.ptr)
		}
		refRunes = append(refRunes, rs)
		i := 0
		for i < len(rs) {
			if unicode.IsLetter(rs[i]) {
				j := i + 1
				for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]) || rs[j] == '\'' || rs[j] == '’' || rs[j] == '`' || rs[j] == '=') {
					j++
				}
				var flags uint8
				if ref.noCase {
					flags |= tokNoCase
				}
				if afterSub {
					flags |= tokAfterSub
				}
				if j < len(rs) && rs[j] == '.' {
					flags |= tokFollowedByDot
				}
				if i >= 2 && rs[i-1] == '-' && unicode.IsDigit(rs[i-2]) {
					flags |= tokAfterDigitHyph
				}
				if j < len(rs) && rs[j] == '-' {
					flags |= tokBeforeHyph
				}
				if i > 0 && rs[i-1] == '-' {
					flags |= tokAfterHyph
				}
				tokens = append(tokens, token{
					refIdx: int32(ri),
					start:  int32(i),
					end:    int32(j),
					flags:  flags,
				})
				afterSub = false
				i = j
			} else {
				r := rs[i]
				if r == ':' || r == '?' || r == '!' {
					afterSub = true
				} else if r == '.' {
					if i+1 >= len(rs) || unicode.IsSpace(rs[i+1]) {
						afterSub = true
					}
				} else if !unicode.IsSpace(r) && r != '"' && r != '“' && r != '”' && r != '\'' && r != '‘' && r != '’' && r != '(' && r != '[' {
					afterSub = false
				}
				i++
			}
		}
	}

	if len(tokens) == 0 {
		return
	}
	firstWordIdx, lastWordIdx := 0, len(tokens)-1

	var modifiedBuf [4]bool
	var modified []bool
	if len(refs) <= len(modifiedBuf) {
		modified = modifiedBuf[:len(refs)]
	} else {
		modified = make([]bool, len(refs))
	}

	for idx, tk := range tokens {
		if tk.flags&tokNoCase != 0 {
			continue
		}
		rs := refRunes[tk.refIdx][tk.start:tk.end]

		// Do not touch non-Latin letters (e.g. Greek 'β' in "β-Carotine").
		if rs[0] >= 0x80 && !unicode.Is(unicode.Latin, rs[0]) {
			continue
		}
		// Do not capitalize single-letter suffix after digit-hyphen (e.g. "07-x").
		if tk.flags&tokAfterDigitHyph != 0 && len(rs) == 1 {
			continue
		}

		isStop := isTitleCaseStopWordRunes(rs, tk.flags&tokFollowedByDot != 0)
		mustCap := idx == firstWordIdx || idx == lastWordIdx || tk.flags&tokAfterSub != 0 ||
			(tk.flags&tokBeforeHyph != 0 && tk.flags&tokAfterHyph == 0)

		// Preserve words with intentional internal uppercase or ALL-CAPS acronyms (e.g. "PLOS ONE", "NASA AND THE USA", "UK", "iPhone", "LaTeX", "PhD").
		if hasInternalUpper(rs) {
			continue
		}
		// Preserve uppercase single-letter words (e.g. "C", "A", "A.N.")
		// rather than lowercasing them as stop words.
		if len(rs) == 1 && unicode.IsUpper(rs[0]) {
			continue
		}

		orig := rs[0]
		if mustCap || !isStop {
			rs[0] = unicode.ToUpper(orig)
		} else {
			rs[0] = unicode.ToLower(orig)
		}
		if rs[0] != orig {
			modified[tk.refIdx] = true
		}
	}

	for ri, ref := range refs {
		if modified[ri] {
			*ref.ptr = string(refRunes[ri])
		}
	}
}

func hasInternalUpper(word []rune) bool {
	if len(word) <= 1 {
		return false
	}
	for i := 1; i < len(word); i++ {
		if unicode.IsUpper(word[i]) {
			return true
		}
	}
	return false
}

func endsWithSentenceStop(s string) bool {
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return r == '.' || r == '?' || r == '!' || r == ':'
}
