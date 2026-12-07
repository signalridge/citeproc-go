// Command multilingual demonstrates CSL-M language-aware <layout locale="...">
// selection alongside CLDR Chinese Pinyin collation via citeproc.WithCollator
// and incremental document cluster updates via Processor.SetClusters.
package main

import (
	"fmt"
	"log"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/locales"
)

const cslmStyleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info>
    <id>http://example.org/styles/bilingual-cslm</id>
    <title>Bilingual CSL-M Demo</title>
    <updated>2026-01-01T00:00:00Z</updated>
  </info>
  <citation>
    <layout locale="zh" prefix="（" suffix="）" delimiter="；">
      <names variable="author"><name form="long"/></names>
      <date variable="issued" prefix="，"><date-part name="year"/></date>
    </layout>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short" and="text"/></names>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
  </citation>
  <bibliography>
    <sort>
      <key variable="author"/>
      <key variable="issued"/>
    </sort>
    <layout locale="zh" suffix="。">
      <group delimiter="．">
        <names variable="author"><name form="long"/></names>
        <text variable="title"/>
        <date variable="issued"><date-part name="year"/></date>
      </group>
    </layout>
    <layout suffix=".">
      <group delimiter=". ">
        <names variable="author">
          <name name-as-sort-order="first" initialize-with=". "/>
        </names>
        <date variable="issued"><date-part name="year"/></date>
        <text variable="title" font-style="italic"/>
      </group>
    </layout>
  </bibliography>
</style>`

const bilingualItemsJSON = `[
  {
    "id": "zhang2025",
    "type": "article-journal",
    "language": "zh-CN",
    "author": [{"family": "张", "given": "伟"}],
    "title": "引文样式引擎设计",
    "issued": {"date-parts": [[2025]]}
  },
  {
    "id": "chen2024",
    "type": "article-journal",
    "language": "zh-CN",
    "author": [{"family": "陈", "given": "明"}],
    "title": "多语种文献排版规范",
    "issued": {"date-parts": [[2024]]}
  },
  {
    "id": "smith2024",
    "type": "book",
    "language": "en-US",
    "author": [{"family": "Smith", "given": "Alice"}],
    "title": "Citation Processing at Scale",
    "issued": {"date-parts": [[2024]]}
  }
]`

func cldrCollator(locale, a, b string) int {
	tag, err := language.Parse(locale)
	if err != nil {
		tag = language.Und
	}
	return collate.New(tag).CompareString(a, b)
}

func main() {
	style, err := citeproc.ParseStyle([]byte(cslmStyleXML))
	if err != nil {
		log.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		log.Fatal(err)
	}
	zhCN, err := locales.Load("zh-CN")
	if err != nil {
		log.Fatal(err)
	}

	proc := citeproc.NewProcessor(
		style,
		citeproc.WithLocales(enUS, zhCN),
		citeproc.WithDefaultLocale("zh-CN-u-co-pinyin"),
		citeproc.WithCollator(cldrCollator),
	)

	items, err := citeproc.ParseItems([]byte(bilingualItemsJSON))
	if err != nil {
		log.Fatal(err)
	}
	proc.AddItems(items...)

	upd, err := proc.SetClusters([]citeproc.Cluster{
		{ID: "c1", Items: []citeproc.CiteItem{{ID: "zhang2025"}, {ID: "smith2024"}}},
		{ID: "c2", Items: []citeproc.CiteItem{{ID: "chen2024"}}},
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, cl := range upd.ChangedClusters {
		fmt.Printf("Cluster %s: %s\n", cl.ID, cl.Rendered.Plain())
	}
	if upd.Bibliography != nil {
		fmt.Println("\nSorted Bibliography (Pinyin + Latin):")
		fmt.Println(upd.Bibliography.Plain())
	}
}
