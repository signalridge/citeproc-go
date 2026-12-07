package citeproc_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

const goldenItemsJSON = `[
  {
    "id": "p1",
    "type": "article-journal",
    "title": "Deep Residual Learning for Image Recognition",
    "author": [
      {"family": "He", "given": "Kaiming"},
      {"family": "Zhang", "given": "Xiangyu"},
      {"family": "Ren", "given": "Shaoqing"},
      {"family": "Sun", "given": "Jian"}
    ],
    "issued": {"date-parts": [[2016, 6]]},
    "container-title": "IEEE Transactions on Pattern Analysis and Machine Intelligence",
    "container-title-short": "IEEE Trans. Pattern Anal. Mach. Intell.",
    "volume": "38",
    "issue": "6",
    "page": "1120-1134",
    "DOI": "10.1109/TPAMI.2016.0001",
    "language": "en",
    "citation-key": "he2016deep"
  },
  {
    "id": "p2",
    "type": "paper-conference",
    "title": "Attention Is All You Need",
    "author": [
      {"family": "Vaswani", "given": "Ashish"},
      {"family": "Shazeer", "given": "Noam"}
    ],
    "editor": [
      {"family": "Guyon", "given": "Isabelle"},
      {"family": "von Luxburg", "given": "Ulrike"}
    ],
    "issued": {"date-parts": [[2017, 12]]},
    "container-title": "Advances in Neural Information Processing Systems",
    "page": "5998-6008",
    "publisher": "Curran Associates",
    "publisher-place": "Red Hook, NY",
    "language": "en",
    "citation-key": "vaswani2017attention"
  },
  {
    "id": "p3",
    "type": "book",
    "title": "Discipline and Punish: The Birth of the Prison",
    "author": [{"family": "Foucault", "given": "Michel"}],
    "translator": [{"family": "Sheridan", "given": "Alan"}],
    "issued": {"date-parts": [[1995]]},
    "publisher": "Vintage Books",
    "publisher-place": "New York",
    "edition": "2",
    "language": "en",
    "citation-key": "foucault1995discipline"
  },
  {
    "id": "p4",
    "type": "book",
    "title": "Deep Learning Foundations",
    "editor": [
      {"family": "Goodfellow", "given": "Ian"},
      {"family": "Bengio", "given": "Yoshua"}
    ],
    "issued": {"date-parts": [[2016]]},
    "publisher": "MIT Press",
    "publisher-place": "Cambridge, MA",
    "language": "en",
    "citation-key": "goodfellow2016deep"
  },
  {
    "id": "p5",
    "type": "article-journal",
    "title": "面向大语言模型的学术文献知识图谱构建方法",
    "author": [
      {"family": "张", "given": "伟"},
      {"family": "李", "given": "娜"},
      {"family": "王", "given": "强"},
      {"family": "刘", "given": "洋"}
    ],
    "issued": {"date-parts": [[2024, 3]]},
    "container-title": "计算机学报",
    "volume": "47",
    "issue": "3",
    "page": "512-528",
    "DOI": "10.11897/SP.J.1016.2024.00512",
    "language": "zh-CN",
    "citation-key": "zhang2024mianxiang"
  },
  {
    "id": "p6",
    "type": "book",
    "title": "计算机程序设计艺术：第1卷",
    "author": [{"family": "Knuth", "given": "Donald E."}],
    "translator": [{"family": "苏", "given": "运霖"}],
    "issued": {"date-parts": [[2016]]},
    "publisher": "人民邮电出版社",
    "publisher-place": "北京",
    "edition": "3",
    "language": "zh-CN",
    "citation-key": "knuth2016taocp"
  },
  {
    "id": "p7",
    "type": "chapter",
    "title": "什么是可复现的学术引用？",
    "author": [
      {"family": "陈", "given": "明"},
      {"family": "赵", "given": "敏"}
    ],
    "editor": [{"family": "周", "given": "涛"}],
    "issued": {"date-parts": [[2023]]},
    "container-title": "数字人文与科学计量学文集",
    "page": "45-68",
    "publisher": "清华大学出版社",
    "publisher-place": "北京",
    "language": "zh-CN",
    "citation-key": "chen2023shenme"
  },
  {
    "id": "p8",
    "type": "chapter",
    "title": "Why Open Citation Standards Matter?",
    "author": [{"literal": "World Health Organization"}],
    "editor": [{"family": "Doe", "given": "Jane"}],
    "issued": {"date-parts": [[2022]]},
    "container-title": "Handbook of Scholarly Publishing",
    "page": "101-125",
    "publisher": "Academic Press",
    "publisher-place": "London",
    "language": "en",
    "citation-key": "who2022why"
  }
]`

func loadGoldenStyle(t *testing.T, name string) *citeproc.Style {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "golden", "styles", name))
	if err != nil {
		t.Fatalf("read style %s: %v", name, err)
	}
	st, err := citeproc.ParseStyle(data)
	if err != nil {
		t.Fatalf("parse style %s: %v", name, err)
	}
	return st
}

func TestGoldenCorpus(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatalf("locales.All: %v", err)
	}
	items, err := citeproc.ParseItems([]byte(goldenItemsJSON))
	if err != nil {
		t.Fatalf("ParseItems: %v", err)
	}

	cases := []struct {
		name       string
		styleFile  string
		locale     string
		goldenFile string
	}{
		{"APA 7th (en-US)", "apa.csl", "en-US", "apa.en-US.bib.golden"},
		{"Chicago 18th author-date (en-US)", "chicago-author-date.csl", "en-US", "chicago-author-date.en-US.bib.golden"},
		{"GB/T 7714-2015 numeric (zh-CN)", "china-national-standard-gb-t-7714-2015-numeric.csl", "zh-CN", "gb-t-7714-2015.zh-CN.bib.golden"},
		{"IEEE (en-US)", "ieee.csl", "en-US", "ieee.en-US.bib.golden"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := loadGoldenStyle(t, tc.styleFile)
			proc := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale(tc.locale))
			proc.AddItems(items...)

			bib, err := proc.Bibliography()
			if err != nil {
				t.Fatalf("Bibliography: %v", err)
			}
			wantBytes, err := os.ReadFile(filepath.Join("testdata", "golden", tc.goldenFile))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			want := strings.TrimSpace(strings.ReplaceAll(string(wantBytes), "\r\n", "\n"))
			got := strings.TrimSpace(bib.Plain())
			if got != want {
				gotLines := strings.Split(got, "\n")
				wantLines := strings.Split(want, "\n")
				for i := 0; i < len(wantLines) || i < len(gotLines); i++ {
					var g, w string
					if i < len(gotLines) {
						g = gotLines[i]
					}
					if i < len(wantLines) {
						w = wantLines[i]
					}
					if g != w {
						t.Errorf("line %d mismatch:\n  WANT: %q\n  GOT : %q", i+1, w, g)
					}
				}
			}
			assertSafeCSLHTML(t, bib.HTML())
		})
	}
}

func TestGoldenReviewRegressions(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	apaStyle := loadGoldenStyle(t, "apa.csl")
	chiStyle := loadGoldenStyle(t, "chicago-author-date.csl")

	t.Run("AnonymousWorksInAPAAndChicago_Review3", func(t *testing.T) {
		items, err := citeproc.ParseItems([]byte(`[
			{"id":"anon-book","type":"book","title":"Anonymous Consortium Standard","publisher":"Standards Press","issued":{"date-parts":[[2024]]}},
			{"id":"anon-art","type":"article-journal","title":"Editorial: Open Citation Infrastructure","container-title":"Nature","volume":"625","issue":"8001","page":"1-2","issued":{"date-parts":[[2024]]}}
		]`))
		if err != nil {
			t.Fatal(err)
		}

		// Chicago 18: MUST keep 2024 (NOT n.d.) and journal volume 625!
		chiProc := citeproc.NewProcessor(chiStyle, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale("en-US"))
		chiProc.AddItems(items...)
		chiCite, err := chiProc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "anon-book"}, {ID: "anon-art"}}})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(chiCite.Plain(), "n.d.") || !strings.Contains(chiCite.Plain(), "2024") {
			t.Fatalf("Chicago anonymous cite corrupted date: %q", chiCite.Plain())
		}
		chiBib, err := chiProc.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(chiBib.Plain(), "n.d.") || !strings.Contains(chiBib.Plain(), "Nature 625 (8001): 1–2") {
			t.Fatalf("Chicago anonymous bib corrupted: %q", chiBib.Plain())
		}

		// APA 7: MUST keep Standards Press and 625(8001), 1–2!
		apaProc := citeproc.NewProcessor(apaStyle, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale("en-US"))
		apaProc.AddItems(items...)
		apaBib, err := apaProc.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(apaBib.Plain(), "Standards Press") || !strings.Contains(apaBib.Plain(), "625(8001), 1–2") {
			t.Fatalf("APA anonymous bib dropped fields: %q", apaBib.Plain())
		}
	})

	t.Run("Chicago18ArXivPreprintPreserved_Review6", func(t *testing.T) {
		items, err := citeproc.ParseItems([]byte(`[
			{"id":"arxiv","type":"article","title":"Mamba: Linear-Time Sequence Modeling with Selective State Spaces","author":[{"family":"Gu","given":"Albert"},{"family":"Dao","given":"Tri"}],"issued":{"date-parts":[[2023,12,1]]},"archive":"arXiv","number":"2312.00752","DOI":"10.48550/arXiv.2312.00752"}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(chiStyle, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale("en-US"))
		p.AddItems(items...)
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(bib.Plain(), "Preprint") {
			t.Fatalf("Chicago 18 arXiv preprint dropped 'Preprint': %q", bib.Plain())
		}
	})

	t.Run("CJKSpacingBeforeEtAlAndCollapseUndatedAndAnon_Review5And6", func(t *testing.T) {
		// 1. APA zh-CN 4-author English & Chinese cites must have space before "等".
		items, err := citeproc.ParseItems([]byte(goldenItemsJSON))
		if err != nil {
			t.Fatal(err)
		}
		apaZh := citeproc.NewProcessor(apaStyle, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale("zh-CN"))
		apaZh.AddItems(items...)
		cEn, err := apaZh.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "p1"}}})
		if err != nil {
			t.Fatal(err)
		}
		if cEn.Plain() != "(He 等, 2016)" {
			t.Fatalf("APA zh-CN English et-al = %q, want (He 等, 2016)", cEn.Plain())
		}
		cZh, err := apaZh.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "p5"}}})
		if err != nil {
			t.Fatal(err)
		}
		if cZh.Plain() != "(张 等, 2024)" {
			t.Fatalf("APA zh-CN Chinese et-al = %q, want (张 等, 2024)", cZh.Plain())
		}
		apaZhFull := citeproc.NewProcessor(apaStyle, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale("zh-CN"), citeproc.WithCJKFullShortName(true))
		apaZhFull.AddItems(items...)
		cZhFull, err := apaZhFull.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "p5"}}})
		if err != nil {
			t.Fatal(err)
		}
		if cZhFull.Plain() != "(张伟 等, 2024)" {
			t.Fatalf("APA zh-CN Chinese et-al (WithCJKFullShortName) = %q, want (张伟 等, 2024)", cZhFull.Plain())
		}

		// 2. collapse="year" must NOT drop undated second work AND MUST collapse anonymous substitute terms.
		collapseXML := `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><id>collapse-test</id><title>Collapse Test</title><updated>2026-01-01T00:00:00Z</updated></info>
  <citation disambiguate-add-year-suffix="true" collapse="year">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author">
          <name form="short"/>
          <substitute>
            <text term="anonymous"/>
          </substitute>
        </names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
</style>`
		st, err := citeproc.ParseStyle([]byte(collapseXML))
		if err != nil {
			t.Fatal(err)
		}
		undatedItems, err := citeproc.ParseItems([]byte(`[
			{"id":"nd1","type":"webpage","author":[{"family":"Smith","given":"Alex"}],"title":"Spec 1"},
			{"id":"nd2","type":"webpage","author":[{"family":"Smith","given":"Alex"}],"title":"Spec 2"},
			{"id":"an1","type":"book","title":"Anon A","issued":{"date-parts":[[2024]]}},
			{"id":"an2","type":"book","title":"Anon B","issued":{"date-parts":[[2024]]}}
		]`))
		if err != nil {
			t.Fatal(err)
		}
		p := citeproc.NewProcessor(st, citeproc.WithLocales(allLocales...))
		p.AddItems(undatedItems...)
		gotUndated, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "nd1"}, {ID: "nd2"}}})
		if err != nil {
			t.Fatal(err)
		}
		if gotUndated.Plain() != "(Smith; Smith)" {
			t.Fatalf("collapse=\"year\" dropped undated second citation: got %q, want (Smith; Smith)", gotUndated.Plain())
		}
		gotAnon, err := p.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "an1"}, {ID: "an2"}}})
		if err != nil {
			t.Fatal(err)
		}
		if gotAnon.Plain() != "(作者不详, 2024a, 2024b)" {
			t.Fatalf("collapse=\"year\" failed on anonymous substitute: got %q, want (作者不详, 2024a, 2024b)", gotAnon.Plain())
		}
	})

	t.Run("FullWidthExclamationNoDoublePeriod_Review5", func(t *testing.T) {
		p := citeproc.NewProcessor(apaStyle, citeproc.WithLocales(allLocales...), citeproc.WithDefaultLocale("en-US"))
		p.AddItems(citeproc.Item{
			ID:      "excl",
			Type:    csl.KindBook,
			Strings: map[csl.Variable]string{csl.VarTitle: "人工智能的未来！", csl.VarPublisher: "科学出版社", csl.VarLanguage: "zh-CN"},
			Names:   map[csl.Variable][]citeproc.Name{csl.VarAuthor: {{Family: "张", Given: "伟"}}},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2025, HasYear: true}}},
		})
		bib, err := p.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(bib.Plain(), "！.") {
			t.Fatalf("double punctuation after full-width '！': %q", bib.Plain())
		}
	})
}

func TestProcessorEffectiveLocaleAndCiteCluster(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	apaStyle := loadGoldenStyle(t, "apa.csl")
	gbtStyle := loadGoldenStyle(t, "china-national-standard-gb-t-7714-2015-numeric.csl")

	if got := citeproc.NewProcessor(apaStyle).EffectiveLocale(); got != "en-US" {
		t.Errorf("APA default EffectiveLocale() = %q, want en-US", got)
	}
	if got := citeproc.NewProcessor(gbtStyle).EffectiveLocale(); got != "zh-CN" {
		t.Errorf("GB/T 7714 default EffectiveLocale() = %q, want zh-CN", got)
	}
	if got := citeproc.NewProcessor(apaStyle, citeproc.WithDefaultLocale("en_GB")).EffectiveLocale(); got != "en-GB" {
		t.Errorf("override EffectiveLocale() = %q, want en-GB", got)
	}

	items, err := citeproc.ParseItems([]byte(goldenItemsJSON))
	if err != nil {
		t.Fatal(err)
	}

	// APA multi-item cluster returns combined + per-item outputs in one pass.
	pAPA := citeproc.NewProcessor(apaStyle, citeproc.WithLocales(allLocales...))
	pAPA.AddItems(items...)
	out, err := pAPA.CiteCluster(citeproc.Cluster{
		Items: []citeproc.CiteItem{
			{ID: "p1", Locator: "42", LocatorType: csl.LocatorPage},
			{ID: "p2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rendered.Plain() != "(He et al., 2016, p. 42; Vaswani & Shazeer, 2017)" {
		t.Fatalf("unexpected combined APA cluster: %q", out.Rendered.Plain())
	}
	if len(out.Items) != 2 {
		t.Fatalf("expected 2 per-item outputs, got %d", len(out.Items))
	}
	if out.Items[0].ID != "p1" || out.Items[0].Rendered.Plain() != "(He et al., 2016, p. 42)" {
		t.Errorf("item 0 = %+v (%q)", out.Items[0].ID, out.Items[0].Rendered.Plain())
	}
	if out.Items[1].ID != "p2" || out.Items[1].Rendered.Plain() != "(Vaswani & Shazeer, 2017)" {
		t.Errorf("item 1 = %+v (%q)", out.Items[1].ID, out.Items[1].Rendered.Plain())
	}

	// GB/T 7714 numeric cluster: combined collapses [1–3], while per-item keeps [1], [2], [3].
	pGBT := citeproc.NewProcessor(gbtStyle, citeproc.WithLocales(allLocales...))
	pGBT.AddItems(items...)
	gbtOut, err := pGBT.CiteCluster(citeproc.Cluster{
		Items: []citeproc.CiteItem{{ID: "p1"}, {ID: "p2"}, {ID: "p3"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gbtOut.Rendered.Plain() != "[1–3]" {
		t.Errorf("combined GB/T cluster = %q, want [1–3]", gbtOut.Rendered.Plain())
	}
	if len(gbtOut.Items) != 3 || gbtOut.Items[0].Rendered.Plain() != "[1]" || gbtOut.Items[1].Rendered.Plain() != "[2]" || gbtOut.Items[2].Rendered.Plain() != "[3]" {
		t.Errorf("unexpected GB/T per-item outputs: %q, %q, %q", gbtOut.Items[0].Rendered.Plain(), gbtOut.Items[1].Rendered.Plain(), gbtOut.Items[2].Rendered.Plain())
	}
	allClusters, err := pGBT.CitationClusters()
	if err != nil || len(allClusters) != 1 || allClusters[0].Rendered.Plain() != "[1–3]" {
		t.Errorf("CitationClusters() failed: %v %+v", err, allClusters)
	}

	// Chicago 18 locator page-range-format="chicago-16" formats 1498-1500 as 1498–500.
	chiStyle := loadGoldenStyle(t, "chicago-author-date.csl")
	pChi := citeproc.NewProcessor(chiStyle, citeproc.WithLocales(allLocales...))
	pChi.AddItems(items...)
	chiLoc, err := pChi.Cite(citeproc.Cluster{
		Items: []citeproc.CiteItem{{ID: "p5", Prefix: "see", Locator: "1498-1500", LocatorType: csl.LocatorPage}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(chiLoc.Plain(), "1498–500") {
		t.Errorf("Chicago 18 page locator should use chicago-16 range format (1498–500), got %q", chiLoc.Plain())
	}
}

func TestConcurrentSharedStyleAndLocales(t *testing.T) {
	allLocales, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	apaStyle := loadGoldenStyle(t, "apa.csl")
	items, err := citeproc.ParseItems([]byte(goldenItemsJSON))
	if err != nil {
		t.Fatal(err)
	}

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := citeproc.NewProcessor(apaStyle, citeproc.WithLocales(allLocales...))
			p.AddItems(items...)
			if _, err := p.CiteCluster(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "p1"}, {ID: "p5"}}}); err != nil {
				errs <- err
				return
			}
			if _, err := p.Bibliography(); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
