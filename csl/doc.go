// Package csl provides the Citation Style Language (CSL) 1.0.2 XML parser,
// immutable style and locale AST types, CSL-JSON item model, and closed CSL
// taxonomy (item kinds, standard/number/date/name variables, locators, and terms).
//
// Most callers can use the re-exported types and loaders on the root `citeproc`
// package directly, importing `csl` when constructing [Item] values in Go code,
// inspecting style/locale `<info>` attribution metadata ([Style.Info],
// [Locale.Info]), or referencing typed [Variable], [Kind], and [Locator]
// constants.
package csl
