# CLAUDE.md

このリポジトリは、Atlassian Cloud を手元のファイルと行き来させるコマンドの集まりです（今は Confluence の `atc` だけ）。

- 何を作るか：[10_requirement.md](../changelog/20261201_initial_commit/10_requirement.md)
- どう作るか：[20_design.md](../changelog/20261201_initial_commit/20_design.md)
- 作る順番と、絶対に守ること：[30_plan.md](../changelog/20261201_initial_commit/30_plan.md)（作業を始める前に、必ず 0 章を読む）

## よく使うコマンド（dev container の中で）

```bash
make check    # 整形・vet・lint・テスト。コミットの前に必ず通す
make build    # dist/ に今の OS 向け
make cross    # dist/<os>-<arch>/ にすべての OS 向け
```

## 決まり（短く）

- push しない。本物の Atlassian に要求を送らない。秘密を出さない。依存を増やさない（[30_plan.md の 0 章](../changelog/20261201_initial_commit/30_plan.md#0-絶対に守ること)）。
- 層の向き：cli → bulk（archive）→ page → api → atlassian → netrc。netrc は Go 本体から写したもの（直すときは Go の元の実装に合わせる）。判定は bulk の DecideTitle・DecideTarget だけ。
- 要件と違う動きが要りそうなら、実装で埋めずに聞く。決まったら、先に [10_requirement.md](../changelog/20261201_initial_commit/10_requirement.md)・[20_design.md](../changelog/20261201_initial_commit/20_design.md) を直す。
- テストは表で並べる。偽の Confluence は internal/testutil/fakeconfluence。
- メッセージは日本語、コミットのメッセージは英語（`feat(confluence): …`）。
- 版は `VERSION` だけに書く。タグは打たない（main に merge すると、パイプラインが打ってリリースする。[20_design.md の 5.3](../changelog/20261201_initial_commit/20_design.md#53-リリース)）。
- アーカイブの形や取り込みの決まりを変えたら、[docs/archive-format.md](../docs/archive-format.md)（AI がアーカイブを作るときの説明）も直す。
