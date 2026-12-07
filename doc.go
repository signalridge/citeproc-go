// Package citeproc implements a standalone, pure-Go Citation Style Language
// (CSL) 1.0.2 citation and bibliography processor with selected CSL-M
// multilingual layout extensions.
//
// All library packages build with CGO_ENABLED=0 and zero external runtime
// dependencies. Parsed [*Style] and [*Locale] values are immutable and safe to
// share concurrently across goroutines; each [Processor] or [Session] holds
// per-document state and should be used by one goroutine at a time.
//
// # Quick Start
//
// Parse a CSL 1.0.2 `.csl` style, load one or more CSL locales (from your own
// [io/fs.FS] or the optional embedded `github.com/signalridge/citeproc-go/locales`
// subpackage), add CSL-JSON bibliographic items, and format citations or
// bibliographies:
//
//	style, err := citeproc.ParseStyle(styleXML)
//	enUS, err := locales.Load("en-US")
//	proc := citeproc.NewProcessor(style, citeproc.WithLocales(enUS))
//
//	items, err := citeproc.ParseItems(cslJSON)
//	proc.AddItems(items...)
//
//	cit, err := proc.Cite(citeproc.Cluster{
//		Items: []citeproc.CiteItem{
//			{ID: "doe2024", Locator: "42", LocatorType: citeproc.NormalizeLocator("page")},
//		},
//	})
//	fmt.Println(cit.Plain())
//
//	bib, err := proc.Bibliography()
//	fmt.Println(bib.HTML())
//
// # Processor vs Session
//
//   - [Processor] supports batch formatting ([Processor.Cite], [Processor.CiteCluster],
//     [Processor.Citations], [Processor.Bibliography]) as well as whole-document
//     cluster synchronization with minimal diffs ([Processor.SetClusters],
//     [Processor.UpsertCluster], [Processor.DeleteCluster], [Processor.PreviewCluster]).
//   - [Session] wraps a Processor for stateful interactive editors that insert,
//     move, update, or delete individual citation clusters by ID and need both
//     text-changed (`ChangedIDs`) and state-tainted (`TaintedIDs`) notifications.
//
// # Output Representations
//
// Every formatted citation or bibliography entry is returned as a [Rendered]
// value offering three representations:
//
//   - [Rendered.Plain] — plain text with CSL punctuation-in-quote and duplicate
//     punctuation normalization resolved.
//   - [Rendered.HTML] and [Bibliography.HTML] — XSS-safe HTML (`<i>`, `<b>`,
//     `<sup>`, `<sub>`, `<span style="font-variant:small-caps">`, layout `<div>`s).
//   - `Rendered.Nodes` — structured [Node] tree ([NodeText], [NodeGroup],
//     formatting, display blocks, and semantic [ElemMeta]) for custom renderers
//     targeting Markdown, LaTeX, PDF, or native UI views.
//
// # Custom Collation and Subpackages
//
// By default, sorting uses CSL 1.0.2 Unicode diacritic folding with zero
// external dependencies. Supply [WithCollator] (for example backed by
// `golang.org/x/text/collate`) when full CLDR locale-specific ordering such as
// Chinese Pinyin/stroke order or Nordic diacritic ordering is required.
//
//   - `github.com/signalridge/citeproc-go/csl` exposes the parsed CSL 1.0.2 XML
//     AST, programmatic CSL-JSON [Item] model, and closed CSL taxonomy constants.
//   - `github.com/signalridge/citeproc-go/locales` optionally embeds all 63
//     official CSL 1.0.2 locale files (CC-BY-SA-3.0) in a 161 KB compressed
//     archive with lazy per-locale decompression and caching.
package citeproc
