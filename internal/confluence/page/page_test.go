package page

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
	"github.com/cr1315/atlassian-tools/internal/confluence/api"
	"github.com/cr1315/atlassian-tools/internal/testutil/fakeconfluence"
)

func newClient(t *testing.T) (*api.Client, *fakeconfluence.Server) {
	t.Helper()
	s := fakeconfluence.New(t)
	ac := atlassian.NewClient(atlassian.Site(s.Site()), atlassian.Credentials{Email: fakeconfluence.Email, Token: fakeconfluence.Token}, "atc/test")
	ac.HTTP = s.Client()
	return api.New(ac), s
}

// pageDir はページのフォルダを作る。files は名前 → 中身（page.xhtml も含める）。
func pageDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func img(name string) string {
	return `<ac:image><ri:attachment ri:filename="` + name + `" /></ac:image>`
}

func TestPushBody(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	folder := s.AddFolder(root, "フォルダ")
	p := s.AddPage(root, "今のタイトル", "<p>old</p>")

	tests := []struct {
		name      string
		xhtml     string
		target    Target
		opts      PushOptions
		wantTitle string
		wantBody  string
		wantVer   int
		wantMsg   string
		wantPar   string
	}{
		{"更新：title と BOM を除く", "\uFEFF<title>新</title>\n<p>new</p>", Target{Update, p}, PushOptions{Title: "新"}, "新", "<p>new</p>", 2, DefaultMessage, root},
		{"更新：タイトルが空なら今のまま、-m", "<p>2</p>", Target{Update, p}, PushOptions{Message: "直した"}, "新", "<p>2</p>", 3, "直した", root},
		{"更新：title を使わなくても除く", "<title>別</title><p>3</p>", Target{Update, p}, PushOptions{Title: "-t のタイトル"}, "-t のタイトル", "<p>3</p>", 4, DefaultMessage, root},
		// 作るときは版のメッセージを送らない（v2 の作成に欄がない）
		{"作成：フォルダの下", "<title>子</title><p>c</p>", Target{Create, folder}, PushOptions{Title: "子"}, "子", "<p>c</p>", 1, "", folder},
		{"作成：ページの下、-m があっても", "<p>d</p>", Target{Create, root}, PushOptions{Title: "子 2", Message: "作った"}, "子 2", "<p>d</p>", 1, "", root},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := Push(ctx, c, pageDir(t, map[string]string{BodyFile: tt.xhtml}), tt.target, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := s.Get(id)
			if got.Title != tt.wantTitle || got.Body != tt.wantBody || got.Version != tt.wantVer || got.Message != tt.wantMsg || got.ParentID != tt.wantPar {
				t.Errorf("= %+v", got)
			}
		})
	}
}

func TestPushRefusesBeforeWriting(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	p := s.AddPage(root, "ページ", "<p>old</p>")
	f := s.AddFolder(root, "フォルダ")
	tests := []struct {
		name    string
		files   map[string]string
		target  Target
		title   string
		wantErr string
	}{
		{"図が足りない", map[string]string{BodyFile: img("a.png") + img("b.png"), "a.png": "a"}, Target{Update, p}, "", "b.png"},
		{"図の名前が外に出る", map[string]string{BodyFile: img("../x.png")}, Target{Update, p}, "", "使えません"},
		{"図の名前が meta.json", map[string]string{BodyFile: img("meta.json")}, Target{Update, p}, "", "使えません"},
		{"フォルダにページを入れる", map[string]string{BodyFile: "<p/>"}, Target{Update, f}, "", "ページではありません"},
		{"作るのにタイトルが空", map[string]string{BodyFile: "<p/>"}, Target{Create, root}, "", "タイトルが空"},
		{"ない ID", map[string]string{BodyFile: "<p/>"}, Target{Update, "999"}, "", "999 が見つかりません"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.ResetRequests()
			_, err := Push(ctx, c, pageDir(t, tt.files), tt.target, PushOptions{Title: tt.title})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want に %q", err, tt.wantErr)
			}
			if w := s.Writes(); len(w) != 0 {
				t.Errorf("書き込んだ: %+v", w)
			}
		})
	}
	if got, _ := s.Get(p); got.Version != 1 || got.Body != "<p>old</p>" {
		t.Errorf("ページが変わった: %+v", got)
	}
}

func TestPushAttachments(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "")
	s.AddAttachment(p, "手で上げた.png", []byte("hand"), "")               // 印なし・参照しない → 残す
	s.AddAttachment(p, "印なしで参照.png", []byte("same"), "")              // 印なし・参照する → 1 回だけ上げ直す
	s.AddAttachment(p, "古い図.png", []byte("old"), Mark([]byte("old"))) // 印あり・参照しない → prune で消す
	s.AddAttachment(p, "a.png", []byte("A"), Mark([]byte("A")))       // 印あり・同じ中身 → 上げない
	s.AddAttachment(p, "Case.png", []byte("x"), Mark([]byte("x")))    // 大文字・小文字が違う名前は別のもの → 参照していないので消す
	s.AddAttachment(p, "コメントだけ.png", []byte("c"), "sha256:メモ")        // 印の形でないコメント → 消さない

	body := img("a.png") + img("図 a;b,c.png") + img("A &amp; B.png") + img("印なしで参照.png") + img("case.png") + img("a.png")
	files := map[string]string{
		BodyFile: body, "a.png": "A", "図 a;b,c.png": "zu", "A & B.png": "ab", "印なしで参照.png": "same", "case.png": "lower",
		"参照しない.png": "not uploaded",
	}
	var log bytes.Buffer
	dir := pageDir(t, files)
	if _, err := Push(ctx, c, dir, Target{Update, p}, PushOptions{Prune: true, Log: &log}); err != nil {
		t.Fatal(err)
	}
	uploads := func() []string {
		var out []string
		for _, r := range s.Requests() {
			if r.Method == http.MethodPut && strings.HasSuffix(r.Path, "/child/attachment") {
				name, _, _ := strings.Cut(strings.TrimPrefix(r.Body, "file="), " comment=")
				out = append(out, name)
			}
		}
		return out
	}
	if got := strings.Join(uploads(), "|"); got != "図 a;b,c.png|A & B.png|印なしで参照.png|case.png" {
		t.Errorf("上げたもの = %s", got)
	}
	names := map[string]fakeconfluence.Attachment{}
	for _, a := range s.Attachments(p) {
		names[a.Title] = a
	}
	for _, n := range []string{"手で上げた.png", "印なしで参照.png", "a.png", "case.png", "図 a;b,c.png", "A & B.png", "コメントだけ.png"} {
		if _, ok := names[n]; !ok {
			t.Errorf("%s がない", n)
		}
	}
	for _, n := range []string{"古い図.png", "Case.png"} {
		if _, ok := names[n]; ok {
			t.Errorf("印のある、参照しない図 %s が消えていない", n)
		}
	}
	if a := names["図 a;b,c.png"]; a.Comment != Mark([]byte("zu")) || string(a.Data) != "zu" {
		t.Errorf("上げた図 = %+v", a)
	}
	if !strings.Contains(log.String(), "a.png（変更なし）") || !strings.Contains(log.String(), "古い図.png（消した") {
		t.Errorf("進み具合 = %s", log.String())
	}

	// 2 回目：何も上げない・消さない
	s.ResetRequests()
	if _, err := Push(ctx, c, dir, Target{Update, p}, PushOptions{Prune: true}); err != nil {
		t.Fatal(err)
	}
	if u := uploads(); len(u) != 0 || s.Count(http.MethodDelete, "*") != 0 {
		t.Errorf("2 回目に上げた %v / 消した %d", u, s.Count(http.MethodDelete, "*"))
	}

	// --no-prune：参照しなくなった印のある図も残す
	if _, err := Push(ctx, c, pageDir(t, map[string]string{BodyFile: "<p/>"}), Target{Update, p}, PushOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Attachments(p)); n != 7 {
		t.Errorf("--no-prune で %d 件, want 7", n)
	}
}

func TestPullAndRoundTrip(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	now = func() time.Time { return time.Date(2026, 12, 3, 9, 8, 7, 0, time.Local) }
	t.Cleanup(func() { now = time.Now })

	body := "<p>A &amp; B</p>" + img("図 1.png") + img("手.png")
	p := s.AddPage("", `A & "B"`, body)
	s.AddAttachment(p, "図 1.png", []byte("one"), Mark([]byte("one")))
	s.AddAttachment(p, "手.png", []byte("hand"), "")

	content, err := c.Get(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	children := []MetaChild{{ID: "5", Title: "子", Type: "folder"}}
	n, err := Pull(ctx, c, content, dir, children)
	if err != nil || n != 2 {
		t.Fatalf("Pull = %d, %v", n, err)
	}
	xhtml, _ := os.ReadFile(filepath.Join(dir, BodyFile))
	if string(xhtml) != "<title>A &amp; &quot;B&quot;</title>\n"+body {
		t.Errorf("page.xhtml = %q", xhtml)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "手.png")); string(b) != "hand" {
		t.Errorf("添付 = %q", b)
	}
	m, err := ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	wantMeta := Meta{
		Type: "page", ID: p, Title: `A & "B"`, Version: 1, Space: fakeconfluence.SpaceKey, Site: s.Site(), ExportedAt: "2026-12-03T09:08:07",
		Attachments: []MetaAttachment{{"図 1.png", "image/png", Mark([]byte("one"))}, {"手.png", "image/png", ""}},
		Children:    children,
	}
	if got, want := mustJSON(t, m), mustJSON(t, wantMeta); got != want {
		t.Errorf("meta.json = %s\nwant %s", got, want)
	}

	// 書き出したものを、そのまま取り込む：本文は同じ。印のない添付は 1 回だけ上げ直す
	title, _, _ := ParseTitle(string(xhtml))
	s.ResetRequests()
	if _, err := Push(ctx, c, dir, Target{Update, p}, PushOptions{Title: title, Prune: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(p); got.Body != body || got.Title != `A & "B"` {
		t.Errorf("往復のあと = %+v", got)
	}
	if n := s.Count(http.MethodPut, "/wiki/rest/api/content/"+p+"/child/attachment"); n != 1 {
		t.Errorf("1 回目に上げた数 = %d, want 1（印のない 手.png だけ）", n)
	}
	s.ResetRequests()
	if _, err := Push(ctx, c, dir, Target{Update, p}, PushOptions{Title: title, Prune: true}); err != nil {
		t.Fatal(err)
	}
	if n := s.Count(http.MethodPut, "/wiki/rest/api/content/"+p+"/child/attachment"); n != 0 {
		t.Errorf("2 回目に上げた数 = %d, want 0", n)
	}
	if m, _ := ReadMeta(t.TempDir()); m != nil {
		t.Error("meta.json がないのに nil でない")
	}
}

func TestFolder(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	now = func() time.Time { return time.Date(2026, 12, 3, 1, 2, 3, 0, time.Local) }
	t.Cleanup(func() { now = time.Now })
	root := s.AddPage("", "ルート", "")
	f := s.AddFolder(root, "フォルダ")

	tests := []struct {
		name     string
		title    string
		log      bool
		wantWarn string // "" なら警告なし
	}{
		{"同じタイトル", "フォルダ", true, ""},
		{"タイトルが空", "", true, ""},
		{"違うタイトルは警告だけ", "新しい名前", true, "警告：フォルダ " + f + " のタイトルは「フォルダ」のままです。「新しい名前」にするには、Confluence の画面で変えてください"},
		{"違うタイトル、log が nil", "新しい名前", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.ResetRequests()
			var buf bytes.Buffer
			var log io.Writer
			if tt.log {
				log = &buf
			}
			if id, err := PushFolder(ctx, c, Target{Update, f}, tt.title, log); err != nil || id != f {
				t.Fatalf("= %s, %v", id, err)
			}
			if w := s.Writes(); len(w) != 0 {
				t.Errorf("書き込み = %+v（フォルダの名前は変えない）", w)
			}
			if got := buf.String(); tt.wantWarn == "" && got != "" || !strings.Contains(got, tt.wantWarn) {
				t.Errorf("警告 = %q, want %q", got, tt.wantWarn)
			}
			if got, _ := s.Get(f); got.Title != "フォルダ" || got.Version != 1 {
				t.Errorf("フォルダ = %+v（変えない）", got)
			}
		})
	}
	nf, err := PushFolder(ctx, c, Target{Create, f}, "子フォルダ", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(nf); got.Type != "folder" || got.ParentID != f {
		t.Errorf("作った = %+v", got)
	}
	if _, err := PushFolder(ctx, c, Target{Update, root}, "x", nil); err == nil || !strings.Contains(err.Error(), "フォルダではありません") {
		t.Errorf("ページにフォルダを入れる = %v", err)
	}

	content, _ := c.Get(ctx, f)
	dir := t.TempDir()
	if err := PullFolder(c, content, dir, nil); err != nil {
		t.Fatal(err)
	}
	m, err := ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Meta{Type: "folder", ID: f, Title: "フォルダ", Space: fakeconfluence.SpaceKey, Site: s.Site(), ExportedAt: "2026-12-03T01:02:03"}
	if got, w := mustJSON(t, m), mustJSON(t, want); got != w {
		t.Errorf("meta.json = %s, want %s", got, w)
	}
	b, _ := os.ReadFile(filepath.Join(dir, MetaFile))
	if strings.Contains(string(b), "children") || strings.Contains(string(b), "version") || strings.Contains(string(b), "attachments") {
		t.Errorf("children がないのに書いた: %s", b)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
