# v1 の content API の削除への対応：どう作るか

[10_requirement.md](10_requirement.md) を、どう形にするかです。[初版の設計](../20261201_initial_commit/20_design.md)からの差分で、ここに書いていないことは初版のままです。

## 1. 方針

- **直すのは ④ `internal/confluence/api` の中だけにする。** 初版の [3.2](../20261201_initial_commit/20_design.md#32--internalconfluenceapi) で「v2 に替えるときは、このパッケージの中だけを直す」と決めていたためです。上の層に見せる型（`Content`・`Child`・`Attachment`）は変えません。
- 例外は 2 つです。
  - フォルダの名前を変えなくなる：`RenameFolder` を消し、③ の `PushFolder` で警告を出す。
  - v2 でページを作るには、スペースのキーではなく数値の ID が要る：`CreatePage` の引数を `spaceID` に替える。
- 使ってよいのは、今の資料（[docs/specs/](../../docs/specs/)）にあって、deprecated でない API だけにします。`convert-ids-to-types` の `folder` は資料の enum にありませんが、本物が返すことを確かめた（10 の 1.1）ので使います。

## 2. ④ `internal/confluence/api`（初版の 3.2 の表を置き換える）

| メソッド | API |
|---|---|
| `Get(id)` | 1. `POST /wiki/api/v2/content/convert-ids-to-types`（`{"contentIds": [id]}`）で種類を知る。<br>2. `page` なら `GET /wiki/api/v2/pages/{id}?body-format=storage`、`folder` なら `GET /wiki/api/v2/folders/{id}`。<br>3. `GET /wiki/api/v2/spaces/{spaceId}` でスペースのキーを取る（Client の中に覚えておく）。<br>ページ・フォルダ以外（ホワイトボードなど）は、`Kind` と `ID` だけを返す（上の層は種類を見て止まるだけなので）。`results` に ID がなければ、「見つからない」のエラーにする |
| `Children(kind, id)` | 変えない（v2 の `direct-children`） |
| `CreateFolder(spaceID, parentID, title)` | 変えない（v2 の `POST folders`） |
| ~~`RenameFolder`~~ | **消す**（v2 に代わりがない。10 の 2.1） |
| `Attachments(id)` | `GET /wiki/api/v2/pages/{id}/attachments?limit=250`（カーソルでページ送り。`PaginateV2`）。`Comment` は `comment`、`MediaType` は `mediaType`、取得先は `downloadLink` |
| `Download(attachment, w)` | 変えない（`GET /wiki{downloadLink}`。v1 の `_links.download` と同じ形で、302 でメディアのホストへ） |
| `UploadAttachment(id, name, data, comment)` | 変えない（v1 の `PUT content/{id}/child/attachment`。v2 に代わりがない） |
| `DeleteAttachment(id)` | `DELETE /wiki/api/v2/attachments/{id}`（`purge` は付けない。ゴミ箱に入るのは今までと同じ） |
| `CreatePage(spaceID, parentID, title, body)` | `POST /wiki/api/v2/pages`（`spaceId`・`status: "current"`・`title`・`parentId`・`body: {representation: "storage", value}`）。**版のメッセージの引数をなくす**（10 の 2.2） |
| `UpdatePage(id, title, version, message, body)` | `PUT /wiki/api/v2/pages/{id}`（`id`・`status: "current"`・`title`・`body`・`version: {number, message}`） |

- **スペースのキー**：`Content.SpaceKey` は `meta.json` の `space` に書くだけです（取り込みでは使わない）。v2 は `spaceId` しか返さないので、`GET spaces/{id}` で直します。1 回の実行で触るスペースはたいてい 1 つなので、Client が `spaceId → key` の表を持ちます。atc は要求を並べて送らないので、表に鍵は掛けません。
- **種類を知る方法**：「`pages/{id}` を試して、404 なら `folders/{id}`」という方法なら、要求は 1〜2 回で済みます。ただ、ページでもフォルダでもない ID だと 2 回とも 404 になり、何なのかが分かりません。`convert-ids-to-types` なら、種類が分かるので、cli の「親 X は whiteboard です」をそのまま出せます。
- **タイトルの重複の 400**：v2 の応答の文言は、本物でまだ確かめていません。`titleClash` は、今までと同じく `already exists` と `exists with the same title` を探します。外れていたら、本物での確かめ（10 の 4）で直します。
- v1 の JSON の型（`v1Content`）は、添付を上げる API の応答を読まないので、要らなくなります。

## 3. ③ `internal/confluence/page`（初版の 3.3 から変わるところ）

```go
func PushFolder(ctx context.Context, c *api.Client, t Target, title string, log io.Writer) (folderID string, err error)
```

- 更新（`Update`）で、タイトルが今と違えば、`log` に次の警告を出して、今のタイトルのまま進みます。`log` が nil なら出しません（`PushOptions.Log` と同じ扱い）。

  ```
  警告：フォルダ <ID> のタイトルは「<今のタイトル>」のままです。「<取り込むタイトル>」にするには、Confluence の画面で変えてください（Confluence の API には、フォルダの名前を変える方法がありません）
  ```

- `Push` は、作るときに `parent.SpaceID` を `CreatePage` に渡します。版のメッセージは、置き換えるときだけ渡します。
- ② bulk は、`PushFolder` に `ImportOptions.Log` を渡します。

## 4. 偽の Confluence（初版の 4 章から変わるところ）

- **消えた v1 は 410 を返します。** 本物と同じ本文（`GoneException: This deprecated endpoint has been removed.`）にします。対象は `GET`・`PUT`・`DELETE content/{id}`、`POST content`、`GET content/{id}/child/attachment` です。410 になるかは、テストで確かめます。
- v1 のうち残すのは、`PUT content/{id}/child/attachment`（上げる）と、添付の中身の取得だけです。
- v2 に足すもの：
  - `GET pages/{id}`（`body-format=storage` のときだけ本文を返す）・`PUT pages/{id}`・`POST pages`（親はページでもフォルダでもよい）。
  - `GET pages/{id}/attachments`（カーソルで 2 件ずつ）・`DELETE attachments/{id}`。
  - `POST content/convert-ids-to-types`（ない ID は `results` に入れない）・`GET spaces/{id}`。
- 決まりは今までと同じです。同じスペースで、同じ種類の同じタイトルを作る・同じタイトルに変えると 400。版が今の版 + 1 でなければ 409。`pages/{フォルダの ID}` と `folders/{ページの ID}` は 404（本物と同じ）。
- v2 の 400 と 409 は、本物と同じく `errors: [{status, code, title, detail}]` の形で返します。

## 5. 作る順番とコミット

| # | コミット | 中身 |
|---|---|---|
| 1 | `docs(confluence): plan the move off removed v1 content endpoints` | この 2 つの文書と、[docs/archive-format.md](../../docs/archive-format.md) の「フォルダのタイトルが違えば名前を変える」を「警告して変えない」にする |
| 2 | `fix(confluence): move off removed v1 content endpoints` | 偽の Confluence・④・③・②、テスト（偽の Confluence だけを先に替えるとテストが落ちるので、1 つのコミットにする） |
| 3 | `chore: bump version to 0.1.1` | `VERSION` |

コミットごとに `make check` を通します。push はしません。
