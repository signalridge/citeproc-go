package csl

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ErrMaxDepthExceeded is returned when a CSL style XML or macro call graph
// exceeds the maximum supported nesting depth.
var ErrMaxDepthExceeded = errors.New("csl: maximum style nesting depth exceeded")

// ErrUndefinedMacro is returned when a style references a macro name that is
// not defined by any <macro name="..."> element in the style.
var ErrUndefinedMacro = errors.New("csl: undefined macro reference")

const (
	// maxStyleNestingDepth caps recursive nesting of <group>, <choose>, and
	// <substitute> elements in a CSL style.
	maxStyleNestingDepth = 128
	// maxMacroCallDepth caps the longest chain of macro-to-macro invocations.
	maxMacroCallDepth = 128
	// maxXMLSkipDepth caps nesting depth inside skipped/unknown XML subtrees.
	maxXMLSkipDepth = 256
)

// ParseStyle parses a CSL 1.0.2 <style> XML document.
// Unknown display attribute values are ignored; direct or indirect macro cycles
// are rejected with an error.
func ParseStyle(data []byte) (*Style, error) {
	return parseStyle(data, false)
}

// ParseStyleStrict parses a CSL 1.0.2 <style> XML document and additionally
// rejects unknown enum attribute values (such as unknown display="..." values).
func ParseStyleStrict(data []byte) (*Style, error) {
	return parseStyle(data, true)
}

func parseStyle(data []byte, strict bool) (*Style, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, fmt.Errorf("csl: parse style: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local != "style" {
			return nil, fmt.Errorf("csl: expected <style> root element, got <%s>", se.Name.Local)
		}
		st, err := parseStyleElement(dec, se, strict)
		if err != nil {
			return nil, err
		}
		if err := validateMacroGraph(st); err != nil {
			return nil, err
		}
		return st, nil
	}
}

// ParseLocale parses a CSL 1.0.2 <locale> XML document.
func ParseLocale(data []byte) (*Locale, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, fmt.Errorf("csl: parse locale: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local != "locale" {
			return nil, fmt.Errorf("csl: expected <locale> root element, got <%s>", se.Name.Local)
		}
		return parseLocaleElement(dec, se)
	}
}

func parseStyleElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Style, error) {
	s := &Style{
		Class:                     ClassInText,
		InitializeWithHyphen:      true,
		DemoteNonDroppingParticle: DemoteDisplayAndSort,
		Macros:                    make(map[string]*Macro),
	}

	for _, a := range se.Attr {
		switch a.Name.Local {
		case "default-locale":
			s.DefaultLocale = a.Value
		case "version":
			s.Version = a.Value
		case "class":
			s.Class = StyleClass(a.Value)
		case "initialize-with-hyphen":
			if b, ok := parseBool(a.Value); ok {
				s.InitializeWithHyphen = b
			}
		case "page-range-format":
			s.PageRangeFormat = PageRangeFormat(a.Value)
		case "demote-non-dropping-particle":
			s.DemoteNonDroppingParticle = DemoteNonDroppingParticle(a.Value)
		default:
			applyNameOptionAttr(&s.NameOptions, a)
		}
	}

	for {
		tok, err := dec.RawToken()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "info":
				info, depParent, err := parseStyleInfo(dec)
				if err != nil {
					return nil, err
				}
				s.Info = info
				if depParent != "" {
					s.DependentParent = depParent
				}
			case "locale":
				loc, err := parseLocaleElement(dec, t)
				if err != nil {
					return nil, err
				}
				s.Locales = append(s.Locales, loc)
			case "macro":
				m, err := parseMacroElement(dec, t, strict)
				if err != nil {
					return nil, err
				}
				s.Macros[m.Name] = m
				s.MacroList = append(s.MacroList, m)
			case "citation":
				c, err := parseCitationElement(dec, t, strict)
				if err != nil {
					return nil, err
				}
				s.Citation = c
			case "bibliography":
				b, err := parseBibliographyElement(dec, t, strict)
				if err != nil {
					return nil, err
				}
				s.Bibliography = b
			default:
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "style" {
				s.computeFeatures()
				return s, nil
			}
		}
	}
	s.computeFeatures()
	return s, nil
}

func parseStyleInfo(dec *xml.Decoder) (StyleInfo, string, error) {
	var info StyleInfo
	var depParent string
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return info, depParent, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "id":
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				info.ID = strings.TrimSpace(txt)
			case "title":
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				info.Title = strings.TrimSpace(txt)
			case "title-short":
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				info.ShortTitle = strings.TrimSpace(txt)
			case "category":
				for _, a := range t.Attr {
					if a.Name.Local == "citation-format" && info.CitationFormat == "" {
						info.CitationFormat = strings.TrimSpace(a.Value)
					}
				}
				if err := skipElement(dec); err != nil {
					return info, depParent, err
				}
			case "author":
				name, err := readPersonName(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				if name != "" {
					info.Authors = append(info.Authors, name)
				}
			case "contributor":
				name, err := readPersonName(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				if name != "" {
					info.Contributors = append(info.Contributors, name)
				}
			case "rights":
				for _, a := range t.Attr {
					if a.Name.Local == "license" {
						info.License = strings.TrimSpace(a.Value)
					}
				}
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				info.Rights = strings.TrimSpace(txt)
			case "updated":
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, depParent, err
				}
				info.Updated = strings.TrimSpace(txt)
			case "link":
				var lnk InfoLink
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "href":
						lnk.Href = a.Value
					case "rel":
						lnk.Rel = a.Value
					}
				}
				info.Links = append(info.Links, lnk)
				if lnk.Rel == "independent-parent" {
					depParent = lnk.Href
				}
				if err := skipElement(dec); err != nil {
					return info, depParent, err
				}
			default:
				if err := skipElement(dec); err != nil {
					return info, depParent, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "info" {
				return info, depParent, nil
			}
		}
	}
}

func readPersonName(dec *xml.Decoder, endLocal string) (string, error) {
	var name string
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return name, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "name" {
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return name, err
				}
				name = strings.TrimSpace(txt)
			} else {
				if err := skipElement(dec); err != nil {
					return name, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == endLocal {
				return name, nil
			}
		}
	}
}

func parseLocaleInfo(dec *xml.Decoder) (LocaleInfo, error) {
	var info LocaleInfo
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return info, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "translator":
				name, err := readPersonName(dec, t.Name.Local)
				if err != nil {
					return info, err
				}
				if name != "" {
					info.Translators = append(info.Translators, name)
				}
			case "rights":
				for _, a := range t.Attr {
					if a.Name.Local == "license" {
						info.License = strings.TrimSpace(a.Value)
					}
				}
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, err
				}
				info.Rights = strings.TrimSpace(txt)
			case "updated":
				txt, err := readInnerText(dec, t.Name.Local)
				if err != nil {
					return info, err
				}
				info.Updated = strings.TrimSpace(txt)
			default:
				if err := skipElement(dec); err != nil {
					return info, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "info" {
				return info, nil
			}
		}
	}
}

func parseLocaleElement(dec *xml.Decoder, se xml.StartElement) (*Locale, error) {
	loc := &Locale{
		Dates: make(map[string]*Date),
	}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "lang":
			loc.Lang = a.Value
		case "version":
			loc.Version = a.Value
		}
	}

	for {
		tok, err := dec.RawToken()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "info":
				info, err := parseLocaleInfo(dec)
				if err != nil {
					return nil, err
				}
				loc.Info = info
			case "style-options":
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "limit-day-ordinals-to-day-1":
						if b, ok := parseBool(a.Value); ok {
							loc.StyleOptions.LimitDayOrdinalsToDay1 = &b
						}
					case "punctuation-in-quote":
						if b, ok := parseBool(a.Value); ok {
							loc.StyleOptions.PunctuationInQuote = &b
						}
					}
				}
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			case "date":
				d, err := parseDateElement(dec, t, false)
				if err != nil {
					return nil, err
				}
				if d.Form != "" {
					loc.Dates[d.Form] = d
				}
			case "terms":
				terms, err := parseTermsElement(dec)
				if err != nil {
					return nil, err
				}
				loc.Terms = append(loc.Terms, terms...)
			default:
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "locale" {
				loc.buildIndex()
				return loc, nil
			}
		}
	}
	loc.buildIndex()
	return loc, nil
}

func parseTermsElement(dec *xml.Decoder) ([]LocalizedTerm, error) {
	var terms []LocalizedTerm
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "term" {
				lt, err := parseLocalizedTerm(dec, t)
				if err != nil {
					return nil, err
				}
				terms = append(terms, lt)
			} else {
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "terms" {
				return terms, nil
			}
		}
	}
}

func parseLocalizedTerm(dec *xml.Decoder, se xml.StartElement) (LocalizedTerm, error) {
	lt := LocalizedTerm{
		Form: TermFormLong,
	}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "name":
			lt.Name = Term(a.Value)
		case "form":
			if a.Value != "" {
				lt.Form = TermForm(a.Value)
			}
		case "match":
			lt.Match = a.Value
		case "gender":
			lt.Gender = a.Value
		case "gender-form":
			lt.GenderForm = a.Value
		}
	}

	var plain strings.Builder
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return lt, err
		}
		switch t := tok.(type) {
		case xml.CharData:
			plain.Write(t)
		case xml.StartElement:
			switch t.Name.Local {
			case "single":
				txt, err := readInnerText(dec, "single")
				if err != nil {
					return lt, err
				}
				if strings.ContainsAny(txt, "\n\r") && strings.TrimSpace(txt) == "" {
					txt = ""
				}
				lt.Single = txt
				lt.HasSplit = true
			case "multiple":
				txt, err := readInnerText(dec, "multiple")
				if err != nil {
					return lt, err
				}
				if strings.ContainsAny(txt, "\n\r") && strings.TrimSpace(txt) == "" {
					txt = ""
				}
				lt.Multiple = txt
				lt.HasSplit = true
			default:
				if err := skipElement(dec); err != nil {
					return lt, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "term" {
				if !lt.HasSplit {
					s := plain.String()
					if strings.ContainsAny(s, "\n\r") && strings.TrimSpace(s) == "" {
						s = ""
					}
					lt.Single = s
					lt.Multiple = s
				}
				return lt, nil
			}
		}
	}
}

func parseMacroElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Macro, error) {
	m := &Macro{}
	for _, a := range se.Attr {
		if a.Name.Local == "name" {
			m.Name = a.Value
		}
	}
	elems, err := parseElementsUntil(dec, "macro", strict, 0)
	if err != nil {
		return nil, err
	}
	m.Elements = elems
	return m, nil
}

func parseCitationElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Citation, error) {
	c := &Citation{
		GivennameDisambiguationRule: DisambByCite,
		NearNoteDistance:            5,
	}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "disambiguate-add-givenname":
			if b, ok := parseBool(a.Value); ok {
				c.DisambiguateAddGivenname = b
			}
		case "givenname-disambiguation-rule":
			c.GivennameDisambiguationRule = DisambiguationRule(a.Value)
		case "disambiguate-add-names":
			if b, ok := parseBool(a.Value); ok {
				c.DisambiguateAddNames = b
			}
		case "disambiguate-add-year-suffix":
			if b, ok := parseBool(a.Value); ok {
				c.DisambiguateAddYearSuffix = b
			}
		case "cite-group-delimiter":
			v := a.Value
			c.CiteGroupDelimiter = &v
		case "collapse":
			c.Collapse = Collapse(a.Value)
		case "year-suffix-delimiter":
			v := a.Value
			c.YearSuffixDelimiter = &v
		case "after-collapse-delimiter":
			v := a.Value
			c.AfterCollapseDelimiter = &v
		case "near-note-distance":
			if n, err := strconv.Atoi(a.Value); err == nil && n >= 0 {
				c.NearNoteDistance = n
			}
		default:
			applyNameOptionAttr(&c.NameOptions, a)
		}
	}

	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sort":
				s, err := parseSortElement(dec)
				if err != nil {
					return nil, err
				}
				c.Sort = s
			case "layout":
				l, err := parseLayoutElement(dec, t, strict)
				if err != nil {
					return nil, err
				}
				c.Layouts = append(c.Layouts, l)
				if c.Layout == nil || l.Locale == "" {
					c.Layout = l
				}
			default:
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "citation" {
				return c, nil
			}
		}
	}
}

func parseBibliographyElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Bibliography, error) {
	b := &Bibliography{
		LineSpacing:                    1,
		EntrySpacing:                   1,
		SubsequentAuthorSubstituteRule: SubAuthorCompleteAll,
	}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "hanging-indent":
			if v, ok := parseBool(a.Value); ok {
				b.HangingIndent = v
			}
		case "second-field-align":
			b.SecondFieldAlign = SecondFieldAlign(a.Value)
		case "line-spacing":
			if n, err := strconv.Atoi(a.Value); err == nil && n > 0 {
				b.LineSpacing = n
			}
		case "entry-spacing":
			if n, err := strconv.Atoi(a.Value); err == nil && n >= 0 {
				b.EntrySpacing = n
			}
		case "subsequent-author-substitute":
			v := a.Value
			b.SubsequentAuthorSubstitute = &v
		case "subsequent-author-substitute-rule":
			b.SubsequentAuthorSubstituteRule = SubsequentAuthorSubstituteRule(a.Value)
		default:
			applyNameOptionAttr(&b.NameOptions, a)
		}
	}

	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sort":
				s, err := parseSortElement(dec)
				if err != nil {
					return nil, err
				}
				b.Sort = s
			case "layout":
				l, err := parseLayoutElement(dec, t, strict)
				if err != nil {
					return nil, err
				}
				b.Layouts = append(b.Layouts, l)
				if b.Layout == nil || l.Locale == "" {
					b.Layout = l
				}
			default:
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "bibliography" {
				return b, nil
			}
		}
	}
}

func parseSortElement(dec *xml.Decoder) (*Sort, error) {
	s := &Sort{}
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "key" {
				k := SortKey{Direction: SortAscending}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "variable":
						k.Variable = Variable(a.Value)
					case "macro":
						k.Macro = a.Value
					case "names-min":
						if n, err := strconv.Atoi(a.Value); err == nil {
							k.NamesMin = &n
						}
					case "names-use-first":
						if n, err := strconv.Atoi(a.Value); err == nil {
							k.NamesUseFirst = &n
						}
					case "names-use-last":
						if b, ok := parseBool(a.Value); ok {
							k.NamesUseLast = &b
						}
					case "sort":
						k.Direction = SortDirection(a.Value)
					}
				}
				s.Keys = append(s.Keys, k)
			}
			if err := skipElement(dec); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if t.Name.Local == "sort" {
				return s, nil
			}
		}
	}
}

func parseLayoutElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Layout, error) {
	l := &Layout{}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "locale":
			l.Locale = a.Value
		case "delimiter":
			l.Delimiter = a.Value
		default:
			applyFormattingAttr(&l.Formatting, a)
			applyAffixAttr(&l.Affixes, a)
		}
	}
	elems, err := parseElementsUntil(dec, "layout", strict, 0)
	if err != nil {
		return nil, err
	}
	l.Elements = elems
	return l, nil
}

func parseElementsUntil(dec *xml.Decoder, endTag string, strict bool, depth int) ([]Element, error) {
	if depth > maxStyleNestingDepth {
		return nil, fmt.Errorf("%w (limit %d)", ErrMaxDepthExceeded, maxStyleNestingDepth)
	}
	var elems []Element
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			el, err := parseElement(dec, t, strict, depth)
			if err != nil {
				return nil, err
			}
			if el != nil {
				elems = append(elems, el)
			}
		case xml.EndElement:
			if t.Name.Local == endTag {
				return elems, nil
			}
		}
	}
}

func parseElement(dec *xml.Decoder, se xml.StartElement, strict bool, depth int) (Element, error) {
	switch se.Name.Local {
	case "text":
		return parseTextElement(dec, se, strict)
	case "date":
		return parseDateElement(dec, se, strict)
	case "number":
		return parseNumberElement(dec, se, strict)
	case "names":
		return parseNamesElement(dec, se, strict, depth)
	case "label":
		return parseLabelElement(dec, se)
	case "group":
		return parseGroupElement(dec, se, strict, depth+1)
	case "choose":
		return parseChooseElement(dec, strict, depth+1)
	default:
		if err := skipElement(dec); err != nil {
			return nil, err
		}
		return nil, nil
	}
}

func parseDisplayAttr(val string, strict bool) (Display, error) {
	d, ok := ParseDisplay(val)
	if !ok {
		if strict {
			return "", fmt.Errorf("csl: invalid display attribute %q", val)
		}
		return "", nil
	}
	return d, nil
}

func parseTextElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Text, error) {
	el := &Text{}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "variable":
			el.Variable = Variable(a.Value)
		case "macro":
			el.Macro = a.Value
		case "term":
			el.Term = Term(a.Value)
		case "value":
			el.Value = a.Value
		case "form":
			el.Form = TermForm(a.Value)
		case "plural":
			if b, ok := parseBool(a.Value); ok {
				el.Plural = b
			}
		case "display":
			d, err := parseDisplayAttr(a.Value, strict)
			if err != nil {
				return nil, err
			}
			el.Display = d
		case "quotes":
			if b, ok := parseBool(a.Value); ok {
				el.Quotes = b
			}
		case "strip-periods":
			if b, ok := parseBool(a.Value); ok {
				el.StripPeriods = b
			}
		case "text-case":
			el.TextCase = TextCase(a.Value)
		default:
			applyFormattingAttr(&el.Formatting, a)
			applyAffixAttr(&el.Affixes, a)
		}
	}
	if err := skipElement(dec); err != nil {
		return nil, err
	}
	return el, nil
}

func parseDateElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Date, error) {
	d := &Date{}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "variable":
			d.Variable = Variable(a.Value)
		case "form":
			d.Form = a.Value
		case "date-parts":
			d.DateParts = a.Value
		case "delimiter":
			d.Delimiter = a.Value
		case "display":
			disp, err := parseDisplayAttr(a.Value, strict)
			if err != nil {
				return nil, err
			}
			d.Display = disp
		case "text-case":
			d.TextCase = TextCase(a.Value)
		default:
			applyFormattingAttr(&d.Formatting, a)
			applyAffixAttr(&d.Affixes, a)
		}
	}
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "date-part" {
				dp := DatePart{}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "name":
						dp.Name = a.Value
					case "form":
						dp.Form = a.Value
					case "range-delimiter":
						v := a.Value
						dp.RangeDelimiter = &v
					case "strip-periods":
						if b, ok := parseBool(a.Value); ok {
							dp.StripPeriods = b
						}
					case "text-case":
						dp.TextCase = TextCase(a.Value)
					default:
						applyFormattingAttr(&dp.Formatting, a)
						applyAffixAttr(&dp.Affixes, a)
					}
				}
				d.Parts = append(d.Parts, dp)
			}
			if err := skipElement(dec); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if t.Name.Local == "date" {
				return d, nil
			}
		}
	}
}

func parseNumberElement(dec *xml.Decoder, se xml.StartElement, strict bool) (*Number, error) {
	n := &Number{Form: "numeric"}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "variable":
			n.Variable = Variable(a.Value)
		case "form":
			if a.Value != "" {
				n.Form = a.Value
			}
		case "display":
			disp, err := parseDisplayAttr(a.Value, strict)
			if err != nil {
				return nil, err
			}
			n.Display = disp
		case "text-case":
			n.TextCase = TextCase(a.Value)
		default:
			applyFormattingAttr(&n.Formatting, a)
			applyAffixAttr(&n.Affixes, a)
		}
	}
	if err := skipElement(dec); err != nil {
		return nil, err
	}
	return n, nil
}

func parseNamesElement(dec *xml.Decoder, se xml.StartElement, strict bool, depth int) (*Names, error) {
	ns := &Names{}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "variable":
			for _, f := range strings.Fields(a.Value) {
				ns.Variables = append(ns.Variables, Variable(f))
			}
		case "delimiter":
			v := a.Value
			ns.Delimiter = &v
		case "display":
			disp, err := parseDisplayAttr(a.Value, strict)
			if err != nil {
				return nil, err
			}
			ns.Display = disp
		default:
			applyFormattingAttr(&ns.Formatting, a)
			applyAffixAttr(&ns.Affixes, a)
			applyNameOptionAttr(&ns.NameOptions, a)
		}
	}

	seenName := false
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "name":
				ne, err := parseNameElement(dec, t)
				if err != nil {
					return nil, err
				}
				ns.Name = ne
				ns.HasName = true
				seenName = true
			case "et-al":
				ea := &EtAl{Term: TermEtAl}
				for _, a := range t.Attr {
					if a.Name.Local == "term" && a.Value != "" {
						ea.Term = Term(a.Value)
					} else {
						applyFormattingAttr(&ea.Formatting, a)
					}
				}
				ns.EtAl = ea
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			case "label":
				lbl, err := parseLabelElement(dec, t)
				if err != nil {
					return nil, err
				}
				ns.Label = lbl
				if !seenName {
					ns.LabelBefore = true
				}
			case "substitute":
				elems, err := parseElementsUntil(dec, "substitute", strict, depth+1)
				if err != nil {
					return nil, err
				}
				ns.Substitute = &Substitute{Elements: elems}
			default:
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "names" {
				// If no <name> element appeared at all, <label> comes after implicit <name>
				// ONLY? Wait: in CSL spec, <label> before <name> requires <name> to follow,
				// OR if <name> is omitted, does <label> precede or follow?
				// Per CSL 1.0.2: if <name> is omitted, <label> follows the names.
				if !ns.HasName {
					ns.LabelBefore = false
				}
				return ns, nil
			}
		}
	}
}

func parseNameElement(dec *xml.Decoder, se xml.StartElement) (*NameElem, error) {
	ne := &NameElem{}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "delimiter":
			v := a.Value
			ne.Delimiter = &v
			ne.Options.NameDelimiter = &v
		case "form":
			ne.Form = a.Value
			ne.Options.NameForm = a.Value
		default:
			applyFormattingAttr(&ne.Formatting, a)
			applyAffixAttr(&ne.Affixes, a)
			applyNameOptionAttr(&ne.Options, a)
		}
	}

	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "name-part" {
				np := NamePart{}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "name":
						np.Name = a.Value
					case "text-case":
						np.TextCase = TextCase(a.Value)
					default:
						applyFormattingAttr(&np.Formatting, a)
						applyAffixAttr(&np.Affixes, a)
					}
				}
				ne.Parts = append(ne.Parts, np)
			}
			if err := skipElement(dec); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if t.Name.Local == "name" {
				return ne, nil
			}
		}
	}
}

func parseLabelElement(dec *xml.Decoder, se xml.StartElement) (*Label, error) {
	lbl := &Label{
		Form:   TermFormLong,
		Plural: "contextual",
	}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "variable":
			lbl.Variable = Variable(a.Value)
		case "form":
			if a.Value != "" {
				lbl.Form = TermForm(a.Value)
			}
		case "plural":
			if a.Value != "" {
				lbl.Plural = a.Value
			}
		case "strip-periods":
			if b, ok := parseBool(a.Value); ok {
				lbl.StripPeriods = b
			}
		case "text-case":
			lbl.TextCase = TextCase(a.Value)
		default:
			applyFormattingAttr(&lbl.Formatting, a)
			applyAffixAttr(&lbl.Affixes, a)
		}
	}
	if err := skipElement(dec); err != nil {
		return nil, err
	}
	return lbl, nil
}

func parseGroupElement(dec *xml.Decoder, se xml.StartElement, strict bool, depth int) (*Group, error) {
	if depth > maxStyleNestingDepth {
		return nil, fmt.Errorf("%w (limit %d)", ErrMaxDepthExceeded, maxStyleNestingDepth)
	}
	g := &Group{}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "delimiter":
			g.Delimiter = a.Value
		case "display":
			disp, err := parseDisplayAttr(a.Value, strict)
			if err != nil {
				return nil, err
			}
			g.Display = disp
		default:
			applyFormattingAttr(&g.Formatting, a)
			applyAffixAttr(&g.Affixes, a)
		}
	}
	elems, err := parseElementsUntil(dec, "group", strict, depth)
	if err != nil {
		return nil, err
	}
	g.Elements = elems
	return g, nil
}

func parseChooseElement(dec *xml.Decoder, strict bool, depth int) (*Choose, error) {
	if depth > maxStyleNestingDepth {
		return nil, fmt.Errorf("%w (limit %d)", ErrMaxDepthExceeded, maxStyleNestingDepth)
	}
	ch := &Choose{}
	for {
		tok, err := dec.RawToken()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "if":
				br, err := parseChooseBranch(dec, t, strict, depth)
				if err != nil {
					return nil, err
				}
				ch.If = br
			case "else-if":
				br, err := parseChooseBranch(dec, t, strict, depth)
				if err != nil {
					return nil, err
				}
				ch.ElseIf = append(ch.ElseIf, br)
			case "else":
				elems, err := parseElementsUntil(dec, "else", strict, depth)
				if err != nil {
					return nil, err
				}
				ch.Else = elems
			default:
				if err := skipElement(dec); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "choose" {
				return ch, nil
			}
		}
	}
}

func parseChooseBranch(dec *xml.Decoder, se xml.StartElement, strict bool, depth int) (ChooseBranch, error) {
	br := ChooseBranch{Match: "all"}
	for _, a := range se.Attr {
		switch a.Name.Local {
		case "match":
			if a.Value != "" {
				br.Match = a.Value
			}
		case "disambiguate":
			if b, ok := parseBool(a.Value); ok {
				br.Disambiguate = &b
			}
		case "is-numeric":
			for _, f := range strings.Fields(a.Value) {
				br.IsNumeric = append(br.IsNumeric, Variable(f))
			}
		case "is-uncertain-date":
			for _, f := range strings.Fields(a.Value) {
				br.IsUncertainDate = append(br.IsUncertainDate, Variable(f))
			}
		case "locator":
			for _, f := range strings.Fields(a.Value) {
				br.Locator = append(br.Locator, NormalizeLocator(f))
			}
		case "position":
			br.Position = append(br.Position, strings.Fields(a.Value)...)
		case "type":
			for _, f := range strings.Fields(a.Value) {
				br.Type = append(br.Type, Kind(f))
			}
		case "variable":
			for _, f := range strings.Fields(a.Value) {
				br.Variable = append(br.Variable, Variable(f))
			}
		}
	}
	elems, err := parseElementsUntil(dec, se.Name.Local, strict, depth)
	if err != nil {
		return br, err
	}
	br.Elements = elems
	return br, nil
}

// validateMacroGraph rejects undefined macro references, direct or indirect
// macro call cycles per CSL 1.0.2, and macro call chains exceeding maxMacroCallDepth.
func validateMacroGraph(s *Style) error {
	if s == nil {
		return nil
	}
	checkCalls := func(elems []Element) error {
		for _, target := range collectMacroCalls(elems) {
			if _, exists := s.Macros[target]; !exists {
				return fmt.Errorf("%w: %q", ErrUndefinedMacro, target)
			}
		}
		return nil
	}
	checkSortKeys := func(sort *Sort) error {
		if sort == nil {
			return nil
		}
		for _, k := range sort.Keys {
			if k.Macro != "" {
				if _, exists := s.Macros[k.Macro]; !exists {
					return fmt.Errorf("%w: %q", ErrUndefinedMacro, k.Macro)
				}
			}
		}
		return nil
	}
	for _, m := range s.MacroList {
		if err := checkCalls(m.Elements); err != nil {
			return err
		}
	}
	if s.Citation != nil {
		if err := checkSortKeys(s.Citation.Sort); err != nil {
			return err
		}
		if len(s.Citation.Layouts) > 0 {
			for _, l := range s.Citation.Layouts {
				if err := checkCalls(l.Elements); err != nil {
					return err
				}
			}
		} else if s.Citation.Layout != nil {
			if err := checkCalls(s.Citation.Layout.Elements); err != nil {
				return err
			}
		}
	}
	if s.Bibliography != nil {
		if err := checkSortKeys(s.Bibliography.Sort); err != nil {
			return err
		}
		if len(s.Bibliography.Layouts) > 0 {
			for _, l := range s.Bibliography.Layouts {
				if err := checkCalls(l.Elements); err != nil {
					return err
				}
			}
		} else if s.Bibliography.Layout != nil {
			if err := checkCalls(s.Bibliography.Layout.Elements); err != nil {
				return err
			}
		}
	}
	if len(s.MacroList) == 0 {
		return nil
	}
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(s.Macros))
	height := make(map[string]int, len(s.Macros))
	var dfs func(name string, depth int) (int, error)
	dfs = func(name string, depth int) (int, error) {
		if depth > maxMacroCallDepth {
			return 0, fmt.Errorf("%w: macro call depth exceeds limit %d", ErrMaxDepthExceeded, maxMacroCallDepth)
		}
		state[name] = visiting
		maxChild := 0
		m := s.Macros[name]
		if m != nil {
			for _, target := range collectMacroCalls(m.Elements) {
				if _, exists := s.Macros[target]; !exists {
					continue
				}
				switch state[target] {
				case visiting:
					return 0, fmt.Errorf("csl: macro cycle detected involving %q -> %q", name, target)
				case unvisited:
					h, err := dfs(target, depth+1)
					if err != nil {
						return 0, err
					}
					if h > maxChild {
						maxChild = h
					}
				case visited:
					if h := height[target]; h > maxChild {
						maxChild = h
					}
				}
			}
		}
		h := 1 + maxChild
		if h > maxMacroCallDepth {
			return 0, fmt.Errorf("%w: macro call chain exceeds limit %d", ErrMaxDepthExceeded, maxMacroCallDepth)
		}
		height[name] = h
		state[name] = visited
		return h, nil
	}
	for _, m := range s.MacroList {
		if state[m.Name] == unvisited {
			if _, err := dfs(m.Name, 1); err != nil {
				return err
			}
		}
	}
	return nil
}

func collectMacroCalls(elems []Element) []string {
	var out []string
	var walk func(list []Element)
	walk = func(list []Element) {
		for _, el := range list {
			switch e := el.(type) {
			case *Text:
				if e.Macro != "" {
					out = append(out, e.Macro)
				}
			case *Group:
				walk(e.Elements)
			case *Choose:
				walk(e.If.Elements)
				for _, br := range e.ElseIf {
					walk(br.Elements)
				}
				walk(e.Else)
			case *Names:
				if e.Substitute != nil {
					walk(e.Substitute.Elements)
				}
			}
		}
	}
	walk(elems)
	return out
}

func applyFormattingAttr(f *Formatting, a xml.Attr) {
	switch a.Name.Local {
	case "font-style":
		f.FontStyle = a.Value
	case "font-variant":
		f.FontVariant = a.Value
	case "font-weight":
		f.FontWeight = a.Value
	case "text-decoration":
		f.TextDecoration = a.Value
	case "vertical-align":
		f.VerticalAlign = a.Value
	}
}

func applyAffixAttr(af *Affixes, a xml.Attr) {
	switch a.Name.Local {
	case "prefix":
		af.Prefix = a.Value
	case "suffix":
		af.Suffix = a.Value
	}
}

func applyNameOptionAttr(o *InheritableNameOptions, a xml.Attr) {
	switch a.Name.Local {
	case "and":
		o.And = a.Value
	case "name-delimiter":
		v := a.Value
		o.NameDelimiter = &v
	case "names-delimiter":
		v := a.Value
		o.NamesDelimiter = &v
	case "delimiter-precedes-et-al":
		o.DelimiterPrecedesEtAl = a.Value
	case "delimiter-precedes-last":
		o.DelimiterPrecedesLast = a.Value
	case "et-al-min":
		if n, err := strconv.Atoi(a.Value); err == nil {
			o.EtAlMin = &n
		}
	case "et-al-use-first":
		if n, err := strconv.Atoi(a.Value); err == nil {
			o.EtAlUseFirst = &n
		}
	case "et-al-subsequent-min":
		if n, err := strconv.Atoi(a.Value); err == nil {
			o.EtAlSubsequentMin = &n
		}
	case "et-al-subsequent-use-first":
		if n, err := strconv.Atoi(a.Value); err == nil {
			o.EtAlSubsequentUseFirst = &n
		}
	case "et-al-use-last":
		if b, ok := parseBool(a.Value); ok {
			o.EtAlUseLast = &b
		}
	case "name-form":
		o.NameForm = a.Value
	case "initialize":
		if b, ok := parseBool(a.Value); ok {
			o.Initialize = &b
		}
	case "initialize-with":
		v := a.Value
		o.InitializeWith = &v
	case "name-as-sort-order":
		o.NameAsSortOrder = a.Value
	case "sort-separator":
		v := a.Value
		o.SortSeparator = &v
	}
}

func parseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	}
	return false, false
}

func skipElement(dec *xml.Decoder) error {
	depth := 1
	for depth > 0 {
		tok, err := dec.RawToken()
		if err != nil {
			return err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
			if depth > maxXMLSkipDepth {
				return fmt.Errorf("%w (limit %d)", ErrMaxDepthExceeded, maxXMLSkipDepth)
			}
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

func readInnerText(dec *xml.Decoder, endTag string) (string, error) {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.RawToken()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			sb.Write(t)
		case xml.StartElement:
			depth++
			if depth > maxXMLSkipDepth {
				return "", fmt.Errorf("%w (limit %d)", ErrMaxDepthExceeded, maxXMLSkipDepth)
			}
		case xml.EndElement:
			depth--
			if depth == 0 && t.Name.Local == endTag {
				return sb.String(), nil
			}
		}
	}
	return sb.String(), nil
}
