package fakeconfluence

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
)

func client(s *Server, cred atlassian.Credentials) *atlassian.Client {
	c := atlassian.NewClient(atlassian.Site(s.Site()), cred, "atc/test")
	c.HTTP = s.Client()
	return c
}

var cred = atlassian.Credentials{Email: Email, Token: Token}

type ref struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

func TestFakeTreeAndPagination(t *testing.T) {
	s := New(t)
	c := client(s, cred)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "<p>r</p>")
	p1 := s.AddPage(root, "子 1", "")
	f := s.AddFolder(root, "資料")
	s.AddOther("whiteboard", root, "ボード")
	p2 := s.AddPage(root, "子 2", "")

	kids, err := atlassian.PaginateV2[ref](ctx, c, "/wiki/api/v2/pages/"+root+"/direct-children")
	if err != nil {
		t.Fatal(err)
	}
	if len(kids) != 4 || kids[0].ID != p1 || kids[1].Type != "folder" || kids[2].Type != "whiteboard" || kids[3].ID != p2 {
		t.Errorf("direct-children = %+v", kids)
	}
	pages, err := atlassian.PaginateV1[ref](ctx, c, "/wiki/rest/api/content/"+root+"/child/page?limit=25")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || pages[0].ID != p1 || pages[1].ID != p2 {
		t.Errorf("v1 child/page（フォルダは出ない） = %+v", pages)
	}
	if n := s.Count(http.MethodGet, "/wiki/api/v2/pages/*"); n != 2 {
		t.Errorf("direct-children を %d 回読んだ, want 2（2 件ずつ）", n)
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/pages/"+f, nil); !atlassian.IsStatus(err, 404) {
		t.Errorf("v2 pages/<フォルダ> = %v, want 404", err)
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/folders/"+f+"?body-format=storage", nil); !atlassian.IsStatus(err, 404) {
		t.Errorf("フォルダの body-format = %v, want 404", err)
	}
}

func TestFakeTitlesAndVersions(t *testing.T) {
	s := New(t)
	c := client(s, cred)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	s.AddPage(root, "同じ", "")
	f := s.AddFolder(root, "フォルダ")
	s.AddFolder(root, "別のフォルダ")

	page := func(title string) map[string]any {
		return map[string]any{
			"type": "page", "title": title, "space": map[string]any{"key": SpaceKey},
			"ancestors": []any{map[string]any{"id": f}}, "body": map[string]any{"storage": map[string]any{"value": "<p/>", "representation": "storage"}},
		}
	}
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/rest/api/content", page("同じ"), nil); !atlassian.IsStatus(err, 400) {
		t.Errorf("同じタイトルのページ = %v, want 400", err)
	}
	var created ref
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/rest/api/content", page("フォルダ"), &created); err != nil {
		t.Errorf("フォルダと同じタイトルのページ = %v, want 作れる", err)
	}
	if got, _ := s.Get(created.ID); got.ParentID != f || got.Version != 1 {
		t.Errorf("作ったページ = %+v", got)
	}
	folder := func(title string) map[string]any {
		return map[string]any{"spaceId": SpaceID, "parentId": root, "title": title}
	}
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/folders", folder("フォルダ"), nil); !atlassian.IsStatus(err, 400) {
		t.Errorf("同じタイトルのフォルダ = %v, want 400", err)
	}
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/folders", folder("同じ"), nil); err != nil {
		t.Errorf("ページと同じタイトルのフォルダ = %v, want 作れる", err)
	}

	rename := func(id, typ, title string, v int) error {
		return c.DoJSON(ctx, http.MethodPut, "/wiki/rest/api/content/"+id, map[string]any{"type": typ, "title": title, "version": map[string]any{"number": v}}, nil)
	}
	if err := rename(f, "folder", "x", 1); !atlassian.IsStatus(err, 409) {
		t.Errorf("版が同じ = %v, want 409", err)
	}
	if err := rename(f, "folder", "x", 3); !atlassian.IsStatus(err, 409) {
		t.Errorf("版が + 2 = %v, want 409", err)
	}
	if err := rename(f, "folder", "別のフォルダ", 2); err != nil {
		t.Errorf("フォルダの名前の変更は重複を止めない（本物と同じ） = %v", err)
	}
	if got, _ := s.Get(f); got.Title != "別のフォルダ" || got.Version != 2 {
		t.Errorf("フォルダ = %+v", got)
	}
}

func TestFakeAttachments(t *testing.T) {
	s := New(t)
	c := client(s, cred)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "")
	s.AddAttachment(p, "手で上げた.png", []byte("old"), "")

	upload := func(name, data, comment string) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = io.WriteString(fw, data)
		_ = mw.WriteField("comment", comment)
		_ = mw.Close()
		req, _ := c.NewRequest(ctx, http.MethodPut, "/wiki/rest/api/content/"+p+"/child/attachment", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Atlassian-Token", "no-check")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	upload("図 a;b,c.png", "v1", "sha256:1")
	upload("図 a;b,c.png", "v2", "sha256:2")
	upload("B.png", "b", "sha256:b")

	type att struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Metadata struct {
			Comment string `json:"comment"`
		} `json:"metadata"`
		Links struct {
			Download string `json:"download"`
		} `json:"_links"`
	}
	atts, err := atlassian.PaginateV1[att](ctx, c, "/wiki/rest/api/content/"+p+"/child/attachment?limit=100&expand=metadata")
	if err != nil {
		t.Fatal(err)
	}
	if len(atts) != 3 || atts[1].Title != "図 a;b,c.png" || atts[1].Metadata.Comment != "sha256:2" {
		t.Fatalf("添付 = %+v", atts)
	}
	if got := s.Attachments(p)[1]; got.Version != 2 || string(got.Data) != "v2" {
		t.Errorf("同じ名前は新しい版 = %+v", got)
	}

	req, _ := c.NewRequest(ctx, http.MethodGet, "/wiki"+atts[1].Links.Download, nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "v2" {
		t.Errorf("取得（302 の先） = %q", b)
	}

	if err := c.DoJSON(ctx, http.MethodDelete, "/wiki/rest/api/content/"+atts[0].ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(s.Attachments(p)) != 2 {
		t.Errorf("消したあと = %+v", s.Attachments(p))
	}
	if n := s.Count(http.MethodPut, "/wiki/rest/api/content/"+p+"/child/attachment"); n != 3 {
		t.Errorf("上げた回数 = %d", n)
	}
}

func TestFakeAuthAndFailures(t *testing.T) {
	s := New(t)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "")
	if err := client(s, atlassian.Credentials{Email: Email, Token: "wrong"}).GetJSON(ctx, "/wiki/rest/api/content/"+p, nil); !atlassian.IsStatus(err, 401) {
		t.Errorf("違うトークン = %v, want 401", err)
	}
	c := client(s, cred)
	s.Fail(http.MethodGet, "/wiki/rest/api/content/*", 500)
	if err := c.GetJSON(ctx, "/wiki/rest/api/content/"+p, nil); !atlassian.IsStatus(err, 500) {
		t.Errorf("Fail = %v, want 500", err)
	}
	s.ClearFailures()
	if err := c.GetJSON(ctx, "/wiki/rest/api/content/"+p, nil); err != nil {
		t.Errorf("ClearFailures のあと = %v", err)
	}
	if w := s.Writes(); len(w) != 0 {
		t.Errorf("書き込み = %+v", w)
	}
}
