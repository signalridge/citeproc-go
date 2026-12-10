<div align="center">

<h1>citeproc-go</h1>

<p><strong>A Citation Style Language (CSL 1.0.2) processor for Go: format citations and bibliographies in-process, with no cgo and no JavaScript runtime.</strong></p>

<p>
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/conformance.md">Conformance</a> ·
  <a href="docs/perf.md">Benchmarks</a> ·
  <a href="docs/structure.md">Structure</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <strong>English</strong> ·
  <a href="README.zh.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a>
</p>

<p>
  <img alt="Go 1.26+" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Runtime dependencies: none" src="https://img.shields.io/badge/runtime%20dependencies-0-brightgreen">
  <img alt="License: MIT OR Apache-2.0" src="https://img.shields.io/badge/license-MIT%20OR%20Apache--2.0-blue">
</p>

</div>

citeproc-go takes a CSL style, a locale and CSL-JSON references, and returns formatted in-text citations and a bibliography as plain text, HTML or a structured node tree. Reference managers, publishing pipelines and Go services can use it directly instead of shelling out to Node.js, Pandoc or a native library.

## Highlights

- **Checked against the official test suite.** 827 of the 845 fixtures in the pinned [CSL test suite](https://github.com/citation-style-language/test-suite) pass with upstream expectations unmodified. The other 18 pass against documented, spec-quoted overrides, listed one by one in [docs/conformance.md](docs/conformance.md). CI runs the suite and fails if the unmodified count drops below 827.
- **Pure Go library.** The `citeproc`, `citeproc/csl` and `citeproc/locales` packages use only the standard library and build with `CGO_ENABLED=0`. `golang.org/x/text` appears only in tests and the multilingual example, for optional CLDR collation.
- **Three output forms.** `Plain()`, XSS-escaped `HTML()`, and a `[]Node` tree (`Rendered.Nodes`) for Markdown, LaTeX or native UI targets.
- **Built for editors.** `Cite` appends citations in order, `SetClusters` syncs a whole document and returns only the clusters that changed, and `Session` supports insert, move, update and remove with `ChangedIDs` and `TaintedIDs`.
- **Multilingual.** Name particles, CJK name ordering, selected CSL-M `<layout locale="...">` support, and pluggable collation through `WithCollator`. The optional `locales` package embeds all 63 official CSL 1.0.2 locales in a 161 KB archive.
- **Defensive parsing.** Style nesting depth limits, macro cycle and undefined-macro errors, a per-item macro evaluation budget, and fuzz tests for CSL-JSON, style and locale parsing, and HTML output.

## Quick start

**1. Install.** The repository is private for now, so tell Go to skip the public proxy and authenticate with Git:

```sh
export GOPRIVATE=github.com/signalridge/*
go get github.com/signalridge/citeproc-go@latest
```

The module has no tagged release yet, so `@latest` resolves to the main branch. Go 1.26 or newer is required.

**2. Format a citation and a bibliography.** This program is complete. In real use, replace the inline style with any `.csl` file from the [CSL styles repository](https://github.com/citation-style-language/styles); the library does not bundle styles.

```go
package main

import (
	"fmt"
	"log"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/locales"
)

// A minimal CSL style. In real use, load any .csl file from
// https://github.com/citation-style-language/styles instead.
const styleXML = `<?xml version="1.0" encoding="utf-8"?>
<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0" default-locale="en-US">
  <info>
    <id>http://example.org/styles/mini</id>
    <title>Mini author-date</title>
    <updated>2026-01-01T00:00:00Z</updated>
  </info>
  <citation>
    <layout prefix="(" suffix=")" delimiter="; ">
      <group delimiter=", ">
        <names variable="author"><name form="short"/></names>
        <date variable="issued"><date-part name="year"/></date>
        <group delimiter=" "><label variable="locator" form="short"/><text variable="locator"/></group>
      </group>
    </layout>
  </citation>
  <bibliography>
    <layout suffix=".">
      <group delimiter=" ">
        <names variable="author"><name name-as-sort-order="all" initialize-with="."/></names>
        <date variable="issued" prefix="(" suffix=")"><date-part name="year"/></date>
        <text variable="title" font-style="italic"/>
      </group>
    </layout>
  </bibliography>
</style>`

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
}
```

Output:

```text
(Knuth, 1984, p. 97)
Knuth, D.E. (1984) Literate programming.
```

More programs: [`examples/basic`](examples/basic/main.go) (HTML and node output) and [`examples/multilingual`](examples/multilingual/main.go) (CSL-M layouts and CLDR collation).

## Key concepts

- **Styles and locales are immutable.** Parse them once at startup and share them across goroutines. A `Processor` or `Session` owns document state and belongs to one goroutine at a time.
- **Clusters are citations.** A `Cluster` is one in-text citation made of one or more `CiteItem`s, each with an optional locator.
- **Processor versus Session.** Use `Processor` for batch rendering and whole-document sync (`SetClusters`). Use `Session` when an editor changes one citation at a time and needs to know which others were affected.
- **Disambiguation is retroactive.** Adding a second 2024 work by the same author can turn an earlier citation into "2024a"; the update reports exactly which clusters changed.
- **Locales resolve through a fallback chain.** Locales inline in the style, then those you pass with `WithLocales`, with `en-US` as the last resort.

## How it compares

- **[citeproc-js](https://github.com/Juris-M/citeproc-js)** is the reference implementation and the most complete, including the full CSL-M and Jurism legal extensions. It needs a JavaScript runtime. citeproc-go is in-process Go and supports only selected CSL-M features.
- **[citeproc-rs](https://github.com/zotero/citeproc-rs)** (Rust) and Pandoc's [citeproc](https://github.com/jgm/citeproc) (Haskell) are native processors. They are good choices outside Go; from Go they mean FFI or a subprocess.
- **[Hayagriva](https://github.com/typst/hayagriva)** (Rust) is the bibliography engine behind Typst, with its own format alongside CSL support.
- **Go.** We know of no other native Go CSL processor. The Go packages we found either parse CSL files without rendering or run citeproc-js inside an embedded JavaScript interpreter.

## Status

Pre-1.0 and unreleased: there are no git tags, the API can still change, and the repository is private. Known limits: the 18 documented deviations from the upstream suite, no Jurism legal-jurisdiction modules, and dependent styles expose their parent link but are not resolved for you. Benchmarks on an Apple M3 Max are in [docs/perf.md](docs/perf.md). Release and pkg.go.dev badges are left out until the module is public and tagged.

## Documentation

| Topic | Link |
|---|---|
| CSL coverage, test-suite results, documented deviations | [docs/conformance.md](docs/conformance.md) |
| Benchmarks and optimisation notes | [docs/perf.md](docs/perf.md) |
| Repository structure | [docs/structure.md](docs/structure.md) |
| Contributing and release process | [CONTRIBUTING.md](CONTRIBUTING.md) |
| Third-party licences | [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES) |

## Contributing

Use [Conventional Commits](https://www.conventionalcommits.org/). Before sending a change, run `make check` (format, locale archive parity, vet, tests); `make lint`, `make test-race` and `make test-csl` (the pinned official suite) cover the rest. Details are in [CONTRIBUTING.md](CONTRIBUTING.md).

## Acknowledgements

Parts of this library are derived from `citationberg`, `hayagriva` and `citeproc-lua`, and from official Citation Style Language data (locales, styles and the specification); see [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

## License

Dual-licensed under the [MIT License](LICENSE-MIT) or the [Apache License, Version 2.0](LICENSE-APACHE), at your option. The embedded locales are CC-BY-SA-3.0; see [locales/LICENSE](locales/LICENSE).
