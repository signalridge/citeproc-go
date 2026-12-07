package citeproc_test

import (
	"strings"
	"testing"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

func TestCSLMMultiLayoutByLanguage(t *testing.T) {
	// Bilingual GB/T 7714-style CSL-M stylesheet declaring <layout locale="en">
	// alongside a default <layout> under default-locale="zh-CN".
	const bilingualStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info>
    <title>Bilingual GB/T 7714 Test</title>
    <id>bilingual-gbt-test</id>
  </info>
  <macro name="author-bib">
    <names variable="author">
      <name et-al-min="4" et-al-use-first="3" delimiter=", "/>
    </names>
  </macro>
  <macro name="author-cit">
    <names variable="author">
      <name form="short" et-al-min="3" et-al-use-first="1"/>
    </names>
  </macro>
  <citation>
    <layout locale="en" prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <text macro="author-cit"/>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <text macro="author-cit"/>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography>
    <layout locale="en de" suffix=".">
      <text variable="citation-number" prefix="[" suffix="] "/>
      <text macro="author-bib" suffix=". "/>
      <text variable="title" quotes="true"/>
    </layout>
    <layout suffix=".">
      <text variable="citation-number" prefix="[" suffix="] "/>
      <text macro="author-bib" suffix=". "/>
      <text variable="title"/>
    </layout>
  </bibliography>
</style>`

	style, err := citeproc.ParseStyle([]byte(bilingualStyle))
	if err != nil {
		t.Fatal(err)
	}
	if !style.Features().HasLocalizedLayouts {
		t.Fatalf("expected HasLocalizedLayouts=true")
	}
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}

	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(
		csl.Item{
			ID:      "zh1",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarLanguage: "zh-CN", csl.VarTitle: "中文论文标题"},
			Names: map[csl.Variable][]csl.Name{
				csl.VarAuthor: {
					{Family: "张", Given: "伟"},
					{Family: "李", Given: "娜"},
					{Family: "王", Given: "强"},
					{Family: "刘", Given: "洋"},
				},
			},
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 2024, HasYear: true}},
			},
		},
		csl.Item{
			ID:      "en1",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarLanguage: "en-US", csl.VarTitle: "Deep Residual Learning"},
			Names: map[csl.Variable][]csl.Name{
				csl.VarAuthor: {
					{Family: "He", Given: "Kaiming"},
					{Family: "Zhang", Given: "Xiangyu"},
					{Family: "Ren", Given: "Shaoqing"},
					{Family: "Sun", Given: "Jian"},
				},
			},
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 2016, HasYear: true}},
			},
		},
		csl.Item{
			ID:      "de1",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarLanguage: "de-DE", csl.VarTitle: "Deutscher Aufsatz"},
			Names: map[csl.Variable][]csl.Name{
				csl.VarAuthor: {
					{Family: "Müller", Given: "Hans"},
					{Family: "Schmidt", Given: "Anna"},
					{Family: "Weber", Given: "Max"},
					{Family: "Klein", Given: "Eva"},
				},
			},
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 2022, HasYear: true}},
			},
		},
		csl.Item{
			ID:      "fallback",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarTitle: "无语言标签条目"},
			Names: map[csl.Variable][]csl.Name{
				csl.VarAuthor: {
					{Family: "陈", Given: "明"},
					{Family: "赵", Given: "敏"},
					{Family: "周", Given: "涛"},
					{Family: "吴", Given: "静"},
				},
			},
			Dates: map[csl.Variable]*csl.DateValue{
				csl.VarIssued: {Start: &csl.DateComponents{Year: 2023, HasYear: true}},
			},
		},
	)

	// Citations in a single mixed cluster: zh item uses 等, en item uses et al.
	citOut, err := proc.Cite(citeproc.Cluster{
		Items: []citeproc.CiteItem{{ID: "zh1"}, {ID: "en1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	citPlain := citOut.Plain()
	if !strings.Contains(citPlain, "张 等, 2024") {
		t.Errorf("citation missing Chinese et-al: got %q", citPlain)
	}
	if !strings.Contains(citPlain, "He et al., 2016") {
		t.Errorf("citation missing English et-al: got %q", citPlain)
	}

	// Cite all four items and check bibliography localized layouts.
	if _, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "zh1"}, {ID: "en1"}, {ID: "de1"}, {ID: "fallback"}}},
	}); err != nil {
		t.Fatal(err)
	}
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if len(bib.Entries) != 4 {
		t.Fatalf("got %d entries, want 4", len(bib.Entries))
	}

	zhOut := bib.Entries[0].Rendered.Plain()
	enOut := bib.Entries[1].Rendered.Plain()
	deOut := bib.Entries[2].Rendered.Plain()
	fbOut := bib.Entries[3].Rendered.Plain()

	if !strings.Contains(zhOut, "等.") || strings.Contains(zhOut, "et al.") {
		t.Errorf("zh1 entry = %q, expected Chinese 等 without et al.", zhOut)
	}
	if !strings.Contains(enOut, "et al.") || !strings.Contains(enOut, "“Deep Residual Learning.”") {
		t.Errorf("en1 entry = %q, expected English et al. and en-US punctuation-in-quote", enOut)
	}
	if !strings.Contains(deOut, "„Deutscher Aufsatz“.") {
		t.Errorf("de1 entry = %q, expected de-DE localized quotes „...“.", deOut)
	}
	if !strings.Contains(fbOut, "等.") {
		t.Errorf("fallback entry = %q, expected default zh-CN layout with 等", fbOut)
	}
}

func TestSingleLayoutStyleDoesNotSwitchLocale(t *testing.T) {
	const singleLayoutStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info><title>Strict CSL 1.0.2</title><id>strict-single</id></info>
  <citation><layout><names variable="author"><name et-al-min="3" et-al-use-first="1"/></names></layout></citation>
  <bibliography><layout><names variable="author"><name et-al-min="3" et-al-use-first="1"/></names></layout></bibliography>
</style>`
	style, err := citeproc.ParseStyle([]byte(singleLayoutStyle))
	if err != nil {
		t.Fatal(err)
	}
	if style.Features().HasLocalizedLayouts {
		t.Fatalf("expected HasLocalizedLayouts=false for single-layout CSL 1.0.2 style")
	}
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(csl.Item{
		ID:      "zh1",
		Type:    "book",
		Strings: map[csl.Variable]string{csl.VarLanguage: "zh-CN"},
		Names: map[csl.Variable][]csl.Name{
			csl.VarAuthor: {{Family: "张", Given: "伟"}, {Family: "李", Given: "娜"}, {Family: "王", Given: "强"}},
		},
	})
	bib, err := proc.Bibliography()
	if err != nil {
		t.Fatal(err)
	}
	if got := bib.Entries[0].Rendered.Plain(); !strings.Contains(got, "et al.") {
		t.Errorf("single-layout en-US style got %q, want strict en-US et al.", got)
	}
}

func TestCSLMCitationPerItemQuotesAndPunctInQuote(t *testing.T) {
	const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><title>Citation Quotes Multi</title><id>cit-quotes-multi</id></info>
  <citation>
    <layout locale="en" delimiter="; ">
      <text variable="title" quotes="true" suffix=", "/>
      <date variable="issued"><date-part name="year"/></date>
    </layout>
    <layout locale="de" delimiter="; ">
      <text variable="title" quotes="true" suffix=", "/>
      <date variable="issued"><date-part name="year"/></date>
    </layout>
    <layout delimiter="；">
      <text variable="title" quotes="true" suffix="，"/>
      <date variable="issued"><date-part name="year"/></date>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(
		csl.Item{
			ID:      "en1",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarLanguage: "en-US", csl.VarTitle: "English Paper"},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2024, HasYear: true}}},
		},
		csl.Item{
			ID:      "de1",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarLanguage: "de-DE", csl.VarTitle: "Deutscher Aufsatz"},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2022, HasYear: true}}},
		},
		csl.Item{
			ID:      "zh1",
			Type:    "article-journal",
			Strings: map[csl.Variable]string{csl.VarLanguage: "zh-CN", csl.VarTitle: "中文论文"},
			Dates:   map[csl.Variable]*csl.DateValue{csl.VarIssued: {Start: &csl.DateComponents{Year: 2023, HasYear: true}}},
		},
	)

	enOut, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "en1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := enOut.Plain(), "“English Paper,” 2024"; got != want {
		t.Errorf("en-US cite = %q, want %q", got, want)
	}

	deOut, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "de1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := deOut.Plain(), "„Deutscher Aufsatz“, 2022"; got != want {
		t.Errorf("de-DE cite = %q, want %q", got, want)
	}

	mixedOut, err := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "en1"}, {ID: "de1"}, {ID: "zh1"}}})
	if err != nil {
		t.Fatal(err)
	}
	wantMixed := "“English Paper,” 2024; „Deutscher Aufsatz“, 2022; 《中文论文》，2023"
	if got := mixedOut.Plain(); got != wantMixed {
		t.Errorf("mixed cite = %q, want %q", got, wantMixed)
	}
}

func TestCSLMCitationMatchedLayoutAffixesDelimitersFormatting(t *testing.T) {
	const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><title>Citation Affix Multi</title><id>cit-affix-multi</id></info>
  <citation>
    <layout locale="en" prefix="(" suffix=")" delimiter="; " font-style="italic">
      <text variable="title"/>
    </layout>
    <layout prefix="（" suffix="）" delimiter="；">
      <text variable="title"/>
    </layout>
  </citation>
</style>`
	style, err := citeproc.ParseStyle([]byte(xmlStyle))
	if err != nil {
		t.Fatal(err)
	}
	locs, err := locales.All()
	if err != nil {
		t.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(locs...))
	proc.AddItems(
		csl.Item{ID: "e1", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "en-US", csl.VarTitle: "Alpha"}},
		csl.Item{ID: "e2", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "en-US", csl.VarTitle: "Beta"}},
		csl.Item{ID: "z1", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "zh-CN", csl.VarTitle: "甲"}},
		csl.Item{ID: "z2", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "zh-CN", csl.VarTitle: "乙"}},
	)

	enCluster, err := proc.CiteCluster(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "e1"}, {ID: "e2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := enCluster.Rendered.HTML(), "<i>(Alpha; Beta)</i>"; got != want {
		t.Errorf("en cluster HTML = %q, want %q", got, want)
	}
	if len(enCluster.Items) != 2 || enCluster.Items[0].Rendered.HTML() != "<i>(Alpha)</i>" {
		t.Errorf("en ClusterOutput.Items[0] HTML = %q, want %q", enCluster.Items[0].Rendered.HTML(), "<i>(Alpha)</i>")
	}

	zhCluster, err := proc.CiteCluster(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "z1"}, {ID: "z2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := zhCluster.Rendered.Plain(), "（甲；乙）"; got != want {
		t.Errorf("zh cluster Plain = %q, want %q", got, want)
	}

	// Mixed-language cluster MUST use matching prefix and suffix from the same layout.
	mixedCluster, err := proc.CiteCluster(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "z1"}, {ID: "e1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := mixedCluster.Rendered.Plain(), "（甲；Alpha）"; got != want {
		t.Errorf("mixed cluster Plain = %q, want %q", got, want)
	}
}

func TestCSLMSelectLayoutDialectRules(t *testing.T) {
	t.Run("en-GB must not match en-US and zh-TW must not match zh-CN", func(t *testing.T) {
		const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="fr-FR">
  <info><title>Dialect Guard</title><id>dialect-guard</id></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography>
    <layout locale="en-US"><text value="US: "/><text variable="title"/></layout>
    <layout locale="zh-CN"><text value="CN: "/><text variable="title"/></layout>
    <layout><text value="DEFAULT: "/><text variable="title"/></layout>
  </bibliography>
</style>`
		style, err := citeproc.ParseStyle([]byte(xmlStyle))
		if err != nil {
			t.Fatal(err)
		}
		proc := citeproc.NewProcessor(style)
		proc.AddItems(
			csl.Item{ID: "gb", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "en-GB", csl.VarTitle: "Colour"}},
			csl.Item{ID: "tw", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "zh-TW", csl.VarTitle: "繁體"}},
			csl.Item{ID: "enBare", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "en", csl.VarTitle: "BareEn"}},
			csl.Item{ID: "us", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "en-US", csl.VarTitle: "Color"}},
		)
		bib, err := proc.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"DEFAULT: Colour", "DEFAULT: 繁體", "US: BareEn", "US: Color"}
		for i, w := range want {
			if got := bib.Entries[i].Rendered.Plain(); got != w {
				t.Errorf("entry[%d] = %q, want %q", i, got, w)
			}
		}
	})

	t.Run("first match in document order wins", func(t *testing.T) {
		const xmlStyle = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="zh-CN">
  <info><title>First Match Wins</title><id>first-match-wins</id></info>
  <citation><layout><text variable="title"/></layout></citation>
  <bibliography>
    <layout locale="en"><text value="FIRST: "/><text variable="title"/></layout>
    <layout locale="en"><text value="SECOND: "/><text variable="title"/></layout>
    <layout><text value="DEFAULT: "/><text variable="title"/></layout>
  </bibliography>
</style>`
		style, err := citeproc.ParseStyle([]byte(xmlStyle))
		if err != nil {
			t.Fatal(err)
		}
		proc := citeproc.NewProcessor(style)
		proc.AddItems(
			csl.Item{ID: "gb", Type: "book", Strings: map[csl.Variable]string{csl.VarLanguage: "en-GB", csl.VarTitle: "Book"}},
		)
		bib, err := proc.Bibliography()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := bib.Entries[0].Rendered.Plain(), "FIRST: Book"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
