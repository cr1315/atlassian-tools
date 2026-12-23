// Package cli は atc の ① CLI の層。オプションを読んで確かめ、② bulk に渡す。
//
// 進み具合とエラーは標準エラー出力に出す。標準出力は、のちに機械が読む出力（--json など）のために空けておく。
// 終わり方は 0（成功）、1（失敗）、2（引数の誤り）。
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
	"github.com/cr1315/atlassian-tools/internal/netrc"
)

// 終わり方。
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

const usage = `atc — Confluence Cloud のページとフォルダを、手元のアーカイブと行き来させる

使い方:
  atc import (-u <URL> | -p <親の URL>) [-r] [-t <タイトル>] [-m <版のメッセージ>] [-e <メールアドレス>] [--no-prune] <アーカイブ|フォルダ|パターン>...
  atc export (-u <URL> | -p <親の URL>) [-r] [-f] [-e <メールアドレス>] [<出力フォルダ>]
  atc --version

  オプションでない引数は、いつも手元のパスです。オプションは前にも後ろにも書けます。

import:
  -u, --url <URL>          そのページ（フォルダ）を更新する（アーカイブが 1 つのときだけ）
  -p, --parent <URL>       親の直下に入れる（ID → 同じ種類・同じタイトル → 作る、の順に当てる）
  -r, --recursive          アーカイブの中の子・孫も取り込む（なければ一番上だけ）
  -t, --title <タイトル>   一番上のアーカイブのタイトル（アーカイブが 1 つのときだけ）
  -m, --message <文>       版のメッセージ（ページを更新するときだけ。作るときは送れない）
      --no-prune           本文が参照しなくなった図（atc が上げたもの）を消さない
  <アーカイブ>             .page.zip か .folder.zip
  <フォルダ>               その直下の .page.zip・.folder.zip をすべて（名前の順。下のフォルダは見ない）
  <パターン>               *.page.zip など。atc が展開する（PowerShell でも使える）

export:
  -u, --url <URL>          そのページ（フォルダ）を書き出す
  -p, --parent <URL>       親の直下の子を 1 つずつ書き出す（親は書き出さない）
  -r, --recursive          子孫もアーカイブの中に入れる
  -f, --force              同じ名前のアーカイブを上書きする
  <出力フォルダ>           なければ作る。省略すると今のフォルダ

共通:
  -e, --email <アドレス>   .netrc の login もこのアドレスの行を使う

アーカイブ:
  <ページ ID>_<名前>.page.zip     ページ（本文・図・子）
  <ページ ID>_<名前>.folder.zip   フォルダ（子だけ）

認証:
  ~/.netrc（Windows はホームの _netrc を先に見る。NETRC で場所を変えられる）
  machine <ホスト名> login <メールアドレス> password <API トークン>

詳しくは https://github.com/cr1315/atlassian-tools を参照。
`

// env は外の世界。テストで差し替える。
type env struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	version        string
	http           *http.Client       // nil なら atlassian.NewClient の既定
	prompt         atlassian.Prompter // nil なら端末でない
	netrc          func() ([]netrc.Line, error)
}

// Main は atc の本体。テストからも直接呼べるように、入出力と終わり方を引数と戻り値にしている。
func Main(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	e := &env{stdin: stdin, stdout: stdout, stderr: stderr, version: version, netrc: netrc.Read}
	if in, ok := stdin.(*os.File); ok {
		if errOut, ok := stderr.(*os.File); ok {
			e.prompt = newTerminal(in, errOut)
		}
	}
	return run(ctx, args, e)
}

// usageError は引数の誤り（終わり方 2）。
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return &usageError{fmt.Sprintf(format, a...)} }

func run(ctx context.Context, args []string, e *env) int {
	if len(args) == 0 {
		fmt.Fprint(e.stderr, usage)
		return ExitUsage
	}
	var err error
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(e.stdout, usage)
		return ExitOK
	case "-v", "--version", "version":
		fmt.Fprintf(e.stdout, "atc %s\n", e.version)
		return ExitOK
	case "import":
		err = runImport(ctx, args[1:], e)
	case "export":
		err = runExport(ctx, args[1:], e)
	default:
		fmt.Fprintf(e.stderr, "atc: 知らないコマンドです: %s\n\n%s", args[0], usage)
		return ExitUsage
	}

	var ue *usageError
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, errHelp):
		fmt.Fprint(e.stdout, usage)
		return ExitOK
	case errors.As(err, &ue):
		fmt.Fprintf(e.stderr, "atc %s: %s（atc --help）\n", args[0], ue.msg)
		return ExitUsage
	case ctx.Err() != nil:
		fmt.Fprintf(e.stderr, "atc %s: 中断しました（作業フォルダは消しました。途中までの書き込みは残ります。もう一度流せば続きから当たります）\n", args[0])
		return ExitError
	default:
		fmt.Fprintf(e.stderr, "atc %s: %v\n", args[0], err)
		return ExitError
	}
}
