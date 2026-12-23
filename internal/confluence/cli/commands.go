package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
	"github.com/cr1315/atlassian-tools/internal/confluence/api"
	"github.com/cr1315/atlassian-tools/internal/confluence/bulk"
)

// errHelp は -h・--help（使い方を出して成功で終わる）。
var errHelp = errors.New("help")

func newFlags(name string) *pflag.FlagSet {
	fs := pflag.NewFlagSet(name, pflag.ContinueOnError)
	fs.SetOutput(io.Discard) // 誤りは run がまとめて出す
	return fs
}

// parse はオプションを読む。オプションは位置引数の前にも後ろにも書ける（pflag の既定）。
// 位置引数は、いつも手元のパス（ページとフォルダは -u・-p で渡す）。
func parse(fs *pflag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			return errHelp
		}
		return usagef("%v", err)
	}
	return nil
}

func runImport(ctx context.Context, args []string, e *env) error {
	fs := newFlags("import")
	var url, parent, title, message, email string
	var noPrune, recursive bool
	fs.StringVarP(&url, "url", "u", "", "")
	fs.StringVarP(&parent, "parent", "p", "", "")
	fs.BoolVarP(&recursive, "recursive", "r", false, "")
	fs.StringVarP(&title, "title", "t", "", "")
	fs.StringVarP(&message, "message", "m", "", "")
	fs.StringVarP(&email, "email", "e", "", "")
	fs.BoolVar(&noPrune, "no-prune", false, "")
	if err := parse(fs, args); err != nil {
		return err
	}

	// 引数の組み合わせ（Confluence に問い合わせる前に）
	switch {
	case fs.NArg() == 0:
		return usagef("取り込むアーカイブ（かフォルダ、パターン）を指定してください")
	case url == "" && parent == "":
		return usagef("-u（更新するページの URL）か -p（親の URL）のどちらかが要ります")
	case url != "" && parent != "":
		return usagef("-u と -p は一緒に使えません")
	}
	refStr := url
	if refStr == "" {
		refStr = parent
	}
	ref, err := atlassian.ResolveRef(refStr)
	if err != nil {
		return usagef("%v", err)
	}
	zips, err := bulk.CollectArchives(fs.Args())
	if err != nil {
		return usagef("%v", err)
	}
	switch {
	case url != "" && len(zips) > 1:
		return usagef("-u はアーカイブが 1 つのときだけ使えます（%d 個あります）", len(zips))
	case title != "" && len(zips) > 1:
		return usagef("-t はアーカイブが 1 つのときだけ使えます（%d 個あります）", len(zips))
	}

	c, err := connect(ref.Site, email, e)
	if err != nil {
		return err
	}
	target, err := c.Get(ctx, ref.ID)
	if err != nil {
		return err
	}
	into := bulk.Into{Kind: bulk.IntoPage, ID: target.ID}
	if parent != "" {
		if target.Kind != api.KindPage && target.Kind != api.KindFolder {
			return fmt.Errorf("親 %s は %s です。親にできるのはページとフォルダだけです", target.ID, target.Kind)
		}
		into = bulk.Into{Kind: bulk.UnderParent, ID: target.ID, ParentKind: target.Kind}
	}
	for _, z := range zips {
		if _, err := bulk.Import(ctx, c, z, into, bulk.ImportOptions{Title: title, Message: message, Prune: !noPrune, Recursive: recursive, Log: e.stderr}); err != nil {
			return err
		}
	}
	return nil
}

func runExport(ctx context.Context, args []string, e *env) error {
	fs := newFlags("export")
	var url, parent, email string
	var force, recursive bool
	fs.StringVarP(&url, "url", "u", "", "")
	fs.StringVarP(&parent, "parent", "p", "", "")
	fs.BoolVarP(&recursive, "recursive", "r", false, "")
	fs.BoolVarP(&force, "force", "f", false, "")
	fs.StringVarP(&email, "email", "e", "", "")
	if err := parse(fs, args); err != nil {
		return err
	}
	outDir := "."
	for _, a := range fs.Args() {
		if looksLikeURL(a) {
			return usagef("書き出すページ（フォルダ）は -u <URL> で指定してください（オプションでない引数は出力フォルダです）: %s", a)
		}
	}
	switch {
	case fs.NArg() > 1:
		return usagef("出力フォルダは 1 つだけです（%d 個あります）", fs.NArg())
	case fs.NArg() == 1:
		outDir = fs.Arg(0)
	}
	switch {
	case url == "" && parent == "":
		return usagef("-u（書き出すページの URL）か -p（親の URL）のどちらかが要ります")
	case url != "" && parent != "":
		return usagef("-u と -p は一緒に使えません")
	case outDir == "":
		return usagef("出力フォルダが空です")
	}
	refStr := url
	if refStr == "" {
		refStr = parent
	}
	ref, err := atlassian.ResolveRef(refStr)
	if err != nil {
		return usagef("%v", err)
	}

	c, err := connect(ref.Site, email, e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	o := bulk.ExportOptions{Force: force, Recursive: recursive, Log: e.stderr}
	if parent != "" {
		_, err = bulk.ExportChildren(ctx, c, ref.ID, outDir, o)
		return err
	}
	_, err = bulk.Export(ctx, c, ref.ID, outDir, o)
	return err
}

// looksLikeURL は、0.1.1 までの書き方（atc export <URL>）で URL を位置引数に渡したものかを見る。
// そのまま出力フォルダにすると、https: という名前のフォルダができてしまう。
func looksLikeURL(s string) bool {
	s = strings.ToLower(strings.Trim(strings.TrimSpace(s), `"`))
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// connect は site の認証を決めて、Confluence の Client を作る。
func connect(site atlassian.Site, email string, e *env) (*api.Client, error) {
	lines, err := e.netrc()
	if err != nil {
		return nil, fmt.Errorf(".netrc を読めません: %w", err)
	}
	cred, err := atlassian.ResolveCredentials(site.Host(), email, lines, e.prompt)
	if err != nil {
		return nil, err
	}
	ac := atlassian.NewClient(site, cred, "atc/"+e.version)
	if e.http != nil {
		ac.HTTP = e.http
	}
	return api.New(ac), nil
}
