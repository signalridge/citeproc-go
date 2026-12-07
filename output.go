package citeproc

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/signalridge/citeproc-go/csl"
)

// NodeKind distinguishes the kinds of nodes in a structured Rendered output tree.
type NodeKind int

const (
	// NodeText is a leaf text span with optional formatting.
	NodeText NodeKind = iota
	// NodeGroup is a container of child nodes with shared formatting, quotes, or display role.
	NodeGroup
)

// ElemMeta annotates a rendered node with semantic origin metadata used for
// collapsing, subsequent-author substitution, and bibliography alignment.
type ElemMeta int

// ElemMeta values identify the CSL source construct that produced a Node.
const (
	MetaNone           ElemMeta = iota // no special semantic role
	MetaNames                          // rendered <names> output
	MetaDate                           // rendered <date> output
	MetaYear                           // rendered year <date-part>
	MetaYearSuffix                     // rendered year-suffix disambiguator
	MetaCitationNumber                 // rendered citation-number variable
	MetaCitationLabel                  // rendered citation-label variable
	MetaLocator                        // rendered locator variable
	MetaPrefix                         // prefix affix text
	MetaSuffix                         // suffix affix text
	MetaDelimiter                      // delimiter text between elements or cites
	MetaEtAl                           // rendered et-al term
	MetaTerm                           // rendered <text term="..."> without explicit text-case
)

// localeQuotes overrides quote characters and punctuation-in-quote for a subtree
// (used only by CSL-M multi-layout citations with mixed-language items).
type localeQuotes struct {
	punctInQuote bool
	openQuote    string
	closeQuote   string
	openInnerQ   string
	closeInnerQ  string
}

// Node is a single element in the structured citation/bibliography output tree.
type Node struct {
	Kind            NodeKind
	Text            string
	Children        []Node
	Formatting      csl.Formatting
	Display         csl.Display
	Meta            ElemMeta
	Quotes          bool
	InnerQuote      bool
	quoteFromInline bool
	NoCase          bool
	noDecor         bool
	fromAffix       bool
	// localeQuotesIdx is a 1-based index into Rendered.localeQuotes (0 = use Rendered root quotes).
	// Packed into the 2-byte trailing padding after the bool fields for zero Node size increase.
	localeQuotesIdx uint16
}

// Rendered is the structured output of a formatted citation or bibliography entry.
// It can be serialized to plain text via Plain(), safe HTML via HTML(), or inspected
// directly through Nodes.
type Rendered struct {
	Nodes            []Node
	punctInQ         bool
	secondFieldAlign bool
	OpenQuote        string
	CloseQuote       string
	OpenInnerQ       string
	CloseInnerQ      string
	localeQuotes     []localeQuotes
}

// BibliographyEntry represents a single formatted entry in a bibliography.
type BibliographyEntry struct {
	ID       string
	Rendered Rendered
}

// Bibliography represents the formatted bibliography produced by a Processor.
type Bibliography struct {
	Entries          []BibliographyEntry
	SecondFieldAlign csl.SecondFieldAlign
	HangingIndent    bool
	LineSpacing      int
	EntrySpacing     int
}

// IsEmpty reports whether r produces no visible text.
func (r Rendered) IsEmpty() bool {
	return nodesEmpty(r.Nodes)
}

func nodesEmpty(nodes []Node) bool {
	for i := range nodes {
		if nodes[i].Kind == NodeText {
			if nodes[i].Text != "" {
				return false
			}
		} else if !nodesEmpty(nodes[i].Children) {
			return false
		}
	}
	return true
}

// Plain renders the structured output to plain text with punctuation normalization
// and typographic quotes resolved.
func (r Rendered) Plain() string {
	return r.renderPlain(r.secondFieldAlign)
}

func (r Rendered) renderPlain(secondFieldAlign bool) string {
	if secondFieldAlign && !r.hasExplicitDisplay() && len(r.Nodes) > 1 {
		firstIdx := -1
		for i := range r.Nodes {
			if !nodesEmpty([]Node{r.Nodes[i]}) {
				firstIdx = i
				break
			}
		}
		if firstIdx >= 0 && firstIdx+1 < len(r.Nodes) {
			left := r
			left.Nodes = []Node{r.Nodes[firstIdx]}
			right := r
			right.Nodes = r.Nodes[firstIdx+1:]
			lText := left.renderPlain(false)
			rText := right.renderPlain(false)
			if lText != "" && rText != "" && !strings.HasSuffix(lText, " ") && !strings.HasPrefix(rText, " ") {
				return lText + " " + rText
			}
			return lText + rText
		}
	}
	if !secondFieldAlign && len(r.Nodes) == 1 {
		n := &r.Nodes[0]
		if n.Kind == NodeText && !n.Quotes {
			return n.Text
		}
	}
	var spanBuf [16]flatSpan
	flat := r.flattenInto(spanBuf[:0], false)
	if len(flat) == 0 {
		return ""
	}
	if len(flat) == 1 {
		return flat[0].text
	}
	totalLen := 0
	for i := range flat {
		totalLen += len(flat[i].text)
	}
	var sb strings.Builder
	sb.Grow(totalLen + 4)
	var prevDisp csl.Display
	var lastByte byte
	for i := range flat {
		span := &flat[i]
		if prevDisp == csl.DisplayLeftMargin && span.display == csl.DisplayRightInline {
			if sb.Len() > 0 && span.text != "" && lastByte != ' ' && span.text[0] != ' ' {
				sb.WriteByte(' ')
			}
		}
		if span.text != "" {
			sb.WriteString(span.text)
			lastByte = span.text[len(span.text)-1]
		}
		prevDisp = span.display
	}
	return sb.String()
}

func (r Rendered) hasExplicitDisplay() bool {
	var check func(nodes []Node) bool
	check = func(nodes []Node) bool {
		for i := range nodes {
			if displayOpenTag(nodes[i].Display) != "" {
				return true
			}
			if nodes[i].Kind == NodeGroup && check(nodes[i].Children) {
				return true
			}
		}
		return false
	}
	return check(r.Nodes)
}

// HTML renders the structured output to safe HTML with proper entity escaping,
// flip-flop formatting tags, and display divs.
func (r Rendered) HTML() string {
	return r.renderHTML(r.secondFieldAlign)
}

// Plain renders the bibliography to plain text, one entry per line.
func (b Bibliography) Plain() string {
	var sb strings.Builder
	sb.Grow(len(b.Entries) * 160)
	secondAlign := b.SecondFieldAlign != ""
	for i, e := range b.Entries {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(e.Rendered.renderPlain(secondAlign))
	}
	return sb.String()
}

// HTML renders the bibliography as CSL-standard HTML wrapped in <div class="csl-bib-body">
// and <div class="csl-entry"> containers.
func (b Bibliography) HTML() string {
	var sb strings.Builder
	sb.Grow(len(b.Entries)*256 + 64)
	sb.WriteString(`<div class="csl-bib-body">`)
	secondAlign := b.SecondFieldAlign != ""
	var spanBuf [48]flatSpan
	for _, e := range b.Entries {
		sb.WriteString("\n  <div class=\"csl-entry\">")
		spans := e.Rendered.flattenInto(spanBuf[:0], true)
		if !secondAlign && !spansHaveDisplay(spans) {
			writeSpansHTML(&sb, spans)
			sb.WriteString("</div>")
			continue
		}
		body := e.Rendered.renderHTMLFromSpans(spans, secondAlign)
		if strings.HasPrefix(body, "<div class=\"csl-") {
			sb.WriteString("\n    ")
			sb.WriteString(strings.ReplaceAll(body, "\n", "\n    "))
			sb.WriteString("\n  </div>")
		} else if strings.Contains(body, "<div class=\"csl-") {
			sb.WriteString(body)
			sb.WriteString("\n  </div>")
		} else {
			sb.WriteString(body)
			sb.WriteString("</div>")
		}
	}
	sb.WriteString("\n</div>")
	return sb.String()
}

// htmlTag represents one active formatting tag in the nested tag stack for a span.
type htmlTag struct {
	open  string
	close string
}

// flatSpan is an intermediate flattened text run with its exact nested HTML tag stack.
type flatSpan struct {
	text      string
	tags      []htmlTag
	display   csl.Display
	fromAffix bool
	isCloseQ  bool
	isOpenQ   bool
	// lqIdx is a 1-based index into Rendered.localeQuotes (0 = root quotes).
	// Packed into trailing bool padding for zero flatSpan size increase.
	lqIdx uint16
}

type fmtState struct {
	italic     bool
	bold       bool
	smallCaps  bool
	underline  bool
	vertAlign  string
	inQuotes   bool
	innerQuote bool
	tags       []htmlTag
}

func (r Rendered) quoteChars() (openQ, closeQ, openIn, closeIn string) {
	openQ, closeQ, openIn, closeIn = r.OpenQuote, r.CloseQuote, r.OpenInnerQ, r.CloseInnerQ
	if openQ == "" {
		openQ = "“"
	}
	if closeQ == "" {
		closeQ = "”"
	}
	if openIn == "" {
		openIn = "‘"
	}
	if closeIn == "" {
		closeIn = "’"
	}
	return
}

func (r Rendered) flattenInto(dst []flatSpan, needTags bool) []flatSpan {
	openQ, closeQ, openIn, closeIn := r.quoteChars()
	if need := countEstimatedSpans(r.Nodes); need > cap(dst) {
		dst = make([]flatSpan, 0, need)
	}
	hasQuote := false
	spans := r.walkFlatten(r.Nodes, fmtState{}, "", openQ, closeQ, openIn, closeIn, 0, needTags, dst, &hasQuote)
	return normalizePunctuation(spans, r.punctInQ, closeQ, closeIn, hasQuote, r.localeQuotes)
}

func countEstimatedSpans(nodes []Node) int {
	n := 0
	for i := range nodes {
		if nodes[i].Kind == NodeGroup {
			if nodes[i].Quotes {
				n += 2
			}
			n += countEstimatedSpans(nodes[i].Children)
		} else if nodes[i].Quotes {
			n += 3
		} else {
			n++
		}
	}
	return n
}

// walkFlatten flattens structured output nodes into formatted spans with quote flip-flopping.
func (r Rendered) walkFlatten(nodes []Node, st fmtState, disp csl.Display, openQ, closeQ, openIn, closeIn string, lqIdx uint16, needTags bool, spans []flatSpan, hasQuote *bool) []flatSpan {
	for i := range nodes {
		n := &nodes[i]
		curDisp := disp
		if n.Display != "" {
			curDisp = n.Display
		}
		curOQ, curCQ, curOI, curCI, curLQIdx := openQ, closeQ, openIn, closeIn, lqIdx
		if idx := n.localeQuotesIdx; idx > 0 && int(idx) <= len(r.localeQuotes) {
			curLQIdx = idx
			lq := &r.localeQuotes[idx-1]
			curOQ, curCQ = lq.openQuote, lq.closeQuote
			curOI, curCI = lq.openInnerQ, lq.closeInnerQ
		}

		// Handle quotes wrapping the node (both CSL quotes="true" and structured inline quotes).
		if n.Quotes {
			*hasQuote = true
			useInner := n.InnerQuote
			if st.inQuotes {
				useInner = !st.innerQuote
			}
			oq, cq := curOQ, curCQ
			if useInner {
				oq, cq = curOI, curCI
			}
			innerSt := st
			if needTags {
				innerSt = pushFormattingTags(st, n.Formatting, n.noDecor)
			}
			fromAffix := !n.quoteFromInline
			spans = append(spans, flatSpan{
				text:      oq,
				tags:      innerSt.tags,
				display:   curDisp,
				fromAffix: fromAffix,
				isOpenQ:   true,
				lqIdx:     curLQIdx,
			})
			nextSt := innerSt
			nextSt.inQuotes = true
			nextSt.innerQuote = useInner
			if n.Kind == NodeGroup {
				if len(n.Children) > 0 {
					spans = r.walkFlatten(n.Children, nextSt, curDisp, curOQ, curCQ, curOI, curCI, curLQIdx, needTags, spans, hasQuote)
				}
			} else if n.Text != "" {
				spans = append(spans, flatSpan{
					text:      n.Text,
					tags:      nextSt.tags,
					display:   curDisp,
					fromAffix: n.fromAffix,
					lqIdx:     curLQIdx,
				})
			}
			spans = append(spans, flatSpan{
				text:      cq,
				tags:      innerSt.tags,
				display:   curDisp,
				fromAffix: fromAffix,
				isCloseQ:  true,
				lqIdx:     curLQIdx,
			})
			continue
		}

		nextSt := st
		if needTags {
			nextSt = pushFormattingTags(st, n.Formatting, n.noDecor)
		}

		if n.Kind == NodeGroup {
			if len(n.Children) > 0 {
				spans = r.walkFlatten(n.Children, nextSt, curDisp, curOQ, curCQ, curOI, curCI, curLQIdx, needTags, spans, hasQuote)
			}
			continue
		}
		if n.Text == "" {
			continue
		}

		if !*hasQuote {
			lastB := n.Text[len(n.Text)-1]
			if ((len(curCQ) > 0 && lastB == curCQ[len(curCQ)-1]) ||
				(len(curCI) > 0 && lastB == curCI[len(curCI)-1])) &&
				endsWithClosingQuote(n.Text, curCQ, curCI) {
				*hasQuote = true
			}
		}

		spans = append(spans, flatSpan{
			text:      n.Text,
			tags:      nextSt.tags,
			display:   curDisp,
			fromAffix: n.fromAffix,
			lqIdx:     curLQIdx,
		})
	}
	return spans
}

func pushFormattingTags(st fmtState, fm csl.Formatting, noDecor bool) fmtState {
	if !noDecor && fm.IsEmpty() {
		return st
	}
	next := st
	// Cap the slice to len so appending never overwrites sibling tags sharing the prefix.
	tags := st.tags[:len(st.tags):len(st.tags)]

	if noDecor {
		if st.italic {
			next.italic = false
			tags = append(tags, htmlTag{`<span style="font-style:normal;">`, `</span>`})
		}
		if st.bold {
			next.bold = false
			tags = append(tags, htmlTag{`<span style="font-weight:normal;">`, `</span>`})
		}
		if st.smallCaps {
			next.smallCaps = false
			tags = append(tags, htmlTag{`<span style="font-variant:normal;">`, `</span>`})
		}
		if st.vertAlign == "sup" || st.vertAlign == "sub" {
			next.vertAlign = "baseline"
			tags = append(tags, htmlTag{`<span class="baseline">`, `</span>`})
		}
		next.tags = tags
		return next
	}

	switch fm.FontWeight {
	case "bold":
		if st.bold {
			next.bold = false
			tags = append(tags, htmlTag{`<span style="font-weight:normal;">`, `</span>`})
		} else {
			next.bold = true
			tags = append(tags, htmlTag{`<b>`, `</b>`})
		}
	case "normal":
		if st.bold {
			next.bold = false
			tags = append(tags, htmlTag{`<span style="font-weight:normal;">`, `</span>`})
		}
	}

	switch fm.FontStyle {
	case "italic", "oblique":
		if st.italic {
			next.italic = false
			tags = append(tags, htmlTag{`<span style="font-style:normal;">`, `</span>`})
		} else {
			next.italic = true
			tags = append(tags, htmlTag{`<i>`, `</i>`})
		}
	case "normal":
		if st.italic {
			next.italic = false
			tags = append(tags, htmlTag{`<span style="font-style:normal;">`, `</span>`})
		}
	}

	switch fm.FontVariant {
	case "small-caps":
		if st.smallCaps {
			next.smallCaps = false
			tags = append(tags, htmlTag{`<span style="font-variant:normal;">`, `</span>`})
		} else {
			next.smallCaps = true
			tags = append(tags, htmlTag{`<span style="font-variant:small-caps;">`, `</span>`})
		}
	case "normal":
		if st.smallCaps {
			next.smallCaps = false
			tags = append(tags, htmlTag{`<span style="font-variant:normal;">`, `</span>`})
		}
	}

	if fm.TextDecoration == "underline" && !st.underline {
		next.underline = true
		tags = append(tags, htmlTag{`<span style="text-decoration:underline;">`, `</span>`})
	} else if fm.TextDecoration == "none" && st.underline {
		next.underline = false
	}

	switch fm.VerticalAlign {
	case "sup":
		if st.vertAlign != "sup" {
			next.vertAlign = "sup"
			tags = append(tags, htmlTag{`<sup>`, `</sup>`})
		}
	case "sub":
		if st.vertAlign != "sub" {
			next.vertAlign = "sub"
			tags = append(tags, htmlTag{`<sub>`, `</sub>`})
		}
	case "baseline":
		if st.vertAlign == "sup" || st.vertAlign == "sub" {
			next.vertAlign = "baseline"
			tags = append(tags, htmlTag{`<span class="baseline">`, `</span>`})
		}
	}

	next.tags = tags
	return next
}

// cslPunctTable is a 256-entry fast lookup table for ASCII CSL punctuation bytes.
var cslPunctTable = [256]bool{
	'.': true,
	',': true,
	';': true,
	':': true,
	'!': true,
	'?': true,
}

// normalizePunctuation implements CSL 1.0.2 punctuation-in-quote movement (periods
// and commas only) and boundary punctuation merging/deduplication across spans.
func normalizePunctuation(spans []flatSpan, punctInQuote bool, closeQ, closeIn string, hasQuote bool, lqTable []localeQuotes) []flatSpan {
	n := len(spans)
	if n <= 1 {
		return spans
	}

	var closeQLast, closeInLast byte
	if len(closeQ) > 0 {
		closeQLast = closeQ[len(closeQ)-1]
	}
	if len(closeIn) > 0 {
		closeInLast = closeIn[len(closeIn)-1]
	}

	hasEmpty := false
	for pass := 0; pass < 2; pass++ {
		pass2Changed := false

		// Pass 1: Move punctuation inside closing quotes (only when at least one quote exists).
		if hasQuote {
			for i := 0; i < n-1; i++ {
				ti := spans[i].text
				if ti == "" {
					hasEmpty = true
					continue
				}
				j := i + 1
				if hasEmpty {
					j = nextNonEmptySpan(spans, i+1)
					if j < 0 {
						break
					}
				} else if spans[j].text == "" {
					hasEmpty = true
					j = nextNonEmptySpan(spans, j+1)
					if j < 0 {
						break
					}
				}
				nextTxt := spans[j].text
				incoming := nextTxt[0]
				if !cslPunctTable[incoming] {
					continue
				}
				if spans[j].display != spans[i].display {
					continue
				}
				// Check if span i ends with a closing quote (fast byte guard before suffix check).
				spCloseQ, spCloseIn, spPunctInQ := closeQ, closeIn, punctInQuote
				hasCustomLQ := spans[i].lqIdx > 0 && int(spans[i].lqIdx) <= len(lqTable)
				if hasCustomLQ {
					lq := &lqTable[spans[i].lqIdx-1]
					spCloseQ, spCloseIn, spPunctInQ = lq.closeQuote, lq.closeInnerQ, lq.punctInQuote
				}
				if !spans[i].isCloseQ {
					lastB := ti[len(ti)-1]
					if !hasCustomLQ {
						if lastB != closeQLast && lastB != closeInLast {
							continue
						}
					}
					if !endsWithClosingQuote(ti, spCloseQ, spCloseIn) {
						continue
					}
				}
				// Find the rune immediately before all trailing closing quotes (across preceding spans if needed).
				prevIdx, prevRune := findPunctBeforeTrailingQuotes(spans, i, spCloseQ, spCloseIn)

				// Per CSL 1.0.2 (Locale Options -> punctuation-in-quote): move periods and commas
				// inside closing quotes when from a CSL affix or CSL quotes="true".
				if spPunctInQ && (incoming == '.' || incoming == ',') && (spans[i].fromAffix || spans[j].fromAffix) {
					// Merge incoming punctuation with prevRune inside the quotes.
					action := mergePunctAction(prevRune, incoming)
					switch action {
					case punctDropIncoming:
						spans[j].text = nextTxt[1:]
					case punctReplacePrev:
						replaceLastNonQuoteRune(spans, prevIdx, spCloseQ, spCloseIn, incoming)
						spans[j].text = nextTxt[1:]
					case punctKeepBoth:
						// Insert incoming inside all trailing closing quotes!
						insertBeforeTrailingQuotes(spans, i, spCloseQ, spCloseIn, string(incoming))
						spans[j].text = nextTxt[1:]
					}
					if spans[j].text == "" {
						hasEmpty = true
					}
					i--
					continue
				}

				// Punctuation stays outside the closing quote. Still resolve conflicts with punctuation inside quote!
				if prevRune != 0 && isCSLPunctRune(prevRune) {
					action := mergePunctActionOutsideQuote(prevRune, incoming)
					if action == punctDropIncoming {
						spans[j].text = nextTxt[1:]
						if spans[j].text == "" {
							hasEmpty = true
						}
						i--
					}
				}
			}
		}

		// Pass 2: Standard CSL punctuation merging across adjacent spans (not separated by quotes).
		for i := 0; i < n-1; i++ {
			ti := spans[i].text
			if ti == "" {
				hasEmpty = true
				continue
			}
			lastB := ti[len(ti)-1]
			// Fast reject for ASCII non-punctuation boundaries (most span pairs!).
			if lastB < 0x80 && !cslPunctTable[lastB] {
				continue
			}
			j := i + 1
			if hasEmpty {
				j = nextNonEmptySpan(spans, i+1)
				if j < 0 {
					break
				}
			} else if spans[j].text == "" {
				hasEmpty = true
				j = nextNonEmptySpan(spans, j+1)
				if j < 0 {
					break
				}
			}
			tj := spans[j].text
			firstB := tj[0]
			if firstB < 0x80 && !cslPunctTable[firstB] {
				continue
			}
			if spans[i].display != spans[j].display {
				continue
			}

			var lastR rune
			var lastSz int
			if lastB < 0x80 {
				lastR, lastSz = rune(lastB), 1
			} else {
				lastR, lastSz = utf8.DecodeLastRuneInString(ti)
			}
			var firstR rune
			var firstSz int
			if firstB < 0x80 {
				firstR, firstSz = rune(firstB), 1
			} else {
				firstR, firstSz = utf8.DecodeRuneInString(tj)
			}
			if !isCSLPunctRune(lastR) || !isCSLPunctRune(firstR) {
				continue
			}
			if !spans[j].fromAffix && !(lastR == '.' && firstR == '.') {
				continue
			}
			action := mergePunctAction(lastR, byte(firstR))
			switch action {
			case punctDropIncoming:
				spans[j].text = tj[firstSz:]
				if spans[j].text == "" {
					hasEmpty = true
				}
				pass2Changed = true
				i--
			case punctReplacePrev:
				spans[i].text = ti[:len(ti)-lastSz]
				if spans[i].text == "" {
					hasEmpty = true
				}
				pass2Changed = true
			}
		}

		// Only run a second iteration if Pass 2 mutated a span and quotes exist (which could
		// newly expose punctuation adjacent to a closing quote).
		if !pass2Changed || !hasQuote {
			break
		}
	}

	// Pass 3: Collapse accidental double spaces across span boundaries.
	for i := 0; i < n-1; i++ {
		ti := spans[i].text
		if ti == "" || ti[len(ti)-1] != ' ' {
			continue
		}
		j := i + 1
		if hasEmpty {
			j = nextNonEmptySpan(spans, i+1)
			if j < 0 {
				break
			}
		} else if spans[j].text == "" {
			hasEmpty = true
			j = nextNonEmptySpan(spans, j+1)
			if j < 0 {
				break
			}
		}
		tj := spans[j].text
		if tj[0] == ' ' && spans[i].display == spans[j].display {
			spans[j].text = strings.TrimLeft(tj, " ")
			if spans[j].text == "" {
				hasEmpty = true
			}
		}
	}

	if !hasEmpty {
		return spans
	}
	out := spans[:0]
	for _, s := range spans {
		if s.text != "" {
			out = append(out, s)
		}
	}
	return out
}

type punctAction int

const (
	punctKeepBoth punctAction = iota
	punctDropIncoming
	punctReplacePrev
)

func isCSLPunctRune(r rune) bool {
	return r == '.' || r == ',' || r == ';' || r == ':' || r == '!' || r == '?' ||
		r == '？' || r == '！' || r == '。'
}

// mergePunctAction implements the conventional CSL-processor punctuation
// deduplication and merging rules exercised by the CSL test suite's punctuation
// fixtures (punctuation_FullMontyQuotesIn / punctuation_FullMontyQuotesOut),
// plus full-width CJK terminal punctuation suppression (？., ！., 。.).
func mergePunctAction(prev rune, incoming byte) punctAction {
	switch incoming {
	case ':':
		switch prev {
		case ':', ';', '!', '?', '？', '！':
			return punctDropIncoming
		}
	case '.':
		switch prev {
		case ':', '.', ';', '!', '?', '？', '！', '。':
			return punctDropIncoming
		}
	case ';':
		switch prev {
		case ';':
			return punctDropIncoming
		}
	case '!':
		switch prev {
		case '!', '！':
			return punctDropIncoming
		case ':', ';':
			return punctReplacePrev
		}
	case '?':
		switch prev {
		case '?', '？':
			return punctDropIncoming
		case ':', ';':
			return punctReplacePrev
		}
	case ',':
		switch prev {
		case ',':
			return punctDropIncoming
		}
	}
	return punctKeepBoth
}

func mergePunctActionOutsideQuote(prevInsideQuote rune, incoming byte) punctAction {
	switch incoming {
	case '.':
		if prevInsideQuote == '.' || prevInsideQuote == '!' || prevInsideQuote == '?' ||
			prevInsideQuote == '？' || prevInsideQuote == '！' || prevInsideQuote == '。' {
			return punctDropIncoming
		}
	case '!':
		if prevInsideQuote == '!' || prevInsideQuote == '！' {
			return punctDropIncoming
		}
	case '?':
		if prevInsideQuote == '?' || prevInsideQuote == '？' {
			return punctDropIncoming
		}
	case ',':
		if prevInsideQuote == ',' {
			return punctDropIncoming
		}
	case ';':
		if prevInsideQuote == ';' {
			return punctDropIncoming
		}
	case ':':
		if prevInsideQuote == ':' || prevInsideQuote == ';' || prevInsideQuote == '!' || prevInsideQuote == '?' {
			return punctDropIncoming
		}
	}
	return punctKeepBoth
}

func nextNonEmptySpan(spans []flatSpan, start int) int {
	for k := start; k < len(spans); k++ {
		if spans[k].text != "" {
			return k
		}
	}
	return -1
}

func endsWithClosingQuote(s, closeQ, closeIn string) bool {
	return (closeQ != "" && strings.HasSuffix(s, closeQ)) ||
		(closeIn != "" && strings.HasSuffix(s, closeIn))
}

func stripTrailingQuotes(s, closeQ, closeIn string) (prefix, quotes string) {
	rem := s
	for {
		if closeQ != "" && strings.HasSuffix(rem, closeQ) {
			rem = strings.TrimSuffix(rem, closeQ)
			continue
		}
		if closeIn != "" && strings.HasSuffix(rem, closeIn) {
			rem = strings.TrimSuffix(rem, closeIn)
			continue
		}
		break
	}
	return rem, s[len(rem):]
}

func findPunctBeforeTrailingQuotes(spans []flatSpan, idx int, closeQ, closeIn string) (int, rune) {
	for k := idx; k >= 0; k-- {
		if spans[k].text == "" {
			continue
		}
		rem, _ := stripTrailingQuotes(spans[k].text, closeQ, closeIn)
		if rem != "" {
			r, _ := utf8.DecodeLastRuneInString(rem)
			return k, r
		}
	}
	return -1, 0
}

func replaceLastNonQuoteRune(spans []flatSpan, idx int, closeQ, closeIn string, repl byte) {
	if idx < 0 || idx >= len(spans) {
		return
	}
	rem, q := stripTrailingQuotes(spans[idx].text, closeQ, closeIn)
	if rem == "" {
		return
	}
	_, sz := utf8.DecodeLastRuneInString(rem)
	spans[idx].text = rem[:len(rem)-sz] + string(repl) + q
}

func insertBeforeTrailingQuotes(spans []flatSpan, idx int, closeQ, closeIn string, ins string) {
	// Walk backwards over spans that consist solely of closing quotes so punctuation
	// moves inside BOTH inner and outer quotes (e.g. “This is ‘The One.’”!).
	k := idx
	for k > 0 {
		rem, _ := stripTrailingQuotes(spans[k].text, closeQ, closeIn)
		if rem != "" {
			break
		}
		// Check if previous non-empty span also ends with a closing quote.
		p := k - 1
		for p >= 0 && spans[p].text == "" {
			p--
		}
		if p < 0 || !endsWithClosingQuote(spans[p].text, closeQ, closeIn) {
			break
		}
		k = p
	}
	rem, q := stripTrailingQuotes(spans[k].text, closeQ, closeIn)
	spans[k].text = rem + ins + q
}

func displayOpenTag(d csl.Display) string {
	switch d {
	case csl.DisplayBlock:
		return `<div class="csl-block">`
	case csl.DisplayLeftMargin:
		return `<div class="csl-left-margin">`
	case csl.DisplayRightInline:
		return `<div class="csl-right-inline">`
	case csl.DisplayIndent:
		return `<div class="csl-indent">`
	default:
		return ""
	}
}
func spansHaveDisplay(spans []flatSpan) bool {
	for i := range spans {
		if displayOpenTag(spans[i].display) != "" {
			return true
		}
	}
	return false
}

func (r Rendered) renderHTML(secondFieldAlign bool) string {
	var spanBuf [32]flatSpan
	spans := r.flattenInto(spanBuf[:0], true)
	return r.renderHTMLFromSpans(spans, secondFieldAlign)
}

func (r Rendered) renderHTMLFromSpans(spans []flatSpan, secondFieldAlign bool) string {
	if len(spans) == 0 {
		return ""
	}
	hasDisplay := spansHaveDisplay(spans)
	if !hasDisplay && !secondFieldAlign {
		return renderSpansHTML(spans)
	}
	if secondFieldAlign && !hasDisplay {
		return r.renderSecondFieldAlignHTML()
	}

	var sb strings.Builder
	var prevDisp csl.Display
	i := 0
	for i < len(spans) {
		disp := spans[i].display
		if displayOpenTag(disp) == "" {
			disp = ""
		}
		j := i + 1
		for j < len(spans) {
			nextDisp := spans[j].display
			if displayOpenTag(nextDisp) == "" {
				nextDisp = ""
			}
			if nextDisp != disp {
				break
			}
			j++
		}
		inner := renderSpansHTML(spans[i:j])
		if openTag := displayOpenTag(disp); openTag != "" {
			if sb.Len() > 0 && prevDisp != "" && !(prevDisp == csl.DisplayLeftMargin && disp == csl.DisplayRightInline) {
				sb.WriteByte('\n')
			}
			sb.WriteString(openTag)
			sb.WriteString(inner)
			sb.WriteString(`</div>`)
		} else {
			sb.WriteString(inner)
		}
		prevDisp = disp
		i = j
	}
	return sb.String()
}

func (r Rendered) renderSecondFieldAlignHTML() string {
	if len(r.Nodes) == 0 {
		return ""
	}
	// Find first non-empty top-level node.
	firstIdx := -1
	for i := range r.Nodes {
		if !nodesEmpty([]Node{r.Nodes[i]}) {
			firstIdx = i
			break
		}
	}
	if firstIdx < 0 {
		return ""
	}
	left := r
	left.Nodes = []Node{r.Nodes[firstIdx]}
	right := r
	right.Nodes = r.Nodes[firstIdx+1:]

	var leftBuf [16]flatSpan
	var rightBuf [32]flatSpan
	leftSpans := left.flattenInto(leftBuf[:0], true)
	rightSpans := right.flattenInto(rightBuf[:0], true)

	var sb strings.Builder
	sb.Grow(160)
	sb.WriteString(`<div class="csl-left-margin">`)
	writeSpansHTML(&sb, leftSpans)
	sb.WriteString(`</div>`)
	if len(rightSpans) > 0 {
		sb.WriteString(`<div class="csl-right-inline">`)
		writeSpansHTML(&sb, rightSpans)
		sb.WriteString(`</div>`)
	}
	return sb.String()
}

// renderSpansHTML emits properly nested HTML tags by diffing each span's tag stack
// against the currently open tag stack (preserving true flip-flop nesting like
// `<i>One <span style="font-style:normal;">Two <i>Three</i></span> Four</i>`).
func renderSpansHTML(spans []flatSpan) string {
	if len(spans) == 0 {
		return ""
	}
	totalLen := 0
	for i := range spans {
		totalLen += len(spans[i].text)
	}
	var sb strings.Builder
	sb.Grow(totalLen + 32)
	writeSpansHTML(&sb, spans)
	return sb.String()
}

func writeSpansHTML(sb *strings.Builder, spans []flatSpan) {
	if len(spans) == 0 {
		return
	}
	var stackBuf [8]htmlTag
	openStack := stackBuf[:0]

	for i := range spans {
		s := &spans[i]
		if s.text == "" {
			continue
		}
		// Find common prefix length between openStack and s.tags.
		common := 0
		for common < len(openStack) && common < len(s.tags) && openStack[common] == s.tags[common] {
			common++
		}
		// Close tags down to common prefix (LIFO).
		for k := len(openStack) - 1; k >= common; k-- {
			sb.WriteString(openStack[k].close)
		}
		openStack = openStack[:common]
		// Open new tags from common to len(s.tags).
		for k := common; k < len(s.tags); k++ {
			sb.WriteString(s.tags[k].open)
			openStack = append(openStack, s.tags[k])
		}
		writeEscapedHTML(sb, s.text)
	}
	for k := len(openStack) - 1; k >= 0; k-- {
		sb.WriteString(openStack[k].close)
	}
}

// unicodeSuperscripts maps Unicode superscript / modifier characters to their HTML <sup>...</sup> base forms
// per CSL 1.0.2 / citeproc conventions.
var unicodeSuperscripts = map[rune]string{
	'ª': "a", '²': "2", '³': "3", '¹': "1", 'º': "o",
	'ʰ': "h", 'ʱ': "ɦ", 'ʲ': "j", 'ʳ': "r", 'ʴ': "ɹ", 'ʵ': "ɻ", 'ʶ': "ʁ", 'ʷ': "w", 'ʸ': "y",
	'ˠ': "ɣ", 'ˡ': "l", 'ˢ': "s", 'ˣ': "x", 'ˤ': "ʕ",
	'ᴬ': "A", 'ᴭ': "Æ", 'ᴮ': "B", 'ᴰ': "D", 'ᴱ': "E", 'ᴲ': "Ǝ", 'ᴳ': "G", 'ᴴ': "H", 'ᴵ': "I",
	'ᴶ': "J", 'ᴷ': "K", 'ᴸ': "L", 'ᴹ': "M", 'ᴺ': "N", 'ᴼ': "O", 'ᴽ': "Ȣ", 'ᴾ': "P", 'ᴿ': "R",
	'ᵀ': "T", 'ᵁ': "U", 'ᵂ': "W", 'ᵃ': "a", 'ᵄ': "ɐ", 'ᵅ': "ɑ", 'ᵆ': "ᴂ", 'ᵇ': "b", 'ᵈ': "d",
	'ᵉ': "e", 'ᵊ': "ə", 'ᵋ': "ɛ", 'ᵌ': "ɜ", 'ᵍ': "g", 'ᵏ': "k", 'ᵐ': "m", 'ᵑ': "ŋ", 'ᵒ': "o",
	'ᵓ': "ɔ", 'ᵔ': "ᴖ", 'ᵕ': "ᴗ", 'ᵖ': "p", 'ᵗ': "t", 'ᵘ': "u", 'ᵙ': "ᴝ", 'ᵚ': "ɯ", 'ᵛ': "v",
	'ᵜ': "ᴥ", 'ᵝ': "β", 'ᵞ': "γ", 'ᵟ': "δ", 'ᵠ': "φ", 'ᵡ': "χ",
	'⁰': "0", 'ⁱ': "i", '⁴': "4", '⁵': "5", '⁶': "6", '⁷': "7", '⁸': "8", '⁹': "9",
	'⁺': "+", '⁻': "−", '⁼': "=", '⁽': "(", '⁾': ")", 'ⁿ': "n",
	'℠': "SM", '™': "TM",
	'㆒': "一", '㆓': "二", '㆔': "三", '㆕': "四", '㆖': "上", '㆗': "中", '㆘': "下",
	'㆙': "甲", '㆚': "乙", '㆛': "丙", '㆜': "丁", '㆝': "天", '㆞': "地", '㆟': "人",
	'ˀ': "ʔ", 'ˁ': "ʕ", 'ۥ': "و", 'ۦ': "ي",
}

func writeEscapedHTML(sb *strings.Builder, s string) {
	// Fast path: pure ASCII with no '&', '<', '>' needs no escaping or superscript lookup.
	start := 0
	for i := 0; i < len(s); {
		b := s[i]
		if b < 0x80 {
			switch b {
			case '&':
				if i > start {
					sb.WriteString(s[start:i])
				}
				sb.WriteString("&amp;")
				i++
				start = i
			case '<':
				if i > start {
					sb.WriteString(s[start:i])
				}
				sb.WriteString("&lt;")
				i++
				start = i
			case '>':
				if i > start {
					sb.WriteString(s[start:i])
				}
				sb.WriteString("&gt;")
				i++
				start = i
			default:
				i++
			}
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if base, ok := unicodeSuperscripts[r]; ok {
			if i > start {
				sb.WriteString(s[start:i])
			}
			sb.WriteString("<sup>")
			sb.WriteString(base)
			sb.WriteString("</sup>")
			i += sz
			start = i
		} else {
			i += sz
		}
	}
	if start < len(s) {
		sb.WriteString(s[start:])
	}
}

// parseRichText parses CSL-JSON inline formatting markup (<i>, <b>, <sup>, <sub>,
// <sc>, <span style="font-variant:small-caps;">, <span class="nocase">,
// <span class="nodecor">) and paired straight/curly quotes into structured Nodes.
func parseRichText(s string) []Node {
	return appendRichText(nil, s)
}

func hasRichTextTrigger(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '<' || b == '"' || b == '\'' {
			return true
		}
		// Match opening curly quotes U+2018 (‘ = E2 80 98) and U+201C (“ = E2 80 9C).
		if b == 0xE2 && i+2 < len(s) && s[i+1] == 0x80 && (s[i+2] == 0x98 || s[i+2] == 0x9C) {
			return true
		}
	}
	return false
}

func appendRichText(dst []Node, s string) []Node {
	if s == "" {
		return dst
	}
	if !hasRichTextTrigger(s) {
		return append(dst, Node{Kind: NodeText, Text: s})
	}
	return append(dst, parseRichTextRecursive(s, false)...)
}

func parseRichTextRecursive(s string, inNoCase bool) []Node {
	var rawNodes []Node
	i := 0
	for i < len(s) {
		if s[i] == '<' {
			if tag, inner, endIdx, ok := matchInlineTag(s, i); ok {
				child := buildInlineTagNode(tag, inner, inNoCase)
				if len(child.Children) > 0 {
					rawNodes = append(rawNodes, child)
				}
				i = endIdx
				continue
			}
		}
		start := i
		i++
		for i < len(s) && s[i] != '<' {
			i++
		}
		rawNodes = append(rawNodes, Node{Kind: NodeText, Text: s[start:i], NoCase: inNoCase})
	}
	return groupInlineQuotes(rawNodes, inNoCase)
}

func buildInlineTagNode(tag, inner string, inNoCase bool) Node {
	child := Node{Kind: NodeGroup, NoCase: inNoCase}
	childNoCase := inNoCase
	switch tag {
	case "i":
		child.Formatting.FontStyle = "italic"
	case "b":
		child.Formatting.FontWeight = "bold"
	case "sup":
		child.Formatting.VerticalAlign = "sup"
	case "sub":
		child.Formatting.VerticalAlign = "sub"
	case "sc":
		child.Formatting.FontVariant = "small-caps"
	case "nocase":
		child.NoCase = true
		childNoCase = true
	case "nodecor":
		child.noDecor = true
	}
	child.Children = parseRichTextRecursive(inner, childNoCase)
	return child
}

type quoteFragKind uint8

const (
	fragNode quoteFragKind = iota
	fragQuote
)

type quoteFrag struct {
	text    string
	nodeIdx int32 // >= 0: index into original nodes[] slice; -1: text or quote fragment
	q       rune
	prevR   rune
	nextR   rune
	kind    quoteFragKind
	noCase  bool
}

func countQuoteRunes(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '"' || b == '\'' {
			n++
		} else if b == 0xE2 && i+2 < len(s) && s[i+1] == 0x80 && (s[i+2] == 0x98 || s[i+2] == 0x99 || s[i+2] == 0x9C || s[i+2] == 0x9D) {
			n++
			i += 2
		}
	}
	return n
}

func hasQuoteChar(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '"' || b == '\'' {
			return true
		}
		if b == 0xE2 && i+2 < len(s) && s[i+1] == 0x80 && (s[i+2] == 0x98 || s[i+2] == 0x99 || s[i+2] == 0x9C || s[i+2] == 0x9D) {
			return true
		}
	}
	return false
}

func isQuoteTokenRune(r rune) bool {
	return r == '"' || r == '\'' || r == '“' || r == '”' || r == '‘' || r == '’'
}

func firstRuneOfNode(n Node) rune {
	if n.Kind == NodeText {
		r, _ := utf8.DecodeRuneInString(n.Text)
		if r == utf8.RuneError {
			return 0
		}
		return r
	}
	for i := range n.Children {
		if r := firstRuneOfNode(n.Children[i]); r != 0 {
			return r
		}
	}
	return 0
}

func lastRuneOfNode(n Node) rune {
	if n.Kind == NodeText {
		r, _ := utf8.DecodeLastRuneInString(n.Text)
		if r == utf8.RuneError {
			return 0
		}
		return r
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		if r := lastRuneOfNode(n.Children[i]); r != 0 {
			return r
		}
	}
	return 0
}

// groupInlineQuotes groups paired straight ("...", '...') and curly (“...”, ‘...’)
// quotes across sibling rich-text nodes into structured NodeGroup{Quotes: true}
// subtrees while converting orphan straight apostrophes to U+2019 (’).
func groupInlineQuotes(nodes []Node, inNoCase bool) []Node {
	quoteCount := 0
	for i := range nodes {
		if nodes[i].Kind == NodeText {
			quoteCount += countQuoteRunes(nodes[i].Text)
		}
	}
	if quoteCount == 0 {
		return nodes
	}

	// Tokenize plain text nodes at candidate quote runes while keeping formatted NodeGroups intact.
	// Pre-size frags to avoid repeated slice doubling on large fields.
	frags := make([]quoteFrag, 0, len(nodes)+quoteCount*2+1)
	for ni := range nodes {
		n := &nodes[ni]
		if n.Kind != NodeText || !hasQuoteChar(n.Text) {
			frags = append(frags, quoteFrag{kind: fragNode, nodeIdx: int32(ni)})
			continue
		}
		start := 0
		for i := 0; i < len(n.Text); {
			r, sz := utf8.DecodeRuneInString(n.Text[i:])
			if isQuoteTokenRune(r) {
				if i > start {
					frags = append(frags, quoteFrag{
						kind:    fragNode,
						nodeIdx: -1,
						text:    n.Text[start:i],
						noCase:  n.NoCase,
					})
				}
				frags = append(frags, quoteFrag{kind: fragQuote, nodeIdx: -1, q: r})
				i += sz
				start = i
				continue
			}
			i += sz
		}
		if start < len(n.Text) {
			frags = append(frags, quoteFrag{
				kind:    fragNode,
				nodeIdx: -1,
				text:    n.Text[start:],
				noCase:  n.NoCase,
			})
		}
	}

	// Populate prevR / nextR context for each candidate quote fragment.
	fragLastRune := func(f *quoteFrag) rune {
		if f.kind == fragQuote {
			return f.q
		}
		if f.nodeIdx >= 0 {
			return lastRuneOfNode(nodes[f.nodeIdx])
		}
		r, _ := utf8.DecodeLastRuneInString(f.text)
		if r == utf8.RuneError {
			return 0
		}
		return r
	}
	fragFirstRune := func(f *quoteFrag) rune {
		if f.kind == fragQuote {
			return f.q
		}
		if f.nodeIdx >= 0 {
			return firstRuneOfNode(nodes[f.nodeIdx])
		}
		r, _ := utf8.DecodeRuneInString(f.text)
		if r == utf8.RuneError {
			return 0
		}
		return r
	}
	for i := range frags {
		if frags[i].kind != fragQuote {
			continue
		}
		if i > 0 {
			frags[i].prevR = fragLastRune(&frags[i-1])
		}
		if i+1 < len(frags) {
			frags[i].nextR = fragFirstRune(&frags[i+1])
		}
	}

	type openEntry struct {
		fragIdx int32
		closer  rune
		inner   bool
	}
	var stack []openEntry
	matchClose := make([]int32, len(frags))
	matchInner := make([]bool, len(frags))

	stackHasCloser := func(c rune) int {
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k].closer == c {
				return k
			}
		}
		return -1
	}

	matchedPairs := 0
	for i := range frags {
		if frags[i].kind != fragQuote {
			continue
		}
		q := frags[i].q
		prevR := frags[i].prevR
		nextR := frags[i].nextR

		switch q {
		case '“':
			if nextR != 0 && !unicode.IsSpace(nextR) {
				stack = append(stack, openEntry{fragIdx: int32(i), closer: '”', inner: false})
			}
		case '”':
			if k := stackHasCloser('”'); k >= 0 {
				open := stack[k]
				stack = stack[:k]
				matchClose[open.fragIdx] = int32(i)
				matchInner[open.fragIdx] = open.inner
				matchedPairs++
			}
		case '‘':
			if nextR != 0 && !unicode.IsSpace(nextR) {
				stack = append(stack, openEntry{fragIdx: int32(i), closer: '’', inner: true})
			}
		case '’':
			if k := stackHasCloser('’'); k >= 0 && prevR != 0 && !unicode.IsSpace(prevR) && (nextR == 0 || !unicode.IsLetter(nextR)) {
				open := stack[k]
				stack = stack[:k]
				matchClose[open.fragIdx] = int32(i)
				matchInner[open.fragIdx] = open.inner
				matchedPairs++
			}
		case '"':
			if k := stackHasCloser('"'); k >= 0 && int32(i) > stack[k].fragIdx+1 && prevR != 0 && !unicode.IsSpace(prevR) {
				open := stack[k]
				stack = stack[:k]
				matchClose[open.fragIdx] = int32(i)
				matchInner[open.fragIdx] = open.inner
				matchedPairs++
			} else if (prevR == 0 || isOpenQuotePredecessor(prevR)) && nextR != 0 && nextR != '"' && !unicode.IsSpace(nextR) {
				stack = append(stack, openEntry{fragIdx: int32(i), closer: '"', inner: false})
			}
		case '\'':
			// Contractions (letter'letter) and space-surrounded single quotes are apostrophes.
			if (unicode.IsLetter(prevR) && unicode.IsLetter(nextR)) ||
				(unicode.IsSpace(prevR) && unicode.IsSpace(nextR)) {
				continue
			}
			if k := stackHasCloser('\''); k >= 0 && int32(i) > stack[k].fragIdx+1 && prevR != 0 && !unicode.IsSpace(prevR) && (nextR == 0 || !unicode.IsLetter(nextR)) {
				open := stack[k]
				stack = stack[:k]
				matchClose[open.fragIdx] = int32(i)
				matchInner[open.fragIdx] = open.inner
				matchedPairs++
			} else if (prevR == 0 || isOpenQuotePredecessor(prevR)) && nextR != 0 && nextR != '\'' && !unicode.IsSpace(nextR) {
				stack = append(stack, openEntry{fragIdx: int32(i), closer: '\'', inner: false})
			}
		}
	}

	// Match citeproc-js top-level straight quote convention: when a field mixes
	// double ("/“) and straight single (') quote spans, the first matched outer
	// quote style claims outer quotes and the other style uses inner quotes
	// (e.g. `An undated "quoted" article about the 'Internet'` -> “quoted” / ‘Internet’).
	if matchedPairs > 1 {
		const (
			qNone   = 0
			qDouble = 1
			qSingle = 2
		)
		firstStyle := qNone
		for i := 0; i < len(frags); {
			if frags[i].kind == fragQuote && matchClose[i] > 0 {
				var style int
				switch frags[i].q {
				case '"', '“':
					style = qDouble
				case '\'':
					style = qSingle
				}
				if style != qNone {
					if firstStyle == qNone {
						firstStyle = style
					} else if style != firstStyle {
						matchInner[i] = true
					}
				}
				i = int(matchClose[i]) + 1
				continue
			}
			i++
		}
	}

	// Lazy backing slab for child slices of multi-node matched quote groups;
	// single-text quoted spans emit a flat NodeText directly with zero slab allocation.
	var childSlab []Node
	allocChildren := func(src []Node) []Node {
		n := len(src)
		if n == 0 {
			return nil
		}
		start := len(childSlab)
		if cap(childSlab)-start < n {
			newCap := cap(childSlab) * 2
			if newCap < n+8 {
				newCap = n + 8
			}
			childSlab = make([]Node, 0, newCap)
			start = 0
		}
		childSlab = childSlab[:start+n]
		out := childSlab[start : start+n : start+n]
		copy(out, src)
		return out
	}

	var buildRange func(lo, hi int, topLevel bool) []Node
	buildRange = func(lo, hi int, topLevel bool) []Node {
		var out []Node
		if topLevel {
			est := hi - lo - matchedPairs*2
			if est < 4 {
				est = 4
			}
			out = make([]Node, 0, est)
		}
		for i := lo; i < hi; {
			if frags[i].kind == fragQuote && matchClose[i] > 0 && int(matchClose[i]) < hi {
				end := int(matchClose[i])
				// Fast path for single plain-text quoted span: emit a flat NodeText
				// with Quotes: true directly (no NodeGroup wrapper or childSlab alloc).
				if i+2 == end && frags[i+1].kind == fragNode {
					if frags[i+1].nodeIdx < 0 {
						out = append(out, Node{
							Kind:            NodeText,
							Text:            frags[i+1].text,
							Quotes:          true,
							quoteFromInline: true,
							InnerQuote:      matchInner[i],
							NoCase:          frags[i+1].noCase || inNoCase,
						})
						i = end + 1
						continue
					}
					n := nodes[frags[i+1].nodeIdx]
					if n.Kind == NodeText && !n.Quotes {
						n.Quotes = true
						n.quoteFromInline = true
						n.InnerQuote = matchInner[i]
						if inNoCase {
							n.NoCase = true
						}
						out = append(out, n)
						i = end + 1
						continue
					}
				}
				var children []Node
				if i+2 == end && frags[i+1].kind == fragNode {
					var one [1]Node
					one[0] = nodes[frags[i+1].nodeIdx]
					children = allocChildren(one[:])
				} else {
					children = allocChildren(buildRange(i+1, end, false))
				}
				out = append(out, Node{
					Kind:            NodeGroup,
					Quotes:          true,
					quoteFromInline: true,
					InnerQuote:      matchInner[i],
					NoCase:          inNoCase,
					Children:        children,
				})
				i = end + 1
				continue
			}
			if frags[i].kind == fragQuote {
				r := frags[i].q
				if r == '\'' {
					r = '’'
				}
				out = appendMergedTextNode(out, string(r), inNoCase)
				i++
				continue
			}
			if frags[i].nodeIdx >= 0 {
				n := nodes[frags[i].nodeIdx]
				if n.Kind == NodeText && !n.Quotes && n.Formatting.IsEmpty() && !n.noDecor {
					out = appendMergedTextNode(out, n.Text, n.NoCase)
				} else {
					out = append(out, n)
				}
			} else {
				out = appendMergedTextNode(out, frags[i].text, frags[i].noCase)
			}
			i++
		}
		return out
	}

	return buildRange(0, len(frags), true)
}

func appendMergedTextNode(out []Node, txt string, nc bool) []Node {
	if txt == "" {
		return out
	}
	if len(out) > 0 {
		last := &out[len(out)-1]
		if last.Kind == NodeText && last.NoCase == nc && !last.Quotes && last.Formatting.IsEmpty() && !last.noDecor {
			last.Text += txt
			return out
		}
	}
	return append(out, Node{Kind: NodeText, Text: txt, NoCase: nc})
}

func matchInlineTag(s string, pos int) (kind string, inner string, endIdx int, ok bool) {
	rest := s[pos:]
	var openLen int
	var closeTag string
	switch {
	case strings.HasPrefix(rest, "<i>"):
		kind, openLen, closeTag = "i", 3, "</i>"
	case strings.HasPrefix(rest, "<b>"):
		kind, openLen, closeTag = "b", 3, "</b>"
	case strings.HasPrefix(rest, "<sup>"):
		kind, openLen, closeTag = "sup", 5, "</sup>"
	case strings.HasPrefix(rest, "<sub>"):
		kind, openLen, closeTag = "sub", 5, "</sub>"
	case strings.HasPrefix(rest, "<sc>"):
		kind, openLen, closeTag = "sc", 4, "</sc>"
	case strings.HasPrefix(rest, "<span "):
		gt := strings.IndexByte(rest, '>')
		if gt < 0 {
			return "", "", 0, false
		}
		openTag := rest[:gt+1]
		openLen = gt + 1
		closeTag = "</span>"
		switch {
		case strings.Contains(openTag, `font-variant:small-caps`) || strings.Contains(openTag, `font-variant: small-caps`):
			kind = "sc"
		case strings.Contains(openTag, `nocase`):
			kind = "nocase"
		case strings.Contains(openTag, `nodecor`):
			kind = "nodecor"
		default:
			return "", "", 0, false
		}
	default:
		return "", "", 0, false
	}

	openTagPrefix := "<" + strings.TrimPrefix(closeTag, "</")
	openTagPrefix = strings.TrimSuffix(openTagPrefix, ">")
	depth := 1
	search := pos + openLen
	for search < len(s) {
		nextClose := strings.Index(s[search:], closeTag)
		if nextClose < 0 {
			return "", "", 0, false
		}
		nextCloseAbs := search + nextClose
		nextOpen := -1
		if openTagPrefix == "<span" {
			if idx := strings.Index(s[search:nextCloseAbs], "<span "); idx >= 0 {
				nextOpen = search + idx
			}
		} else {
			if idx := strings.Index(s[search:nextCloseAbs], openTagPrefix+">"); idx >= 0 {
				nextOpen = search + idx
			}
		}
		if nextOpen >= 0 {
			depth++
			search = nextOpen + len(openTagPrefix) + 1
			continue
		}
		depth--
		if depth == 0 {
			return kind, s[pos+openLen : nextCloseAbs], nextCloseAbs + len(closeTag), true
		}
		search = nextCloseAbs + len(closeTag)
	}
	return "", "", 0, false
}

func isOpenQuotePredecessor(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '(' || r == '[' || r == '{' || r == '—' || r == '–' || r == '“' || r == '"' || r == '\'' || r == '‘'
}
