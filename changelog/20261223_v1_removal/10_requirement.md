# v1 の content API の削除への対応：何を変えるか

Confluence Cloud の REST API v1 のうち、atc が使っていた `content` 系の API が消されました（410 Gone）。atc は、ページもフォルダも読めず、取り込みも書き出しもできません。

この文書は、[初版の要件](../20261201_initial_commit/10_requirement.md)からの差分です。ここに書いていないことは、初版のままです。どう作るかは [20_design.md](20_design.md) にあります。

## 1. 何が起きたか

- 2026-12-23、本物で `atc import -p <フォルダの URL> <アーカイブ>` を流したところ、最初の `GET /wiki/rest/api/content/{id}` が次の応答で止まった。

  ```
  410 Gone
  com.atlassian.confluence.api.service.exceptions.pagesmodes.GoneException: This deprecated endpoint has been removed.
  ```

- Atlassian は、RFC-19（2023-08）で、v2 に代わりのある v1 の API を deprecated にしていた。今の v1 の資料（[docs/specs/atlassian_confluence_swagger.v3.json](../../docs/specs/atlassian_confluence_swagger.v3.json)、2026-12-23 に取得）には、`content/{id}` の GET・PUT・DELETE、`POST content`、`GET content/{id}/child/attachment` がもう載っていない。
- 初版のとき（2026-12-03、初版の [30_plan.md の 0-4](../20261201_initial_commit/30_plan.md#phase-0立ち上げ)）は、v1 でフォルダを読めていた。なので、この 3 週間のうちに消されたことになる。

### 1.1 本物で確かめたこと（2026-12-23）

作者の PC から、確認用のスクリプトで流した。書き込みの API には、わざと通らない要求（版 0、ない ID、スペースなし）を送り、410（消えた）か、それ以外（生きている）かで見分けた。

| atc の操作 | v1 | v2 |
|---|---|---|
| ページ・フォルダを読む | `GET content/{id}` は **410**（ページもフォルダも） | `GET pages/{id}?body-format=storage` は 200（`body.storage`・`version`・`spaceId` がある）。`GET folders/{id}` も 200 |
| ID から種類を知る | （v1 では `GET content/{id}` の `type`） | `POST content/convert-ids-to-types` は 200。ページは `page`、フォルダは `folder` を返す（資料の enum には `folder` がないが、本物は返す） |
| スペースのキー | （v1 では `expand=space`） | `GET spaces/{id}` の `key` |
| ページを作る | `POST content` は **410** | `POST pages` は 200。`parentId` にフォルダの ID を渡すと、フォルダの下にできる（`parentType: folder`） |
| ページを更新する | `PUT content/{id}` は **410** | `PUT pages/{id}` は 200。同じ版をもう一度送ると 409 |
| フォルダの名前を変える | `PUT content/{id}` は **410** | 資料にない。`PUT folders/{id}` を送ると、404・405 ではなく 400（`body: body is required`）が返る |
| 添付の一覧 | `GET content/{id}/child/attachment` は **410** | `GET pages/{id}/attachments` は 200。`comment`（atc の印 `sha256:` も入っている）・`mediaType`・`downloadLink`（v1 の `_links.download` と同じ形）・`_links.next` がある |
| 添付を消す | `DELETE content/{添付 ID}` は **410** | `DELETE attachments/{id}` は生きている（ない ID で 404） |
| 添付を上げる | `PUT content/{id}/child/attachment` は**生きている**（ファイルなしで「file がない」の 500） | 上げる API はない |
| 添付の中身を取る | `_links.download` は生きている（資料にもある） | — |

- `v2 の pages/{フォルダの ID}` も `folders/{ページの ID}` も 404 だった。

## 2. 変わること

### 2.1 フォルダの名前は変えない（警告にする）

初版の [3.3](../20261201_initial_commit/10_requirement.md#33-取り込みimport) では、「今あるフォルダのタイトルが違えば、v1 の PUT で変える」としていた。これを次のように変える。

- 今あるフォルダのタイトルが、取り込むタイトルと違えば、**警告を出して、今のタイトルのまま進む**。子の取り込みは続ける。名前は、人が Confluence の画面で変える。
- 同じなら、今までと同じく何も送らない。

理由：
- v1 の PUT は消えた（410）。v2 の資料に、フォルダを更新する API はない。
- `PUT folders/{id}` は 400 を返すので、資料にない受け口があるのかもしれない。ただ、資料にない API に頼ると、今回のように突然消えたときにまた壊れるので、使わない。

見送った案：`-f` で、フォルダを消して作り直す。中身を退避して作り直すことになり、ID・リンク・権限も変わってしまう。重いわりに得るものが少ない。

### 2.2 ページを作るときは、版のメッセージを送らない

v2 の `POST pages` には、版のメッセージを渡す欄がない。

- そこで、ページを作るときは、`-m`（と決まった文言）を送らない。版 1 は「作った」ことそのものなので、メッセージがなくても困らない。
- 本文を置き換えるとき（版 + 1）は、今までと同じく `-m` を送る。初版の 3.3 の「版」の決まりは、置き換えのときのことなので、変わらない。
- これまでの v1 の作り方では、作るときもメッセージを送っていた。

### 2.3 変わらないこと

- コマンド・オプション・アーカイブの形・`meta.json` は変えない。`meta.json` の `space` は、今までと同じく**スペースのキー**（v2 は数値の ID しか返さないので、1 回多く問い合わせてキーに直す）。
- 当て方（DecideTitle・DecideTarget）は変えない。

### 2.4 版

`VERSION` を 0.1.0 から 0.1.1 に上げる。

## 3. 初版の要件で置き換わるところ

| 初版の場所 | 初版の決まり | 新しい決まり |
|---|---|---|
| [3.3 取り込み](../20261201_initial_commit/10_requirement.md#33-取り込みimport) の「フォルダ」 | タイトルが違えば v1 の PUT で変える | 警告して、変えない（2.1） |
| [4.3](../20261201_initial_commit/10_requirement.md#43-ページとフォルダ) の表の「REST API」 | ページは v1 の `content`。フォルダは、作るのは v2、読む・名前を変えるのは v1 | ページもフォルダも v2（読む・作る・更新する・子の一覧）。フォルダの名前を変える API はない。v1 は、添付を上げることと中身を取ることだけ |
| 4.3 の「フォルダの ID は、v1 の子の一覧と `ancestors` で使える」 | （シェル版で確かめた） | v1 側は消えた。v2 の `POST pages` の `parentId` にフォルダの ID を渡せる（1.1） |
| 4.3 の「v1 の `GET content/{id}` はフォルダも読める」 | （2026-12-03 に確かめた） | 2026-12-23 には 410 |
| [8 章](../20261201_initial_commit/10_requirement.md#8-扱わないこと決めていないこと)の「REST API の版」 | v1（ページ）。フォルダの作成と子の一覧だけ v2 | v2。添付を上げることと中身を取ることだけ v1（v2 に代わりがない） |
| 8 章の「フォルダのタイトルの変更」 | 変える（v1 の PUT） | 変えない。警告（2.1） |
| 8 章の「フォルダの名前を変えたときの重複」 | atc では調べない | 名前を変えないので、要らない |

## 4. 受け入れの基準

- 偽の Confluence は、消えた v1 の API に 410 を返す。atc がそれらを使わないことを、テストで確かめる。
- フォルダのタイトルが違うとき、警告を出し、名前を変えずに子の取り込みを続けることを、テストで確かめる。
- 本物での確かめ（人が手で流す）：初版の [9 章](../20261201_initial_commit/10_requirement.md#9-受け入れの基準)の 2 と 3（往復）を流し直す。加えて、フォルダのタイトルが違うときに警告が出ることを見る。
