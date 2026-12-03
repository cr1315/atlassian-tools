package archive

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Kind はアーカイブの種類。
type Kind int

const (
	KindPage   Kind = iota + 1 // .page.zip：ページ（本文・図・子）
	KindFolder                 // .folder.zip：Confluence のフォルダ（子だけ）
)

func (k Kind) String() string {
	switch k {
	case KindPage:
		return "page"
	case KindFolder:
		return "folder"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// 拡張子と、アーカイブの中の決まった名前。
const (
	ExtPage   = ".page.zip"
	ExtFolder = ".folder.zip"

	PageBody    = "page.xhtml"
	PageMeta    = "page.json"
	FolderMeta  = "folder.json"
	ChildrenDir = "children"
)

// Name はアーカイブのファイル名を分けたもの。
type Name struct {
	Kind Kind
	// Prefix は先頭の「<数字>_」の数字（なければ空）。
	// ページ ID としては読まない。書き出したときの ID の名残か、children/ の中での並び順の番号にすぎない。
	Prefix string
	// Rest は拡張子と Prefix を除いた部分。タイトルが決まらないときの最後の候補になる。
	Rest string
}

var rePrefix = regexp.MustCompile(`^([0-9]+)_(.*)$`)

// ParseName はファイル名（パスでもよい）を読む。拡張子の大文字・小文字は区別しない。
// .page.zip と .folder.zip 以外は受け付けない（ただの .zip は、どちらか分からないので止める）。
func ParseName(filename string) (Name, error) {
	base := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	lower := strings.ToLower(base)
	var n Name
	switch {
	case strings.HasSuffix(lower, ExtPage):
		n.Kind, base = KindPage, base[:len(base)-len(ExtPage)]
	case strings.HasSuffix(lower, ExtFolder):
		n.Kind, base = KindFolder, base[:len(base)-len(ExtFolder)]
	default:
		return Name{}, fmt.Errorf("アーカイブの名前は <名前>%s か <名前>%s にしてください: %q", ExtPage, ExtFolder, filename)
	}
	if m := rePrefix.FindStringSubmatch(base); m != nil {
		n.Prefix, n.Rest = m[1], m[2]
	} else {
		n.Rest = base
	}
	if n.Rest == "" && n.Prefix == "" {
		return Name{}, fmt.Errorf("アーカイブの名前が空です: %q", filename)
	}
	return n, nil
}

var reUnsafe = regexp.MustCompile(`[\\/:*?"<>|\s]+`)

// SafeName はタイトルをファイル名の部分にする。\ / : * ? " < > | と空白の続きを「_」1 つにし、
// 前後の「_」を除き、先頭から 60 文字（バイトではなく文字）までにする。
func SafeName(title string) string {
	s := strings.Trim(reUnsafe.ReplaceAllString(title, "_"), "_")
	if utf8.RuneCountInString(s) > 60 {
		s = string([]rune(s)[:60])
	}
	return s
}

// FileName は書き出すときの名前：<ID>_<SafeName(タイトル)><拡張子>。
func FileName(k Kind, id, title string) string {
	ext := ExtPage
	if k == KindFolder {
		ext = ExtFolder
	}
	return id + "_" + SafeName(title) + ext
}
