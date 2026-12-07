<div align="center">

<h1>citeproc-go</h1>

<p><strong>纯 Go 实现、零外部运行时依赖的独立 CSL 1.0.2 引文与参考文献处理引擎</strong></p>

<p>
  <a href="https://github.com/signalridge/citeproc-go/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/signalridge/citeproc-go/ci.yml?branch=main&style=for-the-badge&logo=github&label=CI"></a>&nbsp;
  <a href="https://github.com/signalridge/citeproc-go/releases"><img alt="Release" src="https://img.shields.io/github/v/release/signalridge/citeproc-go?style=for-the-badge&logo=github"></a>&nbsp;
  <a href="https://pkg.go.dev/github.com/signalridge/citeproc-go"><img alt="Go Reference" src="https://img.shields.io/badge/Go-Reference-00ADD8?style=for-the-badge&logo=go&logoColor=white"></a>&nbsp;
  <a href="LICENSE-MIT"><img alt="License" src="https://img.shields.io/badge/License-MIT%20OR%20Apache--2.0-blue?style=for-the-badge"></a>
</p>

[Go API 参考](https://pkg.go.dev/github.com/signalridge/citeproc-go) ·
[快速开始](#快速开始) ·
[性能基准](docs/perf.md) ·
[架构说明](docs/structure.md) ·
[版本记录](CHANGELOG.md)

[English](README.md) · **简体中文** · [日本語](README.ja.md)

</div>

# citeproc-go

`citeproc-go` 是纯 Go（`CGO_ENABLED=0`）实现的独立 **Citation Style Language（CSL）1.0.2** 引文与参考文献格式化引擎，零外部运行时依赖。过去，Go 编写的文献管理工具、学术出版流水线与后端服务往往需要调用外部 JavaScript/Pandoc 子进程或借助 CGO/FFI 才能排版引文；`citeproc-go` 在进程内原生实现完整 CSL 1.0.2 规范——通过官方测试套件 **827 / 845** 项上游原始预期，另含 **18** 项[文档化规范差异](#csl-测试套件合规性与文档化差异)——并在单次求值中同时提供纯文本、防 XSS 的安全 HTML 以及结构化语法树输出。

## 为什么选择 citeproc-go？

- **透明的 CSL 1.0.2 合规性：** 在锁定版本（commit `6eefc5b`）的官方 CSL 处理器测试套件中，**827 / 845** 项直接匹配上游预期，另有 **18** 项记录于 [`testdata/csl-overrides/`](testdata/csl-overrides) 并逐字对照规范校验（CI 通过 `make test-csl` 验证全部 845 项用例），零 panic。
- **纯 Go、零运行时依赖：** `citeproc`、`citeproc/csl` 与 `citeproc/locales` 仅依赖 Go 标准库，支持跨平台 `CGO_ENABLED=0` 静态编译（`golang.org/x/text` 仅用于可选排序测试与 `examples/multilingual`）。
- **三种输出形态：** 单次排版即可获得规范化纯文本（`Plain()`）、安全转义 HTML（`HTML()`）或结构化 `[]Node` 节点树（`Rendered.Nodes`），便于对接 Markdown、LaTeX、PDF 或原生 UI。
- **增量批处理、文档级 Diff 与交互会话：** 支持 `Processor.Cite` 增量追加引用、`SetClusters` 全文档增量对比，以及面向实时编辑器的有状态 `Session`（精确返回 `ChangedIDs` 与 `TaintedIDs`）。
- **可选内嵌 63 套官方 CSL Locale：** `github.com/signalridge/citeproc-go/locales` 将 63 份官方 CSL 1.0.2 Locale（CC-BY-SA-3.0，详见 [`locales/LICENSE`](locales/LICENSE)）封装为 161 KB 确定性 `.tar.gz` 归档，按需解压并缓存；核心包自身不强制绑定内嵌资源。
- **原生多语言与中日韩（CJK）支持：** 完整支持欧洲姓氏虚词（`dropping-particle`、`non-dropping-particle`）、CJK 姓名排序与标点（`form="short"` 默认仅输出姓氏以匹配 `citeproc-js`，可通过 `WithCJKFullShortName` 开启全名短格式）、CSL-M `<layout locale="...">` 按条目语种切换布局，以及通过 `WithCollator` 接入 CLDR 排序规则。
- **面向不可信输入的安全加固：** 内置样式 XML/AST 嵌套深度限制（`ErrMaxDepthExceeded`）、宏循环与未定义宏校验（`ErrMacroCycle`、`ErrUndefinedMacro`）、未知引文条目报错（`ErrUnknownItem`）、单次渲染求值步数预算（`ErrMacroBudgetExceeded`）、严格 HTML 转义与 XML/CSL-JSON 模糊测试。

## 安装

```bash
go get github.com/signalridge/citeproc-go@latest
```

> [!NOTE]
> 在 `github.com/signalridge/citeproc-go` 正式公开前，请配置 `GOPRIVATE` 以跳过公共 Go 模块代理与校验和数据库，并确保本机已配置访问 `github.com/signalridge` 的 Git SSH 或 HTTPS 凭据：
>
> ```bash
> export GOPRIVATE=github.com/signalridge/*
> go get github.com/signalridge/citeproc-go@latest
> ```

## 快速开始

解析任意 CSL 1.0.2 `.csl` 样式文件（例如来自 [`citation-style-language/styles`](https://github.com/citation-style-language/styles)），加载 Locale，注入 CSL-JSON 文献条目并输出正文引文与参考文献表：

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

输出：

```text
(Knuth, 1984, p. 97)
Knuth, D. E. (1984). Literate programming. The Computer Journal, 27(2), 97–111. https://doi.org/10.1093/comjnl/27.2.97
```

更多可直接运行的命令行示例见 [`examples/basic`](examples/basic/main.go) 与 [`examples/multilingual`](examples/multilingual/main.go)。

## 核心概念

### 不可变样式与 Locale vs. 有状态处理器

解析后的 `*citeproc.Style` 与 `*citeproc.Locale`（包含预分析特性标志与词条索引）均为**只读不可变对象**，可在程序启动时解析一次并在多个 goroutine 之间安全共享。每个 `*citeproc.Processor` 或 `*citeproc.Session` 持有单篇文档的可变状态，应在单个 goroutine 内使用。

### 批量格式化、文档级增量 Diff 与编辑器会话

`citeproc-go` 针对不同集成场景提供三层工作流：

- **一次性 / 增量批处理（`Processor.Cite`、`Processor.Citations`、`Processor.Bibliography`）：** 按文档顺序增量追加引文簇并生成最终参考文献表；若未调用 `Cite` 直接调用 `Bibliography()`，则格式化已添加的全部条目。
- **全文档同步与增量更新（`Processor.SetClusters`、`Processor.PreviewCluster`）：** 传入完整引文簇列表并返回 `DocumentUpdate`，仅列出文本或内部消歧状态发生变化的引文簇，适合无状态 RPC 服务或响应式文档管线：

```go
upd1, _ := proc.SetClusters([]citeproc.Cluster{
	{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
})
fmt.Println("step 1:", upd1.ChangedClusters[0].Rendered.Plain()) // (Doe, 2024)

// 新增同一作者同年第二篇文献后，自动回溯更新 c1 -> (Doe, 2024a)。
upd2, _ := proc.SetClusters([]citeproc.Cluster{
	{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
	{ID: "c2", Items: []citeproc.CiteItem{{ID: "doe2024b"}}},
})
for _, d := range upd2.ChangedClusters {
	fmt.Printf("step 2 %s: %s\n", d.ID, d.Rendered.Plain())
}
```

- **交互式编辑会话（`Session`）：** `NewSession` 提供 `InsertCluster`、`AppendCluster`、`UpdateCluster`、`MoveCluster`、`RemoveCluster` 与 `ApplyCitationsStep`，同时报告 `ChangedIDs`（可见渲染结果变化）与 `TaintedIDs`（引用编号、年份后缀或脚注状态变化）。

### 输出表示

每个格式化结果（`Rendered` 与 `Bibliography`）均支持三种消费方式：

- `Plain()` —— 完成 `punctuation-in-quote` 引号内外标点移位与重复标点消解后的纯文本。
- `HTML()` —— 防 XSS 的安全 HTML（`<i>`、`<b>`、`<sup>`、`<sub>`、`<span style="font-variant:small-caps">`、`<span class="nocase">` 以及 `<div class="csl-bib-body">` / `csl-left-margin` / `csl-right-inline` 布局容器）。
- `Rendered.Nodes` —— 携带 `csl.Formatting`、`csl.Display`、引号层级与语义标注 `ElemMeta` 的 `NodeText` / `NodeGroup` 语法树，便于自定义渲染器精确输出。

### 可插拔 CLDR 本地化排序（`WithCollator`）

默认情况下，`citeproc-go` 使用零依赖的 CSL 1.0.2 Unicode 变音折叠规则排序。当需要完整 CLDR 语言排序（如中文拼音/笔画序，或瑞典语与德语不同的变音字母顺序）时，可通过 `WithCollator` 注入 `StringCollator`（例如 `golang.org/x/text/collate`）：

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

## 支持特性矩阵

### CSL 1.0.2 规范覆盖

| 领域 | 状态 | 详细说明 |
| --- | --- | --- |
| 官方 CSL 测试套件 | **827 / 845 上游预期 + 18 项文档化覆写** | 锁定官方测试套件 commit `6eefc5b`（`make test-csl`）：`827` 项直接通过上游预期，另有 `18` 项记录于 [`testdata/csl-overrides/`](testdata/csl-overrides)（详见下表）。未克隆 `.cache/test-suite` 时，普通 `go test ./...` / `make check` 会跳过外部套件。 |
| 消歧（Disambiguation） | 完整支持 | `disambiguate-add-names`（含增量回退）、全部 5 种 `disambiguate-add-givenname` 规则（`all-names`、`all-names-with-initials`、`primary-name`、`primary-name-with-initials`、`by-cite`）、`disambiguate-add-year-suffix`、渐进式 `<if disambiguate="true">`。 |
| 折叠（Collapsing） | 完整支持 | `citation-number`、`year`、`year-suffix`、`year-suffix-ranged`、`cite-group-delimiter`、`after-collapse-delimiter`。 |
| 排序（Sorting） | 完整支持 | 多键变量与宏排序、`names-min` / `names-use-first` / `names-use-last` 覆盖、日期区间、负年份/公元前、Unicode 变音折叠与可插拔 `WithCollator`。 |
| 位置追踪（Position） | 完整支持 | `first`、`subsequent`、`ibid`、`ibid-with-locator`、`near-note`、`first-reference-note-number`。 |
| 人名与虚词 | 完整支持 | `dropping-particle`、`non-dropping-particle`、`demote-non-dropping-particle`、`et-al` / `et-al-subsequent`、`subsequent-author-substitute`（全部 4 种规则）、机构作者与 CJK 姓名排版（`form="short"` 默认仅姓氏，可用 `WithCJKFullShortName` 切换全名）。 |
| 日期与数值页码 | 完整支持 | `date-parts`、字符串与 `raw` 形式的 ISO/EDTF 日期、`literal` 日期、季节、`circa`、开放区间、`page-range-format`（`expanded`、`minimal`、`minimal-two`、`chicago`、`chicago-15`、`chicago-16`）、词性匹配序数词与罗马数字。 |
| 排版与大小写转换 | 完整支持 | `punctuation-in-quote`、引号/斜体/粗体/小型大写字母 flip-flop 嵌套、`title` / `sentence` / 土耳其语大小写规则、`<span class="nocase">`、`display` 块布局与 `second-field-align`（含单条 `BibliographyEntry.Rendered`）。 |

### CSL 测试套件合规性与文档化差异

`make test-csl` 会拉取锁定提交 `6eefc5b` 的 `citation-style-language/test-suite`（覆盖全部 37 个分类、共 `845` 项用例）。其中 `827` 项直接通过上游原始预期，其余 `18` 项记录于 [`testdata/csl-overrides/`](testdata/csl-overrides) 并由 `TestCSLOverridesSpecQuotesVerbatim` 逐字核验规范原文（[`testdata/spec/specification.rst`](testdata/spec/specification.rst)）：

| 测试用例 | 类别 | 差异原因 |
| --- | --- | --- |
| [`bugreports_DemoPageFullCiteCruftOnSubsequent`](testdata/csl-overrides/bugreports_DemoPageFullCiteCruftOnSubsequent.txt) | 用例输入 | 输入对唯一条目硬编码非标准 `"position": 1`；CSL 1.0.2 规定首次引用应为 `position="first"`。 |
| [`bugreports_EnvAndUrb`](testdata/csl-overrides/bugreports_EnvAndUrb.txt) | 规范（Discourse #1801） | `<if disambiguate="true">` 区分相同后续引文；未变化的 cluster 0 输出 `..[0]`。 |
| [`bugreports_NoCaseEscape`](testdata/csl-overrides/bugreports_NoCaseEscape.txt) | HTML 序列化 | 不复刻旧版 `citeproc-js` 在 `csl-block` 周围插入空行及空格移出 `csl-left-margin` 的怪癖。 |
| [`bugreports_OldMhraDisambiguationFailure`](testdata/csl-overrides/bugreports_OldMhraDisambiguationFailure.txt) | 协议标记 | 渲染文本逐字节一致；未变化的 cluster 0 输出 `..[0]` 而非 `>>[0]`。 |
| [`bugreports_SmallCapsEscape`](testdata/csl-overrides/bugreports_SmallCapsEscape.txt) | HTML 序列化 | 不复刻旧版 `citeproc-js` 在 `csl-block` 周围的空行。 |
| [`collapse_ChicagoAfterCollapse`](testdata/csl-overrides/collapse_ChicagoAfterCollapse.txt) | 规范（issue #36） | CSL 1.0.2 规范示例在未折叠单引文后使用 `", "` 而非 `after-collapse-delimiter`。 |
| [`date_DateNoDateNoTest`](testdata/csl-overrides/date_DateNoDateNoTest.txt) | 空输出语义 | 空引文返回 `""`，不输出旧版 `"[CSL STYLE ERROR: reference with no printed form.]"`。 |
| [`date_VariousInvalidDates`](testdata/csl-overrides/date_VariousInvalidDates.txt) | 规范（Discourse #1663） | 拒绝非标准月份 13–18，支持标准 EDTF 季节码 21–24。 |
| [`disambiguate_DisambiguationHang`](testdata/csl-overrides/disambiguate_DisambiguationHang.txt) | 协议标记 | 渲染文本逐字节一致；未变化的 cluster 0–1 输出 `..[0]` / `..[1]`。 |
| [`display_AuthorAsHeading`](testdata/csl-overrides/display_AuthorAsHeading.txt) | HTML 序列化 | 不复刻旧版 `citeproc-js` 在 `csl-block` 周围的空行。 |
| [`name_CiteGroupDelimiterWithYearSuffixCollapse2`](testdata/csl-overrides/name_CiteGroupDelimiterWithYearSuffixCollapse2.txt) | 规范（issue #39） | 即使没有 `<citation><sort>`，只要设置了 `collapse` 或 `cite-group-delimiter`，CSL 1.0.2 即启用引文分组。 |
| [`number_OrdinalSpacing`](testdata/csl-overrides/number_OrdinalSpacing.txt) | CSL 1.0.2 规范 | 非数值 `<number>`（`"7, p. 3-8"`）按规范原样输出，不执行子定位符解析。 |
| [`punctuation_FrenchOrthography`](testdata/csl-overrides/punctuation_FrenchOrthography.txt) | 语种边界 | 在 `en-US` Locale 下不自动改写法语书名号窄空格。 |
| [`punctuation_FullMontyQuotesIn`](testdata/csl-overrides/punctuation_FullMontyQuotesIn.txt) | CSL 1.0.2 规范 | `punctuation-in-quote` 仅将 `.` 与 `,` 移入引号内，保留 `!` 与 `?` 在引号外。 |
| [`sort_OmittedBibRefMixedNumericStyle`](testdata/csl-overrides/sort_OmittedBibRefMixedNumericStyle.txt) | 空输出语义 | 省略空参考文献条目，不输出旧版 `"[CSL STYLE ERROR: ...]"`。 |
| [`textcase_SkipNameParticlesInTitleCase`](testdata/csl-overrides/textcase_SkipNameParticlesInTitleCase.txt) | CSL 1.0.2 规范 | 官方 CSL `stop-words.json` 不含 `"about"`，因此在标题大小写中将 `"About"` 首字母大写。 |
| [`variables_ContainerTitleShort`](testdata/csl-overrides/variables_ContainerTitleShort.txt) | HTML 序列化 | 在 `csl-right-inline` 内保留布局 `suffix=". "`，不复刻旧版尾随空格裁切怪癖。 |
| [`variables_ContainerTitleShort2`](testdata/csl-overrides/variables_ContainerTitleShort2.txt) | HTML 序列化 | 同上：`csl-right-inline` 序列化行为一致。 |

### 样式、Locale、输出格式与 CSL-M 扩展

| 维度 | 支持范围 | 说明 |
| --- | --- | --- |
| 独立 CSL 1.0.2 样式 | 完整支持（`in-text` 与 `note`） | `ParseStyle`、`ParseStyleStrict`、`LoadStyle`（支持任意 `io/fs.FS`）。 |
| 依赖样式（Dependent style） | 解析元数据 | 暴露 `Style.DependentParent` 父样式链接，由调用方按需加载独立父样式 XML。 |
| CSL 1.0.2 Locale | 6 级回退链 | 样式内联 `<locale>` + 外部 Locale（最终回退 `en-US`）；可通过可选 `citeproc-go/locales` 包按需加载 63 套官方 Locale（`Load`、`List`、`All`、`FS`）。 |
| CSL-JSON 输入 | 数组或单对象 | 支持标准 CSL-JSON、Crossref `application/vnd.citationstyles.csl+json` 单对象及类型别名，以及 `note` 扩展字段语法（`{:original-date: 1999}`）。 |
| 输出格式 | 纯文本、HTML、Nodes AST | `Rendered.Plain()`、安全转义 `Rendered.HTML()` / `Bibliography.HTML()` 与 `Rendered.Nodes`。 |
| CSL-M 多语种扩展 | 精选支持（`<layout locale="...">`） | 支持 `<citation>` 与 `<bibliography>` 中基于条目 `language` 的 `<layout locale="...">` 布局匹配（含多语种混排引文簇中的逐条目引号/前后缀/分隔符切换）；不包含 Jurism 法律管辖区模块（`cs:institution`、缩写表）。 |

## 同类方案对比与定位

| 方案形态 | 运行时与打包方式 | 定位与权衡 |
| --- | --- | --- |
| **`citeproc-go`** | 纯 Go（`CGO_ENABLED=0`），零运行时依赖 | 进程内 Go 库，官方 CSL 套件 827/845 上游通过 + 18 项文档化覆写，提供增量 `Cite` + Diff + Session API 及精选 CSL-M `<layout locale>`；不内置 `.csl` 样式库与 Jurism 法律模块。 |
| **外部 JS / Pandoc 子进程** | 独立 Node.js 或外部可执行文件 | 需要维护子进程生命周期、跨进程序列化以及额外运行时或二进制文件分发。 |
| **CGO / FFI 原生绑定** | 原生 C/C++/Rust 动态/静态库 | 吞吐量高，但会破坏 `CGO_ENABLED=0` 纯静态编译并增加交叉编译与部署复杂度。 |

## 性能与基准测试

在 Apple M3 Max（`darwin/arm64`，Go `1.27.4`）上基于官方 `.csl` 样式、Locale XML 与确定性 CSL-JSON 数据集测得（完整方法论与优化明细见 [`docs/perf.md`](docs/perf.md)）：

| 基准场景 | `citeproc-go` 延迟 | `citeproc-go` 内存 | `citeproc-go` 分配次数 |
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

可通过 `make bench` 在本地复现。

## 文档索引

- [Go 包参考文档（`pkg.go.dev`）](https://pkg.go.dev/github.com/signalridge/citeproc-go)
- [仓库目录结构与架构审计](docs/structure.md)
- [性能基准与优化报告](docs/perf.md)
- [基础命令行示例](examples/basic/main.go) · [多语种 CSL-M 与 CLDR 排序示例](examples/multilingual/main.go)
- [贡献指南](CONTRIBUTING.md) · [变更日志](CHANGELOG.md) · [第三方许可声明](THIRD_PARTY_LICENSES)

## 版本策略与稳定性

`citeproc-go` 遵循[语义化版本（SemVer）](https://semver.org/lang/zh-CN/)与 Go 模块兼容性规范：

- **1.0 前阶段（`v0.x`）：** 当前处于 `v0.x` 演进阶段。Pull Request CI 会针对最新发布的 tag 运行 [`gorelease`](https://pkg.go.dev/golang.org/x/exp/cmd/gorelease) 进行 API 兼容性检查（`v0.x` 期间以告警提示，`v1.0.0` 起作为强制门禁）。
- **主版本升级（`v2+`）：** `v1.0.0` 之后的任何破坏性公共 API 变更均会按 Go 模块规范递增模块路径后缀（`github.com/signalridge/citeproc-go/v2`）。
- **不可变 Tag 与 `retract` 撤回策略：** 已发布的 `v*` 标签绝不删除或移动。若某一已发布版本存在严重缺陷，将通过后续补丁版本在 [`go.mod`](go.mod) 中添加 `retract` 指令予以撤回。

## 参与贡献

欢迎提交 Issue 与 Pull Request。提交信息与 PR 标题请遵循 [Conventional Commits](https://www.conventionalcommits.org/)（`feat:`、`fix:`、`perf:`、`refactor:`、`docs:`、`test:` 等），并在提交前运行检查套件：

```bash
make check       # gofmt、locales-check、CGO_ENABLED=0 go vet、CGO_ENABLED=0 go test
make lint        # fmt-check、locales-check、vet、staticcheck
make test-race   # go test -race ./...
make test-csl    # 锁定版本的官方 845 项 CSL 1.0.2 测试套件（827 上游 + 18 覆写）
```

完整开发与发布流程说明见 [`CONTRIBUTING.md`](CONTRIBUTING.md)。

## 许可证

`citeproc-go` 采用 [MIT License](LICENSE-MIT) 与 [Apache License, Version 2.0](LICENSE-APACHE) 双许可证发布（`MIT OR Apache-2.0`），使用者可任选其一。

## 致谢

本库的部分实现与数据源自 `citationberg`、`hayagriva`、`citeproc-lua` 以及官方 Citation Style Language 数据（Locale、样式与规范），详见 [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES)。

## 仓库状态

当前处于活跃的 `v0.x` 开发阶段（`go 1.26.0`，`CGO_ENABLED=0`；CI 矩阵覆盖 Go `1.26.x`、`1.27.x` 与 `stable`）。每次提交均由 CI 自动验证代码格式、内嵌 Locale 归档一致性、`go vet`、`staticcheck`、`-race` 竞态测试、锁定版本的官方 845 项 CSL 1.0.2 测试用例（`827` 项上游预期 + `18` 项文档化覆写）以及 `gorelease` API 兼容性。
