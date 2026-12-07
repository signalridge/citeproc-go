package citeproc_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func TestSessionYearSuffixAfterInsert(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	apa := loadGoldenStyle(t, "apa.csl")
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"d1","type":"article-journal","title":"Alpha Study","author":[{"family":"Doe","given":"Jane"}],"issued":{"date-parts":[[2020]]}},
		{"id":"d2","type":"article-journal","title":"Beta Study","author":[{"family":"Doe","given":"Jane"}],"issued":{"date-parts":[[2020]]}},
		{"id":"r1","type":"article-journal","title":"Unrelated Work","author":[{"family":"Roe","given":"John"}],"issued":{"date-parts":[[2019]]}}
	]`))
	if err != nil {
		t.Fatal(err)
	}

	sess := citeproc.NewSession(apa, citeproc.WithLocales(allLocales...))
	sess.AddItems(items...)

	// Step 1: Cite d1 -> "(Doe, 2020)"
	u1, err := sess.AppendCluster(citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "d1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if u1.Clusters[0].Rendered.Plain() != "(Doe, 2020)" {
		t.Fatalf("step 1 c1 = %q, want (Doe, 2020)", u1.Clusters[0].Rendered.Plain())
	}
	if !reflect.DeepEqual(u1.ChangedIDs, []string{"c1"}) {
		t.Fatalf("step 1 ChangedIDs = %v, want [c1]", u1.ChangedIDs)
	}

	// Step 2: Cite unrelated r1 -> c1 MUST NOT change!
	u2, err := sess.AppendCluster(citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "r1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(u2.ChangedIDs, []string{"c2"}) {
		t.Fatalf("step 2 ChangedIDs = %v, want [c2]", u2.ChangedIDs)
	}
	if u2.Clusters[0].Changed {
		t.Errorf("step 2 unexpectedly marked c1 changed")
	}

	// Step 3: Insert d2 at index 1 (between c1 and c2) -> c1 transitions 2020 -> 2020a,
	// c3 renders 2020b, while c2 stays unchanged!
	u3, err := sess.InsertCluster(1, citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "d2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if u3.Clusters[0].Rendered.Plain() != "(Doe, 2020a)" {
		t.Errorf("step 3 c1 = %q, want (Doe, 2020a)", u3.Clusters[0].Rendered.Plain())
	}
	if u3.Clusters[1].Rendered.Plain() != "(Doe, 2020b)" {
		t.Errorf("step 3 c3 = %q, want (Doe, 2020b)", u3.Clusters[1].Rendered.Plain())
	}
	if u3.Clusters[2].Rendered.Plain() != "(Roe, 2019)" {
		t.Errorf("step 3 c2 = %q, want (Roe, 2019)", u3.Clusters[2].Rendered.Plain())
	}
	if !reflect.DeepEqual(u3.ChangedIDs, []string{"c1", "c3"}) {
		t.Fatalf("step 3 ChangedIDs = %v, want [c1 c3]", u3.ChangedIDs)
	}

	// Step 4: Remove c3 -> c1 transitions back 2020a -> 2020!
	u4, err := sess.RemoveCluster("c3")
	if err != nil {
		t.Fatal(err)
	}
	if u4.Clusters[0].Rendered.Plain() != "(Doe, 2020)" {
		t.Errorf("step 4 c1 = %q, want (Doe, 2020)", u4.Clusters[0].Rendered.Plain())
	}
	if !reflect.DeepEqual(u4.ChangedIDs, []string{"c1"}) {
		t.Fatalf("step 4 ChangedIDs = %v, want [c1]", u4.ChangedIDs)
	}
}

func TestSessionNumericRenumberingAfterInsertAndMove(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	ieee := loadGoldenStyle(t, "ieee.csl")
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"a","type":"book","title":"First Book","author":[{"family":"Alpha","given":"A."}],"issued":{"date-parts":[[2020]]}},
		{"id":"b","type":"book","title":"Second Book","author":[{"family":"Beta","given":"B."}],"issued":{"date-parts":[[2021]]}},
		{"id":"c","type":"book","title":"Third Book","author":[{"family":"Gamma","given":"C."}],"issued":{"date-parts":[[2022]]}}
	]`))
	if err != nil {
		t.Fatal(err)
	}

	sess := citeproc.NewSession(ieee, citeproc.WithLocales(allLocales...))
	sess.AddItems(items...)

	if _, err := sess.AppendCluster(citeproc.Cluster{ID: "cA", Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	u2, err := sess.AppendCluster(citeproc.Cluster{ID: "cB", Items: []citeproc.CiteItem{{ID: "b"}}})
	if err != nil {
		t.Fatal(err)
	}
	if u2.Clusters[0].Rendered.Plain() != "[1]" || u2.Clusters[1].Rendered.Plain() != "[2]" {
		t.Fatalf("before insert: %q, %q", u2.Clusters[0].Rendered.Plain(), u2.Clusters[1].Rendered.Plain())
	}

	// Insert cC at index 0 -> cC becomes [1], cA renumbers [1]->[2], cB renumbers [2]->[3]!
	u3, err := sess.InsertCluster(0, citeproc.Cluster{ID: "cC", Items: []citeproc.CiteItem{{ID: "c"}}})
	if err != nil {
		t.Fatal(err)
	}
	if u3.Clusters[0].Rendered.Plain() != "[1]" || u3.Clusters[1].Rendered.Plain() != "[2]" || u3.Clusters[2].Rendered.Plain() != "[3]" {
		t.Fatalf("after insert at 0: %q %q %q", u3.Clusters[0].Rendered.Plain(), u3.Clusters[1].Rendered.Plain(), u3.Clusters[2].Rendered.Plain())
	}
	if !reflect.DeepEqual(u3.ChangedIDs, []string{"cC", "cA", "cB"}) {
		t.Fatalf("after insert ChangedIDs = %v, want [cC cA cB]", u3.ChangedIDs)
	}

	// Move cB (currently index 2, [3]) to index 0 -> order is [cB, cC, cA] =>
	// cB: [3]->[1], cC: [1]->[2], cA: [2]->[3]! All three renumbered!
	u4, err := sess.MoveCluster("cB", 0)
	if err != nil {
		t.Fatal(err)
	}
	if u4.Clusters[0].ID != "cB" || u4.Clusters[0].Rendered.Plain() != "[1]" ||
		u4.Clusters[1].ID != "cC" || u4.Clusters[1].Rendered.Plain() != "[2]" ||
		u4.Clusters[2].ID != "cA" || u4.Clusters[2].Rendered.Plain() != "[3]" {
		t.Fatalf("after move: %+v", u4.Clusters)
	}
	if !reflect.DeepEqual(u4.ChangedIDs, []string{"cB", "cC", "cA"}) {
		t.Fatalf("after move ChangedIDs = %v, want [cB cC cA]", u4.ChangedIDs)
	}

	// Verify live bibliography reflects new order [1] Beta, [2] Gamma, [3] Alpha.
	bib, err := sess.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 3 || bib.Entries[0].ID != "b" || bib.Entries[1].ID != "c" || bib.Entries[2].ID != "a" {
		t.Fatalf("unexpected bib order after move: %+v", bib.Entries)
	}

	// UpdateCluster edits cB in place to add a locator.
	u5, err := sess.UpdateCluster(citeproc.Cluster{
		ID:    "cB",
		Items: []citeproc.CiteItem{{ID: "b", Locator: "12", LocatorType: csl.LocatorPage}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u5.Clusters[0].Rendered.Plain(), "12") {
		t.Errorf("updated cB missing locator: %q", u5.Clusters[0].Rendered.Plain())
	}
	if !reflect.DeepEqual(u5.ChangedIDs, []string{"cB"}) {
		t.Errorf("update ChangedIDs = %v, want [cB]", u5.ChangedIDs)
	}
}

func TestSessionIbidAndFirstReferenceNoteNumberChanges(t *testing.T) {
	styleXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="note" version="1.0">
  <info><title>Note Supra Test</title><id>http://example.org/note-supra</id><updated>2026-01-01T00:00:00Z</updated></info>
  <citation>
    <layout suffix=".">
      <choose>
        <if position="ibid">
          <text term="ibid" text-case="capitalize-first"/>
        </if>
        <else-if position="subsequent">
          <group delimiter=", ">
            <names variable="author"><name form="short"/></names>
            <text variable="first-reference-note-number" prefix="supra note "/>
          </group>
        </else-if>
        <else>
          <group delimiter=", ">
            <names variable="author"><name/></names>
            <text variable="title"/>
          </group>
        </else>
      </choose>
    </layout>
  </citation>
</style>`
	st, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		t.Fatal(err)
	}
	allLocales, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	items, err := citeproc.ParseItems([]byte(`[
		{"id":"a","type":"book","title":"Book A","author":[{"family":"Doe","given":"John"}]},
		{"id":"b","type":"book","title":"Book B","author":[{"family":"Roe","given":"Jane"}]}
	]`))
	if err != nil {
		t.Fatal(err)
	}

	sess := citeproc.NewSession(st, citeproc.WithLocales(allLocales...))
	sess.AddItems(items...)

	if _, err := sess.AppendCluster(citeproc.Cluster{ID: "n1", Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	u2, err := sess.AppendCluster(citeproc.Cluster{ID: "n2", Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	if u2.Clusters[1].Rendered.Plain() != "Ibid." {
		t.Fatalf("expected Ibid., got %q", u2.Clusters[1].Rendered.Plain())
	}

	// Insert nMid (Book B) between n1 and n2 -> n2 transitions from "Ibid." to "Doe, supra note 1."!
	u3, err := sess.InsertCluster(1, citeproc.Cluster{ID: "nMid", Items: []citeproc.CiteItem{{ID: "b"}}})
	if err != nil {
		t.Fatal(err)
	}
	if u3.Clusters[2].Rendered.Plain() != "Doe, supra note 1." {
		t.Fatalf("n2 after insert between = %q, want 'Doe, supra note 1.'", u3.Clusters[2].Rendered.Plain())
	}
	if !reflect.DeepEqual(u3.ChangedIDs, []string{"nMid", "n2"}) {
		t.Fatalf("after insert ChangedIDs = %v, want [nMid n2]", u3.ChangedIDs)
	}

	// Move nMid to index 0 (before n1) -> n1 shifts from note 1 to note 2,
	// and n2 becomes "Ibid." (since n1 and n2 are now adjacent again)!
	u4, err := sess.MoveCluster("nMid", 0)
	if err != nil {
		t.Fatal(err)
	}
	if u4.Clusters[2].Rendered.Plain() != "Ibid." {
		t.Fatalf("n2 after moving nMid to 0 = %q, want 'Ibid.'", u4.Clusters[2].Rendered.Plain())
	}
	if !reflect.DeepEqual(u4.ChangedIDs, []string{"nMid", "n2"}) {
		t.Fatalf("after move ChangedIDs = %v, want [nMid n2]", u4.ChangedIDs)
	}
}
