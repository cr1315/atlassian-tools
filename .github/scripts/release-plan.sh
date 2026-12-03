#!/usr/bin/env bash
# VERSION の版をリリースするかを決める（release.yml と ci.yml から呼ぶ）。
#
#   VERSION が、リモートのどのタグ（v<数字>.<数字>.<数字>）より新しい → タグを打ってリリースする
#   タグ v<VERSION> はあるが、GitHub のリリースがない               → リリースだけ作り直す（前の失敗から治す）
#   タグもリリースもある                                            → 何もしない（版を上げていない変更）
#   VERSION が最新のタグより古い                                    → 何もしない（警告）
#
# 結果は $GITHUB_OUTPUT（なければ標準出力）に version・tag・release・create_tag を書く。
# 使い方: release-plan.sh [VERSION のファイル]。git のタグは呼ぶ前に取ってくる（checkout の fetch-depth: 0）。
# gh は GH_TOKEN で GitHub のリリースを見る。
set -euo pipefail

file=${1:-VERSION}
version=$(tr -d '[:space:]' < "$file")
if ! [[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "::error file=$file::版の形が違います（<数字>.<数字>.<数字>）: '$version'"
  exit 1
fi
tag="v$version"
latest=$(git tag -l 'v*' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sed 's/^v//' | sort -V | tail -n 1 || true)

release=false
create_tag=false
if git rev-parse -q --verify "refs/tags/$tag" > /dev/null; then
  if gh release view "$tag" > /dev/null 2>&1; then
    echo "::notice::$tag はリリース済みです（VERSION を上げていないので、リリースしません）"
  else
    release=true
    echo "::notice::$tag のタグはありますが、リリースがありません。リリースを作り直します"
  fi
elif [[ -z $latest || $(printf '%s\n%s\n' "$latest" "$version" | sort -V | tail -n 1) == "$version" ]]; then
  release=true
  create_tag=true
  echo "::notice::$tag をリリースします（いままでの最新: ${latest:+v}${latest:-なし}）"
else
  echo "::warning file=$file::VERSION（$version）が、最新のタグ（v$latest）より古いので、リリースしません"
fi

{
  echo "version=$version"
  echo "tag=$tag"
  echo "release=$release"
  echo "create_tag=$create_tag"
} >> "${GITHUB_OUTPUT:-/dev/stdout}"
