# CSL conformance and feature coverage

Details moved out of the README. Back to the [README](../README.md).

## CSL 1.0.2 coverage

| Area | Status | Details |
| --- | --- | --- |
| Official CSL test suite | **827 / 845 upstream + 18 overrides** | Pinned to commit `6eefc5b` (`make test-csl`). `827` fixtures match upstream expectations unmodified; the other `18` pass only against documented overrides in [`testdata/csl-overrides/`](../testdata/csl-overrides) (listed below). Plain `go test ./...` / `make check` skips the external suite when `.cache/test-suite` is not cloned. |
| Disambiguation | Supported | `disambiguate-add-names` (with rollback), all 5 `disambiguate-add-givenname` rules (`all-names`, `all-names-with-initials`, `primary-name`, `primary-name-with-initials`, `by-cite`), `disambiguate-add-year-suffix`, incremental `<if disambiguate="true">`. |
| Collapsing | Supported | `citation-number`, `year`, `year-suffix`, `year-suffix-ranged`, `cite-group-delimiter`, `after-collapse-delimiter`. |
| Sorting | Supported | Multi-key variable and macro sorting, `names-min` / `names-use-first` / `names-use-last` overrides, date ranges, negative/BC years, Unicode diacritic folding, and pluggable `WithCollator`. |
| Position tracking | Supported | `first`, `subsequent`, `ibid`, `ibid-with-locator`, `near-note`, `first-reference-note-number`. |
| Names & particles | Supported | `dropping-particle`, `non-dropping-particle`, `demote-non-dropping-particle`, `et-al` / `et-al-subsequent`, `subsequent-author-substitute` (all 4 rules), institutional names, CJK name formatting (family-only `form="short"` by default; opt-in full CJK short names via `WithCJKFullShortName`). |
| Dates & numbers | Supported | `date-parts`, string-valued and `raw` ISO/EDTF dates, `literal` dates, seasons, `circa`, open-ended ranges, `page-range-format` (`expanded`, `minimal`, `minimal-two`, `chicago`, `chicago-15`, `chicago-16`), gendered ordinals, Roman numerals. |
| Formatting & text-case | Supported | `punctuation-in-quote`, nested quote/italic/bold/small-caps flip-flop, `title` / `sentence` / Turkish casing, `<span class="nocase">`, `display` blocks, `second-field-align` (including per-entry `BibliographyEntry.Rendered`). |

## CSL test-suite conformance and documented deviations

`make test-csl` clones `citation-style-language/test-suite` at pinned commit `6eefc5b` (`845` fixtures across all 37 categories). `827` fixtures pass with unmodified upstream expectations; the remaining `18` fixtures in [`testdata/csl-overrides/`](../testdata/csl-overrides) carry spec-quoted overrides verified verbatim against [`testdata/spec/specification.rst`](../testdata/spec/specification.rst) by `TestCSLOverridesSpecQuotesVerbatim`:

| Fixture | Category | Rationale |
| --- | --- | --- |
| [`bugreports_DemoPageFullCiteCruftOnSubsequent`](../testdata/csl-overrides/bugreports_DemoPageFullCiteCruftOnSubsequent.txt) | Fixture input | Input injects non-standard `"position": 1` on a sole item; CSL 1.0.2 treats the first citation as `position="first"`. |
| [`bugreports_EnvAndUrb`](../testdata/csl-overrides/bugreports_EnvAndUrb.txt) | Spec (Discourse #1801) | `<if disambiguate="true">` disambiguates identical subsequent cites; unchanged cluster 0 emits `..[0]`. |
| [`bugreports_NoCaseEscape`](../testdata/csl-overrides/bugreports_NoCaseEscape.txt) | HTML serializer | Avoids legacy `citeproc-js` blank lines around `csl-block` and hoisted space outside `csl-left-margin`. |
| [`bugreports_OldMhraDisambiguationFailure`](../testdata/csl-overrides/bugreports_OldMhraDisambiguationFailure.txt) | Protocol | Rendered text matches byte-for-byte; unchanged cluster 0 emits `..[0]` instead of `>>[0]`. |
| [`bugreports_SmallCapsEscape`](../testdata/csl-overrides/bugreports_SmallCapsEscape.txt) | HTML serializer | Avoids legacy `citeproc-js` blank lines around `csl-block`. |
| [`collapse_ChicagoAfterCollapse`](../testdata/csl-overrides/collapse_ChicagoAfterCollapse.txt) | Spec (issue #36) | Normative CSL 1.0.2 example uses `", "` rather than `after-collapse-delimiter` after an uncollapsed single cite. |
| [`date_DateNoDateNoTest`](../testdata/csl-overrides/date_DateNoDateNoTest.txt) | Empty output | Empty citation renders `""` rather than legacy `"[CSL STYLE ERROR: reference with no printed form.]"`. |
| [`date_VariousInvalidDates`](../testdata/csl-overrides/date_VariousInvalidDates.txt) | Spec (Discourse #1663) | Rejects non-standard months 13–18 and supports standard EDTF season codes 21–24. |
| [`disambiguate_DisambiguationHang`](../testdata/csl-overrides/disambiguate_DisambiguationHang.txt) | Protocol | Rendered text matches byte-for-byte; unchanged clusters 0–1 emit `..[0]` / `..[1]`. |
| [`display_AuthorAsHeading`](../testdata/csl-overrides/display_AuthorAsHeading.txt) | HTML serializer | Avoids legacy `citeproc-js` blank lines around `csl-block`. |
| [`name_CiteGroupDelimiterWithYearSuffixCollapse2`](../testdata/csl-overrides/name_CiteGroupDelimiterWithYearSuffixCollapse2.txt) | Spec (issue #39) | CSL 1.0.2 activates cite grouping when `collapse` or `cite-group-delimiter` is set even without `<citation><sort>`. |
| [`number_OrdinalSpacing`](../testdata/csl-overrides/number_OrdinalSpacing.txt) | CSL 1.0.2 spec | Renders non-numeric `<number>` (`"7, p. 3-8"`) verbatim without sub-locator parsing. |
| [`punctuation_FrenchOrthography`](../testdata/csl-overrides/punctuation_FrenchOrthography.txt) | Locale scope | Does not apply automatic French guillemet thin-space rewriting under an `en-US` locale. |
| [`punctuation_FullMontyQuotesIn`](../testdata/csl-overrides/punctuation_FullMontyQuotesIn.txt) | CSL 1.0.2 spec | `punctuation-in-quote` moves only `.` and `,` inside closing quotes, leaving `!` and `?` outside. |
| [`sort_OmittedBibRefMixedNumericStyle`](../testdata/csl-overrides/sort_OmittedBibRefMixedNumericStyle.txt) | Empty output | Omits empty bibliography entry instead of emitting legacy `"[CSL STYLE ERROR: ...]"`. |
| [`textcase_SkipNameParticlesInTitleCase`](../testdata/csl-overrides/textcase_SkipNameParticlesInTitleCase.txt) | CSL 1.0.2 spec | Official CSL `stop-words.json` excludes `"about"`, so `"About"` is capitalized in title case. |
| [`variables_ContainerTitleShort`](../testdata/csl-overrides/variables_ContainerTitleShort.txt) | HTML serializer | Preserves layout `suffix=". "` inside `csl-right-inline` without legacy trailing-space stripping quirks. |
| [`variables_ContainerTitleShort2`](../testdata/csl-overrides/variables_ContainerTitleShort2.txt) | HTML serializer | Same `csl-right-inline` HTML serializer behavior as above. |

## Styles, locales, output formats, and CSL-M

| Dimension | Support | Notes |
| --- | --- | --- |
| Independent CSL 1.0.2 styles | Full (`in-text` & `note`) | `ParseStyle`, `ParseStyleStrict`, `LoadStyle` from any `io/fs.FS`. |
| Dependent CSL styles | Metadata parsed | Exposes `Style.DependentParent` link so callers can resolve the parent independent style XML. |
| CSL 1.0.2 locales | 6-step fallback chain | Inline `<style>` locales + external locales (`en-US` ultimate fallback); optional 63 embedded locales in `citeproc-go/locales` (`Load`, `List`, `All`, `FS`). |
| CSL-JSON input | Array or single object | Supports standard CSL-JSON, Crossref `application/vnd.citationstyles.csl+json` single objects/work-type aliases, and `note` cheater syntax (`{:original-date: 1999}`). |
| Output formats | Plain, HTML, Nodes AST | `Rendered.Plain()`, XSS-escaped `Rendered.HTML()` / `Bibliography.HTML()`, and `Rendered.Nodes`. |
| CSL-M extensions | Selected (`<layout locale="...">`) | Language-aware `<layout locale="...">` selection in `<citation>` and `<bibliography>` (including per-item quote/affix/delimiter routing in mixed-language clusters). Jurism legal jurisdiction modules (`cs:institution`, abbreviation tables) are out of scope. |

