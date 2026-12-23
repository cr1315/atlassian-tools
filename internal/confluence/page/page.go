package page

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cr1315/atlassian-tools/internal/confluence/api"
)

// Mode は書き込み方。
type Mode int

const (
	Update Mode = iota // ID のものを更新する
	Create             // ID（親）の下に作る
)

// Target は入れ先。Update なら更新するページ（フォルダ）の ID、Create なら親の ID。
type Target struct {
	Mode Mode
	ID   string
}

// DefaultMessage は、-m がないときの版のメッセージ。
const DefaultMessage = "atc import"

// PushOptions は Push の指定。
type PushOptions struct {
	Title   string    // タイトル。空なら、更新では今のタイトルのまま（作るときは要る）
	Message string    // 版のメッセージ。空なら DefaultMessage
	Prune   bool      // 印の付いた添付のうち、本文が参照しなくなったものを消す
	Log     io.Writer // 進み具合（図ごと）。nil なら出さない
}

var (
	reAttachRef = regexp.MustCompile(`ri:attachment\s+ri:filename="([^"]*)"`)
	reMark      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Mark は中身の印（sha256:<16 進の小文字>）。
func Mark(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Push はページのフォルダ dir を t に書き込み、ページ ID を返す
// （changelog/20261201_initial_commit/10_requirement.md の 3.3）。
//
//  1. 本文が参照する図が dir にそろっているかを確かめる（足りなければ、何も書かずに止まる）
//  2. 本文（先頭の <title> と BOM を除く）を、版 + 1 で送る。作るときは POST
//  3. 図：同じ名前で同じ印の添付があれば上げない。それ以外は印を付けて上げる
//  4. Prune なら、印の付いた添付のうち、本文が参照しなくなったものを消す
func Push(ctx context.Context, c *api.Client, dir string, t Target, o PushOptions) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, BodyFile))
	if err != nil {
		return "", err
	}
	_, body, _ := ParseTitle(string(raw)) // 先頭の <title> は、タイトルに使ったかどうかに関係なく除く
	refs, err := references(body)
	if err != nil {
		return "", err
	}
	files := map[string][]byte{}
	var missing []string
	for _, name := range refs {
		b, err := os.ReadFile(filepath.Join(dir, name))
		switch {
		case err == nil:
			files[name] = b
		case errors.Is(err, fs.ErrNotExist):
			missing = append(missing, name)
		default:
			return "", err
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("本文が参照する図が %s にありません（何も書き込んでいません）: %s", dir, strings.Join(missing, ", "))
	}

	msg := o.Message
	if msg == "" {
		msg = DefaultMessage
	}
	var id string
	switch t.Mode {
	case Update:
		cur, err := c.Get(ctx, t.ID)
		if err != nil {
			return "", err
		}
		if cur.Kind != api.KindPage {
			return "", fmt.Errorf("%s はページではありません（%s）。ページのアーカイブは入れられません", t.ID, cur.Kind)
		}
		title := o.Title
		if title == "" {
			title = cur.Title
		}
		if _, err := c.UpdatePage(ctx, cur.ID, title, cur.Version+1, msg, body); err != nil {
			return "", err
		}
		id = cur.ID
	case Create:
		if o.Title == "" {
			return "", errors.New("作るページのタイトルが空です")
		}
		parent, err := c.Get(ctx, t.ID)
		if err != nil {
			return "", err
		}
		if parent.Kind != api.KindPage && parent.Kind != api.KindFolder {
			return "", fmt.Errorf("%s（%s）の下にはページを作れません", t.ID, parent.Kind)
		}
		p, err := c.CreatePage(ctx, parent.SpaceID, parent.ID, o.Title, body) // 作るときは版のメッセージを送れない（v2）
		if err != nil {
			return "", err
		}
		id = p.ID
	default:
		return "", fmt.Errorf("入れ方が違います: %d", t.Mode)
	}

	if err := pushAttachments(ctx, c, id, refs, files, o); err != nil {
		return id, err
	}
	return id, nil
}

func pushAttachments(ctx context.Context, c *api.Client, pageID string, refs []string, files map[string][]byte, o PushOptions) error {
	log := o.Log
	if log == nil {
		log = io.Discard
	}
	current, err := c.Attachments(ctx, pageID)
	if err != nil {
		return err
	}
	byTitle := map[string]api.Attachment{}
	for _, a := range current {
		byTitle[a.Title] = a // 大文字・小文字を区別する
	}
	for _, name := range refs {
		mark := Mark(files[name])
		if a, ok := byTitle[name]; ok && a.Comment == mark {
			fmt.Fprintf(log, "  図：%s（変更なし）\n", name)
			continue
		}
		if err := c.UploadAttachment(ctx, pageID, name, files[name], mark); err != nil {
			return fmt.Errorf("図 %s を上げられません: %w", name, err)
		}
		fmt.Fprintf(log, "  図：%s（上げた）\n", name)
	}
	if !o.Prune {
		return nil
	}
	for _, a := range current {
		if !reMark.MatchString(a.Comment) || slices.Contains(refs, a.Title) {
			continue // 印のない添付（人が画面から上げたもの）と、参照しているものは消さない
		}
		if err := c.DeleteAttachment(ctx, a.ID); err != nil {
			return fmt.Errorf("図 %s を消せません: %w", a.Title, err)
		}
		fmt.Fprintf(log, "  図：%s（消した。本文が参照していない）\n", a.Title)
	}
	return nil
}

// references は本文が参照する添付の名前（現れた順、重複なし）。
func references(body string) ([]string, error) {
	var out []string
	for _, m := range reAttachRef.FindAllStringSubmatch(body, -1) {
		name := HTMLDecode(m[1])
		if err := checkFileName(name); err != nil {
			return nil, fmt.Errorf("本文が参照する図の名前が使えません: %w", err)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// checkFileName は、添付の名前を、ページのフォルダの直下のファイル名として使えるか確かめる。
func checkFileName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return fmt.Errorf("%q", name)
	case strings.ContainsAny(name, `/\`):
		return fmt.Errorf("%q（/ や \\ を含む）", name)
	case strings.EqualFold(name, BodyFile) || strings.EqualFold(name, MetaFile):
		return fmt.Errorf("%q（atc が使う名前と同じ）", name)
	}
	return nil
}

// Pull はページ p を、空のフォルダ dir に書き出す（page.xhtml・meta.json・すべての添付）。
// children は meta.json の children に書く（-r で書き出すとき。なければ nil）。
func Pull(ctx context.Context, c *api.Client, p *api.Content, dir string, children []MetaChild) (attachments int, err error) {
	if p.Kind != api.KindPage {
		return 0, fmt.Errorf("%s はページではありません（%s）", p.ID, p.Kind)
	}
	atts, err := c.Attachments(ctx, p.ID)
	if err != nil {
		return 0, err
	}
	meta := Meta{
		Type: string(api.KindPage), ID: p.ID, Title: p.Title, Version: p.Version, Space: p.SpaceKey, Site: string(c.Site()),
		ExportedAt: exportedAt(), Children: children,
	}
	for _, a := range atts {
		if err := checkFileName(a.Title); err != nil {
			return 0, fmt.Errorf("ページ %s の添付の名前は、ファイルにできません: %w", p.ID, err)
		}
		var buf bytes.Buffer
		if err := c.Download(ctx, a, &buf); err != nil {
			return 0, err
		}
		if err := os.WriteFile(filepath.Join(dir, a.Title), buf.Bytes(), 0o644); err != nil {
			return 0, fmt.Errorf("添付 %s を書けません: %w", a.Title, err)
		}
		meta.Attachments = append(meta.Attachments, MetaAttachment{Title: a.Title, MediaType: a.MediaType, Comment: a.Comment})
	}
	if err := os.WriteFile(filepath.Join(dir, BodyFile), []byte(FormatTitle(p.Title)+p.Body), 0o644); err != nil {
		return 0, err
	}
	if err := writeJSON(filepath.Join(dir, MetaFile), meta); err != nil {
		return 0, err
	}
	return len(atts), nil
}

// PushFolder はフォルダ（Confluence のフォルダ）を t に書き込み、フォルダの ID を返す。
// 書くのはタイトルだけ（本文・図はない）。更新では何も送らない。タイトルが今と違えば、log に警告を出す
// （Confluence の API には、フォルダの名前を変える方法がない）。log が nil なら出さない。
func PushFolder(ctx context.Context, c *api.Client, t Target, title string, log io.Writer) (string, error) {
	switch t.Mode {
	case Update:
		cur, err := c.Get(ctx, t.ID)
		if err != nil {
			return "", err
		}
		if cur.Kind != api.KindFolder {
			return "", fmt.Errorf("%s はフォルダではありません（%s）。フォルダのアーカイブは入れられません", t.ID, cur.Kind)
		}
		if title != "" && title != cur.Title && log != nil {
			fmt.Fprintf(log, "警告：フォルダ %s のタイトルは「%s」のままです。「%s」にするには、Confluence の画面で変えてください（Confluence の API には、フォルダの名前を変える方法がありません）\n", cur.ID, cur.Title, title)
		}
		return cur.ID, nil
	case Create:
		if title == "" {
			return "", errors.New("作るフォルダのタイトルが空です")
		}
		parent, err := c.Get(ctx, t.ID)
		if err != nil {
			return "", err
		}
		if parent.Kind != api.KindPage && parent.Kind != api.KindFolder {
			return "", fmt.Errorf("%s（%s）の下にはフォルダを作れません", t.ID, parent.Kind)
		}
		f, err := c.CreateFolder(ctx, parent.SpaceID, parent.ID, title)
		if err != nil {
			return "", err
		}
		return f.ID, nil
	default:
		return "", fmt.Errorf("入れ方が違います: %d", t.Mode)
	}
}

// PullFolder はフォルダ f を、空のフォルダ dir に書き出す（meta.json だけ）。
func PullFolder(c *api.Client, f *api.Content, dir string, children []MetaChild) error {
	if f.Kind != api.KindFolder {
		return fmt.Errorf("%s はフォルダではありません（%s）", f.ID, f.Kind)
	}
	return writeJSON(filepath.Join(dir, MetaFile), Meta{
		Type: string(api.KindFolder), ID: f.ID, Title: f.Title, Space: f.SpaceKey, Site: string(c.Site()),
		ExportedAt: exportedAt(), Children: children,
	})
}
