<div align="center">

<h1>citeproc-go</h1>

<p><strong>面向 Go 的 CSL 1.0.2 引文样式处理器：在进程内生成引文和参考文献，无需 cgo，也不需要 JavaScript 运行时。</strong></p>

<p>
  <a href="#快速开始">快速开始</a> ·
  <a href="docs/conformance.md">一致性</a> ·
  <a href="docs/perf.md">基准测试</a> ·
  <a href="docs/structure.md">结构</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="README.md">English</a> ·
  <strong>简体中文</strong> ·
  <a href="README.ja.md">日本語</a>
</p>

<p>
  <img alt="Go 1.26+" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Runtime dependencies: none" src="https://img.shields.io/badge/runtime%20dependencies-0-brightgreen">
  <img alt="License: MIT OR Apache-2.0" src="https://img.shields.io/badge/license-MIT%20OR%20Apache--2.0-blue">
</p>

</div>

citeproc-go 接收 CSL 样式、本地化文件和 CSL-JSON 文献数据，输出纯文本、HTML 或结构化节点树形式的正文引文和参考文献表。文献管理器、出版流水线和 Go 服务可以直接调用它，不必再启动 Node.js、Pandoc 或原生库子进程。

## 特点

- **对照官方测试套件验证。** 在固定版本的 [CSL 测试套件](https://github.com/citation-style-language/test-suite) 的 845 个用例中，827 个按上游期望原样通过；其余 18 个对照有文档说明、引用规范原文的覆盖用例通过，逐条列在 [docs/conformance.md](docs/conformance.md)。CI 会运行该套件，原样通过数低于 827 即失败。
- **纯 Go 库。** `citeproc`、`citeproc/csl`、`citeproc/locales` 只用标准库，可在 `CGO_ENABLED=0` 下构建。`golang.org/x/text` 只出现在测试和多语言示例里，用于可选的 CLDR 排序。
- **三种输出形式。** `Plain()` 纯文本、经过转义的 `HTML()`，以及供 Markdown、LaTeX 或原生 UI 使用的 `[]Node` 树（`Rendered.Nodes`）。
- **为编辑器设计。** `Cite` 按顺序追加引文，`SetClusters` 同步整篇文档并只返回发生变化的引文，`Session` 支持插入、移动、更新和删除，并通过 `ChangedIDs` 与 `TaintedIDs` 告知影响范围。
- **多语言。** 支持姓名小品词、CJK 姓名顺序、部分 CSL-M `<layout locale="...">`，并可通过 `WithCollator` 接入自定义排序。可选的 `locales` 包把 63 个官方 CSL 1.0.2 本地化文件打包成约 161 KB 的压缩档。
- **防御式解析。** 限制样式嵌套深度，检测宏循环和未定义的宏，限制单条文献的宏求值预算，并对 CSL-JSON、样式与本地化解析、HTML 输出做了模糊测试。

## 快速开始

**1. 安装。** 仓库目前是私有的，需要让 Go 跳过公共代理，并通过 Git 认证：

```sh
export GOPRIVATE=github.com/signalridge/*
go get github.com/signalridge/citeproc-go@latest
```

模块还没有打 tag，所以 `@latest` 解析到 main 分支。需要 Go 1.26 或更新版本。

**2. 生成一条引文和参考文献。** 下面是完整程序。实际使用时，请把内联样式换成 [CSL 样式仓库](https://github.com/citation-style-language/styles) 里的任意 `.csl` 文件；本库不内置样式。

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

输出：

```text
(Knuth, 1984, p. 97)
Knuth, D.E. (1984) Literate programming.
```

更多程序：[`examples/basic`](examples/basic/main.go)（HTML 与节点输出）、[`examples/multilingual`](examples/multilingual/main.go)（CSL-M 布局与 CLDR 排序）。

## 核心概念

- **样式和本地化文件不可变。** 启动时解析一次，即可在多个 goroutine 间共享。`Processor` 或 `Session` 持有文档状态，同一时刻只应由一个 goroutine 使用。
- **Cluster 就是一条引文。** 一个 `Cluster` 是一处正文引文，由一个或多个 `CiteItem` 组成，每个可带定位信息（locator）。
- **Processor 与 Session。** 批量渲染和整篇文档同步（`SetClusters`）用 `Processor`；编辑器每次只改一处引文、并需要知道还有哪些引文受影响时用 `Session`。
- **消歧是回溯式的。** 为同一作者再加入一篇 2024 年的作品，之前的引文可能变成“2024a”；更新结果会准确列出哪些 cluster 变了。
- **本地化通过回退链解析。** 先用样式内联的本地化，再用 `WithLocales` 传入的，最后回退到 `en-US`。

## 与其他方案对比

- **[citeproc-js](https://github.com/Juris-M/citeproc-js)** 是参考实现，也是最完整的一个，包含完整的 CSL-M 与 Jurism 法律扩展，但需要 JavaScript 运行时。citeproc-go 是进程内的 Go 实现，只支持部分 CSL-M 特性。
- **[citeproc-rs](https://github.com/zotero/citeproc-rs)**（Rust）和 Pandoc 的 [citeproc](https://github.com/jgm/citeproc)（Haskell）都是原生处理器。在 Go 之外它们很合适；在 Go 里使用则意味着 FFI 或子进程。
- **[Hayagriva](https://github.com/typst/hayagriva)**（Rust）是 Typst 背后的参考文献引擎，除 CSL 支持外还有自己的文献格式。
- **Go 生态。** 据我们所知，目前没有其他原生 Go 的 CSL 处理器。我们找到的 Go 包要么只解析 CSL 文件而不渲染，要么在内嵌的 JavaScript 解释器里运行 citeproc-js。

## 状态

尚未发布、1.0 之前：没有 git tag，API 仍可能变化，仓库为私有。已知限制：与上游测试套件存在 18 处有文档说明的差异；不含 Jurism 法律管辖区模块；从属样式（dependent style）只暴露父样式链接，不会替你解析。Apple M3 Max 上的基准测试见 [docs/perf.md](docs/perf.md)。在模块公开并打 tag 之前，这里不放发布版本和 pkg.go.dev 徽章。

## 文档

| 主题 | 链接 |
|---|---|
| CSL 覆盖范围、测试套件结果、文档化的差异 | [docs/conformance.md](docs/conformance.md) |
| 基准测试与优化记录 | [docs/perf.md](docs/perf.md) |
| 仓库结构 | [docs/structure.md](docs/structure.md) |
| 贡献与发布流程 | [CONTRIBUTING.md](CONTRIBUTING.md) |
| 第三方许可证 | [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES) |

## 参与贡献

提交信息请使用 [Conventional Commits](https://www.conventionalcommits.org/)。提交前运行 `make check`（格式、本地化档案一致性、vet、测试）；`make lint`、`make test-race` 和 `make test-csl`（固定版本的官方套件）覆盖其余检查。详见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 致谢

本库部分代码源自 `citationberg`、`hayagriva` 和 `citeproc-lua`，并使用了 Citation Style Language 官方数据（本地化文件、样式与规范）；详见 [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES)。

## 许可证

以 [MIT 许可证](LICENSE-MIT) 或 [Apache 许可证 2.0 版](LICENSE-APACHE) 双许可，任选其一。内嵌的本地化文件采用 CC-BY-SA-3.0，见 [locales/LICENSE](locales/LICENSE)。
