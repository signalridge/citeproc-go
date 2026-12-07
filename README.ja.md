<div align="center">

<h1>citeproc-go</h1>

<p><strong>純 Go 実装・外部ランタイム依存ゼロのスタンドアロン CSL 1.0.2 引用・参考文献プロセッサ</strong></p>

<p>
  <a href="https://github.com/signalridge/citeproc-go/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/signalridge/citeproc-go/ci.yml?branch=main&style=for-the-badge&logo=github&label=CI"></a>&nbsp;
  <a href="https://github.com/signalridge/citeproc-go/releases"><img alt="Release" src="https://img.shields.io/github/v/release/signalridge/citeproc-go?style=for-the-badge&logo=github"></a>&nbsp;
  <a href="https://pkg.go.dev/github.com/signalridge/citeproc-go"><img alt="Go Reference" src="https://img.shields.io/badge/Go-Reference-00ADD8?style=for-the-badge&logo=go&logoColor=white"></a>&nbsp;
  <a href="LICENSE-MIT"><img alt="License" src="https://img.shields.io/badge/License-MIT%20OR%20Apache--2.0-blue?style=for-the-badge"></a>
</p>

[Go リファレンス](https://pkg.go.dev/github.com/signalridge/citeproc-go) ·
[クイックスタート](#クイックスタート) ·
[ベンチマーク](docs/perf.md) ·
[アーキテクチャ](docs/structure.md) ·
[リリースノート](CHANGELOG.md)

[English](README.md) · [简体中文](README.zh.md) · **日本語**

</div>

# citeproc-go

`citeproc-go` は、外部ランタイム依存ゼロ・純 Go（`CGO_ENABLED=0`）で実装されたスタンドアロンの **Citation Style Language（CSL）1.0.2** 引用・参考文献プロセッサです。これまで Go 製の文献管理ツール、学術出版パイプライン、バックエンドサービスで引用を組版するには、外部の JavaScript/Pandoc プロセス呼び出しや CGO/FFI バインディングに頼る必要がありました。`citeproc-go` は CSL 1.0.2 仕様をプロセス内でネイティブに実行し、公式 CSL プロセッサテストスイートの **827 / 845 件**の上流期待値に未変更のまま合格（残り **18 件**は[文書化された仕様差異](#csl-テストスイート準拠状況と文書化された差異)）するとともに、1 回の評価パスからプレーンテキスト、XSS 安全な HTML、構造化 AST を出力します。

## citeproc-go を使う理由

- **透明な CSL 1.0.2 準拠:** コミット `6eefc5b` に固定した公式 CSL プロセッサテストスイートで **827 / 845 件**の上流期待値にそのまま合格し、残り **18 件**は仕様と照合して [`testdata/csl-overrides/`](testdata/csl-overrides) に明示（CI の `make test-csl` で全 845 件を検証）、パニックゼロ。
- **純 Go・外部ランタイム依存ゼロ:** `citeproc`、`citeproc/csl`、`citeproc/locales` は Go 標準ライブラリのみを使用し、`CGO_ENABLED=0` でクロスプラットフォームにビルド可能（`golang.org/x/text` は任意の照合テストと `examples/multilingual` でのみ使用）。
- **3 つの出力表現:** 正規化済みプレーンテキスト（`Plain()`）、XSS エスケープ済み HTML（`HTML()`）、および Markdown・LaTeX・PDF・ネイティブ UI へ変換しやすい構造化 `[]Node` ツリー（`Rendered.Nodes`）を提供。
- **インクリメンタル追加・文書差分・対話型セッションに対応:** `Processor.Cite` によるインクリメンタル追加、`SetClusters` による文書全体の最小差分計算、ライブエディタ向けのステートフルな `Session`（`ChangedIDs` と `TaintedIDs`）をサポート。
- **任意の 63 公式 CSL ロケール内蔵パッケージ:** `github.com/signalridge/citeproc-go/locales` は 63 個の公式 CSL 1.0.2 ロケール（CC-BY-SA-3.0、[`locales/LICENSE`](locales/LICENSE) 参照）を 161 KB の決定論的 `.tar.gz` アーカイブとして埋め込み、ロケール単位で遅延展開・キャッシュします（コアエンジン自体は埋め込みデータから独立）。
- **多言語・CJK（日中韓）対応:** 欧文姓接辞（`dropping-particle`、`non-dropping-particle`）、CJK 氏名の語順・句読点（`form="short"` は `citeproc-js` に合わせて既定で姓のみ、フルネーム短形式は `WithCJKFullShortName` で明示有効化）、CSL-M `<layout locale="...">` による項目別レイアウト選択、および `WithCollator` による CLDR 照合順序の注入に対応。
- **信頼できない入力に対する堅牢性:** スタイル XML/AST ネスト深さ上限（`ErrMaxDepthExceeded`）、マクロ循環・未定義マクロの検出（`ErrMacroCycle`、`ErrUndefinedMacro`）、未登録引用項目 ID のエラー化（`ErrUnknownItem`）、1 項目あたりの評価ステップ上限（`ErrMacroBudgetExceeded`）、厳格な HTML エスケープ、ファジング検証済みの XML/CSL-JSON パーサを搭載。

## インストール

```bash
go get github.com/signalridge/citeproc-go@latest
```

> [!NOTE]
> `github.com/signalridge/citeproc-go` がパブリックリポジトリとして公開されるまでは、パブリックな Go モジュールプロキシとチェックサム DB をバイパスするため `GOPRIVATE` を設定し、`github.com/signalridge` への Git SSH または HTTPS 認証を構成してください。
>
> ```bash
> export GOPRIVATE=github.com/signalridge/*
> go get github.com/signalridge/citeproc-go@latest
> ```

## クイックスタート

任意の CSL 1.0.2 `.csl` スタイル（例: [`citation-style-language/styles`](https://github.com/citation-style-language/styles)）を解析し、ロケールと CSL-JSON 書誌項目を読み込んで引用と参考文献リストを生成します。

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

出力:

```text
(Knuth, 1984, p. 97)
Knuth, D. E. (1984). Literate programming. The Computer Journal, 27(2), 97–111. https://doi.org/10.1093/comjnl/27.2.97
```

そのまま実行できる CLI サンプルは [`examples/basic`](examples/basic/main.go) および [`examples/multilingual`](examples/multilingual/main.go) に用意されています。

## コア概念

### イミュータブルな Style / Locale とステートフルな Processor

解析済みの `*citeproc.Style` と `*citeproc.Locale`（事前解析された機能フラグや用語インデックスを含む）は**不変（immutable）**です。起動時に一度だけパースし、複数の goroutine やリクエスト間で安全に共有できます。一方、`*citeproc.Processor` と `*citeproc.Session` は文書単位の可変状態を保持するため、1 つの goroutine から操作してください。

### バッチ組版・文書全体の差分同期・エディタセッション

用途に応じて 3 つの API レイヤを使い分けられます。

- **バッチ／インクリメンタル組版（`Processor.Cite`、`Processor.Citations`、`Processor.Bibliography`）:** 文書順に引用クラスタをインクリメンタルに追加し、引用文字列と参考文献リストを取得します。`Cite` を呼ばずに `Bibliography()` を呼ぶと、`AddItems` で登録した全項目を組版します。
- **文書全体の差分同期（`Processor.SetClusters`、`Processor.PreviewCluster`）:** 文書内の全クラスタを順序付きスライスで渡すと、前回スナップショットから表示テキストまたは曖昧さ回避状態が変化したクラスタだけを含む `DocumentUpdate` を返します。

```go
upd1, _ := proc.SetClusters([]citeproc.Cluster{
	{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
})
fmt.Println("step 1:", upd1.ChangedClusters[0].Rendered.Plain()) // (Doe, 2024)

// 同一著者・同一年の 2 件目を引用すると、c1 も遡及的に (Doe, 2024a) へ更新されます。
upd2, _ := proc.SetClusters([]citeproc.Cluster{
	{ID: "c1", Items: []citeproc.CiteItem{{ID: "doe2024a"}}},
	{ID: "c2", Items: []citeproc.CiteItem{{ID: "doe2024b"}}},
})
for _, d := range upd2.ChangedClusters {
	fmt.Printf("step 2 %s: %s\n", d.ID, d.Rendered.Plain())
}
```

- **対話型エディタセッション（`Session`）:** `NewSession` は `InsertCluster`、`AppendCluster`、`UpdateCluster`、`MoveCluster`、`RemoveCluster`、`ApplyCitationsStep` を備え、表示が変化した `ChangedIDs` と内部状態（引用番号・年サフィックス・脚注番号）が変化した `TaintedIDs` の双方を返します。

### 出力表現

すべての組版結果（`Rendered` と `Bibliography`）は次の 3 形式で取得できます。

- `Plain()` — CSL の `punctuation-in-quote` 処理および重複句読点の正規化を適用したプレーンテキスト。
- `HTML()` — XSS エスケープ済みの HTML（`<i>`、`<b>`、`<sup>`、`<sub>`、`<span style="font-variant:small-caps">`、`<span class="nocase">`、`<div class="csl-bib-body">` / `csl-left-margin` / `csl-right-inline`）。
- `Rendered.Nodes` — `csl.Formatting`、`csl.Display`、引用符状態、意味メタデータ `ElemMeta` を保持する `NodeText` / `NodeGroup` の木構造。

### プラガブルな CLDR 照合順序（`WithCollator`）

既定では外部依存ゼロの CSL 1.0.2 Unicode ダイアクリティカルマーク折り畳みでソートします。中国語ピンイン／画数順やスウェーデン語・ドイツ語の音標文字順序など完全な CLDR 照合が必要な場合は、`WithCollator` で任意の `StringCollator`（例: `golang.org/x/text/collate`）を注入できます。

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

## 対応機能マトリクス

### CSL 1.0.2 カバレッジ

| 領域 | 状態 | 詳細 |
| --- | --- | --- |
| 公式 CSL テストスイート | **827 / 845 上流合格 + 18 オーバーライド** | コミット `6eefc5b` に固定（`make test-csl`）。上流期待値 `827` 件に未変更で合格し、残り `18` 件は [`testdata/csl-overrides/`](testdata/csl-overrides) に明示（下記一覧）。`.cache/test-suite` 未取得時、通常の `go test ./...` / `make check` では外部スイートはスキップされます。 |
| 曖昧さ回避（Disambiguation） | 対応 | `disambiguate-add-names`（ロールバック対応）、全 5 種の `disambiguate-add-givenname` ルール（`all-names`、`all-names-with-initials`、`primary-name`、`primary-name-with-initials`、`by-cite`）、`disambiguate-add-year-suffix`、段階的 `<if disambiguate="true">`。 |
| 折りたたみ（Collapsing） | 対応 | `citation-number`、`year`、`year-suffix`、`year-suffix-ranged`、`cite-group-delimiter`、`after-collapse-delimiter`。 |
| ソート（Sorting） | 対応 | 複数キーの変数・マクロソート、`names-min` / `names-use-first` / `names-use-last` 上書き、日付範囲、負の年（紀元前）、Unicode 折り畳み、`WithCollator`。 |
| 位置追跡（Position） | 対応 | `first`、`subsequent`、`ibid`、`ibid-with-locator`、`near-note`、`first-reference-note-number`。 |
| 氏名・接辞 | 対応 | `dropping-particle`、`non-dropping-particle`、`demote-non-dropping-particle`、`et-al` / `et-al-subsequent`、`subsequent-author-substitute`（全 4 ルール）、機関著者、CJK 氏名組版（`form="short"` は既定で姓のみ、`WithCJKFullShortName` でフルネーム指定可）。 |
| 日付・数値・ページ範囲 | 対応 | `date-parts`、文字列・`raw` 形式の ISO/EDTF 日付、`literal` 日付、季節、`circa`、開放範囲、`page-range-format`（`expanded`、`minimal`、`minimal-two`、`chicago`、`chicago-15`、`chicago-16`）、文法性付き序数詞、ローマ数字。 |
| 書式・大文字小文字変換 | 対応 | `punctuation-in-quote`、引用符／斜体／太字／スモールキャップの入れ子反転（flip-flop）、`title` / `sentence` / トルコ語ケース変換、`<span class="nocase">`、`display` ブロック、`second-field-align`（項目別の `BibliographyEntry.Rendered` を含む）。 |

### CSL テストスイート準拠状況と文書化された差異

`make test-csl` はコミット `6eefc5b` に固定した `citation-style-language/test-suite`（全 37 カテゴリ・`845` 件）を実行します。`827` 件は上流の期待値そのままに合格し、残り `18` 件は [`testdata/csl-overrides/`](testdata/csl-overrides) に仕様引用付きオーバーライドを保持し、`TestCSLOverridesSpecQuotesVerbatim` が [`testdata/spec/specification.rst`](testdata/spec/specification.rst) との逐語一致を検証します。

| フィクスチャ | 分類 | 理由 |
| --- | --- | --- |
| [`bugreports_DemoPageFullCiteCruftOnSubsequent`](testdata/csl-overrides/bugreports_DemoPageFullCiteCruftOnSubsequent.txt) | 入力データ | 単独項目の入力に非標準の `"position": 1` が混入。CSL 1.0.2 では初回引用を `position="first"` として扱います。 |
| [`bugreports_EnvAndUrb`](testdata/csl-overrides/bugreports_EnvAndUrb.txt) | 仕様（Discourse #1801） | `<if disambiguate="true">` により同一の後続引用を区別。未変更の cluster 0 は `..[0]` を出力します。 |
| [`bugreports_NoCaseEscape`](testdata/csl-overrides/bugreports_NoCaseEscape.txt) | HTML シリアライズ | 旧 `citeproc-js` の `csl-block` 前後の空行や `csl-left-margin` 外への空白移動を再現しません。 |
| [`bugreports_OldMhraDisambiguationFailure`](testdata/csl-overrides/bugreports_OldMhraDisambiguationFailure.txt) | プロトコル表記 | 描画文字列は完全一致。未変更の cluster 0 は `>>[0]` ではなく `..[0]` を出力します。 |
| [`bugreports_SmallCapsEscape`](testdata/csl-overrides/bugreports_SmallCapsEscape.txt) | HTML シリアライズ | 旧 `citeproc-js` の `csl-block` 前後の空行を再現しません。 |
| [`collapse_ChicagoAfterCollapse`](testdata/csl-overrides/collapse_ChicagoAfterCollapse.txt) | 仕様（issue #36） | CSL 1.0.2 規範例では未折りたたみの単独引用後に `after-collapse-delimiter` ではなく `", "` を用います。 |
| [`date_DateNoDateNoTest`](testdata/csl-overrides/date_DateNoDateNoTest.txt) | 空出力の扱い | 空の引用は旧来の `"[CSL STYLE ERROR: reference with no printed form.]"` ではなく `""` を返します。 |
| [`date_VariousInvalidDates`](testdata/csl-overrides/date_VariousInvalidDates.txt) | 仕様（Discourse #1663） | 非標準の月番号 13–18 を拒否し、標準 EDTF 季節コード 21–24 をサポートします。 |
| [`disambiguate_DisambiguationHang`](testdata/csl-overrides/disambiguate_DisambiguationHang.txt) | プロトコル表記 | 描画文字列は完全一致。未変更の cluster 0–1 は `..[0]` / `..[1]` を出力します。 |
| [`display_AuthorAsHeading`](testdata/csl-overrides/display_AuthorAsHeading.txt) | HTML シリアライズ | 旧 `citeproc-js` の `csl-block` 前後の空行を再現しません。 |
| [`name_CiteGroupDelimiterWithYearSuffixCollapse2`](testdata/csl-overrides/name_CiteGroupDelimiterWithYearSuffixCollapse2.txt) | 仕様（issue #39） | `<citation><sort>` がなくても `collapse` または `cite-group-delimiter` 指定時にグルーピングを有効化します。 |
| [`number_OrdinalSpacing`](testdata/csl-overrides/number_OrdinalSpacing.txt) | CSL 1.0.2 仕様 | 非数値の `<number>`（`"7, p. 3-8"`）をサブロケータ解析せずそのまま出力します。 |
| [`punctuation_FrenchOrthography`](testdata/csl-overrides/punctuation_FrenchOrthography.txt) | ロケール境界 | `en-US` ロケール下でフランス語ギユメの自動細スペース変換を行いません。 |
| [`punctuation_FullMontyQuotesIn`](testdata/csl-overrides/punctuation_FullMontyQuotesIn.txt) | CSL 1.0.2 仕様 | `punctuation-in-quote` は `.` と `,` のみを引用符内に移動し、`!` と `?` は外側に残します。 |
| [`sort_OmittedBibRefMixedNumericStyle`](testdata/csl-overrides/sort_OmittedBibRefMixedNumericStyle.txt) | 空出力の扱い | 空の参考文献項目は旧来の `"[CSL STYLE ERROR: ...]"` ではなく省略します。 |
| [`textcase_SkipNameParticlesInTitleCase`](testdata/csl-overrides/textcase_SkipNameParticlesInTitleCase.txt) | CSL 1.0.2 仕様 | 公式 `stop-words.json` に `"about"` は含まれないため、タイトルケースで `"About"` を大文字化します。 |
| [`variables_ContainerTitleShort`](testdata/csl-overrides/variables_ContainerTitleShort.txt) | HTML シリアライズ | `csl-right-inline` 内のレイアウト `suffix=". "` を保持し、旧来の末尾空白除去の癖を再現しません。 |
| [`variables_ContainerTitleShort2`](testdata/csl-overrides/variables_ContainerTitleShort2.txt) | HTML シリアライズ | 上記と同じ `csl-right-inline` シリアライズ動作です。 |

### スタイル・ロケール・出力形式・CSL-M

| 項目 | サポート範囲 | 備考 |
| --- | --- | --- |
| 独立 CSL 1.0.2 スタイル | 完全対応（`in-text` / `note`） | `ParseStyle`、`ParseStyleStrict`、任意の `io/fs.FS` からの `LoadStyle`。 |
| 従属スタイル（Dependent style） | メタデータ解析 | `Style.DependentParent` リンクを公開し、呼び出し側で親スタイル XML を解決可能。 |
| CSL 1.0.2 ロケール | 6 段階フォールバック | `<style>` 内蔵ロケール + 外部ロケール（最終フォールバック `en-US`）。任意の `citeproc-go/locales` で公式 63 ロケールを提供（`Load`、`List`、`All`、`FS`）。 |
| CSL-JSON 入力 | 配列または単一オブジェクト | 標準 CSL-JSON、Crossref `application/vnd.citationstyles.csl+json` 単一オブジェクト／種別エイリアス、`note` チーター構文（`{:original-date: 1999}`）に対応。 |
| 出力形式 | Plain / HTML / Nodes AST | `Rendered.Plain()`、XSS 安全な `Rendered.HTML()` / `Bibliography.HTML()`、`Rendered.Nodes`。 |
| CSL-M 拡張 | 一部対応（`<layout locale="...">`） | `<citation>` と `<bibliography>` における言語別 `<layout locale="...">` 選択（多言語混在クラスタでの項目別引用符・接辞・区切り文字切り替えを含む）に対応。Jurism の法域モジュール（`cs:institution`、略語テーブル）は対象外。 |

## 他アプローチとの比較と位置づけ

| アプローチ | ランタイム / パッケージ構成 | 特徴とトレードオフ |
| --- | --- | --- |
| **`citeproc-go`** | 純 Go（`CGO_ENABLED=0`）、外部ランタイム依存ゼロ | インプロセス Go ライブラリ。公式 CSL テスト 827/845 上流合格 + 18 オーバーライド、インクリメンタル `Cite`・差分・Session API と CSL-M `<layout locale>` を提供。`.csl` スタイル集や Jurism 法域モジュールは同梱しない。 |
| **外部 JS / Pandoc サブプロセス** | 別個の Node.js またはバイナリプロセス | サブプロセスのライフサイクル管理、IPC シリアライズ、外部ランタイムやバイナリの配布が必要となる。 |
| **CGO / FFI バインディング** | ネイティブ C/C++/Rust ライブラリ | 高速な一方、`CGO_ENABLED=0` の静的ビルドが困難になり、クロスコンパイルや配布が複雑化する。 |

## パフォーマンスとベンチマーク

Apple M3 Max（`darwin/arm64`、Go `1.27.4`）上で、公式 `.csl` スタイル、ロケール XML、決定論的 CSL-JSON データセットを用いて計測した実測値です（測定条件および最適化の詳細は [`docs/perf.md`](docs/perf.md) を参照）。

| ベンチマーク | `citeproc-go` レイテンシ | `citeproc-go` メモリ | `citeproc-go` アロケーション数 |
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

手元で再現する場合は `make bench` を実行してください。

## ドキュメント

- [Go パッケージリファレンス（`pkg.go.dev`）](https://pkg.go.dev/github.com/signalridge/citeproc-go)
- [リポジトリ構造・アーキテクチャ監査](docs/structure.md)
- [パフォーマンスベンチマーク・最適化レポート](docs/perf.md)
- [基本 CLI サンプル](examples/basic/main.go) · [多言語 CSL-M・CLDR ソートサンプル](examples/multilingual/main.go)
- [コントリビューションガイド](CONTRIBUTING.md) · [変更履歴](CHANGELOG.md) · [サードパーティライセンス](THIRD_PARTY_LICENSES)

## バージョニングと安定性

`citeproc-go` は[セマンティック バージョニング（SemVer）](https://semver.org/lang/ja/)と Go モジュールの互換性規約に従います。

- **v1.0 未満（`v0.x`）:** 現在は公開 API を実運用で検証中の `v0.x` フェーズです。Pull Request CI では直近のリリースタグに対して [`gorelease`](https://pkg.go.dev/golang.org/x/exp/cmd/gorelease) を実行します（`v0.x` では警告表示、`v1.0.0` 以降は非互換変更で失敗）。
- **メジャーバージョン（`v2+`）:** `v1.0.0` 以降に破壊的な公開 API 変更を行う場合は、Go モジュール規約に従いモジュールパス末尾を更新します（`github.com/signalridge/citeproc-go/v2`）。
- **不変タグと `retract` ポリシー:** 公開済みの `v*` タグを削除・移動することはありません。問題のあるバージョンが見つかった場合は、後続のパッチリリースで [`go.mod`](go.mod) に `retract` ディレクティブを追加して撤回します。

## コントリビューション

コントリビューションを歓迎します。コミットメッセージおよび PR タイトルには [Conventional Commits](https://www.conventionalcommits.org/)（`feat:`、`fix:`、`perf:`、`refactor:`、`docs:`、`test:` など）を使用し、提出前に検証スイートを実行してください。

```bash
make check       # gofmt、locales-check、CGO_ENABLED=0 go vet、CGO_ENABLED=0 go test
make lint        # fmt-check、locales-check、vet、staticcheck
make test-race   # go test -race ./...
make test-csl    # コミット固定の公式 845 件 CSL 1.0.2 テストスイート（上流 827 + オーバーライド 18）
```

詳細は [`CONTRIBUTING.md`](CONTRIBUTING.md) を参照してください。

## ライセンス

`citeproc-go` は [MIT License](LICENSE-MIT) または [Apache License, Version 2.0](LICENSE-APACHE) のデュアルライセンス（`MIT OR Apache-2.0`）で提供されます。

## 謝辞

本ライブラリの一部は `citationberg`、`hayagriva`、`citeproc-lua`、および公式 Citation Style Language データ（ロケール、スタイル、仕様）に由来します。詳細は [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES) を参照してください。

## リポジトリの状態

アクティブな `v0.x` 開発段階（`go 1.26.0`、`CGO_ENABLED=0`、CI マトリクスは Go `1.26.x`・`1.27.x`・`stable`）です。すべての変更に対して、CI がフォーマット、埋め込みロケールアーカイブの整合性、`go vet`、`staticcheck`、`-race` テスト、コミット固定の公式 CSL 1.0.2 全 845 テスト（上流 `827` 件 + 文書化オーバーライド `18` 件）、および `gorelease` API 互換性チェックを自動実行します。
