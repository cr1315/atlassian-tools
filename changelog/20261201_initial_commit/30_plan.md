# atlassian-tools 作る順番（Claude Code への指示書）

[10_requirement.md](10_requirement.md)（何を作るか）と [20_design.md](20_design.md)（どう作るか）を、この順番で形にします。
1 つの Phase が終わるごとに `make check` を通してコミットし、🚦 のところでは止まって人の確認を待ちます。

## 0. 絶対に守ること

- **push しない。** コミットまで。push とタグは人が行う。
- **本物の Atlassian に要求を送らない。** テストは偽の Confluence（`internal/testutil/fakeconfluence`）に向ける。本物での確かめは、人が手で流す（🚦）。
- **秘密を出さない。** トークンを、引数・ログ・エラーメッセージ・テストの出力に出さない。`Credentials` は `%v` で出しても伏せる。
- **依存を増やさない。** 外部のモジュールは `github.com/spf13/pflag` と `golang.org/x/term` だけ。ほかが要りそうなら 🚦 で相談する。`internal/netrc` は Go 本体から写したもの（依存ではない。[20_design.md の 1 章](20_design.md#1-方針)）。
- **層を守る。** 依存は ① cli → ② bulk（と archive）→ ③ page → ④ api → ④ atlassian → netrc の向きだけ（① cli は `.netrc` を読むために netrc も import する）。`archive` を import してよいのは `bulk` だけ。判定（タイトル・入れ先）は `bulk` の 2 つの関数だけで行う。
- **決まりを変えない。** 要件と違う動きが要りそうなら、実装で埋めずに 🚦 で相談する。決まったら、先に [10_requirement.md](10_requirement.md)・[20_design.md](20_design.md) を直してから実装する。
- **ついでの改善を混ぜない。** 気づいたことは「残っていること」に書いて、別の作業にする。
- メッセージ（標準エラー出力）は日本語。コミットのメッセージは英語で、`feat(confluence): …` のような形。

## Phase 0：立ち上げ

**0-1（人）dev container**：VS Code で「Reopen in Container」。中で次を確かめる。

```bash
go env GOPATH GOMODCACHE GOCACHE   # /go、/go/pkg/mod、/home/vscode/.cache/go-build
golangci-lint version && goreleaser --version && gofumpt --version
```

ホスト側に `~/go` ができていないことも見る。

**0-2 モジュールの名前**：`github.com/cr1315/atlassian-tools`（済み。2026-12-01）。

**0-3 初版を通す**：初版のコードは、Go のない環境で書いたもので、**一度もビルドもテストもしていない**。

```bash
make tidy && make check
```

- コンパイルのエラー、整形、lint の指摘は直してよい。
- テストが落ちたら、まず実装とテストのどちらが要件（[10_requirement.md の 3.2](10_requirement.md#32-ページの指定url)・[3.5](10_requirement.md#35-認証)・[4.1](10_requirement.md#41-ページのフォルダ)・[4.2](10_requirement.md#42-アーカイブの配置)）と違うかを見る。どちらとも決められないときは 🚦。
- `go.mod` の `go` の行は、今の最新の安定版にする。`.devcontainer/post-create.sh` と `.github/workflows/ci.yml` の道具の版も、最新に上げる（2 か所の golangci-lint の版をそろえる）。

**0-4 本物のフォルダを確かめる**（済み。2026-12-03。作者の許しを得て、テスト用のフォルダの下で Claude が流した）：[10_requirement.md の 4.3](10_requirement.md#43-ページとフォルダ) と 8 章の推論を、本物で確かめる。いちばん安い方法は、フォルダを 1 つ作って次を見ること。

```bash
# dev container の中。トークンは画面にもプロセスの一覧にも出さない（curl の設定を標準入力から渡す）
read -r -p 'メールアドレス: ' EMAIL; read -r -s -p 'API トークン: ' TOKEN; echo
cf() { printf 'user = "%s:%s"\n' "$EMAIL" "$TOKEN" | curl -sS -K - "$@"; }
cf "https://<ホスト>/wiki/api/v2/folders/<フォルダ ID>" | jq 'keys'
cf "https://<ホスト>/wiki/api/v2/pages/<ページ ID>/direct-children?limit=5" | jq
unset TOKEN
```

| 確かめること | 結果を書く場所 |
|---|---|
| フォルダの JSON に本文（`body`）があるか | [10_requirement.md の 4.3](10_requirement.md#43-ページとフォルダ) |
| フォルダの名前を変える API（`PUT /folders/{id}` など）が今の資料にあるか | 8 章「フォルダのタイトルの変更」 |
| 同じスペースで、ページとフォルダが同じタイトルを持てるか | 8 章「フォルダとページのタイトルの重複」 |
| `direct-children` の並びが、画面の並びと同じか | [20_design.md の 3.2](20_design.md#32--internalconfluenceapi) |

🚦 **Gate 0**：0-1〜0-4 の結果を人が確かめ、[10_requirement.md の 8 章](10_requirement.md#8-扱わないこと決めていないこと)の「決めていないこと」のうち、Phase 1〜6 に効くものを決めてから先へ進む。

## Phase 1：④ `internal/atlassian`

- `Credentials`（`String()`・`GoString()` でトークンを伏せる）、`Prompter` の interface、`ResolveCredentials`（`.netrc` の行から `LookupNetrc` で探す → 入力。`-e` があれば `login` も合わせる。端末でなければ止まる。空なら止まる。[10_requirement.md の 3.5](10_requirement.md#35-認証)）。`.netrc` の読み取り（`internal/netrc`）と `LookupNetrc` は初版にある。
- `Client`：Basic 認証、User-Agent（`atc/<版>`）、タイムアウト、4xx/5xx を `HTTPError` に（本文は先頭の 1KB まで。秘密は入らない）、429 は `Retry-After` を見て待つ（上限の回数を決める）。
- ページ送り：v1（`start`・`size`・`_links.next`）と v2（カーソル。`_links.next`）を別の関数にする。
- テスト：`ResolveCredentials` の順番、端末でないとき、`%v` でトークンが出ないこと、429 で待つこと（`httptest`、時計は差し替える）、ページ送りで全件を読むこと。

## Phase 2：偽の Confluence

`internal/testutil/fakeconfluence`。[20_design.md の 4 章](20_design.md#4-テスト)の振る舞いをすべて持たせる。

- v1：`content/{id}`（GET・PUT）、`content`（POST）、`content/{id}/child/page`、`content/{id}/child/attachment`（GET・PUT の multipart）、添付の download、`content/{id}`（DELETE、添付）。
- v2：`pages/{id}`・`folders/{id}`（GET）、`folders`（POST）、`pages/{id}/direct-children`・`folders/{id}/direct-children`。
- 一覧はどれも 2 件ずつ。同じスペースで同じタイトルを作ると 400。版が今の版 + 1 でなければ 409。受けた要求を記録する。
- テストから木を組み立てる関数（`AddPage`・`AddFolder`・`AddAttachment`）と、記録を見る関数を用意する。

## Phase 3：④ `internal/confluence/api`

[20_design.md の 3.2](20_design.md#32--internalconfluenceapi) の表のメソッド。上の層に JSON の形を見せない。テストは偽の Confluence に向ける。

## Phase 4：③ `internal/confluence/page`

- `ParseTitle`・`FormatTitle`・`HTMLDecode`・`HTMLEscape` は初版にある。
- `Push`：図がそろっているかを書き込む前に確かめる → 本文（先頭の `<title>` と BOM を除く）を版 + 1 で送る（作るときは POST）→ 図（印で比べる）→ prune（印のあるものだけ）。
- `Pull`：本文の先頭に `FormatTitle` を足して `page.xhtml`、`meta.json`、すべての添付。
- `PushFolder`・`PullFolder`：タイトルだけ。タイトルが違えば v1 の PUT で変える（Gate 0）。
- テスト：[10_requirement.md の 9 章](10_requirement.md#9-受け入れの基準)のうち、図・prune・印・名前に日本語・空白・`;` `,` を含む図、図が足りないときに何も送らないこと。

## Phase 5：`internal/confluence/archive`

- `ParseName`・`SafeName`・`FileName` は初版にある。
- `Unpack`：1 段だけ展開する。zip の外に出る名前（`..`、絶対パス）を止める。UTF-8 の印のない名前も UTF-8 として読む。`page.xhtml` の置き場所（直下か、直下のフォルダ 1 つの中）、`.folder.zip` の中の `page.xhtml` を止める、深いところのアーカイブを警告する。
- `Pack`：ページ（フォルダ）のフォルダと、子のアーカイブから作る。中のアーカイブは `zip.Store`。
- テスト：上のすべて。Info-ZIP の zip（UTF-8 の印なし）は、テストの中で `zip.FileHeader` の `NonUTF8` を立てて作る。

## Phase 6：② `internal/confluence/bulk`

- `DecideTitle`・`DecideTarget`（種類も合わせて当てる）。
- `Import`：一番上を展開 → タイトルと入れ先を決める → 書き込む → 子を `children` の順（なければ名前の順）に 1 つずつ。`-t` は一番上だけ。アーカイブの名前の先頭の数字を ID として読まない（一番上も子も）。
- `Export`・`ExportChildren`：子は v2 の `direct-children`。ページとフォルダ以外は警告して飛ばす。葉から作る。`children` に `type` を入れる。
- テスト：[10_requirement.md の 9 章](10_requirement.md#9-受け入れの基準)の 1 の木・往復・当て方の項目。

## Phase 7：① `internal/confluence/cli`

- `spf13/pflag` で、オプションを位置引数の前後どちらにも書けるようにする。引数の組み合わせは、Confluence に問い合わせる前に確かめる。終わり方は 0・1・2。
- 入力は `golang.org/x/term`（トークンは画面に出さない）。
- Ctrl-C で作業フォルダを消してから終わる。
- テスト：`cli.Main` を偽の Confluence に向けて呼ぶ結合のテストで、[10_requirement.md の 9 章](10_requirement.md#9-受け入れの基準)の 1 を全部。

🚦 **Gate 7**：人が本物の Confluence で [10_requirement.md の 9 章](10_requirement.md#9-受け入れの基準)の 2 と 3 を流す。マクロの多いページを 1 枚選び、書き出す → 何も変えずに取り込む、で本文に差が出ないこと。フォルダを含む木を書き出して、別の親の下に取り込めること。

## Phase 8：リリースと置き換え

- 人が branch を main に merge する。`VERSION`（`0.1.0`）がどのタグより新しいので、`release.yml` がタグ `v0.1.0` を打ってリリースを作る（[20_design.md の 5.3](20_design.md#53-リリース)）。
- rayrc（別のリポジトリ）：install（`libs/bin/` に入れる）と、入口の関数（`Import-ConfluencePage` → `atc import` など）。
- Claude のスキル create-confluence-page：zip の作り方を `.page.zip`（子はアーカイブの中に置く。[docs/archive-format.md](../../docs/archive-format.md)）に直す。

## 進み具合（2026-12-03）

- Phase 0〜7 は済み。どの Phase も `make check` を通してコミットした。
- Gate 7 の前に、Claude がテスト用のフォルダ（`test-folder-root`）の下で、本物に向けて試した。
  - フォルダ・ページ・孫を含む木を `export -r` → 何も変えずに `import -u`：新しいページもフォルダもできない。ページは版 + 1、タイトルが同じフォルダには何も送らない。
  - マクロ（info・code）と、名前に `;` `,` を含む図のあるページを `import -p` で作成 → もう一度流すと、タイトルで当たって更新し、図は上げない。
  - そのページを書き出す → 何も変えずに取り込む → もう一度書き出す：`page.xhtml` と図は同じ。ただし、**最初に作ったときは Confluence が本文を整え直す**（`ac:macro-id`・`ac:schema-version`・`ri:version-at-save` を足す）。そのため、手で書いた本文は、1 回目の書き出しとは同じにならない。
  - 書き出したアーカイブの権限が 0600 だったので、0644 に直した。
- 残っているのは Gate 7（人）と Phase 8。

## 残っていること

| こと | 中身 |
|---|---|
| 変わっていない本文でも版が上がる | 上の試しで、最初の保存のあとは往復しても本文が同じと分かった。「同じなら送らない」にできる（[10_requirement.md の 8 章](10_requirement.md#8-扱わないこと決めていないこと)の見直し）。木の中のページへのリンク（`<ri:page/>`）の `ri:version-at-save` は、子の版が上がるたびに往復でずれる（[docs/archive-format.md の 8.3](../../docs/archive-format.md#83-本文と版)）。送らないようにすれば、これも止まる |
| ほかのページの添付への参照 | `<ri:attachment ri:filename="x"><ri:page …/></ri:attachment>` も、手元に図があることを求めてしまう（シェル版と同じ） |
| 大文字・小文字だけが違う添付 | Windows・macOS（大文字・小文字を区別しないファイルシステム）で書き出すと、ファイルが重なる |
| 決まったファイル名の重複 | `archive.PageBody` と `page.BodyFile` など、同じ名前の定数が 2 か所にある（初版から） |
| メディアのホストへの Authorization | 添付を取りに行くとき、別のドメインへのリダイレクトで `Authorization` を落とすのは Go の振る舞いに頼っていて、テストでは確かめていない |
| CI の Windows・macOS | 手元では `GOOS` を替えた `go vet` と、Windows 向けのテストのビルドだけ。テストを流すのは CI が初めて |

## 決めたこと・決めていないこと

| 項目 | 状態 | 中身 |
|---|---|---|
| 子の置き場所 | 決めた | アーカイブの中の、ページのフォルダの直下（`page.xhtml` と並べる）。2026-12-03 に `children/` をやめた（種類は二重の拡張子で決まるので、フォルダは要らない）。`.page.zip`・`.folder.zip` で終わる名前の添付は扱えない |
| `meta.json` | 決めた | ページもフォルダも `meta.json`（2026-12-03 に `page.json`・`folder.json` から変えた。種類が増えても名前を変えない）。中の `type` が拡張子と違えば止める |
| `import -r` | 決めた | なくす。アーカイブに子があれば、いつも子まで取り込む |
| ただの `.zip`（シェル版の形式） | 決めた | 受け付けない。書き出し直す |
| `-t` | 決めた | 一番上のアーカイブにだけ効く |
| ページの指定 | 決めた | URL だけ。ID だけの指定と、`import` で名前の数字を ID として読むことはなくす。`import` には `-u` か `-p` が要る |
| 認証の置き場所 | 決めた | `.netrc`（Go 本体の読み方を `internal/netrc` に写す）。`RAYRC_JIRA_*` はなくす |
| モジュールの名前 | 決めた | `github.com/cr1315/atlassian-tools` |
| フォルダの名前の変更・タイトルの重複 | 決めた | [10_requirement.md の 8 章](10_requirement.md#8-扱わないこと決めていないこと)（Gate 0、2026-12-03） |
| メッセージの言語・変わっていない本文・429 の上限 | 決めた | [10_requirement.md の 8 章](10_requirement.md#8-扱わないこと決めていないこと)（Gate 0、2026-12-03） |
| `direct-children` の並びと画面の並び | 確かめた | `childPosition` の昇順で、左のツリーと同じ（[20_design.md の 3.2](20_design.md#32--internalconfluenceapi)） |
