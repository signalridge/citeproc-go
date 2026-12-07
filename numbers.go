package citeproc

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/signalridge/citeproc-go/csl"
)

// isNumericValue implements CSL 1.0.2 `is-numeric`:
// Content is considered numeric if it solely consists of numbers (with optional
// alphabetic prefixes/suffixes like "D2", "2b", "L2d", or lowercase Roman numerals),
// separated by commas, hyphens/en-dashes, or ampersands with optional spaces
// (e.g. "2nd" is TRUE, "2nd edition" and "TR-2020-01" are FALSE).
func isNumericValue(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	parts := parseNumberParts(s)
	if len(parts) == 0 || len(parts)%2 == 0 {
		return false
	}
	for i, p := range parts {
		if i%2 == 1 {
			if !p.isSep {
				return false
			}
			continue
		}
		if p.isSep || !isNumericToken(p.text) {
			return false
		}
	}
	return true
}

// isNumericToken reports whether a single whitespace-free token is numeric
// per CSL 1.0.2: either [letters]*[0-9]+[letters]* (with a single run of ASCII
// digits and no punctuation or spaces) or a valid lowercase Roman numeral.
func isNumericToken(tok string) bool {
	if tok == "" {
		return false
	}
	if isValidLowerRoman(tok) {
		return true
	}
	// State machine: 0 = optional letter prefix, 1 = digits, 2 = optional letter suffix.
	state := 0
	for _, r := range tok {
		if r >= '0' && r <= '9' {
			if state == 2 {
				return false // second digit run after letters (e.g. "US6285999B1")
			}
			state = 1
			continue
		}
		if unicode.IsLetter(r) {
			if state == 1 {
				state = 2
			}
			continue
		}
		return false
	}
	return state >= 1
}

// isValidLowerRoman reports whether s is a valid lowercase Roman numeral (1..3999).
func isValidLowerRoman(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	// Thousands: up to 3 'm'
	for n := 0; n < 3 && i < len(s) && s[i] == 'm'; n++ {
		i++
	}
	// Hundreds: cm | cd | d?c{0,3}
	if strings.HasPrefix(s[i:], "cm") || strings.HasPrefix(s[i:], "cd") {
		i += 2
	} else {
		if i < len(s) && s[i] == 'd' {
			i++
		}
		for n := 0; n < 3 && i < len(s) && s[i] == 'c'; n++ {
			i++
		}
	}
	// Tens: xc | xl | l?x{0,3}
	if strings.HasPrefix(s[i:], "xc") || strings.HasPrefix(s[i:], "xl") {
		i += 2
	} else {
		if i < len(s) && s[i] == 'l' {
			i++
		}
		for n := 0; n < 3 && i < len(s) && s[i] == 'x'; n++ {
			i++
		}
	}
	// Ones: ix | iv | v?i{0,3}
	if strings.HasPrefix(s[i:], "ix") || strings.HasPrefix(s[i:], "iv") {
		i += 2
	} else {
		if i < len(s) && s[i] == 'v' {
			i++
		}
		for n := 0; n < 3 && i < len(s) && s[i] == 'i'; n++ {
			i++
		}
	}
	return i == len(s)
}

func hasDigits(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// isPluralValue determines whether a number/page/locator variable value is plural
// for CSL <label plural="contextual">.
func isPluralValue(sc *styleContext, v csl.Variable, val string) bool {
	val = strings.TrimSpace(val)
	if val == "" {
		return false
	}
	// For number-of-pages and number-of-volumes: plural iff numeric value != 1.
	if v.IsNumberOf() {
		if n, err := strconv.Atoi(val); err == nil {
			return n != 1
		}
	}
	// Check localized "and" term between numbers (e.g., "213 and 235", "213 et 235").
	if sc != nil {
		andWord := sc.lookupTermOr(csl.TermAnd, csl.TermFormLong, false, "and")
		if andWord != "" && strings.Contains(val, " "+andWord+" ") {
			return true
		}
		if andWord != "and" && strings.Contains(val, " and ") {
			return true
		}
	}
	// For standard number variables (not page/locator), only numeric ranges/lists
	// are plural; identifiers like "TR-2020-01" or "GB/T 7714-2015" are singular.
	if v.IsNumber() && v != csl.VarPage && v != csl.VarLocator {
		if !isNumericValue(val) {
			return false
		}
		return len(parseNumberParts(val)) > 1
	}
	// Look for unescaped range/list delimiters: '-', '–', '—', ',', '&'
	escaped := false
	for i, r := range val {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == ',' || r == '&' || r == '–' || r == '—' {
			return true
		}
		if r == '-' && i > 0 && i < len(val)-1 {
			before := val[:i]
			after := val[i+1:]
			if hasDigits(before) && hasDigits(after) {
				return true
			}
			if isRomanNumeral(strings.TrimSpace(before)) && isRomanNumeral(strings.TrimSpace(after)) {
				return true
			}
		}
	}
	return false
}

func isRomanNumeral(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range strings.ToLower(s) {
		switch r {
		case 'i', 'v', 'x', 'l', 'c', 'd', 'm':
		default:
			return false
		}
	}
	return true
}

// formatNumberValue formats a CSL <number> element according to form ("numeric", "ordinal", "long-ordinal", "roman").
func formatNumberValue(sc *styleContext, val string, form string, variable csl.Variable) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}
	if form == "" {
		form = "numeric"
	}

	// Per CSL 1.0.2 (Number): if the value contains non-numeric content, render verbatim.
	if !isNumericValue(val) {
		return val
	}

	gender := sc.lookupTermGender(csl.Term(variable))
	rangeDelim := "–"
	if sc != nil && sc.pageRangeDelim != "" {
		rangeDelim = sc.pageRangeDelim
	}
	parts := parseNumberParts(val)
	var sb strings.Builder
	for _, p := range parts {
		if p.isSep {
			switch p.text {
			case "-", "–":
				sb.WriteString(rangeDelim)
			case ",":
				sb.WriteString(", ")
			case "&":
				sb.WriteString(" & ")
			default:
				sb.WriteString(p.text)
			}
			continue
		}
		if form == "numeric" {
			// Preserve original token verbatim (including leading zeros like "01",
			// prefixes/suffixes like "12a", and Roman numerals like "iv").
			sb.WriteString(p.text)
			continue
		}
		n, err := strconv.Atoi(p.text)
		if err != nil {
			sb.WriteString(p.text)
			continue
		}
		switch form {
		case "ordinal":
			sb.WriteString(sc.lookupOrdinal(n, gender, false))
		case "long-ordinal":
			sb.WriteString(sc.lookupOrdinal(n, gender, true))
		case "roman":
			if r := toRoman(n); r != "" {
				sb.WriteString(r)
			} else {
				sb.WriteString(p.text)
			}
		default:
			sb.WriteString(p.text)
		}
	}
	return sb.String()
}

type numPart struct {
	text  string
	isSep bool
}

func parseNumberParts(s string) []numPart {
	var out []numPart
	i := 0
	for i < len(s) {
		// Skip spaces.
		for i < len(s) && s[i] == ' ' {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] == ',' || s[i] == '-' || s[i] == '&' {
			out = append(out, numPart{text: string(s[i]), isSep: true})
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "–") {
			out = append(out, numPart{text: "–", isSep: true})
			i += len("–")
			continue
		}
		start := i
		for i < len(s) && s[i] != ',' && s[i] != '-' && s[i] != '&' && !strings.HasPrefix(s[i:], "–") {
			i++
		}
		tok := strings.TrimSpace(s[start:i])
		if tok != "" {
			out = append(out, numPart{text: tok})
		}
	}
	return out
}

func toRoman(n int) string {
	if n <= 0 || n >= 4000 {
		return ""
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

// formatPageRange formats a CSL `page` variable according to the style's page-range-format
// and locale's page-range-delimiter.
func formatPageRange(sc *styleContext, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	delim := sc.pageRangeDelim
	if delim == "" {
		delim = "–"
	}
	format := sc.style.PageRangeFormat
	andSym := sc.lookupTermOr(csl.TermAnd, csl.TermFormSymbol, false, "&")

	// Split comma-separated segments, and within each segment handle '&'-separated parts.
	segments := strings.Split(raw, ",")
	for idx, seg := range segments {
		trim := strings.TrimSpace(seg)
		var formatted string
		if strings.Contains(trim, "&") {
			ampParts := strings.Split(trim, "&")
			for ai, ap := range ampParts {
				ampParts[ai] = formatSinglePageSegment(strings.TrimSpace(ap), format, delim)
			}
			formatted = strings.Join(ampParts, " "+andSym+" ")
		} else {
			formatted = formatSinglePageSegment(trim, format, delim)
		}
		if idx == 0 {
			segments[idx] = formatted
		} else {
			segments[idx] = " " + formatted
		}
	}
	return strings.Join(segments, ",")
}

func formatSinglePageSegment(seg string, format csl.PageRangeFormat, delim string) string {
	if seg == "" {
		return ""
	}
	const escHyphen = "\x00"
	work := strings.ReplaceAll(seg, `\-`, escHyphen)
	var sep string
	pos := -1
	for _, candidate := range []string{"–", "--", "-"} {
		if idx := strings.Index(work, candidate); idx > 0 {
			left := strings.TrimSpace(work[:idx])
			right := strings.TrimSpace(work[idx+len(candidate):])
			if left != "" && right != "" {
				sep = candidate
				pos = idx
				break
			}
		}
	}
	if pos < 0 {
		return strings.ReplaceAll(work, escHyphen, "-")
	}
	left := strings.ReplaceAll(strings.TrimSpace(work[:pos]), escHyphen, "-")
	right := strings.ReplaceAll(strings.TrimSpace(work[pos+len(sep):]), escHyphen, "-")

	lp, ln, lok := splitPrefixNumber(left)
	rp, rn, rok := splitPrefixNumber(right)
	if !lok || !rok {
		// Roman numeral range like "i-ix" gets en-dash; non-numeric hyphenated words like "Michaelson-Morely" keep '-'.
		if isRomanNumeral(left) && isRomanNumeral(right) {
			return left + delim + right
		}
		return seg
	}

	// Prefix compatibility rules per CSL 1.0.2:
	if format == csl.PageRangeExpanded {
		if lp != rp || hasDigits(lp) {
			return left + "-" + right
		}
	} else {
		if rp != "" && rp != lp {
			return left + "-" + right
		}
	}

	fullEnd := rn
	if len(rn) < len(ln) {
		if lp != "" && rp == "" && len(rn) > 2 && len(rn) < len(ln) {
			return left + "-" + right
		}
		fullEnd = ln[:len(ln)-len(rn)] + rn
	}
	startNum, err1 := strconv.Atoi(ln)
	endNum, err2 := strconv.Atoi(fullEnd)
	if err1 != nil || err2 != nil || endNum < startNum {
		return left + "-" + right
	}

	var outRight string
	switch format {
	case "":
		outRight = rp + rn
	case csl.PageRangeExpanded:
		outRight = lp + fullEnd
	case csl.PageRangeMinimal:
		outRight = formatMinimalRange(ln, fullEnd, 1)
	case csl.PageRangeMinimalTwo:
		outRight = formatMinimalRange(ln, fullEnd, 2)
	case csl.PageRangeChicago, csl.PageRangeChicago15:
		outRight = formatChicagoRange(startNum, endNum, ln, fullEnd, false)
	case csl.PageRangeChicago16:
		outRight = formatChicagoRange(startNum, endNum, ln, fullEnd, true)
	default:
		outRight = rp + rn
	}
	return left + delim + outRight
}

// formatLocatorValue normalizes numeric ranges (e.g. "100 - 103", "367-368") inside a locator string
// using the locale's page-range-delimiter, and strips any leading embedded locator label if requested.
func formatLocatorValue(sc *styleContext, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	delim := sc.pageRangeDelim
	if delim == "" {
		delim = "–"
	}
	// Replace " - " or "-" between numbers/roman numerals inside comma-separated locator clauses.
	parts := strings.Split(s, ",")
	for i, part := range parts {
		trim := strings.TrimSpace(part)
		formatted := replaceNumericHyphens(trim, delim)
		if i == 0 {
			parts[i] = formatted
		} else {
			parts[i] = " " + formatted
		}
	}
	return strings.Join(parts, ",")
}

func replaceNumericHyphens(s, delim string) string {
	// Look for "N - M" or "N-M" where both sides are numbers or Roman numerals
	// (possibly after a prefix word like "pp. 100-103" or "pp. iv-vi").
	var out strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '-' && i > 0 && i < len(s)-1 {
			// Skip spaces left and right.
			l := i - 1
			for l >= 0 && s[l] == ' ' {
				l--
			}
			r := i + 1
			for r < len(s) && s[r] == ' ' {
				r++
			}
			isRange := false
			if l >= 0 && r < len(s) && s[l] >= '0' && s[l] <= '9' && s[r] >= '0' && s[r] <= '9' {
				isRange = true
			} else if l >= 0 && r < len(s) {
				// Check for Roman numeral range (e.g. "iv-vi", "i - ix").
				lwStart := l
				for lwStart > 0 && s[lwStart-1] != ' ' && s[lwStart-1] != ',' && s[lwStart-1] != ';' {
					lwStart--
				}
				rwEnd := r
				for rwEnd < len(s) && s[rwEnd] != ' ' && s[rwEnd] != ',' && s[rwEnd] != ';' {
					rwEnd++
				}
				if isValidLowerRoman(strings.ToLower(s[lwStart:l+1])) && isValidLowerRoman(strings.ToLower(s[r:rwEnd])) {
					isRange = true
				}
			}
			if isRange {
				// Trim trailing spaces already written to out.
				cur := strings.TrimRight(out.String(), " ")
				out.Reset()
				out.WriteString(cur)
				out.WriteString(delim)
				i = r
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

// hasEmbeddedLocatorLabel reports whether a locator value already begins with a recognized
// locator label (e.g., "vol. 1, fol. 186" or "page: 666" or "p. 12").
func hasEmbeddedLocatorLabel(s string) (stripped string, embedded bool) {
	trim := strings.TrimSpace(s)
	low := strings.ToLower(trim)
	// Explicit "label: value" syntax (e.g. "page: 666").
	for _, pref := range []string{
		"page:", "p.:", "pp.:", "chapter:", "chap.:", "section:", "sec.:",
		"volume:", "vol.:", "folio:", "fol.:", "figure:", "fig.:", "line:", "note:",
	} {
		if strings.HasPrefix(low, pref) {
			return strings.TrimSpace(trim[len(pref):]), true
		}
	}
	// Abbreviated locator prefix followed by space + number (e.g. "vol. 1, fol. 186").
	for _, pref := range []string{
		"vol. ", "vols. ", "fol. ", "fols. ", "fig. ", "figs. ", "ch. ", "chap. ", "chaps. ",
		"sec. ", "secs. ", "para. ", "paras. ", "no. ", "nos. ", "bk. ", "pt. ", "p. ", "pp. ",
	} {
		if strings.HasPrefix(low, pref) {
			return trim, true
		}
	}
	return trim, false
}

func splitPrefixNumber(s string) (prefix, num string, ok bool) {
	if s == "" {
		return "", "", false
	}
	i := len(s)
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if i == len(s) {
		return "", "", false
	}
	return s[:i], s[i:], true
}

func formatMinimalRange(startStr, endStr string, minDigits int) string {
	if len(startStr) != len(endStr) {
		return endStr
	}
	// Find first differing digit index.
	diff := 0
	for diff < len(startStr) && startStr[diff] == endStr[diff] {
		diff++
	}
	keep := len(endStr) - diff
	if keep < minDigits {
		keep = minDigits
	}
	if keep >= len(endStr) {
		return endStr
	}
	return endStr[len(endStr)-keep:]
}

// formatChicagoRange implements Chicago Manual of Style 15th/16th edition page range rules:
//   - < 100: use all digits (3-10, 71-72, 96-117)
//   - 100 or multiples of 100: use all digits (100-104, 1100-1113)
//   - 101-109, 201-209, etc. (tens digit is 0): use changed part only (101-8, 808-33, 1103-4)
//   - 110-199, 210-299, etc.: use two digits unless more needed (321-28, 498-532, 1087-89, 1496-500)
//   - For 15th ed only: if 4-digit numbers where 3 digits change (e.g. 1496-1500), use all 4 digits!
func formatChicagoRange(start, end int, startStr, endStr string, chicago16 bool) string {
	if start < 100 || start%100 == 0 || len(startStr) != len(endStr) {
		return endStr
	}
	if (start % 100) < 10 {
		// 101-109, 201-209, 1101-1109: minimal (1 digit minimum)
		out := formatMinimalRange(startStr, endStr, 1)
		if !chicago16 && len(startStr) == 4 && len(out) == 3 {
			return endStr
		}
		return out
	}
	// 110-199, etc.: minimal-two (2 digits minimum)
	out := formatMinimalRange(startStr, endStr, 2)
	if !chicago16 && len(startStr) == 4 && len(out) == 3 {
		return endStr
	}
	return out
}
