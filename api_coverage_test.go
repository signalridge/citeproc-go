package citeproc_test

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

const minimalBookStyleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><id>min</id><title>Min</title></info>
  <citation>
    <layout prefix="(" suffix=")" delimiter="; ">
      <text variable="title"/>
    </layout>
  </citation>
  <bibliography>
    <layout suffix=".">
      <text variable="title"/>
    </layout>
  </bibliography>
</style>`

const noBibStyleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>nobib</id><title>NoBib</title></info>
  <citation><layout><text variable="title"/></layout></citation>
</style>`

const noCitLayoutStyleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <info><id>nocit</id><title>NoCit</title></info>
</style>`

func TestFSLoadersAndWithLocaleFS(t *testing.T) {
	fsys := fstest.MapFS{
		"styles/min.csl":    &fstest.MapFile{Data: []byte(minimalBookStyleXML)},
		"locales-en-US.xml": &fstest.MapFile{Data: []byte(`<locale xmlns="http://purl.org/net/xbiblio/csl" xml:lang="en-US"><terms><term name="and">and</term></terms></locale>`)},
		"README.txt":        &fstest.MapFile{Data: []byte("ignored")},
		"sub/ignored.xml":   &fstest.MapFile{Data: []byte("ignored")},
	}

	st, err := citeproc.LoadStyle(fsys, "styles/min.csl")
	if err != nil || st.Info.Title != "Min" {
		t.Fatalf("LoadStyle = (%+v, %v)", st, err)
	}
	loc, err := citeproc.LoadLocale(fsys, "locales-en-US.xml")
	if err != nil || loc.Lang != "en-US" {
		t.Fatalf("LoadLocale = (%+v, %v)", loc, err)
	}
	locs, err := citeproc.LoadLocales(fsys)
	if err != nil || len(locs) != 1 || locs[0].Lang != "en-US" {
		t.Fatalf("LoadLocales = (%+v, %v)", locs, err)
	}

	// Error cases for nil FS and missing files.
	if _, err := citeproc.LoadStyle(nil, "a.csl"); err == nil || !strings.Contains(err.Error(), "nil fs.FS") {
		t.Errorf("LoadStyle(nil) = %v", err)
	}
	if _, err := citeproc.LoadStyle(fsys, "missing.csl"); err == nil || !strings.Contains(err.Error(), "load style") {
		t.Errorf("LoadStyle(missing) = %v", err)
	}
	if _, err := citeproc.LoadLocale(nil, "a.xml"); err == nil || !strings.Contains(err.Error(), "nil fs.FS") {
		t.Errorf("LoadLocale(nil) = %v", err)
	}
	if _, err := citeproc.LoadLocale(fsys, "missing.xml"); err == nil || !strings.Contains(err.Error(), "load locale") {
		t.Errorf("LoadLocale(missing) = %v", err)
	}
	if _, err := citeproc.LoadLocales(nil); err == nil || !strings.Contains(err.Error(), "nil fs.FS") {
		t.Errorf("LoadLocales(nil) = %v", err)
	}

	badFS := fstest.MapFS{
		"locales-bad.xml": &fstest.MapFile{Data: []byte(`<not-locale/>`)},
	}
	if _, err := citeproc.LoadLocales(badFS); err == nil {
		t.Errorf("LoadLocales(badFS) expected error")
	}

	// WithLocaleFS success and error propagation.
	pOK := citeproc.NewProcessor(st, citeproc.WithLocaleFS(fsys))
	pOK.AddItems(citeproc.Item{ID: "1", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Alpha"}})
	if out, err := pOK.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "1"}}}); err != nil || out.Plain() != "(Alpha)" {
		t.Errorf("WithLocaleFS valid Cite = (%q, %v)", out.Plain(), err)
	}

	for _, opt := range []citeproc.Option{
		citeproc.WithLocaleFS(nil),
		citeproc.WithLocaleFS(badFS),
	} {
		pErr := citeproc.NewProcessor(st, opt)
		if _, err := pErr.Cite(citeproc.Cluster{}); err == nil {
			t.Errorf("expected initErr from Cite")
		}
		if _, err := pErr.Citations(); err == nil {
			t.Errorf("expected initErr from Citations")
		}
		if _, err := pErr.CitationClusters(); err == nil {
			t.Errorf("expected initErr from CitationClusters")
		}
		if _, err := pErr.Bibliography(); err == nil {
			t.Errorf("expected initErr from Bibliography")
		}
		if _, err := pErr.SetClusters(nil); err == nil {
			t.Errorf("expected initErr from SetClusters")
		}
		if _, err := pErr.PreviewCluster(0, citeproc.Cluster{}); err == nil {
			t.Errorf("expected initErr from PreviewCluster")
		}
	}
}

func TestProcessorCatalogUncitedAndErrorPaths(t *testing.T) {
	st, err := citeproc.ParseStyle([]byte(minimalBookStyleXML))
	if err != nil {
		t.Fatal(err)
	}
	noBib, err := citeproc.ParseStyle([]byte(noBibStyleXML))
	if err != nil {
		t.Fatal(err)
	}
	noCit, err := citeproc.ParseStyle([]byte(noCitLayoutStyleXML))
	if err != nil {
		t.Fatal(err)
	}

	// Nil style and missing citation layout errors across Processor methods.
	for _, tc := range []struct {
		name    string
		style   *citeproc.Style
		wantErr string
	}{
		{"nil style", nil, "nil style"},
		{"no citation layout", noCit, "no <citation><layout>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := citeproc.NewProcessor(tc.style)
			if _, err := p.Cite(citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Cite err = %v, want %q", err, tc.wantErr)
			}
			if _, err := p.CiteCluster(citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("CiteCluster err = %v, want %q", err, tc.wantErr)
			}
			if _, err := p.Citations(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Citations err = %v, want %q", err, tc.wantErr)
			}
			if _, err := p.CitationClusters(); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("CitationClusters err = %v, want %q", err, tc.wantErr)
			}
			if _, err := p.SetClusters(nil); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("SetClusters err = %v, want %q", err, tc.wantErr)
			}
			if _, err := p.PreviewCluster(0, citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("PreviewCluster err = %v, want %q", err, tc.wantErr)
			}
		})
	}

	if _, err := citeproc.NewProcessor(nil).Bibliography(); err == nil || !strings.Contains(err.Error(), "nil style") {
		t.Errorf("nil style Bibliography err = %v", err)
	}
	if bib, err := citeproc.NewProcessor(noBib).Bibliography(); err != nil || len(bib.Entries) != 0 {
		t.Errorf("no-bib Bibliography = (%+v, %v), want empty nil err", bib, err)
	}

	// RemoveItems, AddUncitedItems, SetUncitedItems, CiteCluster, CitationClusters.
	p := citeproc.NewProcessor(st)
	p.AddItems(
		citeproc.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Book A"}},
		citeproc.Item{ID: "b", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Book B"}},
		citeproc.Item{ID: "c", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Book C"}},
	)
	p.RemoveItems() // no-op
	p.RemoveItems("nonexistent")
	p.AddUncitedItems() // no-op
	p.AddUncitedItems("", "b", "b", "unknown")

	co, err := p.CiteCluster(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil || co.Rendered.Plain() != "(Book A)" || len(co.Items) != 1 || co.Items[0].ID != "a" || co.Items[0].Rendered.Plain() != "(Book A)" {
		t.Fatalf("CiteCluster = (%+v, %v)", co, err)
	}
	if _, err := p.CiteCluster(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "missing"}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
		t.Errorf("CiteCluster(missing) err = %v, want ErrUnknownItem", err)
	}

	allCO, err := p.CitationClusters()
	if err != nil || len(allCO) != 1 || allCO[0].Rendered.Plain() != "(Book A)" || len(allCO[0].Items) != 1 || allCO[0].Items[0].Rendered.Plain() != "(Book A)" {
		t.Fatalf("CitationClusters = (%+v, %v)", allCO, err)
	}

	bib, err := p.Bibliography()
	if err != nil || len(bib.Entries) != 2 ||
		bib.Entries[0].ID != "a" || bib.Entries[0].Rendered.Plain() != "Book A." ||
		bib.Entries[1].ID != "b" || bib.Entries[1].Rendered.Plain() != "Book B." {
		t.Fatalf("Bibliography with uncited b = (%+v, %v), want [a: Book A., b: Book B.]", bib.Entries, err)
	}

	// SetUncitedItems replaces uncited list; empty call clears it.
	p.SetUncitedItems("", "c", "c")
	bib, err = p.Bibliography()
	if err != nil || len(bib.Entries) != 2 ||
		bib.Entries[0].ID != "a" || bib.Entries[0].Rendered.Plain() != "Book A." ||
		bib.Entries[1].ID != "c" || bib.Entries[1].Rendered.Plain() != "Book C." {
		t.Fatalf("Bibliography after SetUncitedItems(c) = (%+v, %v), want [a: Book A., c: Book C.]", bib.Entries, err)
	}
	p.SetUncitedItems()
	p.RemoveItems("c")
	bib, err = p.Bibliography()
	if err != nil || len(bib.Entries) != 1 || bib.Entries[0].ID != "a" || bib.Entries[0].Rendered.Plain() != "Book A." {
		t.Fatalf("Bibliography after clearing uncited and removing c = (%+v, %v), want [a: Book A.]", bib.Entries, err)
	}
}

func TestDocumentUpsertDeletePreviewAndErrors(t *testing.T) {
	st, err := citeproc.ParseStyle([]byte(minimalBookStyleXML))
	if err != nil {
		t.Fatal(err)
	}
	p := citeproc.NewProcessor(st)
	p.AddItems(
		citeproc.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Alpha"}},
		citeproc.Item{ID: "b", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Beta"}},
		citeproc.Item{ID: "c", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Gamma"}},
	)

	// SetClusters duplicate ID and unknown item errors.
	if _, err := p.SetClusters([]citeproc.Cluster{
		{ID: "dup", Items: []citeproc.CiteItem{{ID: "a"}}},
		{ID: "dup", Items: []citeproc.CiteItem{{ID: "b"}}},
	}); err == nil || !strings.Contains(err.Error(), "duplicate cluster ID") {
		t.Errorf("SetClusters(dup) err = %v", err)
	}
	if _, err := p.SetClusters([]citeproc.Cluster{
		{ID: "x", Items: []citeproc.CiteItem{{ID: "missing"}}},
	}); !errors.Is(err, citeproc.ErrUnknownItem) {
		t.Errorf("SetClusters(missing) err = %v, want ErrUnknownItem", err)
	}

	// Insert via UpsertCluster at explicit index 0 and move existing cluster.
	if _, err := p.UpsertCluster(0, citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpsertCluster(0, citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	// Move c1 from index 1 to index 0.
	if _, err := p.UpsertCluster(0, citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "a"}}}); err != nil {
		t.Fatal(err)
	}
	movedCits, err := p.Citations()
	if err != nil || len(movedCits) != 2 || movedCits[0].Plain() != "(Alpha)" || movedCits[1].Plain() != "(Beta)" {
		t.Fatalf("Citations after move = (%+v, %v), want [(Alpha), (Beta)]", movedCits, err)
	}

	// Out-of-range UpsertCluster errors (existing and new).
	if _, err := p.UpsertCluster(5, citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "a"}}}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("UpsertCluster(existing, OOB) err = %v", err)
	}
	if _, err := p.UpsertCluster(5, citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "c"}}}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("UpsertCluster(new, OOB) err = %v", err)
	}

	// DeleteCluster unknown ID error.
	if _, err := p.DeleteCluster("missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("DeleteCluster(missing) err = %v", err)
	}

	// PreviewCluster: existing replacement, explicit index insert, and error cases without mutating state.
	prevExisting, err := p.PreviewCluster(-1, citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "c"}}})
	if err != nil || prevExisting.Rendered.Plain() != "(Gamma)" || len(prevExisting.Items) != 1 || prevExisting.Items[0].Rendered.Plain() != "(Gamma)" {
		t.Fatalf("PreviewCluster(existing) = (%+v, %v)", prevExisting, err)
	}
	prevAt0, err := p.PreviewCluster(0, citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "c"}}})
	if err != nil || prevAt0.Rendered.Plain() != "(Gamma)" || len(prevAt0.Items) != 1 || prevAt0.Items[0].Rendered.Plain() != "(Gamma)" {
		t.Fatalf("PreviewCluster(new at 0) = (%+v, %v)", prevAt0, err)
	}
	// Verify processor clusters were NOT mutated by PreviewCluster.
	cits, err := p.Citations()
	if err != nil || len(cits) != 2 || cits[0].Plain() != "(Alpha)" || cits[1].Plain() != "(Beta)" {
		t.Fatalf("PreviewCluster mutated state: %+v, err=%v", cits, err)
	}

	if _, err := p.PreviewCluster(5, citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "a"}}}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("PreviewCluster(existing, OOB) err = %v", err)
	}
	if _, err := p.PreviewCluster(5, citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "c"}}}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("PreviewCluster(new, OOB) err = %v", err)
	}
	if _, err := p.PreviewCluster(0, citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "missing"}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
		t.Errorf("PreviewCluster(missing item) err = %v", err)
	}
}

func TestSessionHelpersAndErrorPaths(t *testing.T) {
	enUS, err := locales.Load("en-US")
	if err != nil {
		t.Fatal(err)
	}
	st, err := citeproc.ParseStyle([]byte(minimalBookStyleXML))
	if err != nil {
		t.Fatal(err)
	}

	sess := citeproc.NewSession(st, citeproc.WithLocales(enUS), citeproc.WithDefaultLocale("en-GB"))
	if got := sess.EffectiveLocale(); got != "en-GB" {
		t.Errorf("EffectiveLocale() = %q, want en-GB", got)
	}

	sess.AddItems(
		citeproc.Item{ID: "a", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Alpha"}},
		citeproc.Item{ID: "b", Type: csl.KindBook, Strings: map[csl.Variable]string{csl.VarTitle: "Beta"}},
	)
	sess.SetUncitedItems("b")

	// InsertCluster with empty ID auto-allocates CLUSTER-1.
	u1, err := sess.InsertCluster(0, citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "a"}}})
	if err != nil || len(u1.Clusters) != 1 || u1.Clusters[0].ID != "CLUSTER-1" || u1.Clusters[0].Rendered.Plain() != "(Alpha)" ||
		len(u1.ChangedIDs) != 1 || u1.ChangedIDs[0] != "CLUSTER-1" {
		t.Fatalf("auto-ID InsertCluster = (%+v, %v)", u1, err)
	}

	// Clusters() returns defensive copy.
	snap := sess.Clusters()
	if len(snap) != 1 || snap[0].ID != "CLUSTER-1" {
		t.Fatalf("Clusters() = %+v", snap)
	}
	snap[0].Items[0].ID = "mutated"
	if sess.Clusters()[0].Items[0].ID != "a" {
		t.Errorf("Session.Clusters() did not return a defensive copy")
	}

	bib, err := sess.Bibliography()
	if err != nil || len(bib.Entries) != 2 ||
		bib.Entries[0].ID != "a" || bib.Entries[0].Rendered.Plain() != "Alpha." ||
		bib.Entries[1].ID != "b" || bib.Entries[1].Rendered.Plain() != "Beta." {
		t.Fatalf("Session.Bibliography() = (%+v, %v), want [a: Alpha., b: Beta.]", bib.Entries, err)
	}
	sess.RemoveItems("b")
	bib, err = sess.Bibliography()
	if err != nil || len(bib.Entries) != 1 || bib.Entries[0].ID != "a" || bib.Entries[0].Rendered.Plain() != "Alpha." {
		t.Fatalf("Session.Bibliography() after RemoveItems = (%+v, %v), want [a: Alpha.]", bib.Entries, err)
	}

	// ApplyCitationsStep with HasNote and unknown placement ID.
	uStep, err := sess.ApplyCitationsStep(
		citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "a"}}},
		[]citeproc.ClusterPlacement{
			{ID: "CLUSTER-1", NoteIndex: 1, HasNote: true},
			{ID: "nonexistent-id", NoteIndex: 99, HasNote: true},
			{ID: "c2", NoteIndex: 2, HasNote: true},
		},
	)
	if err != nil || len(uStep.Clusters) != 2 || sess.Clusters()[1].NoteIndex != 2 ||
		uStep.Clusters[0].Rendered.Plain() != "(Alpha)" || uStep.Clusters[1].Rendered.Plain() != "(Alpha)" ||
		len(uStep.ChangedIDs) != 1 || uStep.ChangedIDs[0] != "c2" {
		t.Fatalf("ApplyCitationsStep = (%+v, %v)", uStep, err)
	}

	// Session error paths.
	if _, err := sess.InsertCluster(-1, citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("InsertCluster(-1) err = %v", err)
	}
	if _, err := sess.InsertCluster(0, citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "a"}}}); err == nil || !strings.Contains(err.Error(), "duplicate cluster ID") {
		t.Errorf("InsertCluster(dup) err = %v", err)
	}
	if _, err := sess.InsertCluster(0, citeproc.Cluster{ID: "c3", Items: []citeproc.CiteItem{{ID: "missing"}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
		t.Errorf("InsertCluster(missing) err = %v", err)
	}
	if _, err := sess.UpdateCluster(citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), "non-empty ID") {
		t.Errorf("UpdateCluster(empty ID) err = %v", err)
	}
	if _, err := sess.UpdateCluster(citeproc.Cluster{ID: "nope"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("UpdateCluster(nope) err = %v", err)
	}
	if _, err := sess.UpdateCluster(citeproc.Cluster{ID: "c2", Items: []citeproc.CiteItem{{ID: "missing"}}}); !errors.Is(err, citeproc.ErrUnknownItem) {
		t.Errorf("UpdateCluster(missing) err = %v", err)
	}
	if _, err := sess.RemoveCluster("nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("RemoveCluster(nope) err = %v", err)
	}
	if _, err := sess.MoveCluster("nope", 0); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("MoveCluster(nope) err = %v", err)
	}
	if _, err := sess.MoveCluster("c2", 99); err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("MoveCluster(OOB) err = %v", err)
	}

	// Nil style / missing layout in Session.
	noCit, _ := citeproc.ParseStyle([]byte(noCitLayoutStyleXML))
	if _, err := citeproc.NewSession(nil).AppendCluster(citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), "nil style") {
		t.Errorf("nil style session err = %v", err)
	}
	if _, err := citeproc.NewSession(noCit).AppendCluster(citeproc.Cluster{}); err == nil || !strings.Contains(err.Error(), "no <citation><layout>") {
		t.Errorf("no-layout session err = %v", err)
	}
}
