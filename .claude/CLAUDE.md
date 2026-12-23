# CLAUDE.md

このリポジトリは、Atlassian Cloud を手元のファイルと行き来させるコマンドの集まりです（今は Confluence の `atc` だけ）。

- 何を作るか：[docs/requirement.md](../docs/requirement.md)
- どう作るか：[docs/design.md](../docs/design.md)
- アーカイブの形（AI と人がアーカイブを作るための説明）：[docs/archive-format.md](../docs/archive-format.md)
- Confluence の REST API の資料（v1・v2 の OpenAPI の写し）：[docs/specs/](../docs/specs/)

## よく使うコマンド（dev container の中で）

```bash
make check    # 整形・vet・lint・テスト。コミットの前に必ず通す
make build    # dist/ に今の OS 向け
make cross    # dist/<os>-<arch>/ にすべての OS 向け
```

## 絶対に守ること

- **push しない。** コミットまで。push とタグは人が行う。
- **本物の Atlassian に要求を送らない。** テストは偽の Confluence（`internal/testutil/fakeconfluence`）に向ける。本物での確かめは、人が手で流す。
- **秘密を出さない。** トークンを、引数・ログ・エラーメッセージ・テストの出力に出さない。`Credentials` は `%v` で出しても伏せる。
- **依存を増やさない。** 外部のモジュールは `github.com/spf13/pflag` と `golang.org/x/term` だけ。ほかが要りそうなら相談する。`internal/netrc` は Go 本体から写したもの（依存ではない。直すときは Go の元の実装に合わせる）。
- **層を守る。** 依存は ① cli → ② bulk（と archive）→ ③ page → ④ api → ④ atlassian → netrc の向きだけ（① cli は `.netrc` を読むために netrc も import する）。`archive` を import してよいのは `bulk` だけ。判定（タイトル・入れ先）は `bulk` の DecideTitle・DecideTarget だけで行う。
- **決まりを変えない。** 要件と違う動きが要りそうなら、実装で埋めずに相談する。決まったら、先に [docs/requirement.md](../docs/requirement.md)・[docs/design.md](../docs/design.md) を直してから実装する。
- **使う API は、[docs/specs/](../docs/specs/) の資料にあって、deprecated でないものだけ。** 0.1.0 が使っていた v1 の `content` 系は、2026-12-23 に 410 Gone になった。
- **ついでの改善を混ぜない。** 気づいたことは、GitHub の Issue にして、別の作業にする。
- メッセージ（標準エラー出力）は日本語。コミットのメッセージは英語で、`feat(confluence): …` のような形。

## そのほかの決まり

- テストは表で並べる。
- 版は `VERSION` だけに書く。タグは打たない（main に merge すると、パイプラインが打ってリリースする。[docs/design.md の 5.3](../docs/design.md#53-リリース)）。
- アーカイブの形や取り込みの決まりを変えたら、[docs/archive-format.md](../docs/archive-format.md) も直す。
- **`changelog/<日付>_<作業>/` は作業の記録。** セッションをまたいで作業を続けるための一時的なもので、溜まったら消す。CLAUDE.md・`docs/`・コードのコメントからは参照しない。作業の中で決まったことのうち長く残すものは、`docs/` に書く。
