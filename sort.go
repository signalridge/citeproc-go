package citeproc

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/signalridge/citeproc-go/csl"
)

// sortValue represents one evaluated CSL <key> for comparison.
type sortValue struct {
	empty    bool
	isNum    bool
	num      float64
	isDate   bool
	year     int
	month    int
	day      int
	hasEnd   bool
	endYear  int
	endMonth int
	endDay   int
	text     string
	raw      string // original text for secondary tie-breaking (case/diacritics)
	collKey  string // CSL-normalized Unicode sort text (punctuation/quotes stripped, letters/diacritics/CJK preserved) for WithCollator
}

// sortScratch holds reusable buffers across a batch of evalSortKey calls.
type sortScratch struct {
	rc        renderContext
	nodes     []Node
	groupSlab []Node
}

// evalSortKey evaluates a single CSL <key> for an item using reusable scratch buffers.
func evalSortKey(sc *styleContext, item *csl.Item, key csl.SortKey, citeNum int, citeLabel string, yearSuffix int, ctxNameOpts csl.InheritableNameOptions, scratch *sortScratch) (sortValue, error) {
	if key.Macro != "" {
		m := key.ResolvedMacro()
		if m == nil {
			m = sc.style.Macros[key.Macro]
		}
		if m == nil {
			return sortValue{empty: true}, nil
		}
		rc := &scratch.rc
		initRenderContext(rc, sc, item, modeSort)
		scratch.groupSlab = scratch.groupSlab[:0]
		rc.groupSlab = &scratch.groupSlab
		rc.nameOpts = ctxNameOpts
		rc.citeNum = citeNum
		rc.citeLabel = citeLabel
		// Per CSL 1.0.2, year-suffix is assigned from bibliography order and must
		// not leak into macro sort keys (otherwise a descending date macro key
		// would sort "2020b" before "2020a").
		rc.sortNamesMin = key.NamesMin
		rc.sortNamesUseFirst = key.NamesUseFirst
		rc.sortNamesUseLast = key.NamesUseLast
		// Per CSL 1.0.2: during sort macro evaluation, name-as-sort-order is forced to "all"
		// and formatting/affixes on layout don't apply.
		rc.nameOpts.NameAsSortOrder = "all"

		scratch.nodes = rc.appendElements(scratch.nodes[:0], m.Elements, "")
		if rc.evalErr != nil {
			return sortValue{empty: true}, rc.evalErr
		}
		stripSortNodeQuotes(scratch.nodes)
		r := Rendered{
			Nodes:       scratch.nodes,
			punctInQ:    sc.punctInQuote,
			OpenQuote:   sc.openQuote,
			CloseQuote:  sc.closeQuote,
			OpenInnerQ:  sc.openInnerQ,
			CloseInnerQ: sc.closeInnerQ,
		}
		txt := strings.TrimSpace(r.Plain())
		if txt == "" {
			return sortValue{empty: true}, nil
		}
		sv := makeSortValueFromText(txt)
		if sc.collator != nil && !sv.isNum && !sv.isDate {
			sv.collKey = normalizeCollatorText(sv.raw)
		}
		return sv, nil
	}

	v := key.Variable
	if v == "" {
		return sortValue{empty: true}, nil
	}

	// Citation number.
	if v == csl.VarCitationNumber {
		if citeNum > 0 {
			return sortValue{isNum: true, num: float64(citeNum), text: strconv.Itoa(citeNum)}, nil
		}
		if s, ok := item.GetString(v); ok {
			if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
				return sortValue{isNum: true, num: n, text: s}, nil
			}
		}
		return sortValue{empty: true}, nil
	}

	// Date variable: sort chronologically (supporting negative/BC years and range end tie-breaking!).
	if v.IsDate() {
		dv, ok := item.GetDate(v)
		if !ok || dv.IsEmpty() {
			return sortValue{empty: true}, nil
		}
		if dv.Start != nil && dv.Start.HasYear {
			m := dv.Start.Month
			if m == 0 && dv.Start.Season > 0 {
				m = dv.Start.Season * 3
			}
			sv := sortValue{
				isDate: true,
				year:   dv.Start.Year,
				month:  m,
				day:    dv.Start.Day,
			}
			if dv.End != nil && dv.End.HasYear {
				em := dv.End.Month
				if em == 0 && dv.End.Season > 0 {
					em = dv.End.Season * 3
				}
				sv.hasEnd = true
				sv.endYear = dv.End.Year
				sv.endMonth = em
				sv.endDay = dv.End.Day
			}
			return sv, nil
		}
		if dv.Literal != "" {
			sv := makeSortValueFromText(dv.Literal)
			if sc.collator != nil && !sv.isNum && !sv.isDate {
				sv.collKey = normalizeCollatorText(sv.raw)
			}
			return sv, nil
		}
		return sortValue{empty: true}, nil
	}

	// Name variable: format inverted sort string per CSL 1.0.2 name sort rules.
	if v.IsName() {
		names, ok := item.GetNames(v)
		if !ok || len(names) == 0 {
			return sortValue{empty: true}, nil
		}
		rc := &scratch.rc
		initRenderContext(rc, sc, item, modeSort)
		rc.sortNamesMin = key.NamesMin
		rc.sortNamesUseFirst = key.NamesUseFirst
		rc.sortNamesUseLast = key.NamesUseLast
		txt := formatNamesForSort(rc, names, key)
		if txt == "" {
			return sortValue{empty: true}, nil
		}
		sv := sortValue{text: normalizeSortText(txt), raw: txt}
		if sc.collator != nil {
			sv.collKey = normalizeCollatorText(txt)
		}
		return sv, nil
	}

	// Number / page / standard variable.
	var val string
	var ok bool
	if v == csl.VarYearSuffix && yearSuffix > 0 {
		val, ok = formatYearSuffix(yearSuffix), true
	} else if v == csl.VarCitationLabel && citeLabel != "" {
		val, ok = citeLabel, true
	} else {
		val, ok = item.GetString(v)
	}
	if !ok || strings.TrimSpace(val) == "" {
		return sortValue{empty: true}, nil
	}
	val = strings.TrimSpace(val)

	// Numeric variables sort numerically when leading number exists (e.g. volume, issue, page, edition).
	if v.IsNumber() {
		if n, rest, ok := extractLeadingNumber(val); ok {
			if rest == "" {
				return sortValue{isNum: true, num: float64(n), text: val, raw: val}, nil
			}
			return sortValue{isNum: true, num: float64(n), text: normalizeSortText(rest), raw: val}, nil
		}
	}

	sv := makeSortValueFromText(val)
	if sc.collator != nil && !sv.isNum && !sv.isDate {
		sv.collKey = normalizeCollatorText(sv.raw)
	}
	return sv, nil
}

func makeSortValueFromText(s string) sortValue {
	// Strip HTML-like tags if any remained.
	clean := stripInlineTags(s)
	clean = strings.TrimSpace(clean)
	if clean == "" {
		return sortValue{empty: true}
	}
	// Detect negative year or pure number rendered by a macro sort key.
	if n, ok := parsePureInt(clean); ok {
		return sortValue{isNum: true, num: float64(n), text: clean, raw: clean}
	}
	// Detect "NNN BC" / "NNN B.C." / "NNN AD" / "100BC-7-13" from macro-rendered dates.
	if y, m, d, ok := parseBCADDateText(clean); ok {
		return sortValue{isDate: true, year: y, month: m, day: d, text: clean, raw: clean}
	}
	return sortValue{text: normalizeSortText(clean), raw: clean}
}

func parsePureInt(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	i := 0
	if s[0] == '-' || s[0] == '+' {
		if len(s) == 1 {
			return 0, false
		}
		i = 1
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func parseBCADDateText(s string) (year, month, day int, ok bool) {
	// Fast reject: a BC/AD date must contain at least one ASCII digit.
	hasDigit := false
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			hasDigit = true
			break
		}
	}
	if !hasDigit {
		return 0, 0, 0, false
	}
	u := strings.ToUpper(strings.TrimSpace(s))
	// Split optional "-M-D" suffix after BC/AD era marker.
	var rest string
	eraPart := u
	for _, marker := range []string{" BC", " B.C.", " BCE", " B.C.E.", "BC", "BCE", " AD", " A.D.", " CE", " C.E.", "AD", "CE"} {
		if idx := strings.Index(u, marker); idx > 0 {
			numPart := strings.TrimSpace(u[:idx])
			if n, err := strconv.Atoi(numPart); err == nil && n > 0 {
				isBC := strings.Contains(marker, "B")
				if isBC {
					year = -n
				} else {
					year = n
				}
				rest = strings.TrimLeft(u[idx+len(marker):], "-/ ")
				ok = true
				break
			}
		}
	}
	if !ok {
		// Also handle "AD 54" or "AD54" prefix form.
		for _, pre := range []string{"AD ", "A.D. ", "CE ", "C.E. ", "AD"} {
			if strings.HasPrefix(eraPart, pre) {
				rem := strings.TrimSpace(eraPart[len(pre):])
				parts := strings.SplitN(rem, "-", 2)
				if n, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil && n > 0 {
					year = n
					if len(parts) == 2 {
						rest = parts[1]
					}
					ok = true
					break
				}
			}
		}
	}
	if !ok {
		return 0, 0, 0, false
	}
	if rest != "" {
		nums := strings.FieldsFunc(rest, func(r rune) bool { return r == '-' || r == '/' || r == ' ' })
		if len(nums) >= 1 {
			month, _ = strconv.Atoi(nums[0])
		}
		if len(nums) >= 2 {
			day, _ = strconv.Atoi(nums[1])
		}
	}
	return year, month, day, true
}

func formatNamesForSort(rc *renderContext, names []csl.Name, key csl.SortKey) string {
	limit := len(names)
	useLast := false
	if key.NamesMin != nil && key.NamesUseFirst != nil && len(names) >= *key.NamesMin && *key.NamesUseFirst < len(names) {
		limit = *key.NamesUseFirst
		if key.NamesUseLast != nil && *key.NamesUseLast && len(names) >= limit+2 {
			useLast = true
		}
	}
	demote := rc.sc.style.DemoteNonDroppingParticle
	if demote == "" {
		demote = csl.DemoteDisplayAndSort
	}
	var parts []string
	for i := 0; i < limit; i++ {
		parts = append(parts, formatOneNameForSort(names[i], demote))
	}
	if useLast {
		parts = append(parts, formatOneNameForSort(names[len(names)-1], demote))
	}
	return strings.Join(parts, " ")
}

func formatOneNameForSort(n csl.Name, demote csl.DemoteNonDroppingParticle) string {
	pn := parseNameParts(n)
	if pn.literal != "" {
		return pn.literal
	}
	if pn.isCJK {
		return pn.family + pn.given
	}
	if demote == csl.DemoteNever {
		fam := joinParticleAndFamily(pn.nonDroppingParticle, pn.family)
		return joinNonEmpty(" ", fam, pn.given, pn.droppingParticle, pn.suffix)
	}
	// sort-only or display-and-sort: demote non-dropping-particle behind family.
	return joinNonEmpty(" ", pn.family, pn.given, pn.droppingParticle, pn.nonDroppingParticle, pn.suffix)
}

// compareSortValues compares two evaluated sort keys according to dir.
// Per CSL 1.0.2: empty values ALWAYS sort AFTER non-empty values, regardless of direction!
func compareSortValues(a, b sortValue, dir csl.SortDirection, lang string, collator StringCollator) int {
	if a.empty && b.empty {
		return 0
	}
	if a.empty {
		return 1
	}
	if b.empty {
		return -1
	}

	var cmp int
	switch {
	case a.isDate && b.isDate:
		if a.year != b.year {
			cmp = cmpInt(a.year, b.year)
		} else if a.month != b.month {
			cmp = cmpInt(a.month, b.month)
		} else if a.day != b.day {
			cmp = cmpInt(a.day, b.day)
		} else if a.hasEnd != b.hasEnd {
			// A range (hasEnd) sorts after a point date (or before? Check CSL: point date < range with later end).
			if a.hasEnd {
				cmp = 1
			} else {
				cmp = -1
			}
		} else if a.hasEnd && b.hasEnd {
			if a.endYear != b.endYear {
				cmp = cmpInt(a.endYear, b.endYear)
			} else if a.endMonth != b.endMonth {
				cmp = cmpInt(a.endMonth, b.endMonth)
			} else {
				cmp = cmpInt(a.endDay, b.endDay)
			}
		}
	case a.isNum && b.isNum:
		if a.num < b.num {
			cmp = -1
		} else if a.num > b.num {
			cmp = 1
		} else {
			cmp = strings.Compare(a.text, b.text)
		}
	default:
		at := a.text
		if a.isDate && at == "" {
			at = fmt.Sprintf("%05d-%02d-%02d", a.year+10000, a.month, a.day)
		}
		bt := b.text
		if b.isDate && bt == "" {
			bt = fmt.Sprintf("%05d-%02d-%02d", b.year+10000, b.month, b.day)
		}
		if collator != nil {
			ar := a.collKey
			if ar == "" {
				if a.raw != "" {
					ar = normalizeCollatorText(a.raw)
				} else {
					ar = at
				}
			}
			br := b.collKey
			if br == "" {
				if b.raw != "" {
					br = normalizeCollatorText(b.raw)
				} else {
					br = bt
				}
			}
			cmp = collator(lang, ar, br)
			if cmp == 0 {
				cmp = compareAlphaNumeric(at, bt)
			}
		} else {
			cmp = compareAlphaNumeric(at, bt)
			if cmp == 0 {
				cmp = strings.Compare(a.raw, b.raw)
			}
		}
	}

	if dir == csl.SortDescending {
		return -cmp
	}
	return cmp
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// compareAlphaNumeric compares normalized strings with embedded numbers compared numerically
// (e.g. "page 2" < "page 10") so page/volume macro sorts work naturally.
func compareAlphaNumeric(a, b string) int {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		da := isASCIIDigit(a[ia])
		db := isASCIIDigit(b[ib])
		if da && db {
			ja := ia
			for ja < len(a) && isASCIIDigit(a[ja]) {
				ja++
			}
			jb := ib
			for jb < len(b) && isASCIIDigit(b[jb]) {
				jb++
			}
			na, _ := strconv.Atoi(a[ia:ja])
			nb, _ := strconv.Atoi(b[ib:jb])
			if na != nb {
				return cmpInt(na, nb)
			}
			ia, ib = ja, jb
			continue
		}
		if a[ia] != b[ib] {
			if a[ia] < b[ib] {
				return -1
			}
			return 1
		}
		ia++
		ib++
	}
	return cmpInt(len(a)-ia, len(b)-ib)
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func extractLeadingNumber(s string) (int, string, bool) {
	i := 0
	if len(s) > 0 && s[0] == '-' {
		i = 1
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return 0, "", false
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil {
		return 0, "", false
	}
	return n, strings.TrimSpace(s[i:]), true
}

func stripInlineTags(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	var sb strings.Builder
	inTag := false
	for i := 0; i < len(s); i++ {
		if s[i] == '<' {
			inTag = true
			continue
		}
		if s[i] == '>' {
			inTag = false
			continue
		}
		if !inTag {
			sb.WriteByte(s[i])
		}
	}
	return sb.String()
}

// stripSortNodeQuotes disables Quotes wrappers on rendered sort-macro nodes so
// quotation marks (including locale-specific quotes) never perturb sort order.
func stripSortNodeQuotes(nodes []Node) {
	for i := range nodes {
		nodes[i].Quotes = false
		if len(nodes[i].Children) > 0 {
			stripSortNodeQuotes(nodes[i].Children)
		}
	}
}

// normalizeCollatorText strips CSL sort-ignored punctuation and quotation marks
// while preserving letters, case, diacritics, and CJK/Unicode characters verbatim
// for external locale-aware collators (WithCollator).
func normalizeCollatorText(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	lastSpace := true
	for i := 0; i < len(s); {
		b := s[i]
		if b < 0x80 {
			i++
			switch b {
			case '"', '(', ')', '[', ']', '{', '}', ',', '.', ';', ':':
				continue
			case '\'', ' ', '\t', '\n', '\r', '\v', '\f':
				if !lastSpace {
					sb.WriteByte(' ')
					lastSpace = true
				}
				continue
			}
			lastSpace = false
			sb.WriteByte(b)
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		i += sz
		if r == '“' || r == '”' || r == '‘' || r == '«' || r == '»' || r == '„' || r == '‚' {
			continue
		}
		if r == '’' || unicode.IsSpace(r) {
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		lastSpace = false
		sb.WriteRune(r)
	}
	res := sb.String()
	if len(res) > 0 && res[len(res)-1] == ' ' {
		res = res[:len(res)-1]
	}
	return res
}

// normalizeSortText folds case, strips leading/embedded punctuation ignored in sorting,
// and folds common Latin diacritics (e.g. é -> e, ü -> u, ñ -> n, ø -> o, ß -> ss)
// for pure-Go Unicode-friendly sorting with zero external dependencies.
func normalizeSortText(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	lastSpace := true
	for i := 0; i < len(s); {
		b := s[i]
		if b < 0x80 {
			i++
			switch b {
			case '"', '(', ')', '[', ']', '{', '}', ',', '.', ';', ':':
				continue
			case '\'', ' ', '\t', '\n', '\r', '\v', '\f':
				if !lastSpace {
					sb.WriteByte(' ')
					lastSpace = true
				}
				continue
			}
			lastSpace = false
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			sb.WriteByte(b)
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		i += sz
		if r == '“' || r == '”' || r == '‘' {
			continue
		}
		if r == '’' || unicode.IsSpace(r) {
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		lastSpace = false
		writeFoldedSortRune(&sb, unicode.ToLower(r))
	}
	res := sb.String()
	if len(res) > 0 && res[len(res)-1] == ' ' {
		res = res[:len(res)-1]
	}
	return res
}

// writeFoldedSortRune writes the base collation key for r into sb without intermediate allocations.
func writeFoldedSortRune(sb *strings.Builder, r rune) {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą':
		sb.WriteByte('a')
	case 'æ':
		sb.WriteString("ae")
	case 'ç', 'ć', 'ĉ', 'ċ', 'č':
		sb.WriteByte('c')
	case 'ď', 'đ', 'ð':
		sb.WriteByte('d')
	case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě':
		sb.WriteByte('e')
	case 'ĝ', 'ğ', 'ġ', 'ģ':
		sb.WriteByte('g')
	case 'ĥ', 'ħ':
		sb.WriteByte('h')
	case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı':
		sb.WriteByte('i')
	case 'ĵ':
		sb.WriteByte('j')
	case 'ķ':
		sb.WriteByte('k')
	case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
		sb.WriteByte('l')
	case 'ñ', 'ń', 'ņ', 'ň':
		sb.WriteByte('n')
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő':
		sb.WriteByte('o')
	case 'œ':
		sb.WriteString("oe")
	case 'ŕ', 'ŗ', 'ř':
		sb.WriteByte('r')
	case 'ś', 'ŝ', 'ş', 'š', 'ș':
		sb.WriteByte('s')
	case 'ß':
		sb.WriteString("ss")
	case 'ţ', 'ť', 'ŧ', 'ț':
		sb.WriteByte('t')
	case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų':
		sb.WriteByte('u')
	case 'ŵ':
		sb.WriteByte('w')
	case 'ý', 'ÿ', 'ŷ':
		sb.WriteByte('y')
	case 'ź', 'ż', 'ž':
		sb.WriteByte('z')
	case 'þ':
		sb.WriteString("th")
	default:
		sb.WriteRune(r)
	}
}
