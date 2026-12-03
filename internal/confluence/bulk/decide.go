package bulk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cr1315/atlassian-tools/internal/confluence/api"
	"github.com/cr1315/atlassian-tools/internal/confluence/archive"
	"github.com/cr1315/atlassian-tools/internal/confluence/page"
)

// Kind は入れ方。
type Kind int

const (
	IntoPage    Kind = iota + 1 // -u：指定したページ（フォルダ）を更新する
	UnderParent                 // -p と子：親の直下に入れる
)

// Into は入れ先の指定。
type Into struct {
	Kind Kind
	// ID は、IntoPage なら更新するページ（フォルダ）、UnderParent なら親。
	ID string
	// ParentKind は、UnderParent のときの親の種類（直下の子を読むのに要る）。
	ParentKind api.Kind
}

// meta はアーカイブの page.json か folder.json のうち、取り込むときに読むもの（ID・タイトル・サイト・子）。
type meta struct {
	ID, Title, Site string
	Children        []page.MetaChild
}

func readMeta(u *archive.Unpacked) (*meta, error) {
	if u.Kind == archive.KindFolder {
		m, err := page.ReadFolderMeta(u.Dir)
		if err != nil || m == nil {
			return nil, err
		}
		return &meta{m.ID, m.Title, m.Site, m.Children}, nil
	}
	m, err := page.ReadMeta(u.Dir)
	if err != nil || m == nil {
		return nil, err
	}
	return &meta{m.ID, m.Title, m.Site, m.Children}, nil
}

// DecideTitle はタイトルを決める（changelog/20261201_initial_commit/10_requirement.md の 3.3）。上から順に、最初に見つかったもの。
//
//  1. override（-t）
//  2. page.xhtml の先頭の <title> の文字（空なら次へ。フォルダにはない）
//  3. page.json（folder.json）の title
//  4. IntoPage なら ""（今のタイトルのまま）。UnderParent ならアーカイブの名前（拡張子と、先頭の <数字>_ を除く）
func DecideTitle(override string, u *archive.Unpacked, name archive.Name, k Kind) (string, error) {
	if t := strings.TrimSpace(override); t != "" {
		return t, nil
	}
	if u.Kind == archive.KindPage {
		b, err := os.ReadFile(filepath.Join(u.Dir, page.BodyFile))
		if err != nil {
			return "", err
		}
		if t, _, _ := page.ParseTitle(string(b)); t != "" {
			return t, nil
		}
	}
	m, err := readMeta(u)
	if err != nil {
		return "", err
	}
	if m != nil && strings.TrimSpace(m.Title) != "" {
		return strings.TrimSpace(m.Title), nil
	}
	if k == IntoPage {
		return "", nil
	}
	if t := strings.TrimSpace(name.Rest); t != "" {
		return t, nil
	}
	return "", errors.New("タイトルが決まりません（-t、先頭の <title>、page.json の title、アーカイブの名前のどれもない）")
}

// DecideTarget は入れ先を決める（changelog/20261201_initial_commit/10_requirement.md の 3.3）。
//
//   - IntoPage：into.ID を更新
//   - UnderParent：上から順に、最初に当たったもの
//     1. page.json（folder.json）の site が同じで、その id が親の直下にあれば、それを更新（種類も同じとき）
//     2. 親の直下に、同じ種類で同じタイトルのものがあれば、それを更新
//     3. どちらもなければ、親の下に作る
//
// アーカイブの名前の先頭の数字は、ID として読まない。
func DecideTarget(ctx context.Context, c *api.Client, into Into, u *archive.Unpacked, title string) (page.Target, error) {
	switch into.Kind {
	case IntoPage:
		return page.Target{Mode: page.Update, ID: into.ID}, nil
	case UnderParent:
	default:
		return page.Target{}, fmt.Errorf("入れ方が違います: %d", into.Kind)
	}
	kind := apiKind(u.Kind)
	children, err := c.Children(ctx, into.ParentKind, into.ID)
	if err != nil {
		return page.Target{}, err
	}
	m, err := readMeta(u)
	if err != nil {
		return page.Target{}, err
	}
	if m != nil && m.ID != "" && sameSite(m.Site, string(c.Site())) {
		for _, ch := range children {
			if ch.ID == m.ID && ch.Kind == kind {
				return page.Target{Mode: page.Update, ID: ch.ID}, nil
			}
		}
	}
	var hits []string
	for _, ch := range children {
		if ch.Kind == kind && ch.Title == title {
			hits = append(hits, ch.ID)
		}
	}
	switch len(hits) {
	case 0:
		return page.Target{Mode: page.Create, ID: into.ID}, nil
	case 1:
		return page.Target{Mode: page.Update, ID: hits[0]}, nil
	default:
		return page.Target{}, fmt.Errorf("親 %s の直下に、同じタイトル「%s」の%sが %d つあります（%s）。-u で入れ先を指定してください",
			into.ID, title, kindName(kind), len(hits), strings.Join(hits, ", "))
	}
}

func sameSite(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimRight(a, "/"), strings.TrimRight(b, "/"))
}

func apiKind(k archive.Kind) api.Kind {
	if k == archive.KindFolder {
		return api.KindFolder
	}
	return api.KindPage
}

func archiveKind(k api.Kind) (archive.Kind, bool) {
	switch k {
	case api.KindPage:
		return archive.KindPage, true
	case api.KindFolder:
		return archive.KindFolder, true
	}
	return 0, false
}

func kindName(k api.Kind) string {
	switch k {
	case api.KindPage:
		return "ページ"
	case api.KindFolder:
		return "フォルダ"
	}
	return string(k)
}
