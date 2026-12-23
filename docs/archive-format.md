# アーカイブの作り方（.page.zip / .folder.zip）

`atc import` に渡すアーカイブの形を説明します。会話の内容を Confluence のページにまとめて `.page.zip` を作る AI と、それを自分で作る人のための文書です。

- この文書の決まりを守ったアーカイブは、`atc import` でそのまま Confluence に入ります。
- `atc export` で書き出したアーカイブも同じ形です。書き出したものを直して取り込み直すこともできます。
- 決まりの正本は [requirement.md の 4 章](requirement.md#4-形式)です。この文書と食い違ったら、そちらが正です。

## 1. 全体の流れ

```mermaid
flowchart LR
    A[会話の内容] --> B["page.xhtml<br/>（ストレージ形式）"]
    A --> C[図・添付のファイル]
    B & C --> Z["<名前>.page.zip<br/>子のアーカイブも中に"]
    Z -- "atc import -p <親の URL> -r" --> CF[(Confluence)]
    CF -- "atc export -u <URL> -r" --> Z
```

1. 本文を `page.xhtml` に、Confluence の**ストレージ形式**（XHTML）で書く。先頭の 1 行は `<title>ページのタイトル</title>`。
2. 本文が参照する図を、`page.xhtml` と同じフォルダに置く。
3. 子ページがあれば、子のアーカイブを先に作って、`page.xhtml` と同じ所に置く。
4. zip にして、名前を `<名前>.page.zip` にする。
5. `atc import -p <親のページかフォルダの URL> -r <アーカイブ>` で取り込む（子があるなら `-r` が要る。なければ一番上だけ）。

## 2. アーカイブの種類と名前

| 名前 | 中身 |
|---|---|
| `<名前>.page.zip` | ページ 1 枚（`page.xhtml`・図・`meta.json`）と、その子 |
| `<名前>.folder.zip` | Confluence のフォルダ 1 つ（`meta.json`）と、その子。本文はない |

- 種類は、名前の**二重の拡張子**で決まります（`.tar.gz` と同じ考え方）。大文字・小文字は区別しません（`.PAGE.ZIP` でもよい）。
- **ただの `.zip` は受け付けません。** 必ず `.page.zip` か `.folder.zip` にします。
- 名前の先頭に `<数字>_` を付けてよいです（`01_手順.page.zip`、`330137615_promote.page.zip`）。
  - この数字は、**ページ ID としては読みません。** 入れ先を決めるのは `-u`・`-p` と、`meta.json` の `id` です（8 章）。
  - 子のアーカイブでは、並び順の番号として使えます（`01_`・`02_`。6 章）。
  - `atc export` は `<ページ ID>_<タイトル>` の形で書き出します。
- 名前から拡張子と先頭の `<数字>_` を除いた部分は、タイトルの最後の候補になります（8.1）。`01_手順.page.zip` なら「手順」。

## 3. 中の配置

```
01_手順.page.zip
├── page.xhtml          本文。先頭の 1 行が <title>（必須。ちょうど 1 つ）
├── meta.json           書き出したときの情報（新しく作るときは要らない）
├── 構成図.png          本文が参照する図・添付
├── 設定例.yaml
├── 01_準備.page.zip    子のアーカイブ（アーカイブのまま、page.xhtml と同じ所に置く）
├── 02_資料.folder.zip
│   ├── meta.json
│   └── 01_用語.page.zip  孫は、子のアーカイブの中
└── 03_後片付け.page.zip
```

子のための決まった名前のフォルダはありません。種類は二重の拡張子で決まるので、名前が `.page.zip`・`.folder.zip` で終わるファイルが子です。

- **`children/` のようなフォルダに子を入れません**（0.1.0 より前の形）。そこにある子のアーカイブは、警告して無視されます。親のページは書き込まれるので、子のないページが Confluence に残ります。

| 決まり | 中身 |
|---|---|
| `page.xhtml` の場所 | zip の直下か、直下のフォルダ 1 つの中（`X/page.xhtml`）。そのフォルダが「ページのフォルダ」になる。2 段以上深いところは数えない |
| `page.xhtml` の数 | `.page.zip` にはちょうど 1 つ。0 個も 2 個も止まる |
| `.folder.zip` | `page.xhtml` があれば止まる（種類の取り違え） |
| 子の場所 | ページのフォルダの直下（`page.xhtml` と同じ所）。名前が `.page.zip`・`.folder.zip` で終わるファイルが子で、添付としては上げない |
| 深いところのアーカイブ | ページのフォルダの下のフォルダの中にあるアーカイブは、子として読まない（警告して無視する。親は書き込まれる） |
| 子と区別できない添付 | 名前が `.page.zip`・`.folder.zip` で終わる添付は扱えない（書き出すときに止まる） |
| 図の場所 | ページのフォルダの直下（`page.xhtml` と同じ所）。サブフォルダの中は参照できない |
| 中の名前の文字コード | UTF-8。Windows のエクスプローラーで作った zip（名前が CP932）は止まる |
| 止まる名前 | zip の外に出る名前（`../`、絶対パス、`C:\`）、`:` を含む名前（どの OS でも）、シンボリックリンク、同じ名前が 2 つ |
| ページのフォルダの外のファイル | 警告して無視する（`X/page.xhtml` のときの、直下の `README.txt` など） |

## 4. page.xhtml

### 4.1 先頭の `<title>` の行

```xml
<title>ページのタイトル</title>
<p>ここから下が本文（ストレージ形式）</p>
```

- 先頭の `<title>…</title>` がタイトルの場所です。前に BOM と空白があってもよく、属性も書けます（`<title lang="ja">`）。
- **取り込むとき、この行は必ず本文から取り除かれます**（直後の改行 1 つも一緒に）。タイトルとして使わなかったとき（`-t` があるときなど）も同じです。
- 中の文字は、`&amp; &lt; &gt; &quot; &apos;` と数値の参照（`&#12354;`）を戻し、空白の続きを 1 つに詰めて読みます。ほかの名前の参照（`&nbsp;` など）は戻さず、そのまま残します。
- タイトルに `& < > " '` を含むときは、`&amp; &lt; &gt; &quot; &#39;` と書きます。
- `<title></title>`（空）なら、次の候補（`meta.json` の `title`、アーカイブの名前）を使います。
- **先頭の `<h1>` はタイトルとして読みません。** 本文の見出しとして、そのまま残ります。
- 同じスペースの中で、ページのタイトルは重複できません（Confluence の決まり）。新しいページには、スペースの中で一意なタイトルを付けます。

### 4.2 本文はストレージ形式（XHTML）

本文は、Confluence の REST API の `body.storage.value` そのものです。Markdown ではありません。

- **XHTML の決まりを守ります。** タグは必ず閉じ、空の要素は `<br />` `<hr />` のように自分で閉じます。属性は `"` で囲みます。
- `<html>` `<head>` `<body>` は書きません（本文の断片だけを書く）。
- `&` `<` `>` は、文字としては `&amp;` `&lt;` `&gt;` と書きます。改行しない空白は `&nbsp;` より `&#160;` が安全です。
- `<script>` や `style` 属性は使いません（Confluence が落とすか、表示が崩れます）。
- 本文は丸ごと置き換わります（8.3）。今のページに足すのではありません。

### 4.3 よく使う要素

| 書きたいもの | ストレージ形式 |
|---|---|
| 段落 | `<p>文</p>` |
| 見出し | `<h2>見出し</h2>`（`h1`〜`h6`。ページのタイトルがあるので、本文は `h2` から始めることが多い） |
| 太字・斜体・下線・取り消し | `<strong>` `<em>` `<u>` `<s>` |
| 行の中のコード | `<code>kubectl get pods</code>` |
| 箇条書き | `<ul><li><p>項目</p></li></ul>`（`<li>` の中は `<p>` でも文字だけでもよい） |
| 番号付き | `<ol><li>手順 1</li><li>手順 2</li></ol>` |
| 外へのリンク | `<a href="https://example.com/">表示</a>` |
| 改行・区切り線 | `<br />` `<hr />` |
| 引用 | `<blockquote><p>引用</p></blockquote>` |
| 表 | 下の例 |

```xml
<table>
  <tbody>
    <tr><th><p>項目</p></th><th><p>値</p></th></tr>
    <tr><td><p>リージョン</p></td><td><p>ap-northeast-1</p></td></tr>
  </tbody>
</table>
```

### 4.4 マクロ

マクロは `<ac:structured-macro ac:name="…">` で書きます。`ac:macro-id` は書かなくてよいです（Confluence が最初の保存で足します）。

**コード**（`language` は `bash` `python` `go` `java` `sql` `yaml` `json` `xml` `powershell` など）

```xml
<ac:structured-macro ac:name="code">
  <ac:parameter ac:name="language">bash</ac:parameter>
  <ac:parameter ac:name="title">確かめ方</ac:parameter>
  <ac:parameter ac:name="linenumbers">true</ac:parameter>
  <ac:plain-text-body><![CDATA[curl -sS https://example.com/health | jq .]]></ac:plain-text-body>
</ac:structured-macro>
```

- コードは `<![CDATA[ … ]]>` の中に、エスケープせずにそのまま書きます（`<` `&` もそのまま）。
- コードの中に `]]>` があるときだけ、`]]]]><![CDATA[>` と書いて CDATA を分けます。

**情報・注意・警告・ヒントのパネル**（`info` `note` `warning` `tip`）

```xml
<ac:structured-macro ac:name="warning">
  <ac:parameter ac:name="title">本番では流さない</ac:parameter>
  <ac:rich-text-body><p>この手順は検証環境だけで使います。</p></ac:rich-text-body>
</ac:structured-macro>
```

**折りたたみ**

```xml
<ac:structured-macro ac:name="expand">
  <ac:parameter ac:name="title">ログの全文</ac:parameter>
  <ac:rich-text-body><p>…</p></ac:rich-text-body>
</ac:structured-macro>
```

**目次**

```xml
<ac:structured-macro ac:name="toc" />
```

この章のマクロ（`code`・`info`・`warning`・`expand`・`toc`）と、11 章の例の書き方は、`atc` で本物の Confluence に取り込み、マクロが落ちないことを確かめています（2026-12-03）。

### 4.5 図と添付

```xml
<ac:image ac:width="600"><ri:attachment ri:filename="構成図.png" /></ac:image>
<p><ac:link><ri:attachment ri:filename="設定例.yaml" /></ac:link></p>
```

- 図・添付は `<ri:attachment ri:filename="ファイル名" />` で参照します。**`ri:filename` を `ri:attachment` の最初の属性にします**（`atc` はこの並びで参照を探します）。
- 参照したファイルは、ページのフォルダの直下に、**同じ名前**で置きます。
  - 名前の大文字・小文字は区別します（`A.png` と `a.png` は別の添付）。
  - 名前に `&` を含むときは、属性の中では `&amp;` と書きます（`ri:filename="A &amp; B.png"` → ファイル `A & B.png`）。
  - 名前に日本語・空白・`;` `,` を含んでもよいです。`/` `\` は使えません。`page.xhtml` `meta.json` という名前と、`.page.zip`・`.folder.zip` で終わる名前（子と区別できない）も使えません。
  - `:` は使えません。zip の中の名前に `:` があると、どの OS でも取り込みが止まります（ドライブの指定と区別できないため）。
  - Windows でも扱うなら、`* ? " < > |` も使いません。
- **参照したファイルが 1 つでも足りなければ、何も書き込まずに止まります。**
- **上げるのは、本文が参照しているファイルだけです。** ページのフォルダにあっても、参照していないファイルは上げません。
- 図は PNG・SVG・JPEG がよいです。draw.io の図は、PNG か SVG に書き出したものを置きます（draw.io のマクロは、プラグインがないと表示されません）。
- Mermaid は Confluence で描かれません。図にするなら、画像にして置きます。

### 4.6 ほかのページへのリンク

```xml
<ac:link>
  <ri:page ri:content-title="用語" />
  <ac:plain-text-link-body><![CDATA[用語の一覧]]></ac:plain-text-link-body>
</ac:link>
```

- 同じスペースのページは、タイトルで指せます。別のスペースなら `ri:space-key="KEY"` も付けます。
- **ほかのページの添付を指す書き方**（`<ri:attachment ri:filename="x.png"><ri:page … /></ri:attachment>`）は避けます。`atc` はその図も手元にあることを求めるので、図が足りないとして止まります。

## 5. meta.json

ページもフォルダも、同じ `meta.json` という名前です。**新しく作るときには要りません。** 書き出したアーカイブにはあるので、直して取り込み直すときは残しておきます。

ページの `meta.json`（`atc export` が書く）

```json
{
  "type": "page",
  "id": "330137615",
  "title": "手順",
  "version": 12,
  "space": "NF",
  "site": "https://example.atlassian.net",
  "exportedAt": "2026-12-03T10:20:30",
  "attachments": [{ "title": "構成図.png", "mediaType": "image/png", "comment": "sha256:…" }],
  "children": [{ "id": "330137700", "title": "準備", "type": "page" }]
}
```

フォルダの `meta.json`（`version` と `attachments` はない）

```json
{ "type": "folder", "id": "330137800", "title": "資料", "space": "NF", "site": "https://example.atlassian.net", "exportedAt": "…", "children": [] }
```

- 取り込むときに読むのは `type`・`title`・`site`・`id`・`children` だけです。ほかは知らせるための情報です。
- `type` は `page` か `folder` です。アーカイブの拡張子と違えば、何も書かずに止まります（種類の取り違え）。書くなら、拡張子と合わせます。
- `site` と `id` があり、そのページが `-p` の親の直下にあれば、タイトルを変えていても同じページに当たります（8.2）。
- AI が新しく作るときは、`id` を**作らない**でください。なければ、タイトルで当たるか、新しく作ります。
- `children` は子の並び順です（6 章）。

## 6. 子と並び順

- 子は、親のアーカイブの**中**に、`page.xhtml` と並べて、アーカイブのまま入れます（展開しない）。孫は、子のアーカイブの中です。
- `-r` を付けて取り込むと、子は親のページ（フォルダ）の直下に入ります。孫から下も同じです。`-r` がなければ、子は取り込みません（その数を知らせます）。
- 取り込む順番が、Confluence での並びになります。
  1. 親の `meta.json` に `children` があれば、その順。`children` の `id`・`type` と、子のアーカイブの名前の先頭の数字・種類を突き合わせます（書き出したもののとき）。
  2. 書いていないものは、その後ろに**名前の順**。新しく作るときは `01_`・`02_` のように番号を付ければ、その順に並びます。
- `-t` は一番上のアーカイブにだけ効きます。子のタイトルは、それぞれの `<title>` などで決まります。

## 7. フォルダ（.folder.zip）

本文の要らない、目次だけの階層に使います。説明を書きたい階層はページにします。

```
02_資料.folder.zip
├── meta.json           なくてもよい（タイトルは名前から）
└── 01_用語.page.zip
```

- フォルダには本文・図・版のメッセージがありません。取り込むのはタイトルと子だけです。
- タイトルは `meta.json` の `title`、なければ名前（`02_資料` → 「資料」）。
- 今あるフォルダのタイトルが違っても、名前は変えません。警告を出し、今のタイトルのまま子を取り込みます（Confluence の API には、フォルダの名前を変える方法がないため）。名前は、Confluence の画面で変えてください。
- 同じスペースの中で、フォルダのタイトルも重複できません（ページとフォルダは同じタイトルでもよい）。

## 8. 取り込むと何が起きるか

```bash
atc import -p <親の URL> [-r] <アーカイブ|フォルダ|パターン>...   # 親の直下に入れる（作るか、当たれば更新）
atc import -u <URL>      [-r] <アーカイブ>                      # そのページ（フォルダ）を更新
#   -r 中の子・孫も取り込む  -t <タイトル>  -m <版のメッセージ>  --no-prune  -e <メールアドレス>
```

URL はブラウザーのアドレス欄のもの（`…/pages/<数字>/…` か `…/folder/<数字>`）です。ID だけや、短縮 URL（`/wiki/x/…`）は使えません。

取り込むものは、アーカイブのファイルのほか、フォルダ（直下の `.page.zip`・`.folder.zip` をすべて。名前の順）と、パターン（`*.page.zip`。PowerShell でも atc が展開する）でも指定できます。

### 8.1 タイトル

上から順に、最初に見つかったもの。

1. `-t`
2. `page.xhtml` の先頭の `<title>` の文字（空なら次へ。フォルダにはない）
3. `meta.json` の `title`
4. `-u` なら今のタイトルのまま。`-p` ならアーカイブの名前（拡張子と、先頭の `<数字>_` を除く）

### 8.2 入れ先（`-p` と子）

上から順に、最初に当たったもの。

1. `meta.json` の `site` が同じで、その `id` のもの（同じ種類）が親の直下にあれば、それを更新（タイトルを変えても同じもの）
2. 親の直下に、**同じ種類**（ページかフォルダ）で同じタイトルのものがあれば、それを更新
3. どちらもなければ、親の下に作る

- ページとフォルダは、同じタイトルでも取り違えません。
- 親の直下でないところに同じタイトルのページがあると、作るときに Confluence が断ります（「同じスペースに、同じタイトルのページがあります」）。

### 8.3 本文と版

- 本文は `page.xhtml`（先頭の `<title>` の行を除く）で丸ごと置き換え、版を 1 つ上げます。版のメッセージは `-m`（なければ `atc import`）。
- 新しく作るページ（版 1）には、版のメッセージが付きません（Confluence の v2 の API に、作るときにメッセージを渡す欄がない）。
- 本文が同じでも、今は毎回版を上げます。
- Confluence は最初の保存で本文を整え直します（`ac:macro-id`・`ac:schema-version`・`ri:version-at-save` を足す、`&#160;` を `&nbsp;` にする、など）。手で書いた `page.xhtml` と、書き出したものが少し違うのはそのためです。書き出したものを取り込み直しても、本文はふつう変わりません。
- ただし、**同じ木の中のページへのリンク**（`<ri:page …/>`）は、Confluence が保存したときのリンク先の版（`ri:version-at-save`）を書き込みます。木を取り込むと、親を保存したあとで子の版が上がるので、往復するたびにこの数字が 1 つずれます。表示には効きません。

### 8.4 図

1. 本文が参照する図がそろっているかを、**書き込む前に**確かめる。足りなければ、何も書かずに止まる。
2. 同じ名前で、同じ印（`sha256:<中身のハッシュ>`。添付のコメント）の添付があれば上げない。それ以外は上げて、コメントに印を付ける（同じ名前があれば新しい版になる）。
3. `--no-prune` がなければ、印の付いた添付のうち、本文が参照しなくなったものを消す。**印のない添付（人が画面から上げたもの）は消さない。**

### 8.5 何度流しても

- 同じアーカイブをもう一度取り込んでも、新しいページはできず、変わっていない図は上げません。
- 途中で失敗しても巻き戻しません。直してもう一度流せば、ID かタイトルで当たって続きから更新されます。

## 9. zip の作り方

子のアーカイブを先に作り（葉から）、親のページのフォルダ（`page.xhtml` と同じ所）に置いてから、親を zip にします。zip の**中の名前が UTF-8** になる道具を使います。

**bash（Linux・macOS・WSL）**：ページのフォルダの中で、中身だけを zip にします。

```bash
cd 01_手順/                         # page.xhtml・図・子のアーカイブのあるフォルダ
zip -r ../01_手順.page.zip .
```

**Python**（どこでも。UTF-8 の名前になる）

```python
import pathlib, zipfile

def pack(src: str, out: str) -> None:
    src_dir = pathlib.Path(src)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for p in sorted(src_dir.rglob("*")):
            if p.is_file():
                z.write(p, p.relative_to(src_dir).as_posix())

pack("01_手順", "01_手順.page.zip")
```

**PowerShell**（Windows）

```powershell
Compress-Archive -Path .\01_手順\* -DestinationPath .\01_手順.page.zip
```

- **エクスプローラーの「圧縮（zip 形式）フォルダーに送る」は使いません。** 中の名前が CP932 になることがあり、`atc` が止めます。
- `-Path` は `フォルダ\*`（中身）にします。フォルダごと入れた形（`01_手順/page.xhtml`）でも読めますが、中身だけの方が素直です。

## 10. AI への頼み方と、確かめること

AI に作ってもらうときは、この文書を渡し、次のことを守ってもらいます。

- 1 枚のページは、1 つのフォルダ（`page.xhtml` と図）にまとめ、`<番号>_<名前>.page.zip` にする。
- `page.xhtml` の 1 行目は `<title>…</title>`。本文はストレージ形式で、Markdown を混ぜない。
- 図は `ri:filename` を最初の属性にして参照し、同じ名前のファイルを置く。
- 子ページは、番号付きのアーカイブにして、親の `page.xhtml` と同じ所に入れる（`children/` などのフォルダは作らない）。
- 親に本文があるなら `.page.zip`。本文のない入れ物だけにしたいときだけ `.folder.zip`（フォルダには本文も図も入らない）。
- 新しく作るときは `meta.json` を作らない（`id` を作らない）。直すときは、書き出した `meta.json` を残す。
- 図・添付の名前を `.page.zip`・`.folder.zip` で終わらせない。

取り込む前に確かめること。

- [ ] 名前が `.page.zip` か `.folder.zip` で終わっている
- [ ] `page.xhtml` がちょうど 1 つあり、1 行目が `<title>…</title>`
- [ ] タイトルが、スペースの中で、ほかのページと重ならない
- [ ] タグが閉じていて、`<br />` などが自分で閉じている
- [ ] `ri:filename` の名前のファイルが、すべてページのフォルダにある（大文字・小文字も同じ）
- [ ] 子のアーカイブが `page.xhtml` と同じ所にあり（`children/` などのフォルダの中ではない）、名前が `.page.zip`・`.folder.zip` で終わる（図はそう終わらない）
- [ ] 図・添付の名前に `:` がない
- [ ] zip の中の名前が UTF-8

## 11. 例

会話の内容を、親 1 枚・子 2 枚にまとめた例です。

```
10_検証環境の作り方.page.zip
├── page.xhtml
├── 構成図.png
├── 01_準備.page.zip          （page.xhtml だけ）
└── 02_後片付け.page.zip      （page.xhtml だけ）
```

`page.xhtml`（親）

```xml
<title>検証環境の作り方</title>
<ac:structured-macro ac:name="toc" />
<h2>目的</h2>
<p>新しいリージョンで、検証環境を 30 分で立ち上げる手順をまとめます。</p>
<ac:structured-macro ac:name="info">
  <ac:rich-text-body><p>準備と後片付けは、子のページにあります。</p></ac:rich-text-body>
</ac:structured-macro>
<h2>構成</h2>
<ac:image ac:width="640"><ri:attachment ri:filename="構成図.png" /></ac:image>
<h2>手順</h2>
<ol>
  <li><p>変数を設定する。</p></li>
  <li><p>適用する。</p>
    <ac:structured-macro ac:name="code">
      <ac:parameter ac:name="language">bash</ac:parameter>
      <ac:plain-text-body><![CDATA[terraform -chdir=envs/verify apply -var "region=ap-northeast-3"]]></ac:plain-text-body>
    </ac:structured-macro>
  </li>
</ol>
<table>
  <tbody>
    <tr><th><p>項目</p></th><th><p>値</p></th></tr>
    <tr><td><p>リージョン</p></td><td><p><code>ap-northeast-3</code></p></td></tr>
  </tbody>
</table>
```

`01_準備.page.zip` の `page.xhtml`

```xml
<title>検証環境の作り方：準備</title>
<ul>
  <li><p>AWS の権限（<code>PowerUserAccess</code>）</p></li>
  <li><p>Terraform 1.9 以上</p></li>
</ul>
```

取り込み（親の URL の下に、3 枚が作られる。もう一度流すと、3 枚とも更新になる）

```bash
atc import -p 'https://example.atlassian.net/wiki/spaces/NF/pages/330137615/検証' -r 10_検証環境の作り方.page.zip
```
