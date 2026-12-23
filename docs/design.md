# atlassian-tools 設計

[requirement.md](requirement.md) の要件を、Go でどう作るかを書きます。守る決まり（push しない、本物の Atlassian に要求を送らない、など）は [.claude/CLAUDE.md](../.claude/CLAUDE.md) にあります。

## 1. 方針

- **言語は Go**。HTTP・multipart・zip・sha256・JSON・HTML のエスケープが標準ライブラリにそろっていて、`CGO_ENABLED=0` で、どの OS 向けのバイナリも Linux の上で作れます。Rust は、Windows 向けにクロスビルドするのに mingw か `cargo-zigbuild` などが要るうえ、メモリ安全や性能という強みが、HTTP をつなぐだけのこの道具では活きません。
- **1 つのリポジトリ、1 つの Go モジュールから、製品ごとに別のバイナリ**を作ります。Go では `cmd/<名前>/` ごとに `package main` を置けば、それぞれが別のバイナリになります。共通の部分は `internal/` に置き、バイナリの間で使い回します。
- **決まりはシェル版から変えません**。シェル版の 4 層（① CLI・② 一括・③ ページ・④ 共通）を、そのままパッケージにします。「何が正か」を決めるのは ② の 2 つの関数だけ、zip を扱うのは ② だけ、という決めごとも同じです。
- **依存は小さく**。外部のモジュールは、オプションの読み取り（`spf13/pflag`）と、画面に出さない入力（`golang.org/x/term`）の 2 つだけにします。
- **`.netrc` は Go 本体の実装を写します**（`internal/netrc`）。Go の `cmd/go/internal/auth/netrc.go`（BSD）は `internal` なので import できません。サードパーティのもの（`bgentry/go-netrc`、`jdx/go-netrc`）には、決め手になるものがありません。どれを使ってもファイルの場所と `login` の選び方は呼ぶ側で書くことになり、前者は 2014 年から止まっていて、後者は `.gpg` で `gpg` を `exec` します。写すことで、`go` コマンドと同じ読み方になり、依存も増えません。

## 2. リポジトリの形

```
atlassian-tools/
├── cmd/
│   ├── atc/main.go                 ① Confluence の CLI の入口（数行。internal/confluence/cli を呼ぶ）
│   └── atj/main.go                 （のちに）Jira
├── internal/
│   ├── atlassian/                  ④ 共通（製品をまたぐ）：サイト、指定（URL）、認証、HTTP、ページ送り、エラー
│   ├── netrc/                      .netrc の読み取り（Go 本体から写したもの。LICENSE は Go のもの）
│   ├── confluence/
│   │   ├── cli/                    ① オプションを読んで確かめ、② に渡す
│   │   ├── bulk/                   ② アーカイブの木をたどる。入れ先とタイトルの決定
│   │   ├── archive/                ② の一部：アーカイブの形（名前、中の配置、展開と作成）。import してよいのは bulk だけ
│   │   ├── page/                   ③ ページのフォルダ ⇔ Confluence のページ 1 枚（フォルダ 1 つも）
│   │   └── api/                    ④ Confluence の REST API（v2。添付を上げることと中身を取ることだけ v1）
│   └── testutil/fakeconfluence/    テスト用の偽の Confluence（httptest）
├── docs/                           長く残す文書
│   ├── requirement.md              何を作るか
│   ├── design.md                   どう作るか（この文書）
│   ├── archive-format.md           アーカイブの形（AI と人がアーカイブを作るための説明）
│   └── specs/                      Confluence の REST API の OpenAPI（v1・v2）の写し
├── changelog/<日付>_<作業>/        作業の記録（セッションをまたぐための一時的なもの。ほかから参照しない。溜まったら消す）
├── .devcontainer/{devcontainer.json,post-create.sh}
├── .github/workflows/{ci.yml,release.yml}
├── .golangci.yml
├── .goreleaser.yaml
├── .claude/CLAUDE.md               Claude Code が守る決まり
├── Makefile
├── go.mod                          module github.com/cr1315/atlassian-tools
└── README.md
```

- `internal/` に置くのは、外のモジュールから import させないためです（公開するのはバイナリで、Go のライブラリではない）。
- `netrc` を `atlassian` から分けるのは、変わる理由が違うからです。`netrc` が変わるのは `.netrc` の書式か Go 本体が変わるときで、Atlassian とは関係がありません。写したコードとそのライセンスの範囲が、フォルダで分かるようにもなります。`netrc` は ④ のさらに下に置き、ファイルを読むのは ① cli、行から探すのは `atlassian` です（3.1）。
- ④ を 2 つに分けます。サイト・認証・HTTP の呼び方・ページ送りは Jira や Bitbucket でも同じなので `internal/atlassian`、Confluence の URL と JSON の形は `internal/confluence/api` です。`atj` を作るときは `internal/jira/{cli,bulk,…}` と `internal/jira/api` を足し、`internal/atlassian` を使い回します。
- `archive` を `bulk` から分けるのは、変わる理由が違うからです。`archive` はアーカイブの形（取り込みと書き出しが共有する契約）で、`bulk` は「何が正か」の決まりです。形を変えても決まりは変わらず、逆も同じです。どちらも ② の層なので、③ から下は `archive` を知りません。

## 3. 層とパッケージ

```mermaid
flowchart TB
    M[cmd/atc] --> CLI
    subgraph CLI["① confluence/cli"]
        I[import]
        E[export]
    end
    subgraph BULK["② confluence/bulk"]
        BI[ImportZip]
        BE[ExportZip / ExportChildren]
        DT{{DecideTitle}}
        DG{{DecideTarget}}
    end
    subgraph PAGE["③ confluence/page"]
        PP[Push]
        PL[Pull]
        PH[ParseTitle]
    end
    subgraph API["④ confluence/api"]
        A[Client: ページ・子・添付]
    end
    subgraph AT["④ atlassian"]
        S[Site / ResolveRef / Auth / HTTP / Paginate]
    end
    I --> BI
    E --> BE
    BI --> DT & DG
    BI --> PP
    BE --> PL
    DT --> PH
    DG --> A
    PP --> A
    PL --> A
    A --> S
    CLI --> S
```

依存は上から下へだけ。下の層は上の層を import しません（Go では循環 import がそもそもできないので、自然に守られます）。

### 3.1 ④ `internal/atlassian`

```go
// サイト（https://<ホスト名>、小文字）
type Site string
func ParseSite(s string) (Site, error)
func (s Site) Host() string

// ページの指定（URL）→ サイトと ID。数字だけは受け付けない
type Ref struct { Site Site; ID string }
func ResolveRef(s string) (Ref, error)

// 認証。.netrc の行から探し、なければ端末で入力を求める
type Credentials struct { Email, Token string }                               // String・GoString でトークンを伏せる
type Prompter interface { IsTerminal() bool; Prompt(label string) (string, error); PromptSecret(label string) (string, error) }
func LookupNetrc(lines []netrc.Line, host, login string) (netrc.Line, bool)   // login が空なら machine だけで当てる
func ResolveCredentials(host, emailFlag string, lines []netrc.Line, prompt Prompter) (Credentials, error)

// HTTP。Basic 認証、User-Agent、タイムアウト（ヘッダーまで 60 秒）、4xx/5xx を error に、429 は Retry-After を見て待つ
type Client struct { Site Site; HTTP *http.Client; UserAgent string; cred Credentials }   // String・GoString でトークンを伏せる
func NewClient(site Site, cred Credentials, userAgent string) *Client
func (c *Client) NewRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) // path は /wiki/...
func (c *Client) Do(req *http.Request) (*http.Response, error)        // Site 以外のホストには送らない
func (c *Client) DoJSON(ctx context.Context, method, path string, in, out any) error
func (c *Client) GetJSON(ctx context.Context, path string, out any) error

// ページ送り（_links.next をたどる）。v1 は _links.base に、v2 はホストにつなぐ（3.2）
func PaginateV1[T any](ctx context.Context, c *Client, path string) ([]T, error)
func PaginateV2[T any](ctx context.Context, c *Client, path string) ([]T, error)

// エラー：HTTP の状態と、応答の本文の先頭（1KB。秘密は含まない）を持つ
type HTTPError struct { Method, URL string; Status int; Body string }
func IsStatus(err error, status int) bool
```

- `.netrc` は ① cli が `netrc.Read()` で読み、行を `ResolveCredentials` に渡します。`ResolveCredentials` はファイルを触らないので、テストでは行を並べるだけで済みます。端末は `Prompter` の interface で受け取り、テストで差し替えます。
- `Credentials` は `String()` / `GoString()` でトークンを伏せ、`%v` で出しても漏れないようにします。`Client` にも同じものを付けます。fmt は、公開していないフィールド（`cred`）の `String()` を呼ばないためです（付けないと `%v` でトークンが出ることを確かめた）。
- 429 で送り直せるのは、本文を作り直せる要求（`req.GetBody` がある）だけです。添付を上げる multipart は、`bytes.Buffer` などに組み立ててから送ります。

### 3.2 ④ `internal/confluence/api`

Confluence の REST API を、型の付いたメソッドにします。使うのは v2 で、v2 に代わりのない「添付を上げる」「添付の中身を取る」だけ v1 です。使ってよいのは、[specs/](specs/) の資料にあって、deprecated でない API だけです。

| メソッド | API |
|---|---|
| `Get(id)` | 1. `POST /wiki/api/v2/content/convert-ids-to-types`（`{"contentIds": [id]}`）で種類を知る。<br>2. `page` なら `GET /wiki/api/v2/pages/{id}?body-format=storage`、`folder` なら `GET /wiki/api/v2/folders/{id}`。<br>3. `GET /wiki/api/v2/spaces/{spaceId}` でスペースのキーを取る（Client の中に覚えておく）。<br>種類、スペースのキーと数値の ID、版、本文（ページだけ）を返す。ページ・フォルダ以外（ホワイトボードなど）は `Kind` と `ID` だけ。`results` に ID がなければ「見つからない」のエラー |
| `Children(kind, id)` | `GET /wiki/api/v2/pages/{id}/direct-children` か `GET /wiki/api/v2/folders/{id}/direct-children`（ページ・フォルダ・ホワイトボードなど。カーソルでページ送り） |
| `CreateFolder(spaceID, parentID, title)` | `POST /wiki/api/v2/folders` |
| `Attachments(id)` | `GET /wiki/api/v2/pages/{id}/attachments?limit=250`（カーソルでページ送り）。`comment`・`mediaType`・`downloadLink` を使う |
| `Download(attachment, w)` | `GET /wiki{downloadLink}`（302 でメディアのホストへ）。`downloadLink` は v1 の `_links.download` と同じ形 |
| `UploadAttachment(id, name, data, comment)` | v1：`PUT /wiki/rest/api/content/{id}/child/attachment`（multipart：`file`（Content-Type は拡張子から）・`comment`・`minorEdit=true`、ヘッダー `X-Atlassian-Token: no-check`） |
| `DeleteAttachment(id)` | `DELETE /wiki/api/v2/attachments/{添付 ID}`（`purge` は付けない。atc が消すのは添付だけ） |
| `CreatePage(spaceID, parentID, title, body)` | `POST /wiki/api/v2/pages`（`spaceId`・`status: "current"`・`title`・`parentId`・`body: {representation: "storage", value}`。親がフォルダでもよい）。版のメッセージを渡す欄はない |
| `UpdatePage(id, title, version, message, body)` | `PUT /wiki/api/v2/pages/{id}`（`id`・`status: "current"`・`title`・`body`・`version: {number, message}`） |

- JSON の型は外に出さず、`Content`（ページかフォルダ）・`Child`・`Attachment` だけを見せます。タイトルの重複の 400 は、「同じスペースに、同じタイトルの…があります」と分かるメッセージにして返します（7 章）。v2 のページの重複の文言は、本物でまだ確かめていません（`already exists` と `exists with the same title` を探す）。
- API の版を替えるときは、このパッケージの中だけを直します。0.1.0 は v1 の `content` 系を使っていましたが、2026-12-23 に 410 Gone になり、0.1.1 で v2 に替えました（[requirement.md の 4.3](requirement.md#43-ページとフォルダ)）。上の層に見せる型は変えていません。変わったのは、`CreatePage` が数値の `spaceID` を取るようになったことと、`RenameFolder` がなくなったことだけです。
- **フォルダの名前を変える API はありません。** v2 の資料に、フォルダを更新するものがありません。
- **種類は `convert-ids-to-types` で知ります。** 資料の enum に `folder` はありませんが、本物は返します（2026-12-23）。「`pages/{id}` を試して、404 なら `folders/{id}`」にすると、ページでもフォルダでもない ID のとき 2 回とも 404 になり、何なのかが分かりません。
- **スペースのキー**は、`meta.json` の `space` に書くためだけに使います。v2 のページ・フォルダは `spaceId` しか返さないので、`spaces/{id}` で直します。atc は要求を並べて送らないので、覚えておく表に鍵は掛けません。
- **子の一覧は `direct-children` を使います。** v1 の `content/{id}/child/page` にはフォルダが出てこなかったためです（シェル版の `export -r` は、ページの下のフォルダを落としていたはず）。`direct-children` は子の種類（`type`）・ID・タイトルだけを返すので、中身は `Get` で読みます。
- v2 のページ送りはカーソルです（応答の `_links.next`、または `Link` ヘッダー）。v1 の `start`・`size` とは別の関数にします。
- **`_links.next` のつなぎ先が v1 と v2 で違います**（本物で確かめた。2026-12-03）。v1 は `/rest/api/...` で、`_links.base`（`https://<ホスト>/wiki`）につなぎます。v2 は `/wiki/api/v2/...` で、ホスト（`https://<ホスト>`）につなぎます。v2 の next を base につなぐと `/wiki/wiki/...` になり、404 になります。
- `direct-children` の並びは `childPosition` の昇順です（カーソルの中身も `contentOrder: child-position`）。これは画面の左のツリーの並びと同じです（2026-12-03 に確かめた。フォルダを開いたときの右側の一覧は、フォルダが先に並ぶので別の並び）。画面で並べ替えたり動かしたりすると `childPosition` が変わり、版は上がりません。書き出しの `children` の順は、この並びをそのまま使います。
- v2 でページ・フォルダを作るときは、スペースの数値の ID（`spaceId`）が要ります。親のページかフォルダを `Get` で読んで取ります。
- 本物の添付（2026-12-03 に v1 で確かめ、2026-12-23 に v2 の一覧を確かめた）：
  - 上げる（`PUT child/attachment`）と、同じ名前があれば同じ ID のまま版が上がり、コメントも替わる。ページの版は上がらない。ファイルなしで送ると 500。
  - v2 の一覧（`pages/{id}/attachments`）に `comment`（atc の印も入る）・`mediaType`・`downloadLink` がある。
  - `downloadLink` は `/rest/api/content/{ページ}/child/attachment/{添付}/...` の形で、base（`/wiki`）につなぐ。取りに行くと 302 で `api.media.atlassian.com` の一時的なトークン付きの URL に飛ぶ。Go の `http.Client` は、別のドメインへ飛ぶときに `Authorization` を落とす。
  - 消すと一覧から消える（v1 の `DELETE content/{添付 ID}` で 204 を確かめた。v2 の `DELETE attachments/{id}` は、ない ID で 404 になることだけを確かめた）。同じ名前で上げ直すと、新しい ID の添付になる。
  - 名前に日本語・空白・`;` `,` を含んでも、multipart の `filename` のまま上がる。
- multipart のファイル名は `mime/multipart` がそのまま UTF-8 で書くので、シェル版の「ASCII の名前の写しを上げて filename= を渡す」工夫は要りません。

### 3.3 ③ `internal/confluence/page`

```go
// page.xhtml の先頭の <title>。ok=false なら先頭が <title> ではない
func ParseTitle(body string) (title, rest string, ok bool)
func HTMLDecode(s string) string   // amp lt gt quot apos と数値の参照だけを戻す
func HTMLEscape(s string) string   // jq の @html と同じ 5 文字

// フォルダ → ページ。Target は「ID を更新」か「親の下に作成」
type Mode int
const ( Update Mode = iota; Create )
type Target struct { Mode Mode; ID string }   // Update なら ページ ID、Create なら 親 ID
type PushOptions struct { Title, Message string; Prune bool; Log io.Writer }   // Log は図ごとの進み具合
func Push(ctx context.Context, c *api.Client, dir string, t Target, o PushOptions) (pageID string, err error)
func Mark(data []byte) string   // 印：sha256:<16 進の小文字>

// ページ → 空のフォルダ。children は meta.json の children（-r のとき。bulk が子を数えてから渡す）
func Pull(ctx context.Context, c *api.Client, p *api.Content, dir string, children []MetaChild) (attachments int, err error)

// meta.json（ページもフォルダも同じ名前・同じ型。Type は page か folder。Version と Attachments はページだけ）
type Meta struct { Type, ID, Title string; Version int; Space, Site, ExportedAt string;
                   Attachments []MetaAttachment; Children []MetaChild }   // MetaChild は {ID, Title, Type}
func ReadMeta(dir string) (*Meta, error)   // なければ nil, nil。Type と拡張子の突き合わせは bulk がする

// フォルダ（Confluence のフォルダ）。本文・図はない
func PushFolder(ctx context.Context, c *api.Client, t Target, title string, log io.Writer) (folderID string, err error)   // 更新では何も送らない
func PullFolder(c *api.Client, f *api.Content, dir string, children []MetaChild) error
```

- `Push` は判定をしません。渡された `Target` をそのまま実行します。図がそろっているかの確かめは、ページに書き込む前にします。作るときは版のメッセージを渡しません（v2 に欄がない）。
- `PushFolder` は、更新でタイトルが今と違えば、`log` に警告を出して、今のタイトルのまま進みます（フォルダの名前を変える API がない）。`log` が nil なら出しません。② bulk は `ImportOptions.Log` を渡します。
- `HTMLDecode` は `html.UnescapeString` を使いません。あちらは `&nbsp;` なども戻してしまい、シェル版と結果が変わるためです。

### 3.4 ② `internal/confluence/bulk` と `internal/confluence/archive`

```go
// archive：アーカイブの形（docs/requirement.md の 4 章）
type Kind int                                   // KindPage / KindFolder
type Name struct { Kind Kind; Prefix, Rest string }
func ParseName(filename string) (Name, error)   // .page.zip / .folder.zip を読む（初版にある）
func FileName(k Kind, id, title string) string  // 書き出すときの名前（初版にある）
type Unpacked struct { Kind Kind; Dir string; Children []string; Warnings []string }   // 展開した 1 件。Children は中の子のアーカイブ（名前の順）
func Unpack(zipPath, tmp string) (*Unpacked, error)   // 1 段だけ展開する（子のアーカイブは展開しない）
func Pack(dir string, children []string, out string) error          // ページ（フォルダ）のフォルダと、子のアーカイブから作る

// bulk：何が正か（docs/requirement.md の 3.3）
type Kind int                                   // IntoPage（-u） / UnderParent（-p・子）
type Into struct { Kind Kind; ID string; ParentKind api.Kind }   // ID は -u のページか親。ParentKind は親の種類（子の一覧を読むため）
func DecideTitle(override string, u *archive.Unpacked, name archive.Name, k Kind) (string, error)
func DecideTarget(ctx context.Context, c *api.Client, into Into, u *archive.Unpacked, title string) (page.Target, error)

func CollectArchives(args []string) ([]string, error)   // import の位置引数（ファイル・フォルダ・パターン）を、取り込むアーカイブの並びにする（3.3）
type ImportOptions struct { Title, Message string; Prune, Recursive bool; Log io.Writer }
func Import(ctx context.Context, c *api.Client, zipPath string, into Into, o ImportOptions) (id string, err error)

type ExportOptions struct { Force, Recursive bool; Log io.Writer }
func Export(ctx context.Context, c *api.Client, id, outDir string, o ExportOptions) (path string, err error)           // ページかフォルダ
func ExportChildren(ctx context.Context, c *api.Client, parentID, outDir string, o ExportOptions) (paths []string, err error)
```

- **入れ子のアーカイブは、1 段ずつ展開します。** 親を展開して書き込み、ID が決まってから子を 1 つずつ展開して書き込みます。一度に全部を展開しないのは、子の入れ先が親を書き込むまで決まらないためと、作業フォルダを小さく保つためです。
- **書き出しは、葉から作ります。** 子孫を一時フォルダに書き出してアーカイブにし、それを親のページのフォルダの隣に置いて、親のアーカイブの中（`page.xhtml` と同じ所）に入れます。
- 子は、ページのフォルダの直下にある、名前が `.page.zip`・`.folder.zip` で終わるファイルです（決まった名前のフォルダは置かない）。そのため、そういう名前の添付は書き出しで止めます（`Pack` が止める）。黙って子と取り違えないためです。
- 展開：`os.MkdirTemp` の下に、`defer os.RemoveAll`。名前が `..` で外に出るもの、絶対パスのものは止めます。Go の `archive/zip` は、UTF-8 の印のない名前もバイトのまま読むので、Info-ZIP の zip の UTF-8 の名前はそのまま正しく読めます。
- 作成：`zip.Writer` で、相対パス（`/` 区切り）で入れます。名前が ASCII でなければ、Go が UTF-8 の印を付けます。中のアーカイブは圧縮しない（`zip.Store`）。
- DecideTarget は、種類（ページかフォルダ）も合わせて当てます。同じタイトルのページとフォルダが親の直下にあっても、取り違えません。親の直下に、同じ種類・同じタイトルのものが 2 つあれば（本物は、フォルダの名前の変更では重複を止めなかった）、どちらにも入れずに止めます。
- **位置引数を広げるのは `bulk` です（CollectArchives）。** パターンの展開は本来シェルの役目ですが、集めたものから「アーカイブの名前のものだけ」を選ぶのに、`archive` の名前の決まり（ParseName）が要るためです（`archive` を import してよいのは `bulk` だけ）。展開と選び分けを cli と bulk に分けると、同じ決まりが 2 か所に散るので、まとめてここに置きます。Confluence には問い合わせないので、① cli が接続する前に呼びます。
- `Recursive` が false なら、子のアーカイブは展開もせず、数だけ知らせます。
- 子を取り込む順番は、親の `meta.json` の `children` の順です。`children` の項目と子のアーカイブは、書き出したときの名前（`<ID>_<名前>`）の先頭の数字と種類で突き合わせます。これは並べるためだけで、入れ先は DecideTarget が決めます。合わないものは、その後ろに名前の順で並べます。
- 書き出しは、一時フォルダで葉から作り、出力フォルダの隣の一時ファイルに書いてから名前を変えます。途中で止まっても、半端なアーカイブを残しません。`-p` では、書き始める前に、すべての子の名前がまだないかを確かめます。

### 3.5 ① `internal/confluence/cli`

- `spf13/pflag` で読みます。標準の `flag` は、最初の位置引数でオプションの読み取りをやめてしまう（`atc import a.zip -p 123` が読めない）ためです。1 文字（`-p`）と長い名前（`--parent`）の両方を持てます。
- 位置引数は、いつも手元のパスです（import は取り込むもの、export は出力フォルダ）。ページとフォルダは `-u`・`-p` で渡します。
- 引数の組み合わせの確かめ（`-u` か `-p` のどちらか 1 つ、`-u`/`-t` と、広げた後のアーカイブの数、`export` の出力フォルダの数と、URL を渡したときの案内）は、Confluence に問い合わせる前に、ここで済ませます。
- `cmd/atc/main.go` は `os.Exit(cli.Main(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))` だけにします。テストからは `cli.Main` を直接呼べます。
- 進み具合（「図：x.png（変更なし）」など）は標準エラー出力に出します。標準出力は、のちに機械が読む出力（`--json` など）のために空けておきます。
- 終わり方は 0（成功）、1（失敗）、2（引数の誤り）。
- Ctrl-C で `context` を取り消し、作業フォルダを消してから終わります。

## 4. テスト

```mermaid
flowchart LR
    T[go test] --> U[単体：表で並べる<br/>ResolveRef・netrc.Parse・LookupNetrc・ParseTitle・HTMLDecode・DecideTitle]
    T --> F[結合：cli.Main を<br/>偽の Confluence に向けて呼ぶ]
    F --> S[(fakeconfluence<br/>httptest.Server)]
```

- **偽の Confluence**（`internal/testutil/fakeconfluence`）：`httptest.Server` に、ページの木・版・添付をメモリで持たせます。シェル版のモックと同じ振る舞いにします。
  - **消えた v1 は 410 を返す**（本物と同じ本文）。対象は `GET`・`PUT`・`DELETE content/{id}`、`POST content`、`GET content/{id}/child/page`・`child/attachment`。v1 で残すのは、添付を上げる `PUT child/attachment` と、中身の取得だけ。
  - v2 の `pages`（GET・PUT・POST。本文は `body-format=storage` のときだけ）、`folders`（GET・POST）、`direct-children`（ページ・フォルダ・ホワイトボードが混ざる）、`pages/{id}/attachments`、`attachments/{id}`（DELETE）、`content/convert-ids-to-types`（ない ID は入れない）、`spaces/{id}` を持つ。`pages/{フォルダの ID}` と `folders/{ページの ID}` は 404（本物と同じ）。
  - v2 の作成・更新の本文に、資料にない項目（作るときの `version` など）が来たら、テストを落とす。
  - 一覧のページ送りは 2 件ずつ（ページ送りのたどり方を確かめるため）。`_links.next` は、ホストからの相対（v2。本物と同じ）。
  - 同じスペースで、同じ種類（ページどうし・フォルダどうし）の同じタイトルを作ると 400。ページとフォルダは同じタイトルを持てる。ページの名前を、同じスペースの別のページと同じタイトルに変えると 400。
  - 版が今の版 + 1 でなければ 409（本物は「+ 2 以上」も 409）。
  - 受けた要求を記録し、「添付を上げたか」「作ったか」をテストから見られるようにする。`convert-ids-to-types` は POST だが読むだけなので、書き込みに数えない。
  - フォルダの名前を変える API はないので、テストで「人が画面で変えた」ことにするには `SetTitle` を使う。
- **結合のテスト**は、[requirement.md の 9 章](requirement.md#9-受け入れの基準)の場合を 1 つずつ書きます。シェル版の PowerShell のテスト（モックに対する 50 ほどの確かめ）を、そのまま移せる粒度です。
- **CI** は ubuntu・windows・macos で `go test ./...` を流します。Windows でのパスと名前（日本語、空白、`;` `,`）は、ここで確かめます。
- 本物の Confluence に対する確かめ（[requirement.md の 9 章](requirement.md#9-受け入れの基準)の 2 と 3）は、手で流します。CI には入れません（秘密と、公開のリポジトリの都合）。

## 5. 開発の環境

### 5.1 dev container

`.devcontainer/devcontainer.json` と `.devcontainer/post-create.sh` にあります。

| 項目 | 中身 | 理由 |
|---|---|---|
| イメージ | `mcr.microsoft.com/devcontainers/go:1`（Debian、ユーザー `vscode`、gopls・dlv・staticcheck 入り） | Go の dev container でいちばん使われている公式のイメージ |
| GOPATH | コンテナの中の `/go`（イメージの既定） | **ホストに `~/go` を作らない** |
| キャッシュ | `/go/pkg/mod` と `~/.cache/go-build` を名前付きのボリュームに | コンテナを作り直しても、モジュールとビルドのキャッシュが残る |
| `GOTOOLCHAIN=auto` | イメージの Go が `go.mod` の版より古くても、新しい版を取ってくる | イメージの版と `go.mod` の版のずれを気にしなくてよい |
| `CGO_ENABLED=0` | C を使わない | どの OS 向けのバイナリも、このコンテナの中で作れる |
| 道具 | golangci-lint v2・goreleaser v2・gofumpt を `post-create.sh` で入れる | 版はこのファイルの 1 か所で固定する |
| 拡張機能 | Go、GitHub Actions、YAML、EditorConfig、Claude Code | 保存のときに gofumpt で整形し、import を整える |
| 秘密 | 渡さない。本物で試すときだけ、コンテナの中で `~/.netrc` を手で作る（下） | リポジトリにもイメージにも入れない |

- `~/.netrc` をホストから持ち込まない理由：Dockerfile の `COPY` はビルドのコンテキスト（リポジトリ）の外を読めず、読めてもイメージのレイヤーに秘密が残ります。bind mount は、ホストにファイルがないとコンテナを作れなくなります。コンテナを作り直すと消えますが、試すときだけ作るので困りません。

  ```bash
  # dev container の中（bash）。トークンを画面にも履歴にも出さない。~/.netrc は上書きする（何度流しても同じ）
  read -r -p 'ホスト名: ' HOST; read -r -p 'メールアドレス: ' EMAIL; read -r -s -p 'API トークン: ' TOKEN; echo
  ( umask 077; printf 'machine %s\n  login %s\n  password %s\n' "$HOST" "$EMAIL" "$TOKEN" > ~/.netrc ) && chmod 600 ~/.netrc
  unset TOKEN
  ```

- 中でソースを直し、`make check`（整形・vet・lint・テスト）と `make build` を流します。Windows のバイナリも、`make cross` でこのコンテナの中で作れます。作った `.exe` は、ワークスペースのフォルダ（ホストと共有）の `dist/` に出るので、そのまま Windows 側で試せます。

### 5.2 ビルド

```make
# Makefile（抜粋）
BINS     := atc            # atj を作ったら足す
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
VERSION  ?= $(shell git describe --tags --always --dirty)
LDFLAGS  := -s -w -X main.version=$(VERSION)

test:
	go test ./...

build:                          # 今の OS 向け
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/ ./cmd/...

cross:                          # すべての OS 向け（GOOS / GOARCH を変えるだけ）
	@for p in $(PLATFORMS); do for b in $(BINS); do \
	  os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
	    -o dist/$$os-$$arch/$$b$$ext ./cmd/$$b || exit 1; \
	done; done

snapshot:                       # リリースと同じものを手元で（タグなし）
	goreleaser release --snapshot --clean
```

- `go build -o dist/ ./cmd/...` で、`cmd/` の下のバイナリが全部できます。1 つだけなら `./cmd/atc`。
- `-X main.version=...` で、`atc --version` に版を埋め込みます。

### 5.3 リリース

```yaml
# .goreleaser.yaml（抜粋）
version: 2
builds:
  - id: atc
    main: ./cmd/atc
    binary: atc
    env: [CGO_ENABLED=0]
    flags: [-trimpath]
    ldflags: [-s -w -X main.version={{.Version}}]
    goos: [linux, darwin, windows]
    goarch: [amd64, arm64]
  # - id: atj
  #   main: ./cmd/atj
  #   binary: atj
  #   （atc と同じ）
archives:
  - id: atc
    ids: [atc]
    name_template: "atc_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
    formats: [tar.gz]
    format_overrides:
      - goos: windows
        formats: [zip]
checksum:
  name_template: checksums.txt
```

```mermaid
flowchart LR
    B["branch で直す<br/>（版を上げるなら VERSION も）"] --> PR["PR<br/>ci.yml：テスト（3 つの OS）・lint<br/>＋ merge したらどの版を出すか"]
    PR -- merge --> M[main] --> R["release.yml<br/>① ci.yml を呼ぶ"]
    R --> PL{"② VERSION が<br/>どのタグより新しい?"}
    PL -- いいえ --> E[終わり]
    PL -- はい --> T["③ タグ v1.2.3 を打って push"] --> G["④ goreleaser"]
    G --> GH[(GitHub のリリース<br/>atc_1.2.3_linux_amd64.tar.gz<br/>atc_1.2.3_windows_amd64.zip<br/>…・checksums.txt)]
    GH --> RC["rayrc の install<br/>libs/bin/ に入れる"]
```

- 版の正本は、リポジトリの直下の `VERSION`（`1.2.3` の形。Go には pyproject.toml や package.json に当たるものがないため）。上げるのは、branch で `VERSION` を直して main に merge するときだけです。タグを人が打つことはありません。
- 判定は [.github/scripts/release-plan.sh](../.github/scripts/release-plan.sh) です。`VERSION` が `v<数字>.<数字>.<数字>` のどのタグより新しければ、タグを打ってリリースします。上げていなければ何もしません。古ければ警告します。
- タグの push とリリースは、同じ workflow の中で続けて行います。`GITHUB_TOKEN` で push したタグは、ほかの workflow を起こさないためです。
- リリースの前に待つのは、ubuntu・windows のテストと lint だけです。macOS の runner はなかなか空かないことがあるので（2026-12-03 に、10 分近く待って取り消した）、main の macOS のテストは `macos.yml` が別に流し、リリースは待ちません。PR では 3 つの OS を流します。
- **再実行で治ります。** タグを打ったあとでリリースが失敗しても、もう一度流せば（Re-run か workflow_dispatch）、「タグはあるのにリリースがない」を見て、リリースだけを作り直します。
- バイナリに埋め込む版（`main.version`）は、goreleaser がタグから取ります。手元の `make build` は `git describe` です。

- 版は、すべてのバイナリで 1 つにします（タグ `v1.2.3` で、`atc` も `atj` も 1.2.3）。バイナリごとに版を分けるのは、GoReleaser の無料版では手間がかかるうえ、利点が小さいためです。
- アーカイブはバイナリごとに分けます（`atc_…`、`atj_…`）。rayrc は使うものだけを取ってきます。

## 6. rayrc への組み込み

```mermaid
flowchart TB
    subgraph rayrc
        IS["src/80_confluence/install.sh / install.ps1<br/>最新のリリースの atc_*_<os>_<arch> を取って libs/bin/ に入れる"]
        MZ["main.zsh：confluence-import / confluence-export → atc import / atc export"]
        MP["main.ps1：Import-ConfluencePage / Export-ConfluencePage → atc.exe import / export"]
    end
    GH[(atlassian-tools のリリース)] --> IS
```

- 取得は rayrc の決まり（`.claude/rules/bash.md` の取得方法の優先順位の 2 番目：GitHub のリリースから直接）に沿います。
- 入口の関数は、引数をそのまま渡すだけにします。PowerShell の `-Url` のような長い名前は、`atc` の名前（`--url`）に合わせて変わります。スキル create-confluence-page の使い方の説明も、そのときに直します。
- 移す順番

  1. `atc` を作り、[requirement.md の 9 章](requirement.md#9-受け入れの基準)の 1 を通す
  2. 本物の Confluence で 9 章の 2 と 3 を確かめる
  3. rayrc の install と入口を `atc` に替える
  4. シェル版の 4 層（`api` / `page` / `bulk` の `.zsh` と `.ps1`）を消す。`refactoring.md` は歴史として残す

## 7. シェル版から引き継ぐ知識

シェル版を作るときに分かったことのうち、Go 版にも関わるものです。

- **同じスペースの中で、ページのタイトルは重複できない**。親の下に作るとき、同じタイトルが別の場所にあると 400 になる。エラーメッセージで、そのことが分かるようにする。
- **フォルダの ID は、ページの ID と同じように使える**（子の一覧、作るときの親）。
- **BOM**：`page.xhtml` の先頭の U+FEFF は、`<title>` を探す前と、本文を送る前に取り除く。
- **添付の名前は大文字・小文字を区別する**。Go の `map[string]` と `==` は区別するので、そのままでよい（PowerShell ではここで間違えやすかった）。
- **一覧は必ずページ送りをたどる**。添付が 100 件を超えるページもある。
- **フォルダ**（2026-12-01 に、公式の v2 の資料と報告で確かめた）
  - 子の一覧は v2 の `pages/{id}/direct-children`・`folders/{id}/direct-children`。ページ・フォルダ・ホワイトボード・データベース・Smart Link が返る。v1 の子の一覧には、フォルダが出てこない。
  - v2 のフォルダの API は、作成・取得・削除が中心で、**更新（名前の変更）がない**という報告がある（CONFCLOUD-84275）。v2 の資料にも `PUT /folders/{id}` はない。0.1.0 は v1 の `PUT content/{id}`（`type: "folder"`）で名前を変えていたが、v1 は 2026-12-23 に消えた（[requirement.md の 8 章](requirement.md#8-扱わないこと決めていないこと)）。
  - v2 の `POST /pages` で親にフォルダを渡すと失敗した、という報告があった（2024 年）。2026-12-23 に本物で確かめたところ、作れた。
- **シェル版のテストの台本**（PowerShell のモックと、本物の curl.exe をローカルの TCP リスナーに向ける確かめ）は、rayrc のリポジトリには入れていない。どの場合を確かめたかは、[requirement.md の 9 章](requirement.md#9-受け入れの基準)に移した。
