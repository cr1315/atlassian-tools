package api

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
	"github.com/cr1315/atlassian-tools/internal/testutil/fakeconfluence"
)

func newClient(t *testing.T) (*Client, *fakeconfluence.Server) {
	t.Helper()
	s := fakeconfluence.New(t)
	ac := atlassian.NewClient(atlassian.Site(s.Site()), atlassian.Credentials{Email: fakeconfluence.Email, Token: fakeconfluence.Token}, "atc/test")
	ac.HTTP = s.Client()
	return New(ac), s
}

func TestGet(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "<p>本文</p>")
	f := s.AddFolder(p, "フォルダ")

	got, err := c.Get(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	want := Content{Kind: KindPage, ID: p, Title: "ページ", SpaceKey: fakeconfluence.SpaceKey, SpaceID: fakeconfluence.SpaceID, Version: 1, Body: "<p>本文</p>"}
	if *got != want {
		t.Errorf("Get(ページ) = %+v, want %+v", *got, want)
	}
	got, err = c.Get(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	want = Content{Kind: KindFolder, ID: f, Title: "フォルダ", SpaceKey: fakeconfluence.SpaceKey, SpaceID: fakeconfluence.SpaceID, Version: 1}
	if *got != want {
		t.Errorf("Get(フォルダ) = %+v, want %+v", *got, want)
	}
	w := s.AddOther("whiteboard", p, "ボード")
	if got, err := c.Get(ctx, w); err != nil || *got != (Content{Kind: "whiteboard", ID: w}) {
		t.Errorf("Get(ホワイトボード) = %+v, %v（種類と ID だけ）", got, err)
	}
	if _, err := c.Get(ctx, "999"); err == nil || !strings.Contains(err.Error(), "999 が見つかりません") {
		t.Errorf("ない ID = %v", err)
	}
	for _, bad := range []string{"", "1/../2", "12a", "att1"} {
		if _, err := c.Get(ctx, bad); err == nil || !strings.Contains(err.Error(), "ID の形") {
			t.Errorf("Get(%q) = %v", bad, err)
		}
	}
	if n := s.Count(http.MethodGet, "/wiki/api/v2/spaces/*"); n != 1 {
		t.Errorf("スペースのキーを %d 回読んだ, want 1（覚えておく）", n)
	}
}

// 消えた v1 の content 系（本物で 410）を、どのメソッドも使わない。
func TestNoRemovedV1(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	f := s.AddFolder(root, "フォルダ")
	s.AddAttachment(root, "a.png", []byte("a"), "")

	steps := []struct {
		name string
		run  func() error
	}{
		{"Get(ページ)", func() error { _, err := c.Get(ctx, root); return err }},
		{"Get(フォルダ)", func() error { _, err := c.Get(ctx, f); return err }},
		{"CreatePage", func() error { _, err := c.CreatePage(ctx, fakeconfluence.SpaceID, f, "新", "<p/>"); return err }},
		{"UpdatePage", func() error { _, err := c.UpdatePage(ctx, root, "ルート", 2, "m", "<p/>"); return err }},
		{"CreateFolder", func() error { _, err := c.CreateFolder(ctx, fakeconfluence.SpaceID, root, "新"); return err }},
		{"Children", func() error { _, err := c.Children(ctx, KindPage, root); return err }},
		{"Attachments と DeleteAttachment", func() error {
			atts, err := c.Attachments(ctx, root)
			if err != nil {
				return err
			}
			return c.DeleteAttachment(ctx, atts[0].ID)
		}},
	}
	for _, st := range steps {
		t.Run(st.name, func(t *testing.T) {
			s.ResetRequests()
			if err := st.run(); err != nil {
				t.Fatal(err)
			}
			for _, r := range s.Requests() {
				if strings.HasPrefix(r.Path, "/wiki/rest/api/") {
					t.Errorf("v1 を使った: %s %s", r.Method, r.Path)
				}
			}
		})
	}
}

func TestCreateAndUpdate(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	f := s.AddFolder(root, "フォルダ")

	p, err := c.CreatePage(ctx, fakeconfluence.SpaceID, f, "新しい", "<p>1</p>")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(p.ID); got.ParentID != f || got.Body != "<p>1</p>" || got.Version != 1 || got.Message != "" {
		t.Errorf("作ったページ = %+v（版のメッセージは送らない）", got)
	}
	if p.Kind != KindPage || p.SpaceID != fakeconfluence.SpaceID || p.Version != 1 {
		t.Errorf("CreatePage の戻り = %+v", p)
	}
	if _, err := c.CreatePage(ctx, fakeconfluence.SpaceID, root, "新しい", ""); err == nil || !strings.Contains(err.Error(), "同じタイトル「新しい」のページ") || !atlassian.IsStatus(err, 400) {
		t.Errorf("同じタイトル = %v", err)
	}

	if _, err := c.UpdatePage(ctx, p.ID, "直した", 2, "直しました", "<p>2</p>"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(p.ID); got.Title != "直した" || got.Body != "<p>2</p>" || got.Version != 2 || got.Message != "直しました" {
		t.Errorf("直したページ = %+v", got)
	}
	if _, err := c.UpdatePage(ctx, p.ID, "直した", 2, "", "<p>3</p>"); !atlassian.IsStatus(err, 409) {
		t.Errorf("同じ版 = %v, want 409", err)
	}
	if _, err := c.UpdatePage(ctx, p.ID, "ルート", 3, "", "<p>3</p>"); err == nil || !strings.Contains(err.Error(), "同じタイトル「ルート」") {
		t.Errorf("ほかのページと同じタイトルに変える = %v", err)
	}

	nf, err := c.CreateFolder(ctx, fakeconfluence.SpaceID, root, "新しいフォルダ")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(nf.ID); got.Type != "folder" || got.ParentID != root || nf.Kind != KindFolder || nf.Version != 1 {
		t.Errorf("作ったフォルダ = %+v / %+v", got, nf)
	}
	if _, err := c.CreateFolder(ctx, fakeconfluence.SpaceID, root, "フォルダ"); err == nil || !strings.Contains(err.Error(), "同じタイトル「フォルダ」のフォルダ") {
		t.Errorf("同じタイトルのフォルダ = %v", err)
	}
	if _, err := c.CreateFolder(ctx, fakeconfluence.SpaceID, root, "新しい"); err != nil {
		t.Errorf("ページと同じタイトルのフォルダ = %v", err)
	}
}

func TestChildren(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	a := s.AddPage(root, "A", "")
	f := s.AddFolder(root, "F")
	w := s.AddOther("whiteboard", root, "W")
	b := s.AddPage(root, "B", "")
	fa := s.AddPage(f, "FA", "")

	got, err := c.Children(ctx, KindPage, root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Child{{KindPage, a, "A"}, {KindFolder, f, "F"}, {"whiteboard", w, "W"}, {KindPage, b, "B"}}
	if len(got) != len(want) {
		t.Fatalf("Children = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Children[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got, err := c.Children(ctx, KindFolder, f); err != nil || len(got) != 1 || got[0].ID != fa {
		t.Errorf("フォルダの子 = %+v, %v", got, err)
	}
	if _, err := c.Children(ctx, KindPage, f); !atlassian.IsStatus(err, 404) {
		t.Errorf("種類の取り違え = %v", err)
	}
	if _, err := c.Children(ctx, "whiteboard", w); err == nil {
		t.Error("ホワイトボードの子を読もうとした")
	}
}

func TestAttachments(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "")
	s.AddAttachment(p, "手で上げた.png", []byte("hand"), "")

	names := []string{"図 a;b,c.png", "日本語の図.drawio", "Z.svg"}
	for i, n := range names {
		if err := c.UploadAttachment(ctx, p, n, []byte{byte('0' + i)}, "sha256:"+n); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.UploadAttachment(ctx, p, "Z.svg", []byte("new"), "sha256:new"); err != nil {
		t.Fatal(err)
	}

	got, err := c.Attachments(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("Attachments = %+v", got)
	}
	byName := map[string]Attachment{}
	for _, a := range got {
		byName[a.Title] = a
	}
	if a := byName["図 a;b,c.png"]; a.Comment != "sha256:図 a;b,c.png" || a.MediaType != "image/png" {
		t.Errorf("図 = %+v", a)
	}
	if a := byName["手で上げた.png"]; a.Comment != "" {
		t.Errorf("印のない添付 = %+v", a)
	}
	var buf bytes.Buffer
	if err := c.Download(ctx, byName["Z.svg"], &buf); err != nil || buf.String() != "new" {
		t.Errorf("Download = %q, %v", buf.String(), err)
	}
	if err := c.DeleteAttachment(ctx, byName["日本語の図.drawio"].ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Attachments(p)) != 3 {
		t.Errorf("消したあと = %+v", s.Attachments(p))
	}
	if err := c.DeleteAttachment(ctx, p); err == nil {
		t.Error("ページの ID で DeleteAttachment が通った")
	}
	if n := s.Count(http.MethodPut, "/wiki/rest/api/content/"+p+"/child/attachment"); n != 4 {
		t.Errorf("上げた回数 = %d", n)
	}
}
