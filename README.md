<div align="center">

<h1>citeproc-go</h1>

<p><strong>Standalone, zero-runtime-dependency Citation Style Language (CSL 1.0.2) processor for Go</strong></p>

<p>
  <a href="https://github.com/signalridge/citeproc-go/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/signalridge/citeproc-go/ci.yml?branch=main&style=for-the-badge&logo=github&label=CI"></a>&nbsp;
  <a href="https://github.com/signalridge/citeproc-go/releases"><img alt="Release" src="https://img.shields.io/github/v/release/signalridge/citeproc-go?style=for-the-badge&logo=github"></a>&nbsp;
  <a href="https://pkg.go.dev/github.com/signalridge/citeproc-go"><img alt="Go Reference" src="https://img.shields.io/badge/Go-Reference-00ADD8?style=for-the-badge&logo=go&logoColor=white"></a>&nbsp;
  <a href="LICENSE-MIT"><img alt="License" src="https://img.shields.io/badge/License-MIT%20OR%20Apache--2.0-blue?style=for-the-badge"></a>
</p>

[Go Reference](https://pkg.go.dev/github.com/signalridge/citeproc-go) ·
[Quick start](#quick-start) ·
[Benchmarks](docs/perf.md) ·
[Architecture](docs/structure.md) ·
[Release notes](CHANGELOG.md)

**English** · [简体中文](README.zh.md) · [日本語](README.ja.md)

</div>

# citeproc-go

`citeproc-go` is a standalone, pure-Go (`CGO_ENABLED=0`) Citation Style Language (CSL) 1.0.2 citation and bibliography processor with zero external runtime dependencies. Reference managers, academic publishing pipelines, and backend services written in Go previously had to shell out to external JavaScript/Pandoc subprocesses or CGO/FFI bindings to format scholarly citations; `citeproc-go` runs the full CSL 1.0.2 specification natively in-process—passing **827 / 845** unmodified upstream expectations in the official CSL processor test suite plus **18** [documented deviations](#csl-test-suite-conformance-and-documented-deviations)—and emits plain text, XSS-safe HTML, or a structured AST from a single evaluation pass.

## Why use citeproc-go?

- **Transparent CSL 1.0.2 conformance:** passes **827 / 845** upstream expectations unmodified in the pinned official CSL processor test suite (commit `6eefc5b`), plus **18** documented, spec-checked overrides in [`testdata/csl-overrides/`](testdata/csl-overrides) (all 845 fixtures verified in CI via `make test-csl`), with zero panics.
- **Pure Go, zero runtime dependencies:** `citeproc`, `citeproc/csl`, and `citeproc/locales` use only the Go standard library and build cleanly with `CGO_ENABLED=0` across platforms (`golang.org/x/text` is only used by optional collator tests and `examples/multilingual`).
- **Three output representations:** render citations and bibliographies as normalized plain text (`Plain()`), XSS-escaped semantic HTML (`HTML()`), or a structured `[]Node` tree (`Rendered.Nodes`) for Markdown, LaTeX, PDF, or native UI targets.
- **Batch, diff, and interactive workflows:** append citations incrementally with `Processor.Cite`, synchronize whole documents with minimal diffs via `SetClusters`, or drive live document editors with `Session` (`ChangedIDs` and `TaintedIDs`).
- **Optional 63 embedded CSL locales:** `github.com/signalridge/citeproc-go/locales` bundles all 63 official CSL 1.0.2 locales (CC-BY-SA-3.0; see [`locales/LICENSE`](locales/LICENSE)) inside a 161 KB compressed `.tar.gz` archive with lazy per-locale decompression, while keeping the core engine decoupled from embedded assets.
- **Multilingual & CJK-ready:** handles European name particles (`dropping-particle`, `non-dropping-particle`), CJK name ordering and punctuation (family-only `form="short"` by default matching `citeproc-js`, with opt-in full short names via `WithCJKFullShortName`), CSL-M `<layout locale="...">` per-item routing, and optional CLDR collation via `WithCollator`.
- **Hardened against untrusted inputs:** enforces style XML/AST nesting depth limits (`ErrMaxDepthExceeded`), macro cycle and undefined-macro rejection (`ErrMacroCycle`, `ErrUndefinedMacro`), unknown cluster item ID errors (`ErrUnknownItem`), per-item macro evaluation budgets (`ErrMacroBudgetExceeded`), strict HTML escaping, and fuzz-tested XML/CSL-JSON decoders.

## Installation

```bash
go get github.com/signalridge/citeproc-go@latest
```

> [!NOTE]
> Until `github.com/signalridge/citeproc-go` is published as a public repository, configure Go to bypass the public module proxy and checksum database for `signalridge` modules and authenticate via Git SSH or HTTPS:
>
> ```bash
> export GOPRIVATE=github.com/signalridge/*
> go get github.com/signalridge/citeproc-go@latest
> ```

## Quick start

Parse any CSL 1.0.2 `.csl` style (for example from [`citation-style-language/styles`](https://github.com/citation-style-language/styles)), load a locale, add CSL-JSON items, and format citations and bibliographies:

```go
package main

import (
	"fmt"
	"log"

	"github.com/signalridge/citeproc-go"
	"github.com/signalridge/citeproc-go/locales"
)

func main() {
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
}
```

Output:

```text
(Knuth, 1984, p. 97)
Knuth, D. E. (1984). Literate programming. The Computer Journal, 27(2), 97–111. https://doi.org/10.1093/comjnl/27.2.97
```

Runnable standalone programs are also available in [`examples/basic`](examples/basic/main.go) and [`examples/multilingual`](examples/multilingual/main.go).

## Key concepts

### Immutable styles and locales vs. stateful processors

Parsed `*citeproc.Style` and `*citeproc.Locale` values (including precomputed feature flags and locale term indices) are **immutable** after parsing. Parse styles and load locales once at startup, then share them freely across goroutines. Each `*citeproc.Processor` or `*citeproc.Session` owns mutable document state and is used by a single goroutine per formatting operation.

### Batch formatting, document diffs, and editor sessions

`citeproc-go` provides three ways to drive citation state depending on your application:

- **One-shot / batch (`Processor.Cite`, `Processor.Citations`, `Processor.Bibliography`):** append clusters incrementally in document order and render citations and the final bibliography. Calling `Bibliography()` without calling `Cite` formats every item registered via `AddItems`.
- **Whole-document synchronization (`Processor.SetClusters`, `Processor.PreviewCluster`):** pass the complete ordered slice of document clusters and receive a `DocumentUpdate` containing only the clusters whose text or disambiguation state changed—ideal for stateless RPC handlers or reactive document pipelines:

```go
upd1, _ := proc.SetClusters([]citeproc.Cluster{
	{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
})
fmt.Println("step 1:", upd1.ChangedClusters[0].Rendered.Plain()) // (Doe, 2024)

// Citing a second 2024 work by Doe retroactively disambiguates c1 -> (Doe, 2024a).
upd2, _ := proc.SetClusters([]citeproc.Cluster{
	{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
	{ID: "c2", Items: []citeproc.CiteItem{{ID: "doe2024b"}}},
})
for _, d := range upd2.ChangedClusters {
	fmt.Printf("step 2 %s: %s\n", d.ID, d.Rendered.Plain())
}
```

- **Interactive editor session (`Session`):** `NewSession` supports `InsertCluster`, `AppendCluster`, `UpdateCluster`, `MoveCluster`, `RemoveCluster`, and `ApplyCitationsStep`, reporting both `ChangedIDs` (visible HTML changed) and `TaintedIDs` (internal numbering, year suffix, or note state changed).

### Output representations

Every formatted cluster (`Rendered`) and bibliography (`Bibliography`) exposes:

- `Plain()` — plain text with CSL `punctuation-in-quote` placement and duplicate punctuation elision applied.
- `HTML()` — XSS-safe HTML (`<i>`, `<b>`, `<sup>`, `<sub>`, `<span style="font-variant:small-caps">`, `<span class="nocase">`, and `<div class="csl-bib-body">` / `csl-left-margin` / `csl-right-inline` wrappers).
- `Rendered.Nodes` — a tree of `NodeText` and `NodeGroup` nodes carrying `csl.Formatting`, `csl.Display`, quote state, and `ElemMeta` annotations for custom target formats.

### Locale-aware CLDR collation (`WithCollator`)

By default, `citeproc-go` sorts text keys using CSL 1.0.2 Unicode diacritic folding with zero external dependencies. When full CLDR collation (such as Chinese Pinyin/stroke ordering or Swedish vs. German diacritic ordering) is needed, inject any `StringCollator`—for example `golang.org/x/text/collate`:

```go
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
```

## Supported features

### CSL 1.0.2 coverage

| Area | Status | Details |
| --- | --- | --- |
| Official CSL test suite | **827 / 845 upstream + 18 overrides** | Pinned to commit `6eefc5b` (`make test-csl`). All 845 fixtures pass: `827` match upstream expectations unmodified and `18` use documented overrides in [`testdata/csl-overrides/`](testdata/csl-overrides) (listed below). Plain `go test ./...` / `make check` skips the external suite when `.cache/test-suite` is not cloned. |
| Disambiguation | Supported | `disambiguate-add-names` (with rollback), all 5 `disambiguate-add-givenname` rules (`all-names`, `all-names-with-initials`, `primary-name`, `primary-name-with-initials`, `by-cite`), `disambiguate-add-year-suffix`, incremental `<if disambiguate="true">`. |
| Collapsing | Supported | `citation-number`, `year`, `year-suffix`, `year-suffix-ranged`, `cite-group-delimiter`, `after-collapse-delimiter`. |
| Sorting | Supported | Multi-key variable and macro sorting, `names-min` / `names-use-first` / `names-use-last` overrides, date ranges, negative/BC years, Unicode diacritic folding, and pluggable `WithCollator`. |
| Position tracking | Supported | `first`, `subsequent`, `ibid`, `ibid-with-locator`, `near-note`, `first-reference-note-number`. |
| Names & particles | Supported | `dropping-particle`, `non-dropping-particle`, `demote-non-dropping-particle`, `et-al` / `et-al-subsequent`, `subsequent-author-substitute` (all 4 rules), institutional names, CJK name formatting (family-only `form="short"` by default; opt-in full CJK short names via `WithCJKFullShortName`). |
| Dates & numbers | Supported | `date-parts`, string-valued and `raw` ISO/EDTF dates, `literal` dates, seasons, `circa`, open-ended ranges, `page-range-format` (`expanded`, `minimal`, `minimal-two`, `chicago`, `chicago-15`, `chicago-16`), gendered ordinals, Roman numerals. |
| Formatting & text-case | Supported | `punctuation-in-quote`, nested quote/italic/bold/small-caps flip-flop, `title` / `sentence` / Turkish casing, `<span class="nocase">`, `display` blocks, `second-field-align` (including per-entry `BibliographyEntry.Rendered`). |

### CSL test-suite conformance and documented deviations

`make test-csl` clones `citation-style-language/test-suite` at pinned commit `6eefc5b` (`845` fixtures across all 37 categories). `827` fixtures pass with unmodified upstream expectations; the remaining `18` fixtures in [`testdata/csl-overrides/`](testdata/csl-overrides) carry spec-quoted overrides verified verbatim against [`testdata/spec/specification.rst`](testdata/spec/specification.rst) by `TestCSLOverridesSpecQuotesVerbatim`:

| Fixture | Category | Rationale |
| --- | --- | --- |
| [`bugreports_DemoPageFullCiteCruftOnSubsequent`](testdata/csl-overrides/bugreports_DemoPageFullCiteCruftOnSubsequent.txt) | Fixture input | Input injects non-standard `"position": 1` on a sole item; CSL 1.0.2 treats the first citation as `position="first"`. |
| [`bugreports_EnvAndUrb`](testdata/csl-overrides/bugreports_EnvAndUrb.txt) | Spec (Discourse #1801) | `<if disambiguate="true">` disambiguates identical subsequent cites; unchanged cluster 0 emits `..[0]`. |
| [`bugreports_NoCaseEscape`](testdata/csl-overrides/bugreports_NoCaseEscape.txt) | HTML serializer | Avoids legacy `citeproc-js` blank lines around `csl-block` and hoisted space outside `csl-left-margin`. |
| [`bugreports_OldMhraDisambiguationFailure`](testdata/csl-overrides/bugreports_OldMhraDisambiguationFailure.txt) | Protocol | Rendered text matches byte-for-byte; unchanged cluster 0 emits `..[0]` instead of `>>[0]`. |
| [`bugreports_SmallCapsEscape`](testdata/csl-overrides/bugreports_SmallCapsEscape.txt) | HTML serializer | Avoids legacy `citeproc-js` blank lines around `csl-block`. |
| [`collapse_ChicagoAfterCollapse`](testdata/csl-overrides/collapse_ChicagoAfterCollapse.txt) | Spec (issue #36) | Normative CSL 1.0.2 example uses `", "` rather than `after-collapse-delimiter` after an uncollapsed single cite. |
| [`date_DateNoDateNoTest`](testdata/csl-overrides/date_DateNoDateNoTest.txt) | Empty output | Empty citation renders `""` rather than legacy `"[CSL STYLE ERROR: reference with no printed form.]"`. |
| [`date_VariousInvalidDates`](testdata/csl-overrides/date_VariousInvalidDates.txt) | Spec (Discourse #1663) | Rejects non-standard months 13–18 and supports standard EDTF season codes 21–24. |
| [`disambiguate_DisambiguationHang`](testdata/csl-overrides/disambiguate_DisambiguationHang.txt) | Protocol | Rendered text matches byte-for-byte; unchanged clusters 0–1 emit `..[0]` / `..[1]`. |
| [`display_AuthorAsHeading`](testdata/csl-overrides/display_AuthorAsHeading.txt) | HTML serializer | Avoids legacy `citeproc-js` blank lines around `csl-block`. |
| [`name_CiteGroupDelimiterWithYearSuffixCollapse2`](testdata/csl-overrides/name_CiteGroupDelimiterWithYearSuffixCollapse2.txt) | Spec (issue #39) | CSL 1.0.2 activates cite grouping when `collapse` or `cite-group-delimiter` is set even without `<citation><sort>`. |
| [`number_OrdinalSpacing`](testdata/csl-overrides/number_OrdinalSpacing.txt) | CSL 1.0.2 spec | Renders non-numeric `<number>` (`"7, p. 3-8"`) verbatim without sub-locator parsing. |
| [`punctuation_FrenchOrthography`](testdata/csl-overrides/punctuation_FrenchOrthography.txt) | Locale scope | Does not apply automatic French guillemet thin-space rewriting under an `en-US` locale. |
| [`punctuation_FullMontyQuotesIn`](testdata/csl-overrides/punctuation_FullMontyQuotesIn.txt) | CSL 1.0.2 spec | `punctuation-in-quote` moves only `.` and `,` inside closing quotes, leaving `!` and `?` outside. |
| [`sort_OmittedBibRefMixedNumericStyle`](testdata/csl-overrides/sort_OmittedBibRefMixedNumericStyle.txt) | Empty output | Omits empty bibliography entry instead of emitting legacy `"[CSL STYLE ERROR: ...]"`. |
| [`textcase_SkipNameParticlesInTitleCase`](testdata/csl-overrides/textcase_SkipNameParticlesInTitleCase.txt) | CSL 1.0.2 spec | Official CSL `stop-words.json` excludes `"about"`, so `"About"` is capitalized in title case. |
| [`variables_ContainerTitleShort`](testdata/csl-overrides/variables_ContainerTitleShort.txt) | HTML serializer | Preserves layout `suffix=". "` inside `csl-right-inline` without legacy trailing-space stripping quirks. |
| [`variables_ContainerTitleShort2`](testdata/csl-overrides/variables_ContainerTitleShort2.txt) | HTML serializer | Same `csl-right-inline` HTML serializer behavior as above. |

### Styles, locales, output formats, and CSL-M

| Dimension | Support | Notes |
| --- | --- | --- |
| Independent CSL 1.0.2 styles | Full (`in-text` & `note`) | `ParseStyle`, `ParseStyleStrict`, `LoadStyle` from any `io/fs.FS`. |
| Dependent CSL styles | Metadata parsed | Exposes `Style.DependentParent` link so callers can resolve the parent independent style XML. |
| CSL 1.0.2 locales | 6-step fallback chain | Inline `<style>` locales + external locales (`en-US` ultimate fallback); optional 63 embedded locales in `citeproc-go/locales` (`Load`, `List`, `All`, `FS`). |
| CSL-JSON input | Array or single object | Supports standard CSL-JSON, Crossref `application/vnd.citationstyles.csl+json` single objects/work-type aliases, and `note` cheater syntax (`{:original-date: 1999}`). |
| Output formats | Plain, HTML, Nodes AST | `Rendered.Plain()`, XSS-escaped `Rendered.HTML()` / `Bibliography.HTML()`, and `Rendered.Nodes`. |
| CSL-M extensions | Selected (`<layout locale="...">`) | Language-aware `<layout locale="...">` selection in `<citation>` and `<bibliography>` (including per-item quote/affix/delimiter routing in mixed-language clusters). Jurism legal jurisdiction modules (`cs:institution`, abbreviation tables) are out of scope. |

## Comparison and positioning

| Approach | Runtime / Packaging | Positioning & trade-offs |
| --- | --- | --- |
| **`citeproc-go`** | Pure Go (`CGO_ENABLED=0`), zero runtime dependencies | In-process Go library, 827/845 upstream CSL tests + 18 documented overrides, incremental `Cite` + diff + session APIs, selected CSL-M `<layout locale>`. Does not bundle CSL `.csl` styles or full Jurism legal modules. |
| **External JS / Pandoc subprocesses** | Separate Node.js or binary process | Requires managing subprocess lifecycles, IPC serialization, and external binary/runtime distribution alongside Go services. |
| **CGO / FFI bindings** | Native C/C++/Rust shared library | High throughput, but breaks `CGO_ENABLED=0` static builds and complicates cross-compilation and deployment. |

## Performance and benchmarks

Measured on Apple M3 Max (`darwin/arm64`, Go `1.27.4`) on official `.csl` styles, locale XMLs, and deterministic CSL-JSON datasets (full methodology and optimization breakdown in [`docs/perf.md`](docs/perf.md)):

| Scenario | `citeproc-go` latency | `citeproc-go` memory | `citeproc-go` allocs |
| --- | ---: | ---: | ---: |
| `ParseStyleLocale/APA` | **1.66 ms** | 1.09 MB | 21.4k |
| `SingleCiteWarm/APA` | **6.5 µs** | 13.4 KB | 46 |
| `SingleCiteWarm/IEEE` | **2.9 µs** | 8.8 KB | 37 |
| `Cluster5/APA-Disambig` | **87.0 µs** | 109.0 KB | 368 |
| `Bib100/APA` | **2.48 ms** | 2.12 MB | 4.4k |
| `Bib1000/APA` | **36.34 ms** | 34.99 MB | 85.8k |
| `Bib1000/IEEE` | **8.32 ms** | 17.65 MB | 27.8k |
| `Bib1000/GBT7714` | **7.10 ms** | 12.28 MB | 26.2k |
| `SequentialCite1000` (APA) | **24.00 ms** | 24.58 MB | 93.6k |

Run benchmarks locally with `make bench`.

## Documentation

- [Go package reference (`pkg.go.dev`)](https://pkg.go.dev/github.com/signalridge/citeproc-go)
- [Repository structure & architecture audit](docs/structure.md)
- [Performance benchmarks & optimization report](docs/perf.md)
- [Basic CLI example](examples/basic/main.go) · [Multilingual CSL-M & CLDR collation example](examples/multilingual/main.go)
- [Contributing guide](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Third-party licenses](THIRD_PARTY_LICENSES)

## Versioning and stability

`citeproc-go` follows [Semantic Versioning](https://semver.org/) and Go module compatibility conventions:

- **Pre-1.0 (`v0.x`):** the module is currently in `v0.x` while its public API settles under real-world integration. Pull request CI runs [`gorelease`](https://pkg.go.dev/golang.org/x/exp/cmd/gorelease) against the latest release tag (advisory warnings during `v0.x`; blocking check from `v1.0.0` onward).
- **Major versions (`v2+`):** any breaking public API change after `v1.0.0` will increment the module path suffix (`github.com/signalridge/citeproc-go/v2`).
- **Immutable tags & `retract` policy:** published `v*` tags are never deleted or moved. Defective releases are withdrawn by publishing a new patch version with a `retract` directive in [`go.mod`](go.mod).

## Contributing

Contributions are welcome. Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `perf:`, `refactor:`, `docs:`, `test:`, etc.) for commit messages and pull request titles, and run the verification suite before submitting:

```bash
make check       # gofmt, locales-check, CGO_ENABLED=0 go vet, CGO_ENABLED=0 go test
make lint        # fmt-check, locales-check, vet, staticcheck
make test-race   # go test -race ./...
make test-csl    # pinned official 845-case CSL 1.0.2 test suite (827 upstream + 18 overrides)
```

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for full workflow and release-automation details.

## License

`citeproc-go` is dual-licensed under the [MIT License](LICENSE-MIT) or the [Apache License, Version 2.0](LICENSE-APACHE), at your option (`MIT OR Apache-2.0`).

## Acknowledgements

Parts of this library are derived from `citationberg`, `hayagriva`, `citeproc-lua`, and official Citation Style Language data (locales, styles, and specification); see [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

## Repository status

Active `v0.x` development (`go 1.26.0`, `CGO_ENABLED=0`; tested on Go `1.26.x`, `1.27.x`, and `stable`). CI verifies formatting, embedded locale archive parity, `go vet`, `staticcheck`, `-race` unit tests, the pinned 845-case official CSL 1.0.2 test suite (`827` upstream expectations + `18` documented overrides), and `gorelease` API compatibility on every change.
