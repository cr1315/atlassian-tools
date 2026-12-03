package archive

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Unpacked は、アーカイブを 1 段だけ展開したもの。
type Unpacked struct {
	Kind Kind
	// Dir はページのフォルダ（.folder.zip なら meta.json のあるフォルダ）。子のアーカイブは含まない。
	Dir string
	// Children は、ページのフォルダの直下にあった子のアーカイブ（展開していない）。名前の順。
	Children []string
	// Warnings は、止めるほどではないが知らせること（深いところのアーカイブなど）。
	Warnings []string
}

// ChildNames は Children のファイル名（パスを除いたもの）。
func (u *Unpacked) ChildNames() []string {
	out := make([]string, len(u.Children))
	for i, c := range u.Children {
		out[i] = filepath.Base(c)
	}
	return out
}

// Unpack は zipPath を tmp（空のフォルダ）に 1 段だけ展開する
// （changelog/20261201_initial_commit/10_requirement.md の 4.2）。
//
//   - 種類は名前の拡張子で決める（.page.zip / .folder.zip）
//   - zip の外に出る名前（..、絶対パス）、シンボリックリンク、UTF-8 として読めない名前、同じ名前の重複は止める
//   - .page.zip：page.xhtml はちょうど 1 つ。直下か、直下のフォルダ 1 つの中。そのフォルダがページのフォルダ
//   - .folder.zip：page.xhtml があれば止める（種類の取り違え）
//   - ページのフォルダの直下で、名前が .page.zip・.folder.zip で終わるファイルは子。展開せずに取り出す。
//     それより深いところのアーカイブは、警告して無視する
func Unpack(zipPath, tmp string) (*Unpacked, error) {
	name, err := ParseName(zipPath)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("%s を zip として開けません: %w", filepath.Base(zipPath), err)
	}
	defer func() { _ = zr.Close() }() // 読むだけ

	where := filepath.Base(zipPath)
	files, err := entries(zr.File, where)
	if err != nil {
		return nil, err
	}
	root, err := findRoot(name.Kind, files, where)
	if err != nil {
		return nil, err
	}

	u := &Unpacked{Kind: name.Kind, Dir: filepath.Join(tmp, "page")}
	if name.Kind == KindFolder {
		u.Dir = filepath.Join(tmp, "folder")
	}
	if err := os.MkdirAll(u.Dir, 0o755); err != nil {
		return nil, err
	}
	childDir := filepath.Join(tmp, "children") // 作業フォルダの中の置き場所（アーカイブの形とは関係ない）
	for _, e := range files {
		rel, inRoot := strings.CutPrefix(e.name, root)
		if !inRoot {
			u.Warnings = append(u.Warnings, fmt.Sprintf("%s：ページのフォルダの外にあるので無視します: %s", where, e.name))
			continue
		}
		if isArchive(rel) {
			if strings.Contains(rel, "/") {
				u.Warnings = append(u.Warnings, fmt.Sprintf("%s：子のアーカイブは、%s と同じ所に置いてください（無視します）: %s", where, PageBody, e.name))
				continue
			}
			out := filepath.Join(childDir, rel)
			if err := extract(e.f, out); err != nil {
				return nil, err
			}
			u.Children = append(u.Children, out)
			continue
		}
		if err := extract(e.f, filepath.Join(u.Dir, filepath.FromSlash(rel))); err != nil {
			return nil, err
		}
	}
	slices.Sort(u.Children)
	return u, nil
}

type entry struct {
	name string // / 区切り。フォルダの項目は含めない
	f    *zip.File
}

// entries は zip の中のファイルの一覧を確かめて返す。
func entries(zfs []*zip.File, where string) ([]entry, error) {
	var out []entry
	seen := map[string]bool{}
	for _, f := range zfs {
		if !utf8.ValidString(f.Name) {
			return nil, fmt.Errorf("%s：中の名前が UTF-8 ではありません（Windows のエクスプローラーで作った zip など）。UTF-8 で作り直してください: %q", where, f.Name)
		}
		n := strings.ReplaceAll(f.Name, `\`, "/") // Windows の道具が \ で区切ることがある
		if strings.HasSuffix(n, "/") || f.FileInfo().IsDir() {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(n)) || path.IsAbs(n) || strings.Contains(n, ":") {
			return nil, fmt.Errorf("%s：zip の外に出る名前は受け付けません: %q", where, f.Name)
		}
		if f.Mode().Type() != 0 {
			return nil, fmt.Errorf("%s：ふつうのファイル以外（シンボリックリンクなど）は受け付けません: %q", where, f.Name)
		}
		n = path.Clean(n)
		if seen[n] {
			return nil, fmt.Errorf("%s：同じ名前が 2 つあります: %q", where, n)
		}
		seen[n] = true
		out = append(out, entry{n, f})
	}
	return out, nil
}

// findRoot は、ページ（フォルダ）のフォルダの、zip の中での場所（"" か "<名前>/"）を決める。
func findRoot(k Kind, files []entry, where string) (string, error) {
	var bodies []string // 数える page.xhtml の置き場所
	for _, e := range files {
		parts := strings.Split(e.name, "/")
		if parts[len(parts)-1] != PageBody {
			continue
		}
		if k == KindFolder {
			return "", fmt.Errorf("%s：%s の中に %s があります（種類の取り違え）。ページなら %s にしてください: %q", where, ExtFolder, PageBody, ExtPage, e.name)
		}
		switch {
		case len(parts) == 1:
			bodies = append(bodies, "")
		case len(parts) == 2:
			bodies = append(bodies, parts[0]+"/")
		}
	}
	if k == KindPage {
		switch len(bodies) {
		case 1:
			return bodies[0], nil
		case 0:
			return "", fmt.Errorf("%s：%s がありません（直下か、直下のフォルダ 1 つの中に置いてください）", where, PageBody)
		default:
			return "", fmt.Errorf("%s：%s が %d つあります。1 つにしてください", where, PageBody, len(bodies))
		}
	}
	// フォルダ：meta.json の場所。なければ、すべてが 1 つのフォルダの中にあるときはそこ、ほかは直下
	tops := map[string]bool{}
	for _, e := range files {
		parts := strings.Split(e.name, "/")
		if parts[len(parts)-1] == MetaFile && len(parts) <= 2 {
			if len(parts) == 1 {
				return "", nil
			}
			return parts[0] + "/", nil
		}
		if len(parts) == 1 {
			tops[""] = true
		} else {
			tops[parts[0]] = true
		}
	}
	if len(tops) == 1 {
		for t := range tops {
			if t != "" {
				return t + "/", nil
			}
		}
	}
	return "", nil
}

// isArchive は、名前（/ 区切りのパス）が .page.zip・.folder.zip で終わるか。
func isArchive(name string) bool {
	_, err := ParseName(name)
	return err == nil
}

func extract(f *zip.File, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return fmt.Errorf("zip の中の %s を読めません: %w", f.Name, err)
	}
	defer r.Close()
	w, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		_ = w.Close()
		return fmt.Errorf("zip の中の %s を書き出せません: %w", f.Name, err)
	}
	return w.Close()
}

// Pack は、ページ（フォルダ）のフォルダ dir の中身と、子のアーカイブ children から、アーカイブ out を作る。
// 中の名前は / 区切りの相対パス（ASCII でなければ、Go が UTF-8 の印を付ける）。子のアーカイブは直下に、
// 圧縮せずに（zip.Store）入れる。dir の中に、名前が .page.zip・.folder.zip で終わるファイルがあれば止める
// （取り込むときに子と取り違えるため。そういう名前の添付は扱えない）。
func Pack(dir string, children []string, out string) (err error) {
	w, err := os.Create(out)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(out)
		}
	}()
	zw := zip.NewWriter(w)

	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if isArchive(rel) {
			return fmt.Errorf("%s：名前が %s・%s で終わるファイル（添付）は、子のアーカイブと区別できないので入れられません", rel, ExtPage, ExtFolder)
		}
		return addFile(zw, p, rel, zip.Deflate)
	})
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, c := range children {
		base := filepath.Base(c)
		if _, err := ParseName(base); err != nil {
			return err
		}
		if seen[strings.ToLower(base)] {
			return fmt.Errorf("子のアーカイブの名前が重なっています: %s", base)
		}
		seen[strings.ToLower(base)] = true
		if err := addFile(zw, c, base, zip.Store); err != nil {
			return err
		}
	}
	return zw.Close()
}

func addFile(zw *zip.Writer, src, name string, method uint16) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("ふつうのファイルではありません: " + src)
	}
	h, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	h.Name, h.Method = name, method
	fw, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	r, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }() // 読むだけ
	_, err = io.Copy(fw, r)
	return err
}
