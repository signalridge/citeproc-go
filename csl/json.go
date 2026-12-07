package csl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Item represents a CSL-JSON bibliographic item.
type Item struct {
	ID      string
	Type    Kind
	Strings map[Variable]string
	Names   map[Variable][]Name
	Dates   map[Variable]*DateValue
}

// Name represents a person or institutional name in CSL-JSON.
type Name struct {
	Family              string `json:"family,omitempty"`
	Given               string `json:"given,omitempty"`
	DroppingParticle    string `json:"dropping-particle,omitempty"`
	NonDroppingParticle string `json:"non-dropping-particle,omitempty"`
	Suffix              string `json:"suffix,omitempty"`
	CommaSuffix         bool   `json:"comma-suffix,omitempty"`
	StaticOrdering      bool   `json:"static-ordering,omitempty"`
	Literal             string `json:"literal,omitempty"`
	ParseNames          bool   `json:"parse-names,omitempty"`
	IsInstitution       bool   `json:"isInstitution,omitempty"`
}

// DateValue represents a CSL-JSON date or date range.
type DateValue struct {
	DateParts [][]int // 1 or 2 date-part arrays: [year, month, day]
	Season    string
	Circa     bool
	Literal   string
	Raw       string
	EDTF      string
	// OpenEnd is true when a date range has an open end (e.g., "1999/" or [[1999], [0]]).
	OpenEnd bool
	// Parsed from Raw/EDTF if DateParts is empty.
	Start *DateComponents
	End   *DateComponents
}

// DateComponents holds structured date components for one endpoint of a date.
type DateComponents struct {
	Year    int
	HasYear bool
	Month   int // 1..12 (or 0 if absent; 21..24 in EDTF mapped to Season 1..4)
	Day     int // 1..31 (or 0 if absent)
	Season  int // 1..4 (Spring..Winter)
	Circa   bool
	Open    bool
}

// normalizeItemType maps common Crossref REST API CSL-JSON work types
// onto canonical CSL 1.0.2 item types while leaving all other types intact.
func normalizeItemType(raw string) Kind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "journal-article":
		return KindArticleJournal
	case "proceedings-article":
		return KindPaperConference
	case "book-chapter":
		return KindChapter
	case "dissertation":
		return KindThesis
	default:
		return Kind(raw)
	}
}

// ParseItems parses a CSL-JSON array of items (`[...]`) or a single CSL-JSON
// item object (`{...}`), such as a direct Crossref application/vnd.citationstyles.csl+json
// response.
func ParseItems(data []byte) ([]Item, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var it Item
		if err := it.UnmarshalJSON(trimmed); err != nil {
			return nil, fmt.Errorf("csl: parse item: %w", err)
		}
		return []Item{it}, nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, fmt.Errorf("csl: parse items: %w", err)
	}
	items := make([]Item, 0, len(raw))
	for i, r := range raw {
		var it Item
		if err := it.UnmarshalJSON(r); err != nil {
			return nil, fmt.Errorf("csl: parse item[%d]: %w", i, err)
		}
		items = append(items, it)
	}
	return items, nil
}

// UnmarshalJSON decodes a single CSL-JSON item object, normalizing legacy
// field aliases and parsing note cheater syntax when present.
func (it *Item) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	it.Strings = make(map[Variable]string)
	it.Names = make(map[Variable][]Name)
	it.Dates = make(map[Variable]*DateValue)
	var canonicalSet map[Variable]bool

	for k, v := range raw {
		if len(v) == 0 || string(v) == "null" {
			continue
		}
		if k == "id" {
			it.ID = decodeFlexString(v)
			continue
		}
		if k == "type" {
			it.Type = normalizeItemType(decodeFlexString(v))
			continue
		}
		vk := normalizeJSONKey(k)
		isCanonical := k == string(vk)
		if vk.IsName() {
			var names []Name
			if err := json.Unmarshal(v, &names); err == nil {
				if isCanonical || !canonicalSet[vk] {
					it.Names[vk] = names
					if isCanonical {
						if canonicalSet == nil {
							canonicalSet = make(map[Variable]bool)
						}
						canonicalSet[vk] = true
					}
				}
				continue
			}
		}
		if vk.IsDate() {
			var dv DateValue
			if err := json.Unmarshal(v, &dv); err == nil {
				if !dv.IsEmpty() && (isCanonical || !canonicalSet[vk]) {
					it.Dates[vk] = &dv
					if isCanonical {
						if canonicalSet == nil {
							canonicalSet = make(map[Variable]bool)
						}
						canonicalSet[vk] = true
					}
				}
				continue
			}
		}
		// Try string/number first, fall back to date/names if unknown key
		if s, ok := tryDecodeFlexString(v); ok {
			if s != "" && (isCanonical || !canonicalSet[vk]) {
				it.Strings[vk] = s
				if isCanonical {
					if canonicalSet == nil {
						canonicalSet = make(map[Variable]bool)
					}
					canonicalSet[vk] = true
				}
			}
			continue
		}
		// Could be a date object under a non-standard key
		var dv DateValue
		if err := json.Unmarshal(v, &dv); err == nil && (len(dv.DateParts) > 0 || dv.Raw != "" || dv.Literal != "" || dv.EDTF != "") {
			if isCanonical || !canonicalSet[vk] {
				it.Dates[vk] = &dv
				if isCanonical {
					if canonicalSet == nil {
						canonicalSet = make(map[Variable]bool)
					}
					canonicalSet[vk] = true
				}
			}
		}
	}

	// Parse CSL-JSON "note" cheater syntax (e.g. "{:original-date: 1999}" or "original-date: 1999")
	if note, ok := it.Strings[VarNote]; ok && note != "" {
		it.extractNoteCheaterFields(note)
	}

	// Derive page-first from page if page-first is absent.
	if _, hasPF := it.Strings[VarPageFirst]; !hasPF {
		if page, ok := it.Strings[VarPage]; ok && page != "" {
			if pf := extractFirstPage(page); pf != "" {
				it.Strings[VarPageFirst] = pf
			}
		}
	}

	return nil
}

// GetString returns the string value for variable v (handling CSL aliases and fallbacks).
func (it *Item) GetString(v Variable) (string, bool) {
	if s, ok := it.Strings[v]; ok && s != "" {
		return s, true
	}
	// Handle legacy/short aliases.
	switch v {
	case VarEvent:
		if s, ok := it.Strings[VarEventTitle]; ok && s != "" {
			return s, true
		}
	case VarEventTitle:
		if s, ok := it.Strings[VarEvent]; ok && s != "" {
			return s, true
		}
	}
	return "", false
}

// GetDate returns the date value for variable v.
func (it *Item) GetDate(v Variable) (*DateValue, bool) {
	if d, ok := it.Dates[v]; ok && d != nil && !d.IsEmpty() {
		return d, true
	}
	return nil, false
}

// GetNames returns the name slice for variable v.
func (it *Item) GetNames(v Variable) ([]Name, bool) {
	if ns, ok := it.Names[v]; ok && len(ns) > 0 {
		return ns, true
	}
	return nil, false
}

// HasVariable reports whether the item has a non-empty value for v.
func (it *Item) HasVariable(v Variable) bool {
	if v == VarEditorTranslator {
		ed, ok1 := it.Names[VarEditor]
		tr, ok2 := it.Names[VarTranslator]
		return ok1 && ok2 && len(ed) > 0 && namesEqual(ed, tr)
	}
	if v.IsName() {
		_, ok := it.GetNames(v)
		return ok
	}
	if v.IsDate() {
		_, ok := it.GetDate(v)
		return ok
	}
	_, ok := it.GetString(v)
	return ok
}

func namesEqual(a, b []Name) bool {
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

func normalizeJSONKey(k string) Variable {
	switch k {
	case "shortTitle":
		return VarTitleShort
	case "journalAbbreviation":
		return VarContainerTitleShort
	case "archive-location":
		return VarArchiveLocation
	case "archive-collection":
		return VarArchiveCollection
	case "archive_place":
		return VarArchivePlace
	case "doi":
		return VarDOI
	case "isbn":
		return VarISBN
	case "issn":
		return VarISSN
	case "pmcid":
		return VarPMCID
	case "pmid":
		return VarPMID
	case "url":
		return VarURL
	}
	return Variable(k)
}

func decodeFlexString(raw json.RawMessage) string {
	s, _ := tryDecodeFlexString(raw)
	return s
}

func tryDecodeFlexString(raw json.RawMessage) (string, bool) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, true
	}
	var num json.Number
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&num); err == nil && num != "" {
		// Ensure it was actually a JSON number and not an object/array/bool.
		trimmed := strings.TrimSpace(string(raw))
		if len(trimmed) > 0 && (trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9')) {
			return num.String(), true
		}
	}
	return "", false
}

// UnmarshalJSON decodes a CSL-JSON Name, accepting comma-suffix as bool, string, or int.
func (n *Name) UnmarshalJSON(data []byte) error {
	type rawName struct {
		Family              string          `json:"family"`
		Given               string          `json:"given"`
		DroppingParticle    string          `json:"dropping-particle"`
		NonDroppingParticle string          `json:"non-dropping-particle"`
		Suffix              string          `json:"suffix"`
		CommaSuffix         json.RawMessage `json:"comma-suffix"`
		StaticOrdering      json.RawMessage `json:"static-ordering"`
		Literal             string          `json:"literal"`
		ParseNames          json.RawMessage `json:"parse-names"`
		IsInstitution       json.RawMessage `json:"isInstitution"`
	}
	var rn rawName
	if err := json.Unmarshal(data, &rn); err != nil {
		return err
	}
	n.Family = rn.Family
	n.Given = rn.Given
	n.DroppingParticle = rn.DroppingParticle
	n.NonDroppingParticle = rn.NonDroppingParticle
	n.Suffix = rn.Suffix
	n.Literal = rn.Literal
	n.CommaSuffix = decodeFlexBool(rn.CommaSuffix)
	n.StaticOrdering = decodeFlexBool(rn.StaticOrdering)
	n.ParseNames = decodeFlexBool(rn.ParseNames)
	n.IsInstitution = decodeFlexBool(rn.IsInstitution)
	return nil
}

// UnmarshalJSON decodes a CSL-JSON DateValue (date-parts, raw, literal, edtf,
// season, circa, or a direct ISO/EDTF/raw string like "2020-03-15").
func (d *DateValue) UnmarshalJSON(data []byte) error {
	var rawStr string
	if err := json.Unmarshal(data, &rawStr); err == nil {
		rawStr = strings.TrimSpace(rawStr)
		if rawStr != "" {
			d.Raw = rawStr
			d.normalize()
		}
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	if v, ok := obj["literal"]; ok {
		d.Literal = decodeFlexString(v)
	}
	if v, ok := obj["raw"]; ok {
		d.Raw = decodeFlexString(v)
	}
	if v, ok := obj["edtf"]; ok {
		d.EDTF = decodeFlexString(v)
	}
	if v, ok := obj["season"]; ok {
		d.Season = decodeFlexString(v)
	}
	if v, ok := obj["circa"]; ok {
		d.Circa = decodeFlexBool(v)
	}
	if v, ok := obj["date-parts"]; ok {
		var rawOuter [][]json.RawMessage
		if err := json.Unmarshal(v, &rawOuter); err == nil {
			for _, inner := range rawOuter {
				var parts []int
				for _, elem := range inner {
					s := strings.TrimSpace(decodeFlexString(elem))
					if s == "" {
						continue
					}
					if n, err := strconv.Atoi(s); err == nil {
						parts = append(parts, n)
					} else if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && f >= -1e9 && f <= 1e9 {
						parts = append(parts, int(f))
					}
				}
				d.DateParts = append(d.DateParts, parts)
			}
		}
	}
	d.normalize()
	return nil
}

// IsEmpty reports whether the date holds no usable date information.
func (d *DateValue) IsEmpty() bool {
	return d == nil || (d.Start == nil && d.Literal == "" && d.Raw == "" && d.EDTF == "")
}

func (d *DateValue) normalize() {
	if len(d.DateParts) > 0 {
		if len(d.DateParts[0]) > 0 {
			d.Start = partsToComponents(d.DateParts[0], d.Season, d.Circa)
		}
		if len(d.DateParts) > 1 {
			if len(d.DateParts[1]) == 0 || (len(d.DateParts[1]) == 1 && d.DateParts[1][0] == 0) {
				d.OpenEnd = true
			} else {
				d.End = partsToComponents(d.DateParts[1], "", false)
			}
		}
		return
	}
	if d.EDTF != "" {
		d.parseRawOrEDTF(d.EDTF)
		return
	}
	if d.Raw != "" {
		d.parseRawOrEDTF(d.Raw)
		return
	}
}

func partsToComponents(parts []int, season string, circa bool) *DateComponents {
	if len(parts) == 0 {
		return nil
	}
	dc := &DateComponents{
		Year:    parts[0],
		HasYear: true,
		Circa:   circa,
	}
	if len(parts) >= 2 {
		m := parts[1]
		if m >= 21 && m <= 24 {
			dc.Season = m - 20
		} else if m >= 1 && m <= 12 {
			dc.Month = m
		}
	}
	if len(parts) >= 3 && parts[2] > 0 {
		dc.Day = parts[2]
	}
	if season != "" && dc.Season == 0 {
		if s := parseSeasonValue(season); s > 0 {
			dc.Season = s
		}
	}
	return dc
}

func parseSeasonValue(s string) int {
	ls := strings.ToLower(strings.TrimSpace(s))
	switch ls {
	case "1", "01", "21", "spring":
		return 1
	case "2", "02", "22", "summer":
		return 2
	case "3", "03", "23", "autumn", "fall":
		return 3
	case "4", "04", "24", "winter":
		return 4
	}
	if n, err := strconv.Atoi(ls); err == nil && n >= 1 && n <= 4 {
		return n
	}
	return 0
}

func (d *DateValue) parseRawOrEDTF(raw string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return
	}
	// Split ranges by "/" first (EDTF/ISO range).
	if strings.Contains(s, "/") {
		parts := strings.SplitN(s, "/", 2)
		st := parseSingleDateString(parts[0])
		enStr := strings.TrimSpace(parts[1])
		if st != nil {
			d.Start = st
			if st.Circa {
				d.Circa = true
			}
			if enStr == "" || enStr == ".." {
				d.OpenEnd = true
			} else if en := parseSingleDateString(enStr); en != nil {
				d.End = en
				if en.Circa {
					d.Circa = true
				}
			}
			applySeasonOverride(d)
			return
		}
	}
	// Try natural-language / numeric range like "1998-2000", "24-26 May 1999", "May 24-26, 1999", "May 1999 - June 2000".
	if st, en, open := parseNaturalDateRange(s); st != nil {
		d.Start = st
		d.End = en
		d.OpenEnd = open
		if st.Circa || (en != nil && en.Circa) {
			d.Circa = true
		}
		applySeasonOverride(d)
		return
	}
	// Fallback: treat raw string as literal.
	if d.Literal == "" {
		d.Literal = s
	}
}

func applySeasonOverride(d *DateValue) {
	if d.Season != "" && d.Start != nil && d.Start.Season == 0 {
		if s := parseSeasonValue(d.Season); s > 0 {
			d.Start.Season = s
		}
	}
}

func parseSingleDateString(s string) *DateComponents {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	circa := false
	if strings.HasSuffix(s, "~") || strings.HasSuffix(s, "?") {
		circa = true
		s = strings.TrimRight(s, "~?")
	}
	if strings.HasPrefix(strings.ToLower(s), "c.") || strings.HasPrefix(strings.ToLower(s), "ca.") || strings.HasPrefix(strings.ToLower(s), "circa ") {
		circa = true
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(s, "circa "), "ca."), "c."))
	}
	// ISO / EDTF format: [-]YYYY[-MM[-DD]]
	if dc := parseISODate(s); dc != nil {
		dc.Circa = dc.Circa || circa
		return dc
	}
	// Natural date like "May 1999", "24 May 1999", "May 24, 1999", "Spring 1999", "1999".
	if dc := parseNaturalSingleDate(s); dc != nil {
		dc.Circa = dc.Circa || circa
		return dc
	}
	return nil
}

func parseISODate(s string) *DateComponents {
	neg := false
	rest := s
	if strings.HasPrefix(rest, "-") {
		neg = true
		rest = rest[1:]
	}
	parts := strings.Split(rest, "-")
	if len(parts) < 1 || len(parts) > 3 {
		return nil
	}
	y, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil
	}
	if neg {
		y = -y
	}
	dc := &DateComponents{Year: y, HasYear: true}
	if len(parts) >= 2 {
		m, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil
		}
		if m >= 21 && m <= 24 {
			dc.Season = m - 20
		} else if m >= 1 && m <= 12 {
			dc.Month = m
		} else {
			return nil
		}
	}
	if len(parts) == 3 {
		day, err := strconv.Atoi(parts[2])
		if err != nil || day < 1 || day > 31 {
			return nil
		}
		dc.Day = day
	}
	return dc
}

var englishMonths = map[string]int{
	"jan": 1, "jan.": 1, "january": 1,
	"feb": 2, "feb.": 2, "february": 2,
	"mar": 3, "mar.": 3, "march": 3,
	"apr": 4, "apr.": 4, "april": 4,
	"may": 5, "may.": 5,
	"jun": 6, "jun.": 6, "june": 6,
	"jul": 7, "jul.": 7, "july": 7,
	"aug": 8, "aug.": 8, "august": 8,
	"sep": 9, "sep.": 9, "sept": 9, "sept.": 9, "september": 9,
	"oct": 10, "oct.": 10, "october": 10,
	"nov": 11, "nov.": 11, "november": 11,
	"dec": 12, "dec.": 12, "december": 12,
}

func parseNaturalSingleDate(s string) *DateComponents {
	clean := strings.ReplaceAll(s, ",", " ")
	fields := strings.Fields(clean)
	if len(fields) == 0 || len(fields) > 4 {
		return nil
	}
	dc := &DateComponents{}
	var nums []int
	bc := false
	for _, f := range fields {
		lf := strings.ToLower(f)
		if lf == "bc" || lf == "b.c." || lf == "bce" || lf == "b.c.e." {
			bc = true
			continue
		}
		if lf == "ad" || lf == "a.d." || lf == "ce" || lf == "c.e." {
			continue
		}
		if m, ok := englishMonths[lf]; ok {
			if dc.Month != 0 {
				return nil
			}
			dc.Month = m
			continue
		}
		if sn := parseSeasonName(lf); sn > 0 {
			if dc.Season != 0 {
				return nil
			}
			dc.Season = sn
			continue
		}
		n, err := strconv.Atoi(strings.TrimRight(f, "stndrh"))
		if err != nil {
			return nil
		}
		nums = append(nums, n)
	}
	if len(nums) == 1 {
		dc.Year = nums[0]
		dc.HasYear = true
	} else if len(nums) == 2 && dc.Month > 0 {
		// One is day (1..31), the other is year.
		if nums[0] <= 31 && nums[1] > 31 {
			dc.Day = nums[0]
			dc.Year = nums[1]
			dc.HasYear = true
		} else if nums[1] <= 31 && nums[0] > 31 {
			dc.Year = nums[0]
			dc.Day = nums[1]
			dc.HasYear = true
		} else {
			dc.Day = nums[0]
			dc.Year = nums[1]
			dc.HasYear = true
		}
	} else {
		return nil
	}
	if bc && dc.Year > 0 {
		dc.Year = -dc.Year
	}
	return dc
}

func parseSeasonName(s string) int {
	switch s {
	case "spring":
		return 1
	case "summer":
		return 2
	case "autumn", "fall":
		return 3
	case "winter":
		return 4
	}
	return 0
}

func parseNaturalDateRange(s string) (*DateComponents, *DateComponents, bool) {
	// Single ISO or natural date first.
	if dc := parseSingleDateString(s); dc != nil {
		return dc, nil, false
	}
	// Check " - " or "–" separated range.
	for _, sep := range []string{" - ", " – ", "–", "—"} {
		if idx := strings.Index(s, sep); idx >= 0 {
			left := strings.TrimSpace(s[:idx])
			right := strings.TrimSpace(s[idx+len(sep):])
			st := parseSingleDateString(left)
			if st != nil {
				if right == "" {
					return st, nil, true
				}
				if en := parseSingleDateString(right); en != nil {
					return st, en, false
				}
			}
		}
	}
	// Check "YYYY-YYYY" or "YYYY-" (open range).
	if strings.HasSuffix(s, "-") {
		if st := parseSingleDateString(strings.TrimSuffix(s, "-")); st != nil {
			return st, nil, true
		}
	}
	if idx := strings.IndexByte(s, '-'); idx > 0 {
		left := strings.TrimSpace(s[:idx])
		right := strings.TrimSpace(s[idx+1:])
		// Only treat as range if both sides look like 4-digit years (not ISO YYYY-MM).
		if len(left) == 4 && len(right) == 4 {
			if y1, err1 := strconv.Atoi(left); err1 == nil {
				if y2, err2 := strconv.Atoi(right); err2 == nil {
					return &DateComponents{Year: y1, HasYear: true}, &DateComponents{Year: y2, HasYear: true}, false
				}
			}
		}
	}
	return nil, nil, false
}

func decodeFlexBool(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s == "true" || s == "1"
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n != 0
	}
	return false
}

// extractNoteCheaterFields parses CSL-JSON "note" embedded variables such as
// "{:original-date: 1999}" or line-based "Original Date: 1999".
func (it *Item) extractNoteCheaterFields(note string) {
	var remaining []string
	lines := strings.Split(note, "\n")
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		// Bracket syntax: {:key: value}
		if strings.HasPrefix(trim, "{:") && strings.HasSuffix(trim, "}") {
			inner := trim[2 : len(trim)-1]
			if idx := strings.IndexByte(inner, ':'); idx > 0 {
				k := normalizeJSONKey(strings.TrimSpace(inner[:idx]))
				v := strings.TrimSpace(inner[idx+1:])
				it.applyCheaterField(k, v)
				continue
			}
		}
		// Plain "Key: value" line syntax (only for known CSL variables)
		if idx := strings.IndexByte(trim, ':'); idx > 0 {
			rawKey := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(trim[:idx]), " ", "-"))
			vk := normalizeJSONKey(rawKey)
			if isKnownCheaterVar(vk) {
				v := strings.TrimSpace(trim[idx+1:])
				it.applyCheaterField(vk, v)
				continue
			}
		}
		remaining = append(remaining, line)
	}
	cleaned := strings.TrimSpace(strings.Join(remaining, "\n"))
	if cleaned == "" {
		delete(it.Strings, VarNote)
	} else {
		it.Strings[VarNote] = cleaned
	}
}

func (it *Item) applyCheaterField(k Variable, v string) {
	if v == "" {
		return
	}
	if k.IsDate() {
		if _, exists := it.Dates[k]; !exists {
			dv := &DateValue{Raw: v}
			dv.normalize()
			it.Dates[k] = dv
		}
		return
	}
	if k.IsName() {
		if _, exists := it.Names[k]; !exists {
			parts := strings.SplitN(v, "||", 2)
			if len(parts) == 2 {
				it.Names[k] = append(it.Names[k], Name{Family: strings.TrimSpace(parts[0]), Given: strings.TrimSpace(parts[1])})
			} else {
				it.Names[k] = append(it.Names[k], Name{Literal: v})
			}
		}
		return
	}
	if _, exists := it.Strings[k]; !exists {
		it.Strings[k] = v
	}
}

func isKnownCheaterVar(v Variable) bool {
	if v.IsDate() || v.IsName() || v.IsNumber() {
		return true
	}
	switch v {
	case VarDOI, VarISBN, VarISSN, VarPMCID, VarPMID, VarURL, VarStatus,
		VarOriginalTitle, VarOriginalPublisher, VarOriginalPublisherPlace,
		VarEventPlace, VarEventTitle, VarEvent, VarJurisdiction, VarAuthority,
		VarGenre, VarMedium, VarLanguage, VarPublisher, VarPublisherPlace,
		VarCollectionTitle, VarContainerTitle, VarContainerTitleShort, VarTitleShort,
		VarArchive, VarArchiveLocation, VarArchiveCollection, VarArchivePlace,
		VarCallNumber, VarReferences, VarReviewedTitle, VarReviewedGenre,
		VarScale, VarSource, VarAnnote, VarAbstract, VarLicense, VarPartTitle, VarVolumeTitle:
		return true
	}
	return false
}

func extractFirstPage(page string) string {
	page = strings.TrimSpace(page)
	if page == "" {
		return ""
	}
	// Split on comma, semicolon, hyphen, en-dash, em-dash, ampersand, slash, whitespace.
	for i, r := range page {
		switch r {
		case '-', '–', '—', ',', ';', '&', ' ':
			if i > 0 {
				return strings.TrimSpace(page[:i])
			}
		}
	}
	return page
}
