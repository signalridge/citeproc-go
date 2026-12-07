# `citeproc-go` Repository Structure Audit & Design

This document records the pre-release structure audit for `github.com/signalridge/citeproc-go`. Structural decisions are grounded in the official Go module layout guide ([go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)), [`signalridge/slipway`](https://github.com/signalridge/slipway), Go standard library package conventions (`net/http`, `encoding/json`, `encoding/xml`), and widely adopted Go libraries (`golang.org/x/text`, `golang.org/x/net`, `google/go-cmp`, `uber-go/zap`, `spf13/cobra`, `stretchr/testify`, `go-chi/chi`, `prometheus/client_golang`, `BurntSushi/toml`, `yuin/goldmark`).

---

## 1. Go Ecosystem Survey: Pattern → Classic Projects → Our Choice

| Pattern | Classic Projects & Official Guidance | Our Choice in `citeproc-go` |
|---|---|---|
| **Root package API** | `go.dev/doc/modules/layout` (*Package with supporting packages*), `uber-go/zap`, `spf13/cobra`, `go-chi/chi`, `BurntSushi/toml`, `yuin/goldmark`, stdlib `encoding/json` & `net/http` *(vs. multi-domain umbrella repos like `golang.org/x/text`, `golang.org/x/net`, `stretchr/testify`)* | Primary API (`Processor`, `Session`, `ParseStyle`, `ParseItems`, `Option`, `Rendered`, `Bibliography`, and aliases for common `csl` types) lives at root `package citeproc`. |
| **`internal/` for private packages** | `go.dev/doc/modules/layout`, `signalridge/slipway` (`internal/{adapter,autopilot,fsutil,jsonstrict,runstore}`), `uber-go/zap` (`internal/{bufferpool,color,exit}`), `google/go-cmp` (`cmp/internal/{diff,value}`), `BurntSushi/toml` (`internal/tag`), `prometheus/client_golang` (`prometheus/internal`), `golang.org/x/{text,net}/internal` | Generic `.tar.gz` `io/fs.FS` implementation lives in `internal/tarfs`, and the deterministic `locales.tar.gz` archive builder/checker lives in `internal/genlocales` so `go vet ./...` and `staticcheck ./...` check it without exposing public symbols. |
| **Subpackages per concern** | `go.dev/doc/modules/layout` (*Multiple packages*), `yuin/goldmark` (`ast`, `parser`, `renderer`, `extension`), `uber-go/zap` (`zapcore`), `go-chi/chi` (`middleware`), `prometheus/client_golang` (`prometheus/promhttp`, `prometheus/collectors`), `golang.org/x/text` (`collate`, `language`) | Only two focused public subpackages: `csl/` (CSL 1.0.2 XML AST, CSL-JSON `Item` model, and closed taxonomy, analogous to `goldmark/ast`) and `locales/` (optional embedded 63 official CC-BY-SA-3.0 locales so core `citeproc` stays asset-free). |
| **Examples: `Example*` tests vs. `examples/` dir** | `Example*` functions in `example_test.go` (`package <pkg>_test`) across Go stdlib (`encoding/json`, `net/http`), `google/go-cmp`, `uber-go/zap`, `BurntSushi/toml`, `stretchr/testify`, `golang.org/x/text`; standalone `examples/` / `_examples/` in `prometheus/client_golang` and `go-chi/chi` where `main` programs add value | Primary examples (including every README Go block) live in `example_test.go` with `// Output:` verified on `go test` and rendered on `pkg.go.dev`. A small `examples/` dir (`basic`, `multilingual`) provides runnable CLI programs demonstrating end-to-end CJK `golang.org/x/text/collate` wiring. |
| **`testdata/`** | `go.dev/doc/modules/layout`, `cmd/go` build ignore rule, Go stdlib (`net/http/testdata`), `BurntSushi/toml` (`testdata/`), `google/go-cmp` | Test-only fixtures sit under `testdata/{csl-overrides,golden,regression,spec}`, automatically excluded from consumer builds by `cmd/go`. |
| **`cmd/` only when shipping a binary** | `go.dev/doc/modules/layout` (*Command*), `signalridge/slipway` (`main.go` + `cmd/`), `BurntSushi/toml` (`cmd/tomlv`), `golang.org/x/text` (`cmd/gotext`); omitted in pure libraries (`google/go-cmp`, `uber-go/zap`, `spf13/cobra`, `stretchr/testify`, `go-chi/chi`, `yuin/goldmark`) | **No `cmd/` directory.** `citeproc-go` distributes no user-facing CLI binary; keeping the internal locale archive generator in `internal/genlocales` avoids advertising a supported CLI under `cmd/` while keeping it vetted by `./...`. |
| **No `pkg/` directory** | Omitted by `go.dev/doc/modules/layout`, Go stdlib, `signalridge/slipway`, `golang.org/x/{text,net}`, `google/go-cmp`, `uber-go/zap`, `spf13/cobra`, `stretchr/testify`, `go-chi/chi`, `prometheus/client_golang`, `BurntSushi/toml`, `yuin/goldmark` | **No `pkg/` directory.** Public packages sit directly at root, `csl/`, and `locales/`; private packages sit under `internal/`. |
| **File naming** | Go stdlib (`net/http/{client.go,server.go,doc.go}`, `encoding/json/{encode.go,decode.go,scanner.go}`), `spf13/cobra` (`command.go`, `args.go`), `uber-go/zap` (`logger.go`, `options.go`, `error.go`), `signalridge/slipway` (`errors.go`, `doctor.go`, `doctor_checks.go`) | Lowercase noun/concern filenames: public files (`doc.go`, `errors.go`, `processor.go`, `document.go`, `session.go`, `output.go`), unexported engine passes (`context.go`, `driver.go`, `render.go`, `names.go`, `dates.go`, `numbers.go`, `sort.go`, `textcase.go`), and `<concern>_test.go`. |
| **`doc.go` package overview** | Go stdlib (`net/http/doc.go`), `golang.org/x/text/doc.go`, `uber-go/zap/doc.go`, `spf13/cobra/doc.go`, `stretchr/testify/doc.go`, `go-chi/chi/doc.go`, `BurntSushi/toml/doc.go`, `yuin/goldmark/doc.go` | Dedicated `doc.go` in root `citeproc` and `csl/doc.go` in `csl`, giving `pkg.go.dev` readers a structured guide before individual symbol docs. |

---

## 2. Audit Findings & Applied Changes

### 2.1 Public API Surface & Package Boundaries

| Package | Role | Audit Finding | Action |
|---|---|---|---|
| `citeproc` (root) | High-level `Processor`, stateful `Session`, options, `Rendered` / `Bibliography` outputs, convenience loaders & type aliases | Compact surface (~23 types/aliases, 10 loader/constructor funcs). Sentinel errors (`ErrMacroBudgetExceeded`, `ErrMacroCycle`) were buried inside `render.go`; `LocatorType` was aliased at root without `NormalizeLocator`. | Extract sentinel errors into `errors.go`; expose `NormalizeLocator` at root alongside `LocatorType` so CSL locator names (`"page"`, `"sub verbo"`) normalize from a single root import. |
| `citeproc/csl` | CSL 1.0.2 XML AST, CSL-JSON `Item` model, and closed CSL taxonomy (`Variable`, `Kind`, `Locator`) | Intentionally public (analogous to `yuin/goldmark/ast`) for callers constructing `csl.Item` values programmatically or inspecting `Style.Info` / `Locale.Info`. Package doc comment lived in `taxonomy.go`. | Move package overview into dedicated `csl/doc.go`; preserve exported AST/taxonomy types for `gorelease` compatibility. |
| `citeproc/locales` | Optional embedded 63 official CSL 1.0.2 locales (`FS`, `Load`, `List`, `All`) | Public API is minimal (1 `fs.FS` var + 3 functions), but `locales/locales.go` carried ~175 lines of generic `.tar.gz` `io/fs.FS` plumbing, and `locales/gen.go` used `//go:build ignore` (invisible to `go vet ./...` and `staticcheck ./...`). | Extract `.tar.gz` `io/fs.FS` (`ReadFileFS` + `ReadDirFS`) implementation to `internal/tarfs`; move archive generator/checker to `internal/genlocales`. |
| Engine files in root (`context.go`, `driver.go`, `render.go`, `names.go`, `dates.go`, `numbers.go`, `sort.go`, `textcase.go`) | Multi-pass CSL resolution, disambiguation, collapsing, sorting, and node evaluation | Evaluated moving the engine to `internal/engine`. However, `Node` packs unexported `localeQuotesIdx uint16` into trailing struct padding for zero-size overhead, and `Rendered` carries unexported `localeQuotes` slices populated directly from slab buffers. Aliasing `Rendered`/`Processor` from an `internal/` package would also suppress method documentation on `pkg.go.dev`. | Keep engine files unexported in `package citeproc` (matching `spf13/cobra`, `BurntSushi/toml`, and stdlib `encoding/json` keeping core engine files unexported inside the root package). |

### 2.2 Moving Implementation Detail to `internal/`

- **`internal/tarfs`**: Pure-Go read-only `io/fs.FS`, `fs.ReadFileFS`, and `fs.ReadDirFS` backed by in-memory `.tar.gz` bytes, with unit tests (`internal/tarfs/tarfs_test.go`). Reduces `locales/locales.go` to focused locale loading and caching logic.
- **`internal/genlocales`**: Deterministic `.tar.gz` archive builder and `-check` drift verifier (replacing `locales/gen.go` `//go:build ignore`, without creating a `cmd/` directory). Because it lives under `internal/`, `go vet ./...` and `staticcheck ./...` typecheck and lint it on every CI run while `cmd/go` blocks external imports.

### 2.3 Examples (`Example*` Tests & `examples/` Programs)

- **`example_test.go`** (`package citeproc_test`, rendered on `pkg.go.dev`):
  - `Example`: minimal quick-start snippet mirrored in `README.md`, `README.zh.md`, and `README.ja.md`.
  - `ExampleProcessor`: author-date disambiguation, year-suffix collapsing, and plain/HTML bibliography output.
  - `ExampleProcessor_SetClusters`: document-order cluster diffing (`DocumentUpdate`) with retroactive disambiguation.
  - `ExampleSession`: interactive citation editing (`AppendCluster`, `InsertCluster`, `ChangedIDs`, `TaintedIDs`).
  - `ExampleWithCollator`: locale-aware sorting via `golang.org/x/text/collate` (Chinese Pinyin collation).
  - `ExampleLoadLocales`: loading locales via `WithLocaleFS(locales.FS)` and inspecting structured `Rendered.Nodes`.
- **`examples/`**:
  - `examples/basic/main.go`: standalone CLI demonstrating style/CSL-JSON parsing, in-text citation formatting, and plain/HTML/structured bibliography output.
  - `examples/multilingual/main.go`: standalone CLI demonstrating multilingual bibliography sorting with `WithCollator` (`golang.org/x/text/collate`) and incremental `SetClusters` updates.

### 2.4 `testdata/` Layout & Embedded Locale Assets

- `testdata/csl-overrides/`: 18 spec-verified overrides for `citation-style-language/test-suite` (pinned to commit `6eefc5b`), validated against `testdata/spec/specification.rst` by `TestCSLOverridesSpecQuotesVerbatim`.
- `testdata/golden/`: golden bibliography outputs and real CSL 1.0.2 styles (`apa.csl`, `chicago-author-date.csl`, `ieee.csl`, `china-national-standard-gb-t-7714-2015-numeric.csl`).
- `testdata/regression/`: 20 local CSL regression fixtures.
- `testdata/spec/`: vendored CSL 1.0.2 specification (`specification.rst`, CC-BY-SA-4.0) used only by tests.
- `locales/locales.tar.gz`: single 161 KB compressed archive of all 63 official CSL 1.0.2 locale XML files embedded via `//go:embed` (avoiding shipping ~1.7 MB of duplicate uncompressed `locales-*.xml` files in the Go module). Each XML entry inside the archive preserves its upstream CC-BY-SA-3.0 `<info>` translator credits; `make locales-check` and `TestLocalesArchiveUpToDate` verify archive integrity and determinism.

### 2.5 Stray / Generated Files & Consistent Naming

- Removed untracked `citeproc-go.test` binary from the working tree and updated `Makefile` `clean` to remove `*.test` and `*.out`.
- Standardized root Go filenames into clear public entry points (`doc.go`, `errors.go`, `processor.go`, `document.go`, `session.go`, `output.go`), unexported engine passes (`context.go`, `driver.go`, `render.go`, `names.go`, `dates.go`, `numbers.go`, `sort.go`, `textcase.go`), and black-box `*_test.go` suites (`package citeproc_test`).

### 2.6 Package Documentation (`doc.go`)

- Expanded root `doc.go` to document architecture, quick-start flow, when to choose `Processor` vs `Session`, output representations (`Plain`, XSS-safe `HTML`, `Nodes`), concurrency invariants, custom collation (`WithCollator`), and subpackage layout.
- Added `csl/doc.go` for the `csl` subpackage overview.

### 2.7 Licensing & Attribution (`LICENSE-*` and `THIRD_PARTY_LICENSES`)

- Updated `LICENSE-MIT` and `LICENSE-APACHE` so copyright lines name `signalridge` only (`Copyright (c) 2026 signalridge` / `Copyright 2026 signalridge`).
- Recorded third-party copyright and license attributions in `THIRD_PARTY_LICENSES`.

### 2.8 `go.mod` `go` Directive Justification

- **Previous**: `go 1.27.4` (pinned to the local patch toolchain used during `go mod init`, unnecessarily rejecting Go `1.26.x` and `1.27.0`–`1.27.3` consumers).
- **Updated**: `go 1.26.0`.
- **Justification**:
  1. All library packages (`citeproc`, `citeproc/csl`, `citeproc/locales`, `internal/tarfs`) use only Go 1.21+ standard library APIs (`embed`, `io/fs`, `archive/tar`, `compress/gzip`, `encoding/xml`, `encoding/json`) with **zero external runtime dependencies** (`go list -deps . ./csl ./locales` contains only standard library packages).
  2. `collator_test.go` and `examples/multilingual` import `golang.org/x/text v0.44.0` to verify `WithCollator` against real CLDR Pinyin, stroke-count, and European collation tables. Because `golang.org/x/text@v0.44.0/go.mod` declares `go 1.26.0` (following the Go project's N-1 two-release support policy alongside Go 1.27), `go 1.26.0` is the oldest Go directive supported by `go mod tidy` without downgrading `golang.org/x/text` to an older security/CLDR baseline.

---

## 3. Target Directory Layout

Following `go.dev/doc/modules/layout` (*Package with supporting packages* + focused `csl/` and `locales/` subpackages):

```text
citeproc-go/
├── doc.go                        # Package overview for pkg.go.dev
├── errors.go                     # Sentinel errors (ErrMacroBudgetExceeded, ErrMacroCycle)
├── processor.go                  # Processor, CiteItem, Cluster, Option, loaders & csl aliases
├── document.go                   # SetClusters, UpsertCluster, DeleteCluster, PreviewCluster
├── session.go                    # Stateful Session for interactive cluster editing
├── output.go                     # Rendered, Node, NodeKind, ElemMeta, Bibliography
├── context.go                    # Unexported locale fallback chain & style context
├── driver.go                     # Unexported multi-pass disambiguation/collapsing driver
├── render.go                     # Unexported CSL element evaluator
├── names.go                      # Unexported name/particle/CJK formatting
├── dates.go                      # Unexported date/range/EDTF formatting
├── numbers.go                    # Unexported number/ordinal/page-range formatting
├── sort.go                       # Unexported sort-key evaluation & Unicode folding
├── textcase.go                   # Unexported title/sentence/Turkish text-case engine
├── *_test.go                     # Black-box test suites, fuzzers, benchmarks, Example* tests
├── csl/                          # Public CSL 1.0.2 XML AST, CSL-JSON model & taxonomy
│   ├── doc.go
│   ├── ast.go
│   ├── json.go
│   ├── taxonomy.go
│   ├── xml.go
│   └── xml_test.go
├── locales/                      # Optional embedded 63 official CSL 1.0.2 locales (CC-BY-SA-3.0)
│   ├── LICENSE
│   ├── locales.go
│   ├── locales_test.go
│   └── locales.tar.gz
├── internal/
│   ├── genlocales/main.go        # Deterministic locales.tar.gz generator & drift checker
│   └── tarfs/                    # Read-only io/fs.FS over embedded .tar.gz bytes
│       ├── tarfs.go
│       └── tarfs_test.go
├── examples/
│   ├── basic/main.go             # Minimal citation & bibliography CLI example
│   └── multilingual/main.go      # CJK + English collation & SetClusters CLI example
├── docs/
│   ├── perf.md                   # Benchmark methodology & results
│   └── structure.md              # This audit & architecture guide
└── testdata/                     # CSL overrides, golden styles/outputs, regression & spec fixtures
```
