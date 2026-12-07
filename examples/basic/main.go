// Command basic demonstrates parsing a CSL 1.0.2 style and CSL-JSON items,
// formatting an in-text citation cluster with a page locator, and rendering
// a sorted bibliography in plain text, HTML, and structured nodes.
package main

import (
	"fmt"
	"log"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/locales"
)

const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info>
    <id>http://example.org/styles/minimal-author-date</id>
    <title>Minimal Author-Date</title>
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

const itemsJSON = `[
  {
    "id": "knuth1984",
    "type": "article-journal",
    "author": [{"family": "Knuth", "given": "Donald E."}],
    "title": "Literate Programming",
    "issued": {"date-parts": [[1984]]}
  },
  {
    "id": "lamport1994",
    "type": "book",
    "author": [{"family": "Lamport", "given": "Leslie"}],
    "title": "LaTeX: A Document Preparation System",
    "issued": {"date-parts": [[1994]]}
  }
]`

func main() {
	style, err := citeproc.ParseStyle([]byte(styleXML))
	if err != nil {
		log.Fatal(err)
	}
	enUS, err := locales.Load("en-US")
	if err != nil {
		log.Fatal(err)
	}

	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))

	items, err := citeproc.ParseItems([]byte(itemsJSON))
	if err != nil {
		log.Fatal(err)
	}
	proc.AddItems(items...)

	cit, err := proc.Cite(citeproc.Cluster{
		Items: []citeproc.CiteItem{
			{ID: "knuth1984", Locator: "97", LocatorType: citeproc.NormalizeLocator("page")},
			{ID: "lamport1994"},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Citation (Plain):", cit.Plain())
	fmt.Println("Citation (HTML): ", cit.HTML())
	fmt.Println("Root AST nodes:  ", len(cit.Nodes))

	bib, err := proc.Bibliography()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("\nBibliography (Plain):")
	fmt.Println(bib.Plain())
	fmt.Println("\nBibliography (HTML):")
	fmt.Println(bib.HTML())
}
