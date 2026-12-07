package citeproc

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/signalridge/citeproc-go/csl"
)

func dateIncludesYear(d *csl.Date) bool {
	if d.Form != "" {
		return d.DateParts == "" || datePartAllowed("year", d.DateParts)
	}
	if len(d.Parts) == 0 {
		return true
	}
	for _, p := range d.Parts {
		if p.Name == "year" {
			return true
		}
	}
	return false
}

// appendDate renders a CSL <date> element (localized or non-localized, single or range) into dst.
func (rc *renderContext) appendDate(dst []Node, d *csl.Date) []Node {
	rc.markVariableAttempted()
	if rc.isSuppressed(d.Variable) {
		return dst
	}
	dv, ok := rc.item.GetDate(d.Variable)
	if !ok || dv.IsEmpty() {
		return dst
	}

	// Literal date (no structured Start component): emit literal only when the
	// <date> element includes a year part (matching citeproc-js so styles that
	// render year and month-day in separate <date> elements do not print "in press" twice).
	if dv.Start == nil {
		if dv.Literal == "" || !dateIncludesYear(d) {
			return dst
		}
		rc.markVariableUsed(d.Variable)
		start := len(dst)
		dst = appendRichText(dst, dv.Literal)
		// Append implicit year-suffix if needed and this is issued date!
		if d.Variable == csl.VarIssued && rc.shouldInjectImplicitYearSuffix() {
			dst = append(dst, rc.renderImplicitYearSuffixNode())
		}
		return rc.wrapRange(dst, start, d.Formatting, d.Affixes, d.Display, d.TextCase, false, MetaDate)
	}

	// Resolve effective date parts and delimiter.
	var partsBuf [4]csl.DatePart
	var parts []csl.DatePart
	var delim string
	var outerFmt csl.Formatting
	var outerAffixes csl.Affixes
	var outerTC csl.TextCase

	if d.Form != "" {
		// Localized date: start with locale's <date form="..."> and overlay style's <date-part> overrides.
		locDate := rc.sc.lookupDate(d.Form)
		datePartsFilter := d.DateParts
		if datePartsFilter == "" {
			datePartsFilter = "year-month-day"
		}
		parts = partsBuf[:0]
		if locDate != nil {
			delim = locDate.Delimiter
			for _, lp := range locDate.Parts {
				if !datePartAllowed(lp.Name, datePartsFilter) {
					continue
				}
				merged := lp
				// Linear scan d.Parts (typically 0-3 items) instead of allocating a map.
				for _, ov := range d.Parts {
					if ov.Name == lp.Name {
						if ov.Form != "" {
							merged.Form = ov.Form
						}
						if ov.RangeDelimiter != nil {
							merged.RangeDelimiter = ov.RangeDelimiter
						}
						merged.Formatting = merged.Formatting.Merge(ov.Formatting)
						if ov.TextCase != "" {
							merged.TextCase = ov.TextCase
						}
						if ov.StripPeriods {
							merged.StripPeriods = true
						}
						break
					}
				}
				parts = append(parts, merged)
			}
		} else {
			// Fallback if locale has no date definition.
			if datePartAllowed("year", datePartsFilter) {
				parts = append(parts, csl.DatePart{Name: "year"})
			}
			if datePartAllowed("month", datePartsFilter) {
				parts = append(parts, csl.DatePart{Name: "month"})
			}
			if datePartAllowed("day", datePartsFilter) {
				parts = append(parts, csl.DatePart{Name: "day"})
			}
			delim = " "
		}
		if d.Delimiter != "" && locDate == nil {
			delim = d.Delimiter
		}
		outerFmt = d.Formatting
		outerAffixes = d.Affixes
		outerTC = d.TextCase
	} else {
		// Non-localized date: use style's explicit <date-part> children.
		parts = d.Parts
		delim = d.Delimiter
		outerFmt = d.Formatting
		outerAffixes = d.Affixes
		outerTC = d.TextCase
	}

	start := len(dst)
	if dv.End != nil {
		dst = rc.appendDateRange(dst, d.Variable, dv.Start, dv.End, dv.Circa, parts, delim, d.Form != "")
	} else {
		dst = rc.appendSingleDate(dst, d.Variable, dv.Start, dv.Circa, dv.OpenEnd, parts, delim, d.Form != "")
	}
	if len(dst) == start {
		return dst
	}
	rc.markVariableUsed(d.Variable)
	return rc.wrapRange(dst, start, outerFmt, outerAffixes, d.Display, outerTC, false, MetaDate)
}

func datePartAllowed(name, filter string) bool {
	switch filter {
	case "year":
		return name == "year"
	case "year-month":
		return name == "year" || name == "month"
	default:
		return true
	}
}

func (rc *renderContext) appendSingleDate(dst []Node, v csl.Variable, dc *csl.DateComponents, circa, openEnd bool, parts []csl.DatePart, delim string, localized bool) []Node {
	// Filter parts that actually have data in dc.
	var activeBuf [4]csl.DatePart
	active := activeBuf[:0]
	for _, p := range parts {
		if hasDatePartValue(dc, p.Name) {
			active = append(active, p)
		}
	}
	if len(active) == 0 {
		return dst
	}

	for i, p := range active {
		if i > 0 && delim != "" {
			dst = append(dst, Node{Kind: NodeText, Text: delim, fromAffix: true, Meta: MetaDelimiter})
		}
		eff := p
		if localized {
			if i == 0 {
				if strings.HasPrefix(eff.Affixes.Prefix, " ") {
					eff.Affixes.Prefix = strings.TrimLeft(eff.Affixes.Prefix, " ")
				}
			}
			if i == len(active)-1 {
				if p.Name != parts[len(parts)-1].Name {
					eff.Affixes.Suffix = trimTrailingDateSep(eff.Affixes.Suffix)
				}
			}
		}
		dst = rc.appendDatePart(dst, v, dc, eff, true)
	}

	if openEnd {
		rangeDelim := "–"
		for _, p := range active {
			if p.RangeDelimiter != nil {
				rangeDelim = *p.RangeDelimiter
				break
			}
		}
		dst = append(dst, Node{Kind: NodeText, Text: rangeDelim, fromAffix: true})
	}
	return dst
}

func (rc *renderContext) appendDateRange(dst []Node, v csl.Variable, start, end *csl.DateComponents, circa bool, parts []csl.DatePart, delim string, localized bool) []Node {
	// Determine largest differing unit between start and end.
	sameYear := start.HasYear && end.HasYear && start.Year == end.Year
	sameMonth := sameYear && start.Month == end.Month && start.Season == end.Season && (start.Month > 0 || start.Season > 0)
	sameDay := sameMonth && start.Day == end.Day && start.Day > 0

	if sameDay || (sameMonth && start.Day == 0 && end.Day == 0) || (sameYear && start.Month == 0 && end.Month == 0 && start.Season == 0 && end.Season == 0) {
		return rc.appendSingleDate(dst, v, start, circa, false, parts, delim, localized)
	}

	// Collect active parts present in either start or end.
	var activeBuf [4]csl.DatePart
	active := activeBuf[:0]
	for _, p := range parts {
		if hasDatePartValue(start, p.Name) || hasDatePartValue(end, p.Name) {
			active = append(active, p)
		}
	}
	if len(active) == 0 {
		return dst
	}

	// Classify each active part as shared vs differing.
	isShared := func(name string) bool {
		switch name {
		case "year":
			return sameYear
		case "month":
			return sameMonth
		case "day":
			return sameDay
		}
		return false
	}

	// Find contiguous span of differing parts [firstDiff..lastDiff].
	firstDiff, lastDiff := -1, -1
	for i, p := range active {
		if !isShared(p.Name) {
			if firstDiff < 0 {
				firstDiff = i
			}
			lastDiff = i
		}
	}
	if firstDiff < 0 {
		return rc.appendSingleDate(dst, v, start, circa, false, parts, delim, localized)
	}

	// Determine range delimiter from the largest differing unit.
	rangeDelim := "–"
	largestDiff := "day"
	if !sameYear {
		largestDiff = "year"
	} else if !sameMonth {
		largestDiff = "month"
	}
	for _, p := range active {
		if p.Name == largestDiff && p.RangeDelimiter != nil {
			rangeDelim = *p.RangeDelimiter
			break
		}
	}

	// 1. Shared prefix parts before firstDiff.
	for i := 0; i < firstDiff; i++ {
		if i > 0 && delim != "" {
			dst = append(dst, Node{Kind: NodeText, Text: delim, fromAffix: true})
		}
		dst = rc.appendDatePart(dst, v, start, active[i], false)
	}

	// 2. Start side of differing span [firstDiff..lastDiff].
	if firstDiff > 0 && delim != "" {
		dst = append(dst, Node{Kind: NodeText, Text: delim, fromAffix: true})
	}
	for i := firstDiff; i <= lastDiff; i++ {
		if i > firstDiff && delim != "" {
			dst = append(dst, Node{Kind: NodeText, Text: delim, fromAffix: true})
		}
		eff := active[i]
		if i == lastDiff {
			eff.Affixes.Suffix = ""
		}
		dst = rc.appendDatePart(dst, v, start, eff, false)
	}

	// Range delimiter.
	dst = append(dst, Node{Kind: NodeText, Text: rangeDelim, fromAffix: true})

	// 3. End side of differing span [firstDiff..lastDiff].
	for i := firstDiff; i <= lastDiff; i++ {
		if i > firstDiff && delim != "" {
			dst = append(dst, Node{Kind: NodeText, Text: delim, fromAffix: true})
		}
		eff := active[i]
		if i == firstDiff {
			eff.Affixes.Prefix = ""
		}
		if localized && i == len(active)-1 && active[i].Name != parts[len(parts)-1].Name {
			eff.Affixes.Suffix = trimTrailingDateSep(eff.Affixes.Suffix)
		}
		dst = rc.appendDatePart(dst, v, end, eff, true)
	}

	// 4. Shared suffix parts after lastDiff.
	for i := lastDiff + 1; i < len(active); i++ {
		if delim != "" {
			dst = append(dst, Node{Kind: NodeText, Text: delim, fromAffix: true})
		}
		eff := active[i]
		if localized && i == len(active)-1 && active[i].Name != parts[len(parts)-1].Name {
			eff.Affixes.Suffix = trimTrailingDateSep(eff.Affixes.Suffix)
		}
		dst = rc.appendDatePart(dst, v, end, eff, true)
	}

	return dst
}

func hasDatePartValue(dc *csl.DateComponents, name string) bool {
	if dc == nil {
		return false
	}
	switch name {
	case "year":
		return dc.HasYear
	case "month":
		return dc.Month > 0 || dc.Season > 0
	case "day":
		return dc.Day > 0
	}
	return false
}

func (rc *renderContext) appendDatePart(dst []Node, v csl.Variable, dc *csl.DateComponents, dp csl.DatePart, allowYearSuffix bool) []Node {
	if dc == nil {
		return dst
	}
	var txt string
	meta := MetaNone
	switch dp.Name {
	case "year":
		if !dc.HasYear {
			return dst
		}
		meta = MetaYear
		txt = rc.formatYear(dc.Year, dp.Form)
	case "month":
		if dc.Season > 0 && dc.Month == 0 {
			form := csl.TermFormLong
			if dp.Form == "short" {
				form = csl.TermFormShort
			}
			txt = rc.sc.lookupTermOr(csl.SeasonTerm(dc.Season), form, false, "")
		} else if dc.Month > 0 {
			txt = rc.formatMonth(dc.Month, dp.Form)
		}
	case "day":
		if dc.Day <= 0 {
			return dst
		}
		txt = rc.formatDay(dc.Day, dc.Month, dp.Form)
	}
	if txt == "" {
		return dst
	}
	if dp.StripPeriods {
		txt = strings.ReplaceAll(txt, ".", "")
	}
	start := len(dst)
	dst = append(dst, Node{Kind: NodeText, Text: txt, Meta: meta})
	if dp.TextCase != "" {
		applyTextCase(dst[start:], dp.TextCase, rc.isEnglishItem(), rc.sc.lang)
	}
	// Inject implicit year-suffix right after the year text (inside any formatting/suffix on the date-part!).
	if dp.Name == "year" && allowYearSuffix && v == csl.VarIssued && rc.shouldInjectImplicitYearSuffix() {
		dst = append(dst, rc.renderImplicitYearSuffixNode())
	}
	return rc.wrapRange(dst, start, dp.Formatting, dp.Affixes, "", "", false, meta)
}

const (
	yearCacheMin = 1800
	yearCacheMax = 2100
)

var yearStringCache [yearCacheMax - yearCacheMin + 1]string

func init() {
	for y := yearCacheMin; y <= yearCacheMax; y++ {
		yearStringCache[y-yearCacheMin] = strconv.Itoa(y)
	}
}

func (rc *renderContext) formatYear(year int, form string) string {
	if year < 0 {
		absY := -year
		bc := rc.sc.lookupTermOr(csl.TermBC, csl.TermFormLong, false, "BC")
		if bc != "" {
			return strconv.Itoa(absY) + bc
		}
		return strconv.Itoa(absY)
	}
	if year == 0 {
		return "0"
	}
	if form == "short" {
		return fmt.Sprintf("%02d", year%100)
	}
	if year >= yearCacheMin && year <= yearCacheMax {
		return yearStringCache[year-yearCacheMin]
	}
	if year > 0 && year < 1000 {
		ad := rc.sc.lookupTermOr(csl.TermAD, csl.TermFormLong, false, " AD")
		if ad != "" {
			return strconv.Itoa(year) + ad
		}
	}
	return strconv.Itoa(year)
}

func (rc *renderContext) formatMonth(month int, form string) string {
	switch form {
	case "numeric":
		return strconv.Itoa(month)
	case "numeric-leading-zeros":
		return fmt.Sprintf("%02d", month)
	case "short":
		return rc.sc.lookupTermOr(csl.MonthTerm(month), csl.TermFormShort, false, strconv.Itoa(month))
	default:
		return rc.sc.lookupTermOr(csl.MonthTerm(month), csl.TermFormLong, false, strconv.Itoa(month))
	}
}

func (rc *renderContext) formatDay(day, month int, form string) string {
	switch form {
	case "numeric-leading-zeros":
		return fmt.Sprintf("%02d", day)
	case "ordinal":
		if rc.sc.limitDayOrd1 && day != 1 {
			return strconv.Itoa(day)
		}
		gender := ""
		if month > 0 {
			gender = rc.sc.lookupTermGender(csl.MonthTerm(month))
		}
		return rc.sc.lookupOrdinal(day, gender, false)
	default:
		return strconv.Itoa(day)
	}
}

func trimTrailingDateSep(s string) string {
	// For localized dates, if a trailing part was omitted (e.g., year missing from "May 12, 1999"),
	// strip trailing ", " or " " or "/" or "-" or "."? Keep "." only if it's an abbreviation period like "Jan."?
	// Actually in locales-en-US.xml, day has suffix=", ", month has suffix=" ".
	// In locales-de-DE.xml, day has suffix=". " -> keep "." when day is last? Wait: "12." is ordinal day in German!
	trimmed := strings.TrimRight(s, " ,/-")
	return trimmed
}
