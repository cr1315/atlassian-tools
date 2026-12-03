// Package cli は atc の ① CLI の層。オプションを読んで確かめ、② bulk に渡す。
//
// 進み具合とエラーは標準エラー出力に出す。標準出力は、のちに機械が読む出力（--json など）のために空けておく。
// 終わり方は 0（成功）、1（失敗）、2（引数の誤り）。
package cli

import (
	"context"
	"fmt"
	"io"
)

// 終わり方。
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

const usage = `atc — Confluence Cloud のページとフォルダを、手元のアーカイブと行き来させる

使い方:
  atc import <アーカイブ>... (-u <URL> | -p <親の URL>) [-t <タイトル>] [-m <版のメッセージ>] [-e <メールアドレス>] [--no-prune]
  atc export <URL>          [-o <出力フォルダ>] [-e <メールアドレス>] [-f] [-r]
  atc export -p <親の URL>  [-o <出力フォルダ>] [-e <メールアドレス>] [-f] [-r]
  atc --version

アーカイブ:
  <ページ ID>_<名前>.page.zip     ページ（本文・図・子）
  <ページ ID>_<名前>.folder.zip   フォルダ（子だけ）

認証:
  ~/.netrc（Windows はホームの _netrc を先に見る。NETRC で場所を変えられる）
  machine <ホスト名> login <メールアドレス> password <API トークン>

詳しくは https://github.com/cr1315/atlassian-tools を参照。
`

// Main は atc の本体。テストからも直接呼べるように、入出力と終わり方を引数と戻り値にしている。
func Main(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	_ = ctx   // import / export の実装で使う
	_ = stdin // 認証の入力で使う
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	case "-v", "--version", "version":
		fmt.Fprintf(stdout, "atc %s\n", version)
		return ExitOK
	case "import", "export":
		fmt.Fprintf(stderr, "atc %s: まだ作っていません\n", args[0])
		return ExitError
	default:
		fmt.Fprintf(stderr, "atc: 知らないコマンドです: %s\n\n%s", args[0], usage)
		return ExitUsage
	}
}
