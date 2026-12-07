package citeproc_test

import (
	"fmt"
	"log"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/csl"
	"github.com/signalridge/citeproc-go/locales"
)

const exampleStyleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info>
    <id>http://example.org/author-date</id>
    <title>Example Author-Date</title>
    <updated>2026-01-01T00:00:00Z</updated>
  </info>
  <macro name="author">
    <names variable="author">
      <name name-as-sort-order="first" and="text" delimiter=", " initialize-with=". "/>
    </names>
  </macro>
  <macro name="author-short">
    <names variable="author">
      <name form="short" and="text" delimiter=", "/>
    </names>
  </macro>
  <citation disambiguate-add-year-suffix="true" collapse="year-suffix">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <text macro="author-short"/>
        <date variable="issued"><date-part name="year"/></date>
        <group delimiter=" ">
          <label variable="locator" form="short"/>
          <text variable="locator"/>
        </group>
      </group>
    </layout>
  </citation>
  <bibliography>
    <sort>
      <key macro="author"/>
      <key variable="issued"/>
      <key variable="title"/>
    </sort>
    <layout suffix=".">
      <group delimiter=". ">
        <text macro="author"/>
        <date variable="issued"><date-part name="year"/></date>
        <text variable="title" font-style="italic"/>
      </group>
    </layout>
  </bibliography>
</style>`

// Example mirrors the README quick-start snippet so it stays compile- and output-checked.
func Example() {
	const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info>
    <id>http://example.org/styles/author-date</id>
    <title>Minimal Author-Date</title>
    <updated>2026-01-01T00:00:00Z</updated>
  </info>
  <citation disambiguate-add-year-suffix="true" collapse="year">
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short" and="symbol"/></names>
        <date variable="issued"><date-part name="year"/></date>
        <group delimiter=" "><label variable="locator" form="short"/><text variable="locator"/></group>
      </group>
    </layout>
  </citation>
  <bibliography hanging-indent="true">
    <sort><key variable="author"/><key variable="issued"/></sort>
    <layout>
      <group delimiter=" ">
        <names variable="author"><name name-as-sort-order="first" and="symbol" initialize-with=". "/></names>
        <date variable="issued" prefix="(" suffix=")."><date-part name="year"/></date>
      </group>
      <text variable="title" prefix=" " suffix="."/>
      <group delimiter=", " prefix=" " suffix=".">
        <text variable="container-title" font-style="italic"/>
        <group><text variable="volume" font-style="italic"/><text variable="issue" prefix="(" suffix=")"/></group>
        <text variable="page"/>
      </group>
      <text variable="DOI" prefix=" https://doi.org/"/>
    </layout>
  </bibliography>
</style>`

	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		log.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		log.Fatal(err)
	}

	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))

	items, err := citeproc.ParseItems([]byte(`[
		{
			"id": "knuth1984",
			"type": "article-journal",
			"author": [{"family": "Knuth", "given": "Donald E."}],
			"title": "Literate programming",
			"container-title": "The Computer Journal",
			"volume": "27",
			"issue": "2",
			"page": "97-111",
			"DOI": "10.1093/comjnl/27.2.97",
			"issued": {"date-parts": [[1984]]}
		}
	]`))
	if err != nil {
		log.Fatal(err)
	}
	proc.AddItems(items...)

	cit, err := proc.Cite(citeproc.Cluster{
		Items: []citeproc.CiteItem{
			{ID: "knuth1984", Locator: "97", LocatorType: citeproc.NormalizeLocator("page")},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cit.Plain())

	bib, err := proc.Bibliography()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(bib.Plain())
	// Output:
	// (Knuth, 1984, p. 97)
	// Knuth, D. E. (1984). Literate programming. The Computer Journal, 27(2), 97–111. https://doi.org/10.1093/comjnl/27.2.97
}

func ExampleProcessor() {
	style, err := citeproc.ParseStyle([]byte(exampleStyleXML))
	if err != nil {
		log.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		log.Fatal(err)
	}

	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))

	items, err := citeproc.ParseItems([]byte(`[
		{
			"id": "doe2024a",
			"type": "book",
			"author": [{"family": "Doe", "given": "Jane"}],
			"title": "Alpha Citations",
			"issued": {"date-parts": [[2024]]}
		},
		{
			"id": "doe2024b",
			"type": "book",
			"author": [{"family": "Doe", "given": "Jane"}],
			"title": "Beta Citations",
			"issued": {"date-parts": [[2024]]}
		}
	]`))
	if err != nil {
		log.Fatal(err)
	}
	proc.AddItems(items...)

	cit, err := proc.Cite(citeproc.Cluster{
		Items: []citeproc.CiteItem{
			{ID: "doe2024a", Locator: "42", LocatorType: csl.LocatorPage},
			{ID: "doe2024b"},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cit.Plain())

	bib, err := proc.Bibliography()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(bib.Plain())
	fmt.Println(bib.Entries[0].Rendered.HTML())
	// Output:
	// (Doe, 2024a, p. 42; 2024b)
	// Doe, J. 2024a. Alpha Citations.
	// Doe, J. 2024b. Beta Citations.
	// Doe, J. 2024a. <i>Alpha Citations</i>.
}

func ExampleProcessor_SetClusters() {
	style, _ := citeproc.ParseStyle([]byte(exampleStyleXML))
	enUS, _ := locales.Load("en-US")
	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))

	items, _ := citeproc.ParseItems([]byte(`[
		{"id":"doe2024a","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Alpha","issued":{"date-parts":[[2024]]}},
		{"id":"doe2024b","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Beta","issued":{"date-parts":[[2024]]}}
	]`))
	proc.AddItems(items...)

	// Initial document has a single citation; no year suffix is needed yet.
	upd1, _ := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
	})
	fmt.Println("step 1:", upd1.ChangedClusters[0].Rendered.Plain())

	// Adding a second work by the same author/year retroactively updates c1 to 2024a.
	upd2, _ := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
		{ID: "c2", Items: []citeproc.CiteItem{{ID: "doe2024b"}}},
	})
	for _, d := range upd2.ChangedClusters {
		fmt.Printf("step 2 %s: %s\n", d.ID, d.Rendered.Plain())
	}
	// Output:
	// step 1: (Doe, 2024)
	// step 2 c1: (Doe, 2024a)
	// step 2 c2: (Doe, 2024b)
}

func ExampleSession() {
	style, _ := citeproc.ParseStyle([]byte(exampleStyleXML))
	enUS, _ := locales.Load("en-US")
	sess := citeproc.NewSession(style, citeproc.WithLocales(enUS))

	items, _ := citeproc.ParseItems([]byte(`[
		{"id":"doe2024a","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Alpha","issued":{"date-parts":[[2024]]}},
		{"id":"doe2024b","type":"book","author":[{"family":"Doe","given":"Jane"}],"title":"Beta","issued":{"date-parts":[[2024]]}}
	]`))
	sess.AddItems(items...)

	_, _ = sess.AppendCluster(citeproc.Cluster{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}})
	upd, _ := sess.InsertCluster(0, citeproc.Cluster{ID: "c0", Items: []citeproc.CiteItem{{ID: "doe2024b"}}})

	fmt.Println("changed:", upd.ChangedIDs)
	for _, cl := range upd.Clusters {
		fmt.Printf("%s: %s\n", cl.ID, cl.Rendered.Plain())
	}
	// Output:
	// changed: [c0 c1]
	// c0: (Doe, 2024b)
	// c1: (Doe, 2024a)
}

func ExampleWithCollator() {
	style, _ := citeproc.ParseStyle([]byte(exampleStyleXML))
	zhCN, _ := locales.Load("zh-CN")

	pinyinCollator := func(locale, a, b string) int {
		tag, err := language.Parse(locale)
		if err != nil {
			tag = language.Und
		}
		return collate.New(tag).CompareString(a, b)
	}

	proc := citeproc.NewProcessor(
		style,
		citeproc.WithLocales(zhCN),
		citeproc.WithDefaultLocale("zh-CN-u-co-pinyin"),
		citeproc.WithCollator(pinyinCollator),
	)
	proc.AddItems(
		csl.Item{ID: "zhang", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "张", Given: "伟"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "引文处理"}},
		csl.Item{ID: "chen", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "陈", Given: "明"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "文献排版"}},
		csl.Item{ID: "wang", Type: csl.KindBook, Names: map[csl.Variable][]csl.Name{csl.VarAuthor: {{Family: "王", Given: "强"}}}, Strings: map[csl.Variable]string{csl.VarTitle: "规范研究"}},
	)

	bib, _ := proc.Bibliography()
	for _, e := range bib.Entries {
		fmt.Println(e.ID)
	}
	// Output:
	// chen
	// wang
	// zhang
}

func ExampleLoadLocales() {
	// LoadLocales accepts any fs.FS, including the optional embedded locales.FS.
	style, err := citeproc.ParseStyle([]byte(exampleStyleXML))
	if err != nil {
		log.Fatal(err)
	}
	proc := citeproc.NewProcessor(style, citeproc.WithLocaleFS(locales.FS))

	items, _ := citeproc.ParseItems([]byte(`[
		{"id":"k1","type":"book","author":[{"family":"Roe","given":"Richard"}],"title":"Pure Go CSL","issued":{"date-parts":[[2026]]}}
	]`))
	proc.AddItems(items...)

	res, _ := proc.Cite(citeproc.Cluster{Items: []citeproc.CiteItem{{ID: "k1"}}})
	fmt.Println(res.Plain())
	fmt.Printf("structured nodes: %d\n", len(res.Nodes))
	// Output:
	// (Roe, 2026)
	// structured nodes: 5
}
