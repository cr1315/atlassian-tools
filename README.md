# atlassian-tools

Atlassian Cloud（今は Confluence）のページとフォルダを、手元のアーカイブと行き来させる小さなコマンドです。

| バイナリ | 製品 | 状態 |
|---|---|---|
| `atc` | Confluence | 0.1.0 の準備中（本物での確かめ待ち） |
| `atj` | Jira | 予定 |

```bash
atc export -r <ページの URL>                        # ページと子孫を <ID>_<タイトル>.page.zip に
atc import -u <ページの URL> 330137615_promote.page.zip   # そのページを更新（子は children/ の中から）
atc import -p <親の URL> sonar.page.zip
```

認証は `~/.netrc`（Windows は `%USERPROFILE%\_netrc` も見る。`NETRC` で場所を変えられる）です。

```
machine example.atlassian.net
  login me@example.com
  password <API トークン>
```

アーカイブは 2 種類です。子は、親のアーカイブの中の `children/` に入れます。作り方（AI に作ってもらうときも）は [docs/archive-format.md](docs/archive-format.md) にあります。

```
<ID>_<名前>.page.zip     page.xhtml（先頭の <title> がタイトル）・page.json・図・children/
<ID>_<名前>.folder.zip   folder.json・children/
```

## 開発

VS Code の dev container で開きます（GOPATH もキャッシュもコンテナの中。ホストに `~/go` を作らない）。

```bash
make help
```

リリースは、branch で `VERSION` を上げて main に merge すると、パイプラインがタグ `v<VERSION>` を打って作ります（[20_design.md の 5.3](changelog/20261201_initial_commit/20_design.md#53-リリース)）。

要件・設計・作る順番は [changelog/20261201_initial_commit/](changelog/20261201_initial_commit/) にあります（作業の記録。利用者向けの文書は、のちに `docs/` に置く）。
