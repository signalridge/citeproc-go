package citeproc_test

import (
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func TestDocumentSetClustersYearSuffixRetroactive(t *testing.T) {
	style := loadGoldenStyle(t, "apa.csl")
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(
		csl.Item{
			ID:      "zeta",
			Type:    "article-journal",
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "Alice"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
			Strings: map[csl.Variable]string{csl.VarTitle: "Zeta Systems", csl.VarContainerTitle: "Journal A"},
		},
		csl.Item{
			ID:      "alpha",
			Type:    "article-journal",
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "Alice"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
			Strings: map[csl.Variable]string{csl.VarTitle: "Alpha Systems", csl.VarContainerTitle: "Journal B"},
		},
		csl.Item{
			ID:      "other",
			Type:    "book",
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Jones", Given: "Bob"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2019, HasYear: true}}},
			Strings: map[csl.Variable]string{csl.VarTitle: "Independent Work", csl.VarPublisher: "Press"},
		},
	)

	// Step 1: Cite zeta and other.
	u1, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "zeta"}}},
		{ID: "c-other", Items: []citeproc.CiteItem{{ID: "other"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(u1.ChangedClusters) != 2 || !u1.BibChanged || u1.Bibliography == nil || len(u1.Bibliography.Entries) != 2 {
		t.Fatalf("unexpected u1: changed=%d bibChanged=%v entries=%v", len(u1.ChangedClusters), u1.BibChanged, u1.Bibliography)
	}
	if got := u1.ChangedClusters[0].Rendered.Plain(); got != "(Smith, 2020)" {
		t.Fatalf("c1 = %q, want (Smith, 2020)", got)
	}

	// Step 2: Insert alpha at the end via UpsertCluster; c1 must retroactively change to (Smith, 2020b),
	// while c-other stays unchanged (not in ChangedClusters)!
	u2, err := proc.UpsertCluster(-1, citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "alpha"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !u2.BibChanged || u2.Bibliography == nil || len(u2.Bibliography.Entries) != 3 {
		t.Fatalf("expected bibliography update with 3 entries, got bibChanged=%v", u2.BibChanged)
	}
	changedByID := make(map[string]citeproc.ClusterDelta)
	for _, d := range u2.ChangedClusters {
		changedByID[d.ID] = d
	}
	if _, ok := changedByID["c-other"]; ok {
		t.Fatalf("c-other should not be reported changed when unaffected")
	}
	if d, ok := changedByID["c1"]; !ok || !d.TextChanged || d.Rendered.Plain() != "(Smith, 2020b)" {
		t.Fatalf("c1 delta = %+v, want TextChanged=true (Smith, 2020b)", d)
	}
	if d, ok := changedByID["c2"]; !ok || !d.TextChanged || d.Rendered.Plain() != "(Smith, 2020a)" {
		t.Fatalf("c2 delta = %+v, want TextChanged=true (Smith, 2020a)", d)
	}

	// Step 3: Delete c2; c1 must revert to (Smith, 2020) and RemovedClusterIDs must list c2.
	u3, err := proc.DeleteCluster("c2")
	if err != nil {
		t.Fatal(err)
	}
	if len(u3.RemovedClusterIDs) != 1 || u3.RemovedClusterIDs[0] != "c2" {
		t.Fatalf("RemovedClusterIDs = %v, want [c2]", u3.RemovedClusterIDs)
	}
	if len(u3.ChangedClusters) != 1 || u3.ChangedClusters[0].ID != "c1" || u3.ChangedClusters[0].Rendered.Plain() != "(Smith, 2020)" {
		t.Fatalf("u3 ChangedClusters = %+v, want only c1=(Smith, 2020)", u3.ChangedClusters)
	}

	// Step 4: Idempotent SetClusters with same state produces zero changes and BibChanged=false.
	u4, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "zeta"}}},
		{ID: "c-other", Items: []citeproc.CiteItem{{ID: "other"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(u4.ChangedClusters) != 0 || len(u4.RemovedClusterIDs) != 0 || u4.BibChanged {
		t.Fatalf("expected no-op update, got changed=%d removed=%v bibChanged=%v", len(u4.ChangedClusters), u4.RemovedClusterIDs, u4.BibChanged)
	}
}

func TestDocumentNumericRenumberingAndPreview(t *testing.T) {
	style := loadGoldenStyle(t, "ieee.csl")
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(
		csl.Item{ID: "p1", Type: "article-journal", Strings: map[csl.Variable]string{csl.VarTitle: "Paper One"}, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "First", Given: "A."}}}},
		csl.Item{ID: "p2", Type: "article-journal", Strings: map[csl.Variable]string{csl.VarTitle: "Paper Two"}, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Second", Given: "B."}}}},
		csl.Item{ID: "p3", Type: "article-journal", Strings: map[csl.Variable]string{csl.VarTitle: "Paper Three"}, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Third", Given: "C."}}}},
	)

	if _, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "p1"}}},
		{ID: "c2", Items: []citeproc.CiteItem{{ID: "p2"}}},
	}); err != nil {
		t.Fatal(err)
	}

	// Non-mutating PreviewCluster inserting p3 at index 0 must render [1] without mutating state.
	prev, err := proc.PreviewCluster(0, citeproc.Cluster{ID: "preview", Items: []citeproc.CiteItem{{ID: "p3"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := prev.Rendered.Plain(); got != "[1]" {
		t.Fatalf("preview = %q, want [1]", got)
	}
	// Verify processor state was untouched by PreviewCluster.
	cits, err := proc.Citations()
	if err != nil {
		t.Fatal(err)
	}
	if len(cits) != 2 || cits[0].Plain() != "[1]" || cits[1].Plain() != "[2]" {
		t.Fatalf("PreviewCluster mutated processor state: %v", cits)
	}

	// Commit inserting p3 at index 0: c1 -> [2], c2 -> [3].
	u, err := proc.UpsertCluster(0, citeproc.Cluster{ID: "c0", Items: []citeproc.CiteItem{{ID: "p3"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(u.ChangedClusters) != 3 {
		t.Fatalf("expected 3 changed clusters, got %d", len(u.ChangedClusters))
	}
	want := []string{"[1]", "[2]", "[3]"}
	for i, d := range u.ChangedClusters {
		if d.Rendered.Plain() != want[i] {
			t.Fatalf("cluster[%d] (%s) = %q, want %q", i, d.ID, d.Rendered.Plain(), want[i])
		}
	}

	// RemoveItems removes p2 from catalog; next SetClusters drops it from bibliography.
	proc.RemoveItems("p2")
	u2, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c0", Items: []citeproc.CiteItem{{ID: "p3"}}},
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "p1"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if u2.Bibliography == nil || len(u2.Bibliography.Entries) != 2 {
		t.Fatalf("expected 2 bib entries after RemoveItems, got %v", u2.Bibliography)
	}
}

func TestDocumentZeroClusterBibliographyEmpty(t *testing.T) {
	style := loadGoldenStyle(t, "apa.csl")
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	items := []csl.Item{
		{
			ID:      "a",
			Type:    "book",
			Strings: map[csl.Variable]string{csl.VarTitle: "Book A"},
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Alpha", Given: "A."}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
		},
		{
			ID:      "b",
			Type:    "book",
			Strings: map[csl.Variable]string{csl.VarTitle: "Book B"},
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Beta", Given: "B."}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2021, HasYear: true}}},
		},
	}

	// 1. Bibliography-only mode (no citations ever registered): returns all added items.
	bibOnly := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	bibOnly.AddItems(items...)
	bAll, err := bibOnly.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bAll.Entries) != 2 {
		t.Fatalf("bibliography-only mode: got %d entries, want 2", len(bAll.Entries))
	}

	// 2. Document mode via SetClusters / DeleteCluster: removing the last cluster yields empty bibliography!
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(items...)
	if _, err := proc.SetClusters([]citeproc.Cluster{{ID: "c1", Items: []citeproc.CiteItem{{ID: "a"}}}}); err != nil {
		t.Fatal(err)
	}
	uEmpty, err := proc.DeleteCluster("c1")
	if err != nil {
		t.Fatal(err)
	}
	if uEmpty.Bibliography == nil || len(uEmpty.Bibliography.Entries) != 0 {
		t.Fatalf("after DeleteCluster(last): got %d bib entries, want 0", len(uEmpty.Bibliography.Entries))
	}
	bEmpty, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bEmpty.Entries) != 0 {
		t.Fatalf("Processor.Bibliography() after deleting all clusters: got %d entries, want 0", len(bEmpty.Entries))
	}

	// 3. Session mode: removing the last cluster yields empty bibliography!
	sess := citeproc.NewSession(style, citeproc.WithLocales(locs...))
	sess.AddItems(items...)
	if _, err := sess.AppendCluster(citeproc.Cluster{ID: "s1", Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.RemoveCluster("s1"); err != nil {
		t.Fatal(err)
	}
	bSess, err := sess.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bSess.Entries) != 0 {
		t.Fatalf("Session.Bibliography() after removing all clusters: got %d entries, want 0", len(bSess.Entries))
	}
}

func TestBibliographyDescendingCitationNumber(t *testing.T) {
	cases := []struct {
		name string
		sort string
	}{
		{
			name: "variable",
			sort: `<sort><key variable="citation-number" sort="descending"/></sort>`,
		},
		{
			name: "macro",
			sort: `<sort><key macro="cnum" sort="descending"/></sort>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			xmlStyle := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>Desc Num</title><id>desc-num</id></info>
  <macro name="cnum"><text variable="citation-number"/></macro>
  <citation>
    <layout delimiter=", "><text variable="citation-number" prefix="[" suffix="]"/></layout>
  </citation>
  <bibliography>
    ` + tc.sort + `
    <layout><text variable="citation-number" prefix="[" suffix="] "/><text variable="title"/></layout>
  </bibliography>
</style>`
			style, err := citeproc.ParseStyle([]byte(xmlStyle))
			if err != nil {
				t.Fatal(err)
			}
			proc := citeproc.NewProcessor(style)
			proc.AddItems(
				csl.Item{ID: "first", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "First Cited"}},
				csl.Item{ID: "second", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "Second Cited"}},
				csl.Item{ID: "third", Type: "book", Strings: map[csl.Variable]string{csl.VarTitle: "Third Cited"}},
			)
			if _, err := proc.SetClusters([]citeproc.Cluster{
				{ID: "c1", Items: []citeproc.CiteItem{{ID: "first"}, {ID: "second"}, {ID: "third"}}},
			}); err != nil {
				t.Fatal(err)
			}
			bib, err := proc.Bibliography()
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"[3] Third Cited", "[2] Second Cited", "[1] First Cited"}
			if len(bib.Entries) != len(want) {
				t.Fatalf("got %d entries, want %d", len(bib.Entries), len(want))
			}
			for i, w := range want {
				if got := bib.Entries[i].Rendered.Plain(); got != w {
					t.Errorf("entry[%d] = %q, want %q", i, got, w)
				}
			}
		})
	}
}

func TestWithCollatorCustomLocaleOrdering(t *testing.T) {
	xmlStyle := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><title>Author Sort</title><id>author-sort</id></info>
  <citation><layout><names variable="author"/></layout></citation>
  <bibliography>
    <sort><key variable="author"/></sort>
    <layout><names variable="author"/></layout>
  </bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}

	// Simulate Chinese pinyin collation (Chen < Li < Liu < Wang < Zhang < Zhao).
	pinyinRank := map[string]int{
		"陈明": 1, "李娜": 2, "刘洋": 3, "王强": 4, "张伟": 5, "赵敏": 6,
	}
	// Simulate Chinese stroke collation (Wang 4 < Liu 6 < Zhang/Li/Chen 7 < Zhao 9).
	strokeRank := map[string]int{
		"王强": 1, "刘洋": 2, "张伟": 3, "李娜": 4, "陈明": 5, "赵敏": 6,
	}
	makeRankCollator := func(ranks map[string]int) citeproc.StringCollator {
		return func(locale, a, b string) int {
			ra, okA := ranks[a]
			rb, okB := ranks[b]
			if okA && okB {
				if ra < rb {
					return -1
				}
				if ra > rb {
					return 1
				}
				return 0
			}
			return strings.Compare(a, b)
		}
	}

	zhItems := []csl.Item{
		{ID: "zhang", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "张", Given: "伟"}}}},
		{ID: "li", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "李", Given: "娜"}}}},
		{ID: "wang", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "王", Given: "强"}}}},
		{ID: "liu", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "刘", Given: "洋"}}}},
		{ID: "chen", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "陈", Given: "明"}}}},
		{ID: "zhao", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "赵", Given: "敏"}}}},
	}

	pPinyin := citeproc.NewProcessor(style, citeproc.WithCollator(makeRankCollator(pinyinRank)))
	pPinyin.AddItems(zhItems...)
	bPinyin, err := pPinyin.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	wantPinyin := []string{"chen", "li", "liu", "wang", "zhang", "zhao"}
	for i, w := range wantPinyin {
		if bPinyin.Entries[i].ID != w {
			t.Fatalf("pinyin[%d] = %q, want %q", i, bPinyin.Entries[i].ID, w)
		}
	}

	pStroke := citeproc.NewProcessor(style, citeproc.WithCollator(makeRankCollator(strokeRank)))
	pStroke.AddItems(zhItems...)
	bStroke, err := pStroke.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	wantStroke := []string{"wang", "liu", "zhang", "li", "chen", "zhao"}
	for i, w := range wantStroke {
		if bStroke.Entries[i].ID != w {
			t.Fatalf("stroke[%d] = %q, want %q", i, bStroke.Entries[i].ID, w)
		}
	}

	// Verify Swedish collation receives raw un-folded diacritics (ö > z).
	svCollator := func(locale, a, b string) int {
		if locale == "sv-SE" {
			aIsO := strings.HasPrefix(a, "Ö")
			bIsO := strings.HasPrefix(b, "Ö")
			if aIsO != bIsO {
				if aIsO {
					return 1
				}
				return -1
			}
		}
		return strings.Compare(a, b)
	}
	pSV := citeproc.NewProcessor(style, citeproc.WithDefaultLocale("sv-SE"), citeproc.WithCollator(svCollator))
	pSV.AddItems(
		csl.Item{ID: "ozil", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Özil"}}}},
		csl.Item{ID: "ozz", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Ozz"}}}},
		csl.Item{ID: "zeta", Type: "book", Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Zeta"}}}},
	)
	bSV, err := pSV.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	wantSV := []string{"ozz", "zeta", "ozil"}
	for i, w := range wantSV {
		if bSV.Entries[i].ID != w {
			t.Fatalf("sv-SE[%d] = %q, want %q", i, bSV.Entries[i].ID, w)
		}
	}
}

func TestDocumentUnaffectedSameSurnameSameYearNotTainted(t *testing.T) {
	const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><title>No Spurious Taint</title><id>no-spurious-taint</id></info>
  <citation et-al-min="3" et-al-use-first="1" et-al-subsequent-min="3" et-al-subsequent-use-first="1" disambiguate-add-names="true">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=" ">
        <names variable="author"><name form="short"/></names>
        <text variable="title"/>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}
	items := []csl.Item{
		{
			ID:      "s1",
			Type:    "book",
			Strings: map[csl.Variable]string{csl.VarTitle: "Apples"},
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "Alice"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
		},
		{
			ID:      "s2",
			Type:    "book",
			Strings: map[csl.Variable]string{csl.VarTitle: "Zebras"},
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Smith", Given: "Bob"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2020, HasYear: true}}},
		},
		{
			ID:      "j",
			Type:    "book",
			Strings: map[csl.Variable]string{csl.VarTitle: "Other"},
			Names:   map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "Jones", Given: "Carol"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2019, HasYear: true}}},
		},
	}

	// Processor Document API check.
	proc := citeproc.NewProcessor(style)
	proc.AddItems(items...)
	if _, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "s1"}}},
		{ID: "c2", Items: []citeproc.CiteItem{{ID: "j"}}},
	}); err != nil {
		t.Fatal(err)
	}
	u, err := proc.UpsertCluster(-1, citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "s2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(u.ChangedClusters) != 1 || u.ChangedClusters[0].ID != "c3" {
		t.Fatalf("Processor.UpsertCluster reported unexpected changed clusters: %+v (want only c3)", u.ChangedClusters)
	}

	// Session API check.
	sess := citeproc.NewSession(style)
	sess.AddItems(items...)
	if _, err := sess.AppendCluster(citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "s1"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.AppendCluster(citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "j"}}}); err != nil {
		t.Fatal(err)
	}
	su, err := sess.AppendCluster(citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "s2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(su.ChangedIDs) != 1 || su.ChangedIDs[0] != "c3" {
		t.Fatalf("Session ChangedIDs = %v, want [c3]", su.ChangedIDs)
	}
	if len(su.TaintedIDs) != 1 || su.TaintedIDs[0] != "c3" {
		t.Fatalf("Session TaintedIDs = %v, want [c3]", su.TaintedIDs)
	}

	// Auto-ID allocation must not collide with explicit CLUSTER-1 later in the same SetClusters call.
	proc2 := citeproc.NewProcessor(style)
	proc2.AddItems(items...)
	if _, err := proc2.SetClusters([]citeproc.Cluster{
		{ID: "", Items: []citeproc.CiteItem{{ID: "s1"}}},
		{ID: "CLUSTER-1", Items: []citeproc.CiteItem{{ID: "j"}}},
	}); err != nil {
		t.Fatalf("SetClusters auto-ID collided with explicit CLUSTER-1: %v", err)
	}
}
