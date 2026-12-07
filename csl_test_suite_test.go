package citeproc_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

// cslTestRatchetMin is the minimum upstream-expectation passing count enforced
// by TestOfficialCSLTestSuite. Every fixture must pass either its upstream
// expectation or its byte-exact spec-corrected override in testdata/csl-overrides/.
const cslTestRatchetMin = 827

const cslOverridesDir = "testdata/csl-overrides"

type cslOverride struct {
	Spec          string
	UpstreamIssue string
	Reason        string
	Result        string
}

func parseCSLOverrideFile(data []byte) (cslOverride, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(data), "\r\n", "\n")

	sections := make(map[string]string)
	lines := strings.Split(text, "\n")
	var curName string
	var curLines []string

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if curName == "" {
			if sec, ok := parseHumanSectionMarker(trim, ">>"); ok {
				curName = sec
				curLines = curLines[:0]
			}
			continue
		}
		if sec, ok := parseHumanSectionMarker(trim, "<<"); ok && sec == curName {
			sections[curName] = strings.Join(curLines, "\n")
			curName = ""
			curLines = curLines[:0]
			continue
		}
		curLines = append(curLines, line)
	}
	if curName != "" {
		return cslOverride{}, fmt.Errorf("unclosed section %q", curName)
	}
	res, hasResult := sections["RESULT"]
	ov := cslOverride{
		Spec:          strings.TrimSpace(sections["SPEC"]),
		UpstreamIssue: strings.TrimSpace(sections["UPSTREAM-ISSUE"]),
		Reason:        strings.TrimSpace(sections["REASON"]),
		Result:        res,
	}
	if ov.Spec == "" || ov.UpstreamIssue == "" || ov.Reason == "" || !hasResult {
		return cslOverride{}, fmt.Errorf("missing required override section(s): spec=%v issue=%v reason=%v result=%v",
			ov.Spec != "", ov.UpstreamIssue != "", ov.Reason != "", hasResult)
	}
	return ov, nil
}

func loadCSLOverrides(dir string) (map[string]cslOverride, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read overrides dir %s: %w", dir, err)
	}
	out := make(map[string]cslOverride, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".txt")
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read override %s: %w", e.Name(), err)
		}
		ov, err := parseCSLOverrideFile(data)
		if err != nil {
			return nil, fmt.Errorf("parse override %s: %w", e.Name(), err)
		}
		out[name] = ov
	}
	return out, nil
}

// TestCSLOverridesFormat verifies that every corrected-expectation override in
// testdata/csl-overrides/ is well-formed (even when the external CSL suite is not checked out).
func TestCSLOverridesFormat(t *testing.T) {
	overrides, err := loadCSLOverrides(cslOverridesDir)
	if err != nil {
		t.Fatalf("loadCSLOverrides: %v", err)
	}
	if len(overrides) == 0 {
		t.Fatalf("expected non-empty %s directory", cslOverridesDir)
	}
}

// TestCSLOverridesSpecQuotesVerbatim verifies that every override file links to
// the official CSL 1.0.2 specification and that every quoted sentence (blockquote
// `> ...` or multi-word quoted span) in its SPEC section appears verbatim in the
// vendored CSL 1.0.2 specification text (testdata/spec/specification.rst).
func TestCSLOverridesSpecQuotesVerbatim(t *testing.T) {
	specBytes, err := os.ReadFile("testdata/spec/specification.rst")
	if err != nil {
		t.Fatalf("read vendored CSL 1.0.2 spec: %v", err)
	}
	specNorm := strings.Join(strings.Fields(string(specBytes)), " ")

	overrides, err := loadCSLOverrides(cslOverridesDir)
	if err != nil {
		t.Fatalf("loadCSLOverrides: %v", err)
	}
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		ov := overrides[name]
		if strings.HasPrefix(ov.Spec, "NOT DEFINED BY CSL 1.0.2:") {
			// Protocol-level overrides (outside the CSL 1.0.2 specification) are accepted
			// only when REASON explicitly documents the implemented protocol semantics.
			rLower := strings.ToLower(ov.Reason)
			if !strings.Contains(rLower, "rendered output") ||
				!strings.Contains(rLower, "citation-number") ||
				!strings.Contains(rLower, "first-reference-note-number") {
				t.Errorf("%s: NOT DEFINED BY CSL 1.0.2 override must explain protocol semantics (rendered output, citation-number, first-reference-note-number) in REASON", name)
			}
			continue
		}
		if !strings.Contains(ov.Spec, "https://docs.citationstyles.org/en/v1.0.2/specification.html#") {
			t.Errorf("%s: SPEC section missing CSL 1.0.2 specification URL", name)
		}
		// Extract every `> ...` blockquote paragraph and check verbatim presence in specification.rst.
		var quotes []string
		var cur []string
		flush := func() {
			if len(cur) > 0 {
				quotes = append(quotes, strings.Join(cur, " "))
				cur = cur[:0]
			}
		}
		for _, line := range strings.Split(ov.Spec, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "> ") {
				cur = append(cur, strings.TrimSpace(strings.TrimPrefix(trimmed, "> ")))
			} else {
				flush()
			}
		}
		flush()
		if len(quotes) == 0 {
			t.Errorf("%s: SPEC section must contain at least one verbatim blockquote (`> ...`) from specification.rst", name)
		}
		for _, q := range quotes {
			qNorm := strings.Join(strings.Fields(q), " ")
			if !strings.Contains(specNorm, qNorm) {
				t.Errorf("%s: SPEC blockquote not found verbatim in testdata/spec/specification.rst:\n  QUOTE: %q", name, qNorm)
			}
		}
	}
}

type cslHumanTest struct {
	Mode          string
	Result        string
	CSL           string
	Input         json.RawMessage
	CitationItems json.RawMessage
	Citations     json.RawMessage
	BibEntries    json.RawMessage
	BibSection    json.RawMessage
	Abbreviations json.RawMessage
	Options       json.RawMessage
}

// parseHumanTestFile parses an authoritative processor-tests/humans/*.txt fixture directly.
func parseHumanTestFile(data []byte) (cslHumanTest, error) {
	// Strip UTF-8 BOM and normalize CRLF.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(data), "\r\n", "\n")

	sections := make(map[string]string)
	lines := strings.Split(text, "\n")
	var curName string
	var curLines []string

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if curName == "" {
			if sec, ok := parseHumanSectionMarker(trim, ">>"); ok {
				curName = sec
				curLines = curLines[:0]
			}
			continue
		}
		if sec, ok := parseHumanSectionMarker(trim, "<<"); ok && sec == curName {
			sections[curName] = strings.Join(curLines, "\n")
			curName = ""
			curLines = curLines[:0]
			continue
		}
		curLines = append(curLines, line)
	}

	var tc cslHumanTest
	tc.Mode = strings.TrimSpace(sections["MODE"])
	tc.Result = sections["RESULT"]
	tc.CSL = sections["CSL"]
	if v := strings.TrimSpace(sections["INPUT"]); v != "" {
		tc.Input = json.RawMessage(v)
	}
	if v := strings.TrimSpace(sections["CITATION-ITEMS"]); v != "" {
		tc.CitationItems = json.RawMessage(v)
	}
	if v := strings.TrimSpace(sections["CITATIONS"]); v != "" {
		tc.Citations = json.RawMessage(v)
	}
	if v := strings.TrimSpace(sections["BIBENTRIES"]); v != "" {
		tc.BibEntries = json.RawMessage(v)
	}
	if v := strings.TrimSpace(sections["BIBSECTION"]); v != "" {
		tc.BibSection = json.RawMessage(v)
	}
	if v := strings.TrimSpace(sections["ABBREVIATIONS"]); v != "" {
		tc.Abbreviations = json.RawMessage(v)
	}
	if v := strings.TrimSpace(sections["OPTIONS"]); v != "" {
		tc.Options = json.RawMessage(v)
	}
	if tc.Mode == "" || tc.CSL == "" || len(tc.Input) == 0 {
		return tc, fmt.Errorf("missing required section(s): mode=%q csl=%d input=%d", tc.Mode, len(tc.CSL), len(tc.Input))
	}
	return tc, nil
}

// parseHumanSectionMarker matches lines like ">>===== MODE =====>>", ">>== RESULT ==>>",
// ">>===== CITATION-ITEMS ====>>", or "<<===== MODE =====<<".
// Both opening and closing delimiters (">>" or "<<") are required so commented-out
// headers such as ">>==== CITATION-ITEMS ====" are ignored cleanly.
func parseHumanSectionMarker(line, delim string) (string, bool) {
	if !strings.HasPrefix(line, delim+"==") || !strings.HasSuffix(line, "=="+delim) {
		return "", false
	}
	rest := line[len(delim) : len(line)-len(delim)]
	rest = strings.TrimLeft(rest, "=")
	rest = strings.TrimRight(rest, "=")
	name := strings.TrimSpace(rest)
	if name == "" {
		return "", false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return "", false
		}
	}
	return name, true
}

type jsonCiteItem struct {
	ID             json.RawMessage `json:"id"`
	Locator        json.RawMessage `json:"locator"`
	Label          string          `json:"label"`
	Prefix         string          `json:"prefix"`
	Suffix         string          `json:"suffix"`
	SuppressAuthor json.RawMessage `json:"suppress-author"`
	AuthorOnly     json.RawMessage `json:"author-only"`
}

type jsonCitationObj struct {
	CitationID    string         `json:"citationID"`
	CitationItems []jsonCiteItem `json:"citationItems"`
	Properties    struct {
		NoteIndex *int `json:"noteIndex"`
	} `json:"properties"`
}

func TestOfficialCSLTestSuite(t *testing.T) {
	suiteDir := os.Getenv("CSL_TEST_SUITE_DIR")
	if suiteDir == "" {
		// Check local .cache/test-suite automatically if present.
		if st, err := os.Stat(filepath.Join(".cache", "test-suite", "processor-tests", "humans")); err == nil && st.IsDir() {
			suiteDir = filepath.Join(".cache", "test-suite")
		} else {
			t.Skip("CSL_TEST_SUITE_DIR not set and .cache/test-suite not found; run 'make test-csl'")
		}
	}

	humansDir := filepath.Join(suiteDir, "processor-tests", "humans")
	entries, err := os.ReadDir(humansDir)
	if err != nil {
		t.Fatalf("read humans dir %s: %v", humansDir, err)
	}

	allLocales, err := locales.All()
	if err != nil {
		t.Fatalf("load locales: %v", err)
	}

	overrides, err := loadCSLOverrides(cslOverridesDir)
	if err != nil {
		t.Fatalf("load overrides: %v", err)
	}

	type catStats struct {
		pass  int
		total int
	}
	byCat := make(map[string]*catStats)
	var totalPass, totalCount, upstreamPass, correctedPass int
	var failures []string
	var staleOverrides []string
	seenOverrides := make(map[string]bool, len(overrides))

	debugFilter := os.Getenv("CSL_TEST_FILTER")

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".txt")
		if debugFilter != "" && !strings.Contains(name, debugFilter) {
			continue
		}
		cat := strings.SplitN(name, "_", 2)[0]
		if byCat[cat] == nil {
			byCat[cat] = &catStats{}
		}
		byCat[cat].total++
		totalCount++

		data, err := os.ReadFile(filepath.Join(humansDir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		tc, err := parseHumanTestFile(data)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: parse error: %v", name, err))
			continue
		}

		got, err := runCSLTestCase(&tc, allLocales)
		upstreamWant := normalizeTestExpected(tc.Result)
		gotExact := strings.ReplaceAll(got, "\r\n", "\n")

		if ov, hasOverride := overrides[name]; hasOverride {
			seenOverrides[name] = true
			if err != nil {
				failures = append(failures, fmt.Sprintf("FAIL %s (override): err=%v", name, err))
				continue
			}
			// Stale-override guard: fail if upstream expectation now matches our output.
			if gotExact == upstreamWant {
				staleOverrides = append(staleOverrides, name)
				continue
			}
			// Byte-exact assertion against spec-corrected override RESULT (no whitespace normalization).
			if gotExact == ov.Result {
				byCat[cat].pass++
				totalPass++
				correctedPass++
			} else {
				failures = append(failures, fmt.Sprintf("FAIL %s (override mismatch):\n  WANT: %q\n  GOT : %q", name, ov.Result, gotExact))
			}
			continue
		}

		if err == nil && gotExact == upstreamWant {
			byCat[cat].pass++
			totalPass++
			upstreamPass++
		} else if err != nil {
			failures = append(failures, fmt.Sprintf("FAIL %s: err=%v", name, err))
		} else {
			failures = append(failures, fmt.Sprintf("FAIL %s:\n  WANT: %q\n  GOT : %q", name, upstreamWant, gotExact))
		}
	}

	var orphanOverrides []string
	if debugFilter == "" {
		for name := range overrides {
			if !seenOverrides[name] {
				orphanOverrides = append(orphanOverrides, name)
			}
		}
		sort.Strings(orphanOverrides)
	}

	// Print per-category report sorted by total descending.
	cats := make([]string, 0, len(byCat))
	for c := range byCat {
		cats = append(cats, c)
	}
	sort.Slice(cats, func(i, j int) bool {
		if byCat[cats[i]].total != byCat[cats[j]].total {
			return byCat[cats[i]].total > byCat[cats[j]].total
		}
		return cats[i] < cats[j]
	})

	var report strings.Builder
	fmt.Fprintf(&report, "\n=== Official CSL 1.0.2 Test Suite Report ===\n")
	fmt.Fprintf(&report, "Result: %d/%d (%d upstream expectations, %d corrected expectations)\n\n",
		totalPass, totalCount, upstreamPass, correctedPass)
	fmt.Fprintf(&report, "%-20s %5s %5s %6s\n", "Category", "Pass", "Total", "Rate")
	fmt.Fprintf(&report, "%-20s %5s %5s %6s\n", strings.Repeat("-", 20), "-----", "-----", "------")
	for _, c := range cats {
		st := byCat[c]
		r := 100.0 * float64(st.pass) / float64(st.total)
		fmt.Fprintf(&report, "%-20s %5d %5d %5.1f%%\n", c, st.pass, st.total, r)
	}
	t.Log(report.String())

	for _, f := range failures {
		t.Log(f)
	}

	if debugFilter == "" {
		if len(failures) > 0 {
			t.Errorf("%d CSL test suite failure(s)", len(failures))
		}
		if len(staleOverrides) > 0 {
			t.Errorf("stale override(s) in %s now match upstream RESULT directly: %v", cslOverridesDir, staleOverrides)
		}
		if len(orphanOverrides) > 0 {
			t.Errorf("orphan override(s) in %s have no matching upstream fixture: %v", cslOverridesDir, orphanOverrides)
		}
		if upstreamPass < cslTestRatchetMin {
			t.Fatalf("upstream CSL expectation pass count regressed: got %d, ratchet minimum is %d",
				upstreamPass, cslTestRatchetMin)
		}
	}
}

func runCSLTestCase(tc *cslHumanTest, allLocales []*csl.Locale, opts ...citeproc.Option) (string, error) {
	style, err := citeproc.ParseStyle([]byte(tc.CSL))
	if err != nil {
		return "", fmt.Errorf("parse style: %w", err)
	}
	items, err := citeproc.ParseItems(tc.Input)
	if err != nil {
		return "", fmt.Errorf("parse items: %w", err)
	}
	for i := range items {
		if items[i].ID == "" {
			items[i].ID = fmt.Sprintf("ITEM-%d", i+1)
		}
	}

	procOpts := make([]citeproc.Option, 0, len(opts)+1)
	procOpts = append(procOpts, citeproc.WithLocales(allLocales...))
	procOpts = append(procOpts, opts...)
	proc := citeproc.NewProcessor(style, procOpts...)
	proc.AddItems(items...)

	// Case 1: Interactive CITATIONS protocol: [[citationObj, pre, post], ...]
	if len(tc.Citations) > 0 && string(tc.Citations) != "false" && string(tc.Citations) != "null" {
		sess := citeproc.NewSession(style, procOpts...)
		sess.AddItems(items...)
		return runCitationsProtocol(sess, tc.Citations, tc.Mode)
	}

	// Case 2: CITATION-ITEMS clusters: [[item, ...], ...]
	hasCiteItems := len(tc.CitationItems) > 0 && string(tc.CitationItems) != "false" && string(tc.CitationItems) != "null"
	if hasCiteItems {
		var clustersRaw [][]jsonCiteItem
		if err := json.Unmarshal(tc.CitationItems, &clustersRaw); err != nil {
			return "", fmt.Errorf("parse citation_items: %w", err)
		}
		for i, cl := range clustersRaw {
			cluster := citeproc.Cluster{NoteIndex: i + 1}
			for _, jci := range cl {
				cluster.Items = append(cluster.Items, convertJSONCiteItem(jci))
			}
			if style.Citation != nil && style.Citation.Layout != nil {
				if _, err := proc.Cite(cluster); err != nil {
					return "", err
				}
			}
		}
	} else if tc.Mode == "citation" {
		// Default single cluster containing all unique input item IDs.
		// Per the test-suite harness convention (test-suite#66), when CITATION-ITEMS
		// and CITATIONS are absent and <citation> has no <sort> while <bibliography>
		// has <sort>, the default cluster follows bibliography-sorted registry order.
		seen := make(map[string]bool, len(items))
		order := make([]string, 0, len(items))
		for _, it := range items {
			if seen[it.ID] {
				continue
			}
			seen[it.ID] = true
			order = append(order, it.ID)
		}
		if (style.Citation == nil || style.Citation.Sort == nil) &&
			style.Bibliography != nil && style.Bibliography.Sort != nil {
			probe := citeproc.NewProcessor(style, citeproc.WithLocales(allLocales...))
			probe.AddItems(items...)
			if b, err := probe.Bibliography(); err == nil && len(b.Entries) == len(order) {
				order = order[:0]
				for _, be := range b.Entries {
					order = append(order, be.ID)
				}
			}
		}
		cluster := citeproc.Cluster{NoteIndex: 1}
		for _, id := range order {
			cluster.Items = append(cluster.Items, citeproc.CiteItem{ID: id})
		}
		if _, err := proc.Cite(cluster); err != nil {
			return "", err
		}
	}

	if tc.Mode == "bibliography" {
		bib, err := proc.Bibliography()
		if err != nil {
			return "", err
		}
		return bib.HTML(), nil
	}

	cites, err := proc.Citations()
	if err != nil {
		return "", err
	}
	var lines []string
	for _, r := range cites {
		lines = append(lines, r.HTML())
	}
	return strings.Join(lines, "\n"), nil
}

func runCitationsProtocol(sess *citeproc.Session, raw json.RawMessage, mode string) (string, error) {
	var steps [][]json.RawMessage
	if err := json.Unmarshal(raw, &steps); err != nil {
		return "", fmt.Errorf("parse citations steps: %w", err)
	}

	var lastUpdate citeproc.SessionUpdate
	for stepIdx, step := range steps {
		if len(step) < 1 {
			continue
		}
		var co jsonCitationObj
		if err := json.Unmarshal(step[0], &co); err != nil {
			return "", fmt.Errorf("parse citation step %d: %w", stepIdx, err)
		}
		cid := co.CitationID
		if cid == "" {
			cid = fmt.Sprintf("CITATION-%d", stepIdx+1)
		}
		cl := citeproc.Cluster{
			ID: cid,
		}
		if co.Properties.NoteIndex != nil {
			cl.NoteIndex = *co.Properties.NoteIndex
		}
		for _, jci := range co.CitationItems {
			cl.Items = append(cl.Items, convertJSONCiteItem(jci))
		}

		var pre, post [][]json.RawMessage
		if len(step) >= 2 {
			_ = json.Unmarshal(step[1], &pre)
		}
		if len(step) >= 3 {
			_ = json.Unmarshal(step[2], &post)
		}

		placements := make([]citeproc.ClusterPlacement, 0, len(pre)+1+len(post))
		for _, p := range pre {
			if len(p) >= 1 {
				pl := citeproc.ClusterPlacement{ID: decodeJSONString(p[0])}
				if len(p) >= 2 {
					ni := decodeJSONInt(p[1])
					pl.NoteIndex = ni
					pl.HasNote = true
				}
				placements = append(placements, pl)
			}
		}
		placements = append(placements, citeproc.ClusterPlacement{ID: cid})
		for _, p := range post {
			if len(p) >= 1 {
				pl := citeproc.ClusterPlacement{ID: decodeJSONString(p[0])}
				if len(p) >= 2 {
					ni := decodeJSONInt(p[1])
					pl.NoteIndex = ni
					pl.HasNote = true
				}
				placements = append(placements, pl)
			}
		}

		upd, err := sess.ApplyCitationsStep(cl, placements)
		if err != nil {
			return "", err
		}
		lastUpdate = upd
	}

	if mode == "bibliography" {
		bib, err := sess.Bibliography()
		if err != nil {
			return "", err
		}
		return bib.HTML(), nil
	}

	lines := make([]string, 0, len(lastUpdate.Clusters))
	for _, sc := range lastUpdate.Clusters {
		prefix := ".."
		if sc.Tainted {
			prefix = ">>"
		}
		lines = append(lines, fmt.Sprintf("%s[%d] %s", prefix, sc.Index, sc.Rendered.HTML()))
	}
	return strings.Join(lines, "\n"), nil
}

func convertJSONCiteItem(jci jsonCiteItem) citeproc.CiteItem {
	return citeproc.CiteItem{
		ID:             decodeJSONString(jci.ID),
		Locator:        decodeJSONString(jci.Locator),
		LocatorType:    csl.NormalizeLocator(jci.Label),
		Prefix:         jci.Prefix,
		Suffix:         jci.Suffix,
		SuppressAuthor: decodeJSONBool(jci.SuppressAuthor),
		AuthorOnly:     decodeJSONBool(jci.AuthorOnly),
	}
}

func decodeJSONString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String()
	}
	return ""
}

func decodeJSONInt(raw json.RawMessage) int {
	var n int
	_ = json.Unmarshal(raw, &n)
	return n
}

func decodeJSONBool(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n != 0
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s == "true" || s == "1"
	}
	return false
}

func normalizeTestExpected(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	// Official CSL test suite encodes HTML entities with numeric character references
	// (&#38;, &#60;, &#62;) while standard safe HTML uses &amp;, &lt;, &gt;.
	s = strings.ReplaceAll(s, "&#38;", "&amp;")
	s = strings.ReplaceAll(s, "&#60;", "&lt;")
	s = strings.ReplaceAll(s, "&#62;", "&gt;")
	return s
}

func normalizeTestGot(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}
