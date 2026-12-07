package citeproc_test

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

// allowedHTMLTagRe matches the complete allowlist of HTML tags that citeproc-go may emit.
var allowedHTMLTagRe = regexp.MustCompile(`^</?(?:i|b|sup|sub|span|div)(?: (?:class="(?:csl-(?:bib-body|entry|block|left-margin|right-inline|indent)|baseline)"|style="(?:font-style:normal;|font-weight:normal;|font-variant:(?:small-caps|normal);|text-decoration:underline;)"))?>$`)

func assertSafeCSLHTML(t testing.TB, html string) {
	t.Helper()
	// Scan every '<...>' tag in the output and verify it belongs strictly to the closed allowlist.
	i := 0
	for i < len(html) {
		lt := strings.IndexByte(html[i:], '<')
		if lt < 0 {
			break
		}
		start := i + lt
		gt := strings.IndexByte(html[start:], '>')
		if gt < 0 {
			t.Fatalf("unclosed '<' in HTML output: %q", html)
		}
		tag := html[start : start+gt+1]
		if !allowedHTMLTagRe.MatchString(tag) {
			t.Fatalf("disallowed raw HTML tag %q in output: %q", tag, html)
		}
		i = start + gt + 1
	}
}

func TestDisplayEnumAndHTMLSafety(t *testing.T) {
	maliciousXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>xss</id><title>XSS Test</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation>
    <layout prefix="&lt;script&gt;" suffix="&lt;/script&gt;" delimiter="&lt;img onerror=alert(1)&gt;">
      <group display="block&quot;&gt;&lt;script&gt;alert(1)&lt;/script&gt;&lt;div class=&quot;x">
        <text variable="title" display="block&quot;&gt;&lt;script&gt;alert(2)&lt;/script&gt;&lt;div class=&quot;y" prefix="&lt;b&gt;" suffix="&lt;/b&gt;"/>
        <date variable="issued" display="evil&quot;&gt;&lt;svg/onload=1&gt;"><date-part name="year"/></date>
        <number variable="volume" display="bad&quot;&gt;&lt;iframe&gt;"/>
        <names variable="author" display="bad&quot;&gt;&lt;script&gt;"><name/></names>
        <text value="&lt;script&gt;alert(3)&lt;/script&gt;&lt;img src=x onerror=alert(4)&gt;"/>
      </group>
    </layout>
  </citation>
  <bibliography subsequent-author-substitute="&lt;script&gt;alert(5)&lt;/script&gt;">
    <layout>
      <names variable="author"/>
      <text variable="title" display="block&quot;&gt;&lt;script&gt;alert(6)&lt;/script&gt;&lt;div class=&quot;z"/>
    </layout>
  </bibliography>
</style>`

	// Strict mode MUST reject unknown display attribute values.
	if _, err := citeproc.ParseStyleStrict([]byte(maliciousXML)); err == nil {
		t.Fatal("ParseStyleStrict accepted unknown display attribute; expected error")
	}

	// Non-strict ParseStyle ignores unknown display values and emits strictly safe HTML.
	st, err := citeproc.ParseStyle([]byte(maliciousXML))
	if err != nil {
		t.Fatalf("ParseStyle failed unexpectedly: %v", err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"i1","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Safe <script>Title</script>","volume":"1","issued":{"date-parts":[[2024]]}},
		{"id":"i2","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Second <b>Safe</b> Title","volume":"2","issued":{"date-parts":[[2024]]}}
	]`))
	if err != nil {
		t.Fatal(err)
	}

	p := citeproc.NewProcessor(st, citeproc.WithLocales(enUS))
	p.AddItems(items...)
	cit, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}, {ID: "i2"}}})
	if err != nil {
		t.Fatal(err)
	}
	assertSafeCSLHTML(t, cit.HTML())
	if strings.Contains(cit.HTML(), "<script>") || strings.Contains(cit.HTML(), "<img") || strings.Contains(cit.HTML(), "<svg") {
		t.Fatalf("raw markup leaked into citation HTML: %s", cit.HTML())
	}

	bib, err := p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	assertSafeCSLHTML(t, bib.HTML())
	if strings.Contains(bib.HTML(), "<script>") {
		t.Fatalf("raw markup leaked into bibliography HTML: %s", bib.HTML())
	}

	// Even if a caller manually constructs a Rendered Node with an invalid Display string,
	// HTML() MUST refuse to interpolate it raw.
	rawRendered := citeproc.Rendered{
		Nodes: []citeproc.Node{{
			Kind:    citeproc.NodeText,
			Text:    "Safe Title",
			Display: csl.Display(`block"><script>alert(1)</script><div class="x`),
		}},
	}
	assertSafeCSLHTML(t, rawRendered.HTML())
	if strings.Contains(rawRendered.HTML(), "<script>") {
		t.Fatalf("manual invalid Display leaked raw HTML: %s", rawRendered.HTML())
	}
}

func TestMacroCycleRejectionAndEvaluationBudget(t *testing.T) {
	t.Run("152ByteBranchingSelfCycleRejectedAtLoad", func(t *testing.T) {
		// Exact 152-byte branching self-cycle that previously triggered 2^33 calls.
		cycleXML := `<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0"><macro name="a"><text macro="a"/><text macro="a"/></macro><citation><layout><text macro="a"/></layout></citation></style>`
		start := time.Now()
		_, err := citeproc.ParseStyle([]byte(cycleXML))
		if err == nil {
			t.Fatal("expected ParseStyle to reject self-calling macro cycle, got nil error")
		}
		if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
			t.Fatalf("macro cycle rejection too slow: %v", elapsed)
		}
	})

	t.Run("IndirectCycleRejectedAtLoad", func(t *testing.T) {
		cycleXML := `<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
			<macro name="a"><text macro="b"/></macro>
			<macro name="b"><choose><if type="book"><text macro="c"/></if></choose></macro>
			<macro name="c"><group><text macro="a"/></group></macro>
			<citation><layout><text macro="a"/></layout></citation>
		</style>`
		if _, err := citeproc.ParseStyle([]byte(cycleXML)); err == nil {
			t.Fatal("expected ParseStyle to reject indirect macro cycle a->b->c->a")
		}
	})

	t.Run("ProgrammaticCycleReturnsErrMacroCycle", func(t *testing.T) {
		m := &csl.Macro{
			Name: "a",
			Elements: []csl.Element{
				&csl.Text{Macro: "a"},
				&csl.Text{Macro: "a"},
			},
		}
		st := &csl.Style{
			Class:     csl.ClassInText,
			Macros:    map[string]*csl.Macro{"a": m},
			MacroList: []*csl.Macro{m},
			Citation:  &csl.Citation{Layout: &csl.Layout{Elements: []csl.Element{&csl.Text{Macro: "a"}}}},
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(citeproc.Item{ID: "x", Type: csl.KindBook})
		start := time.Now()
		_, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "x"}}})
		if !errors.Is(err, citeproc.ErrMacroCycle) {
			t.Fatalf("expected ErrMacroCycle, got %v", err)
		}
		if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
			t.Fatalf("programmatic cycle guard too slow: %v", elapsed)
		}
	})

	t.Run("BinaryDAG20ExceedsBudgetWithinTimeBound", func(t *testing.T) {
		// Acyclic 20-level binary DAG: m0 -> m1+m1 -> ... -> m20 ("x") = 2^20 calls without budget.
		var sb strings.Builder
		sb.WriteString(`<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">`)
		for i := 0; i < 20; i++ {
			fmt.Fprintf(&sb, `<macro name="m%d"><text macro="m%d"/><text macro="m%d"/></macro>`, i, i+1, i+1)
		}
		sb.WriteString(`<macro name="m20"><text value="x"/></macro>`)
		sb.WriteString(`<citation><layout><text macro="m0"/></layout></citation>`)
		sb.WriteString(`<bibliography><layout><text macro="m0"/></layout></bibliography>`)
		sb.WriteString(`</style>`)

		st, err := citeproc.ParseStyle([]byte(sb.String()))
		if err != nil {
			t.Fatalf("acyclic DAG should parse: %v", err)
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(citeproc.Item{ID: "i1", Type: csl.KindBook})

		start := time.Now()
		_, err = p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}})
		elapsed := time.Since(start)
		if !errors.Is(err, citeproc.ErrMacroBudgetExceeded) {
			t.Fatalf("expected ErrMacroBudgetExceeded from Cite, got %v", err)
		}
		if elapsed > 200*time.Millisecond {
			t.Fatalf("DAG budget check exceeded 200ms time bound: %v", elapsed)
		}

		// Also verify Bibliography() returns ErrMacroBudgetExceeded (not silent nil).
		p2 := citeproc.NewProcessor(st)
		p2.AddItems(citeproc.Item{ID: "i1", Type: csl.KindBook})
		start = time.Now()
		_, err = p2.Bibliography()
		elapsed = time.Since(start)
		if !errors.Is(err, citeproc.ErrMacroBudgetExceeded) {
			t.Fatalf("expected ErrMacroBudgetExceeded from Bibliography, got %v", err)
		}
		if elapsed > 200*time.Millisecond {
			t.Fatalf("DAG Bibliography budget check exceeded 200ms: %v", elapsed)
		}
	})
}

func TestStyleNestingDepthLimits(t *testing.T) {
	wrap := func(body string) []byte {
		return []byte(`<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>depth</id><title>Depth</title><updated>2026-01-01T00:00:00Z</updated></info>
` + body + `</style>`)
	}
	simple := func(layout string) []byte {
		return wrap(`<citation><layout>` + layout + `</layout></citation>`)
	}

	cases := []struct {
		name string
		xml  []byte
	}{
		{"deep_group", simple(strings.Repeat("<group>", 300) + `<text variable="title"/>` + strings.Repeat("</group>", 300))},
		{"deep_choose", simple(strings.Repeat(`<choose><if type="book">`, 300) + `<text variable="title"/>` + strings.Repeat("</if></choose>", 300))},
		{"deep_substitute", simple(strings.Repeat(`<names variable="editor"><substitute>`, 300) + `<text variable="title"/>` + strings.Repeat("</substitute></names>", 300))},
		{"deep_unknown_xml", wrap(strings.Repeat("<unknown>", 400) + strings.Repeat("</unknown>", 400) + `<citation><layout><text variable="title"/></layout></citation>`)},
		{"deep_macro_chain", func() []byte {
			var sb strings.Builder
			for i := 0; i < 200; i++ {
				fmt.Fprintf(&sb, `<macro name="m%d"><text macro="m%d"/></macro>`, i, i+1)
			}
			sb.WriteString(`<macro name="m200"><text variable="title"/></macro><citation><layout><text macro="m0"/></layout></citation>`)
			return wrap(sb.String())
		}()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			_, err := citeproc.ParseStyle(tc.xml)
			elapsed := time.Since(start)
			if !errors.Is(err, citeproc.ErrMaxDepthExceeded) {
				t.Fatalf("expected ErrMaxDepthExceeded, got %v", err)
			}
			if elapsed > 200*time.Millisecond {
				t.Fatalf("depth limit check took too long: %v", elapsed)
			}
		})
	}

	t.Run("programmatic_ast_depth_limit", func(t *testing.T) {
		var leaf csl.Element = &csl.Text{Variable: csl.VarTitle}
		cur := leaf
		for i := 0; i < 400; i++ {
			cur = &csl.Group{Elements: []csl.Element{cur}}
		}
		st := &csl.Style{
			Class:    csl.ClassInText,
			Citation: &csl.Citation{Layout: &csl.Layout{Elements: []csl.Element{cur}}},
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(citeproc.Item{ID: "i1", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "T"}})
		_, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}})
		if !errors.Is(err, citeproc.ErrMaxDepthExceeded) {
			t.Fatalf("expected ErrMaxDepthExceeded on programmatic deep AST, got %v", err)
		}
	})
}

func TestLargeFieldMemoryAmplification(t *testing.T) {
	// 256 KB title with dense inline quotes (~12,500 quoted spans).
	big := strings.Repeat(`Lorem ipsum dolor sit amet: "quoted" 'x' `, 6400)
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id>mem</id><title>Mem</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation><layout><text variable="title" text-case="title" quotes="true"/></layout></citation>
  <bibliography><layout><text variable="title" text-case="title" quotes="true"/></layout></bibliography>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	en, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	item := citeproc.Item{
		ID:      "a",
		Type:    csl.KindBook,
		Strings: map[csl.Variable]string{csl.VarTitle: big},
	}

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	p := citeproc.NewProcessor(st, citeproc.WithLocales(en))
	p.AddItems(item)
	r, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	bib, err := p.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Plain()) < len(big) || len(bib.HTML()) < len(big) {
		t.Fatalf("unexpected short output: cite=%d bib=%d", len(r.Plain()), len(bib.HTML()))
	}

	runtime.ReadMemStats(&after)
	allocMB := float64(after.TotalAlloc-before.TotalAlloc) / (1024 * 1024)
	// Previously ~240 MB for 256 KB, then ~55 MB in 930b722, now ~31 MB (cap at 65 MB for race-detector headroom).
	if allocMB > 65 {
		t.Errorf("excessive allocation on 256KB quoted title: %.1f MB (limit 65 MB)", allocMB)
	}
}

func FuzzParseItems(f *testing.F) {
	f.Add([]byte(`[{"id":"1","type":"article-journal","title":"Hello","author":[{"family":"Doe","given":"John"}],"issued":{"date-parts":[[2024,5,1]]}}]`))
	f.Add([]byte(`{"id":2,"type":"journal-article","title":"Single <i>Obj</i>","issued":{"raw":"May 2024"}}`))
	f.Add([]byte(`[{"id":"3","note":"{:original-date: 1999}\nDOI: 10.1/a","author":[{"literal":"WHO"}],"issued":{"date-parts":[[2020],[2022]]}}]`))
	f.Fuzz(func(t *testing.T, data []byte) {
		items, err := citeproc.ParseItems(data)
		if err != nil {
			return
		}
		for _, it := range items {
			_ = it.HasVariable(csl.VarTitle)
			_, _ = it.GetDate(csl.VarIssued)
			_, _ = it.GetNames(csl.VarAuthor)
		}
	})
}

func FuzzParseStyleAndLocale(f *testing.F) {
	f.Add([]byte(`<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0"><macro name="a"><text variable="title"/></macro><citation><layout><text macro="a"/></layout></citation></style>`))
	f.Add([]byte(`<locale xmlns="http://purl.org/net/xbiblio/csl" xml:lang="en-US"><terms><term name="et-al">et al.</term></terms></locale>`))
	f.Add([]byte(`<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0"><macro name="a"><text macro="a"/><text macro="a"/></macro><citation><layout><text macro="a"/></layout></citation></style>`))
	f.Add([]byte(`<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0"><citation><layout>` + strings.Repeat("<group>", 150) + `<text variable="title"/>` + strings.Repeat("</group>", 150) + `</layout></citation></style>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = citeproc.ParseLocale(data)
		st, err := citeproc.ParseStyle(data)
		if err != nil {
			return
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(citeproc.Item{
			ID:      "i1",
			Type:    csl.KindBook,
			Strings: map[csl.Variable]string{csl.VarTitle: "Title <script>x</script>"},
			Names:   map[csl.Variable][]citeproc.Name{csl.VarAuthor: {{Family: "Doe", Given: "Jane"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2024, HasYear: true}}},
		})
		if st.Citation != nil && st.Citation.Layout != nil {
			if r, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "i1"}}}); err == nil {
				assertSafeCSLHTML(t, r.HTML())
			}
		}
		if st.Bibliography != nil && st.Bibliography.Layout != nil {
			if b, err := p.Bibliography(); err == nil {
				assertSafeCSLHTML(t, b.HTML())
			}
		}
	})
}

func FuzzHTMLSafety(f *testing.F) {
	f.Add(`block"><script>alert(1)</script>`, `<img onerror=1>`, `<b>safe</b><script>x</script>`)
	f.Add(`left-margin`, `"quote"`, `<i>italic <span class="nocase">text</span></i>`)
	f.Fuzz(func(t *testing.T, disp, affix, val string) {
		esc := func(s string) string {
			s = strings.ReplaceAll(s, "&", "&amp;")
			s = strings.ReplaceAll(s, "<", "&lt;")
			s = strings.ReplaceAll(s, ">", "&gt;")
			s = strings.ReplaceAll(s, `"`, "&quot;")
			return s
		}
		xml := fmt.Sprintf(`<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
			<citation><layout prefix="%s" suffix="%s"><text variable="title" display="%s"/></layout></citation>
			<bibliography><layout><text variable="title" display="%s" prefix="%s"/></layout></bibliography>
		</style>`, esc(affix), esc(affix), esc(disp), esc(disp), esc(affix))
		st, err := citeproc.ParseStyle([]byte(xml))
		if err != nil {
			return
		}
		p := citeproc.NewProcessor(st)
		p.AddItems(citeproc.Item{
			ID:      "1",
			Type:    csl.KindBook,
			Strings: map[csl.Variable]string{csl.VarTitle: val},
		})
		if r, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "1"}}}); err == nil {
			assertSafeCSLHTML(t, r.HTML())
		}
		if b, err := p.Bibliography(); err == nil {
			assertSafeCSLHTML(t, b.HTML())
		}
	})
}
