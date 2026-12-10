<div align="center">

<h1>citeproc-go</h1>

<p><strong>Go 向けの CSL 1.0.2 引用スタイルプロセッサ。cgo も JavaScript ランタイムも使わず、プロセス内で引用と参考文献を整形します。</strong></p>

<p>
  <a href="#クイックスタート">クイックスタート</a> ·
  <a href="docs/conformance.md">適合性</a> ·
  <a href="docs/perf.md">ベンチマーク</a> ·
  <a href="docs/structure.md">構成</a> ·
  <a href="CHANGELOG.md">変更履歴</a> ·
  <a href="README.md">English</a> ·
  <a href="README.zh.md">简体中文</a> ·
  <strong>日本語</strong>
</p>

<p>
  <img alt="Go 1.26+" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Runtime dependencies: none" src="https://img.shields.io/badge/runtime%20dependencies-0-brightgreen">
  <img alt="License: MIT OR Apache-2.0" src="https://img.shields.io/badge/license-MIT%20OR%20Apache--2.0-blue">
</p>

</div>

citeproc-go は CSL スタイル、ロケール、CSL-JSON の文献データを受け取り、本文中の引用と参考文献リストをプレーンテキスト、HTML、または構造化ノードツリーとして返します。文献管理ツール、出版パイプライン、Go サービスから直接呼び出せるので、Node.js や Pandoc、ネイティブライブラリを別プロセスで起動する必要はありません。

## 特徴

- **公式テストスイートで検証。** 固定バージョンの [CSL テストスイート](https://github.com/citation-style-language/test-suite) 845 件のうち 827 件が、上流の期待値をそのまま使って通ります。残り 18 件は、仕様の原文を引用して文書化したオーバーライドに対して通ります。1 件ずつ [docs/conformance.md](docs/conformance.md) に載せています。CI がスイートを実行し、無修正で通る件数が 827 を下回ると失敗します。
- **純 Go ライブラリ。** `citeproc`、`citeproc/csl`、`citeproc/locales` は標準ライブラリだけを使い、`CGO_ENABLED=0` でビルドできます。`golang.org/x/text` が現れるのはテストと多言語サンプルだけで、任意の CLDR 照合のために使います。
- **3 種類の出力。** `Plain()` のプレーンテキスト、エスケープ済みの `HTML()`、Markdown・LaTeX・ネイティブ UI 向けの `[]Node` ツリー（`Rendered.Nodes`）です。
- **エディター向けの設計。** `Cite` は引用を順に追加し、`SetClusters` は文書全体を同期して変化した引用だけを返し、`Session` は挿入・移動・更新・削除を扱って `ChangedIDs` と `TaintedIDs` で影響範囲を知らせます。
- **多言語対応。** 名前の小辞、CJK の姓名順、一部の CSL-M `<layout locale="...">`、`WithCollator` による照合の差し替えに対応します。任意の `locales` パッケージは、公式の CSL 1.0.2 ロケール 63 個を約 161 KB のアーカイブに収めています。
- **防御的なパース。** スタイルのネスト深さの制限、マクロの循環と未定義マクロの検出、文献 1 件あたりのマクロ評価予算に加え、CSL-JSON、スタイルとロケールのパース、HTML 出力にはファズテストがあります。

## クイックスタート

**1. インストール。** リポジトリは現在非公開なので、公開プロキシを使わず Git で認証するよう Go に伝えます。

```sh
export GOPRIVATE=github.com/signalridge/*
go get github.com/signalridge/citeproc-go@latest
```

モジュールにはまだタグがないため、`@latest` は main ブランチに解決されます。Go 1.26 以降が必要です。

**2. 引用と参考文献を整形する。** 次のプログラムはそのまま動きます。実際には、インラインのスタイルを [CSL スタイルリポジトリ](https://github.com/citation-style-language/styles) の任意の `.csl` ファイルに置き換えてください。このライブラリ自体はスタイルを同梱しません。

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

出力:

```text
(Knuth, 1984, p. 97)
Knuth, D.E. (1984) Literate programming.
```

ほかのプログラム: [`examples/basic`](examples/basic/main.go)（HTML とノード出力）、[`examples/multilingual`](examples/multilingual/main.go)（CSL-M レイアウトと CLDR 照合）。

## コア概念

- **スタイルとロケールは不変。** 起動時に一度パースすれば、goroutine 間で共有できます。`Processor` や `Session` は文書の状態を持つので、同時に使うのは 1 つの goroutine だけにしてください。
- **Cluster は 1 つの引用。** `Cluster` は本文中の引用 1 か所で、1 つ以上の `CiteItem` からなり、それぞれに任意のロケーター（locator）を付けられます。
- **Processor と Session。** 一括レンダリングと文書全体の同期（`SetClusters`）には `Processor` を使います。エディターが引用を 1 つずつ変更し、影響を受けたほかの引用も知りたいときは `Session` を使います。
- **曖昧さ解消はさかのぼって行われる。** 同じ著者の 2024 年の著作をもう 1 つ追加すると、先の引用が「2024a」に変わることがあります。更新結果には、どのクラスターが変わったかが正確に含まれます。
- **ロケールはフォールバックチェーンで解決。** スタイル内のロケール、`WithLocales` で渡したロケールの順に探し、最後は `en-US` です。

## 他の選択肢との比較

- **[citeproc-js](https://github.com/Juris-M/citeproc-js)** はリファレンス実装で最も網羅的です。CSL-M と Jurism の法律向け拡張も完全に扱えますが、JavaScript ランタイムが必要です。citeproc-go はプロセス内で動く Go 実装で、対応する CSL-M 機能は一部です。
- **[citeproc-rs](https://github.com/zotero/citeproc-rs)**（Rust）と Pandoc の [citeproc](https://github.com/jgm/citeproc)（Haskell）はネイティブのプロセッサです。Go 以外では良い選択ですが、Go から使うなら FFI かサブプロセスになります。
- **[Hayagriva](https://github.com/typst/hayagriva)**（Rust）は Typst の参考文献エンジンで、CSL 対応に加えて独自の文献フォーマットを持ちます。
- **Go。** 私たちの知る限り、ほかにネイティブな Go の CSL プロセッサはありません。見つかった Go パッケージは、CSL ファイルをパースするだけで整形はしないか、組み込みの JavaScript インタープリタで citeproc-js を動かすものでした。

## ステータス

未リリースで 1.0 より前です。git タグはなく、API は変わる可能性があり、リポジトリは非公開です。既知の制限: 上流テストスイートとの文書化された差異が 18 件あること、Jurism の法域モジュールがないこと、依存スタイル（dependent style）は親スタイルへのリンクを公開するだけで解決はしないことです。Apple M3 Max でのベンチマークは [docs/perf.md](docs/perf.md) にあります。モジュールが公開されタグが付くまで、リリースや pkg.go.dev のバッジは掲載しません。

## ドキュメント

| トピック | リンク |
|---|---|
| CSL の対応範囲、テストスイートの結果、文書化された差異 | [docs/conformance.md](docs/conformance.md) |
| ベンチマークと最適化の記録 | [docs/perf.md](docs/perf.md) |
| リポジトリ構成 | [docs/structure.md](docs/structure.md) |
| コントリビュートとリリース手順 | [CONTRIBUTING.md](CONTRIBUTING.md) |
| サードパーティライセンス | [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES) |

## コントリビューション

コミットメッセージには [Conventional Commits](https://www.conventionalcommits.org/) を使ってください。変更を送る前に `make check`（書式、ロケールアーカイブの整合性、vet、テスト）を実行します。`make lint`、`make test-race`、`make test-csl`（固定バージョンの公式スイート）がそれ以外を確認します。詳細は [CONTRIBUTING.md](CONTRIBUTING.md) にあります。

## 謝辞

このライブラリの一部は `citationberg`、`hayagriva`、`citeproc-lua` に由来し、Citation Style Language の公式データ（ロケール、スタイル、仕様）を利用しています。詳しくは [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES) を参照してください。

## ライセンス

[MIT ライセンス](LICENSE-MIT) または [Apache License 2.0](LICENSE-APACHE) のデュアルライセンスで、どちらか一方を選べます。同梱のロケールは CC-BY-SA-3.0 です。[locales/LICENSE](locales/LICENSE) を参照してください。
