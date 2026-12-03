package bulk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/cr1315/atlassian-tools/internal/confluence/api"
	"github.com/cr1315/atlassian-tools/internal/confluence/archive"
	"github.com/cr1315/atlassian-tools/internal/confluence/page"
)

// ImportOptions は Import の指定。
type ImportOptions struct {
	Title   string    // -t。一番上のアーカイブにだけ効く
	Message string    // -m
	Prune   bool      // --no-prune でなければ true
	Log     io.Writer // 進み具合。nil なら出さない
}

// CheckArchives は、取り込むアーカイブの名前（.page.zip / .folder.zip）と、ファイルがあるかを確かめる。
// Confluence に問い合わせる前に、① cli が呼ぶ。中身は Import が展開するときに確かめる。
func CheckArchives(paths []string) error {
	for _, p := range paths {
		if _, err := archive.ParseName(p); err != nil {
			return err
		}
		info, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("アーカイブを開けません: %w", err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("アーカイブがファイルではありません: %s", p)
		}
	}
	return nil
}

// Import はアーカイブ zipPath を into に取り込み、子（children/）も同じ決まりで取り込む。
// 入れたページ（フォルダ）の ID を返す。途中で失敗しても巻き戻さない（もう一度流せば、ID かタイトルで当たる）。
func Import(ctx context.Context, c *api.Client, zipPath string, into Into, o ImportOptions) (string, error) {
	log := o.Log
	if log == nil {
		log = io.Discard
	}
	name, err := archive.ParseName(zipPath)
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "atc-import-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	u, err := archive.Unpack(zipPath, tmp)
	if err != nil {
		return "", err
	}
	for _, w := range u.Warnings {
		fmt.Fprintf(log, "警告：%s\n", w)
	}
	title, err := DecideTitle(o.Title, u, name, into.Kind)
	if err != nil {
		return "", fmt.Errorf("%s：%w", filepath.Base(zipPath), err)
	}
	t, err := DecideTarget(ctx, c, into, u, title)
	if err != nil {
		return "", fmt.Errorf("%s：%w", filepath.Base(zipPath), err)
	}

	var id string
	if u.Kind == archive.KindFolder {
		id, err = page.PushFolder(ctx, c, t, title)
	} else {
		id, err = page.Push(ctx, c, u.Dir, t, page.PushOptions{Title: title, Message: o.Message, Prune: o.Prune, Log: log})
	}
	if err != nil {
		return id, fmt.Errorf("%s：%w", filepath.Base(zipPath), err)
	}
	how := "更新"
	if t.Mode == page.Create {
		how = "作成"
	}
	fmt.Fprintf(log, "%s：%s %s を%sしました（%s）\n", filepath.Base(zipPath), kindName(apiKind(u.Kind)), id, how, title)

	m, err := readMeta(u)
	if err != nil {
		return id, err
	}
	var order []page.MetaChild
	if m != nil {
		order = m.Children
	}
	for _, child := range orderChildren(u.Children, order) {
		if err := ctx.Err(); err != nil {
			return id, err
		}
		sub := Into{Kind: UnderParent, ID: id, ParentKind: apiKind(u.Kind)}
		if _, err := Import(ctx, c, child, sub, ImportOptions{Message: o.Message, Prune: o.Prune, Log: o.Log}); err != nil {
			return id, err
		}
	}
	return id, nil
}

// orderChildren は子のアーカイブを、親の page.json の children の順に並べる。書いていないものは、その後ろに名前の順。
// children の項目とアーカイブは、書き出したときの名前（<ID>_<名前>）の先頭の数字と種類で突き合わせる
// （並べるためだけに使う。入れ先は DecideTarget が決める）。
func orderChildren(paths []string, order []page.MetaChild) []string {
	rest := slices.Clone(paths)
	slices.SortFunc(rest, func(a, b string) int {
		if filepath.Base(a) < filepath.Base(b) {
			return -1
		}
		if filepath.Base(a) > filepath.Base(b) {
			return 1
		}
		return 0
	})
	var out []string
	for _, oc := range order {
		for i, p := range rest {
			n, err := archive.ParseName(p)
			if err == nil && n.Prefix == oc.ID && string(apiKind(n.Kind)) == oc.Type {
				out = append(out, p)
				rest = slices.Delete(rest, i, i+1)
				break
			}
		}
	}
	return append(out, rest...)
}

// ExportOptions は Export の指定。
type ExportOptions struct {
	Force     bool      // -f：同じ名前のアーカイブがあれば上書きする
	Recursive bool      // -r：子孫もアーカイブの中の children/ に入れる
	Log       io.Writer // 進み具合と警告。nil なら出さない
}

// Export はページかフォルダ id を、outDir の <ID>_<タイトル>.page.zip（.folder.zip）に書き出し、そのパスを返す。
func Export(ctx context.Context, c *api.Client, id, outDir string, o ExportOptions) (string, error) {
	content, err := c.Get(ctx, id)
	if err != nil {
		return "", err
	}
	k, ok := archiveKind(content.Kind)
	if !ok {
		return "", fmt.Errorf("%s は %s です。書き出せるのはページとフォルダだけです", id, content.Kind)
	}
	out := filepath.Join(outDir, archive.FileName(k, content.ID, content.Title))
	if err := checkOutput(out, o.Force); err != nil {
		return "", err
	}
	return out, exportTo(ctx, c, content, out, o)
}

// ExportChildren は親 parentID の直下の子を 1 つずつ、outDir に直接並べて書き出す（親は書き出さない）。
// 子のないときは、何も書かずにそう伝えて、成功で終わる。
func ExportChildren(ctx context.Context, c *api.Client, parentID, outDir string, o ExportOptions) ([]string, error) {
	log := o.Log
	if log == nil {
		log = io.Discard
	}
	parent, err := c.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	kids, err := children(ctx, c, parent, log)
	if err != nil {
		return nil, err
	}
	if len(kids) == 0 {
		fmt.Fprintf(log, "%s「%s」には、書き出す子がありません\n", kindName(parent.Kind), parent.Title)
		return nil, nil
	}
	outs := make([]string, len(kids))
	for i, kid := range kids {
		k, _ := archiveKind(kid.Kind)
		outs[i] = filepath.Join(outDir, archive.FileName(k, kid.ID, kid.Title))
		if err := checkOutput(outs[i], o.Force); err != nil { // 書き始める前に、すべてを確かめる
			return nil, err
		}
	}
	for i, kid := range kids {
		content, err := c.Get(ctx, kid.ID)
		if err != nil {
			return nil, err
		}
		if err := exportTo(ctx, c, content, outs[i], o); err != nil {
			return nil, err
		}
	}
	return outs, nil
}

func checkOutput(out string, force bool) error {
	_, err := os.Stat(out)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !force:
		return fmt.Errorf("%s はもうあります（上書きするなら -f）", out)
	}
	return nil
}

// exportTo は content（と、Recursive なら子孫）をアーカイブ out にする。
// 一時フォルダに葉から作り、out の隣の一時ファイルに書いてから名前を変える（途中で止まっても、半端な out を残さない）。
func exportTo(ctx context.Context, c *api.Client, content *api.Content, out string, o ExportOptions) error {
	tmp, err := os.MkdirTemp("", "atc-export-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	built, err := build(ctx, c, content, tmp, o)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(out), "."+filepath.Base(out)+".*")
	if err != nil {
		return err
	}
	part := f.Name()
	_ = f.Close()
	if err := copyFile(built, part); err != nil {
		_ = os.Remove(part)
		return err
	}
	if err := os.Chmod(part, 0o644); err != nil { // CreateTemp は 0600 で作る
		_ = os.Remove(part)
		return err
	}
	if err := os.Rename(part, out); err != nil {
		_ = os.Remove(part)
		return err
	}
	if o.Log != nil {
		fmt.Fprintf(o.Log, "書き出しました：%s\n", out)
	}
	return nil
}

// build は content のアーカイブを tmp の下に作り、そのパスを返す。Recursive なら、子のアーカイブを先に作る。
func build(ctx context.Context, c *api.Client, content *api.Content, tmp string, o ExportOptions) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	log := o.Log
	if log == nil {
		log = io.Discard
	}
	work := filepath.Join(tmp, content.ID)
	dir := filepath.Join(work, "content")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	var childZips []string
	var metaChildren []page.MetaChild
	if o.Recursive {
		kids, err := children(ctx, c, content, log)
		if err != nil {
			return "", err
		}
		metaChildren = []page.MetaChild{}
		for _, kid := range kids {
			kc, err := c.Get(ctx, kid.ID)
			if err != nil {
				return "", err
			}
			z, err := build(ctx, c, kc, tmp, o)
			if err != nil {
				return "", err
			}
			childZips = append(childZips, z)
			metaChildren = append(metaChildren, page.MetaChild{ID: kc.ID, Title: kc.Title, Type: string(kc.Kind)})
		}
	}
	k, _ := archiveKind(content.Kind)
	if k == archive.KindFolder {
		if err := page.PullFolder(c, content, dir, metaChildren); err != nil {
			return "", err
		}
	} else if _, err := page.Pull(ctx, c, content, dir, metaChildren); err != nil {
		return "", err
	}
	z := filepath.Join(work, archive.FileName(k, content.ID, content.Title))
	if err := archive.Pack(dir, childZips, z); err != nil {
		return "", err
	}
	return z, nil
}

// children は直下の子のうち、ページとフォルダ。ほかの種類（ホワイトボードなど）は警告して飛ばす。
func children(ctx context.Context, c *api.Client, parent *api.Content, log io.Writer) ([]api.Child, error) {
	all, err := c.Children(ctx, parent.Kind, parent.ID)
	if err != nil {
		return nil, err
	}
	var out []api.Child
	for _, ch := range all {
		if _, ok := archiveKind(ch.Kind); ok {
			out = append(out, ch)
			continue
		}
		fmt.Fprintf(log, "警告：%s「%s」の子 %s「%s」（%s）は書き出しません（書き出せるのはページとフォルダだけ）\n",
			kindName(parent.Kind), parent.Title, ch.ID, ch.Title, ch.Kind)
	}
	return out, nil
}

func copyFile(src, dst string) error {
	r, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }() // 読むだけ
	w, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}
