package fakeconfluence

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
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
	if n := s.Count(http.MethodGet, "/wiki/api/v2/pages/*"); n != 2 {
		t.Errorf("direct-children を %d 回読んだ, want 2（2 件ずつ）", n)
	}

	var page struct {
		Title string `json:"title"`
		Body  struct {
			Storage *struct {
				Value string `json:"value"`
			} `json:"storage"`
		} `json:"body"`
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/pages/"+root+"?body-format=storage", &page); err != nil || page.Body.Storage == nil || page.Body.Storage.Value != "<p>r</p>" {
		t.Errorf("pages/{id}?body-format=storage = %+v, %v", page, err)
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/pages/"+f, nil); !atlassian.IsStatus(err, 404) {
		t.Errorf("v2 pages/<フォルダ> = %v, want 404", err)
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/folders/"+root, nil); !atlassian.IsStatus(err, 404) {
		t.Errorf("v2 folders/<ページ> = %v, want 404", err)
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/folders/"+f+"?body-format=storage", nil); !atlassian.IsStatus(err, 404) {
		t.Errorf("フォルダの body-format = %v, want 404", err)
	}

	var types struct {
		Results map[string]string `json:"results"`
	}
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/content/convert-ids-to-types", map[string]any{"contentIds": []string{root, f, "999"}}, &types); err != nil {
		t.Fatal(err)
	}
	if len(types.Results) != 2 || types.Results[root] != "page" || types.Results[f] != "folder" {
		t.Errorf("convert-ids-to-types = %+v（ない ID は入れない）", types.Results)
	}
	var space struct {
		Key string `json:"key"`
	}
	if err := c.GetJSON(ctx, "/wiki/api/v2/spaces/"+SpaceID, &space); err != nil || space.Key != SpaceKey {
		t.Errorf("spaces/{id} = %+v, %v", space, err)
	}
}

func TestFakeTitlesAndVersions(t *testing.T) {
	s := New(t)
	c := client(s, cred)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	s.AddPage(root, "同じ", "")
	f := s.AddFolder(root, "フォルダ")

	page := func(title string) map[string]any {
		return map[string]any{
			"spaceId": SpaceID, "status": "current", "title": title, "parentId": f,
			"body": map[string]any{"representation": "storage", "value": "<p/>"},
		}
	}
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/pages", page("同じ"), nil); !atlassian.IsStatus(err, 400) {
		t.Errorf("同じタイトルのページ = %v, want 400", err)
	}
	var created ref
	if err := c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/pages", page("フォルダ"), &created); err != nil {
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

	update := func(title string, v int) error {
		return c.DoJSON(ctx, http.MethodPut, "/wiki/api/v2/pages/"+created.ID, map[string]any{
			"id": created.ID, "status": "current", "title": title,
			"body": map[string]any{"representation": "storage", "value": "<p>2</p>"}, "version": map[string]any{"number": v, "message": "m"},
		}, nil)
	}
	tests := []struct {
		name   string
		title  string
		ver    int
		status int // 0 なら通る
	}{
		{"版が同じ", "x", 1, 409},
		{"版が + 2", "x", 3, 409},
		{"ほかのページと同じタイトル", "同じ", 2, 400},
		{"版 + 1", "直した", 2, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := update(tt.title, tt.ver)
			if tt.status == 0 && err != nil || tt.status != 0 && !atlassian.IsStatus(err, tt.status) {
				t.Errorf("err = %v, want %d", err, tt.status)
			}
		})
	}
	if got, _ := s.Get(created.ID); got.Title != "直した" || got.Version != 2 || got.Message != "m" || got.Body != "<p>2</p>" {
		t.Errorf("直したページ = %+v", got)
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
		ID           string `json:"id"`
		Title        string `json:"title"`
		Comment      string `json:"comment"`
		DownloadLink string `json:"downloadLink"`
	}
	atts, err := atlassian.PaginateV2[att](ctx, c, "/wiki/api/v2/pages/"+p+"/attachments?limit=250")
	if err != nil {
		t.Fatal(err)
	}
	if len(atts) != 3 || atts[1].Title != "図 a;b,c.png" || atts[1].Comment != "sha256:2" {
		t.Fatalf("添付 = %+v", atts)
	}
	if got := s.Attachments(p)[1]; got.Version != 2 || string(got.Data) != "v2" {
		t.Errorf("同じ名前は新しい版 = %+v", got)
	}

	req, _ := c.NewRequest(ctx, http.MethodGet, "/wiki"+atts[1].DownloadLink, nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "v2" {
		t.Errorf("取得（302 の先） = %q", b)
	}

	if err := c.DoJSON(ctx, http.MethodDelete, "/wiki/api/v2/attachments/"+atts[0].ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(s.Attachments(p)) != 2 {
		t.Errorf("消したあと = %+v", s.Attachments(p))
	}
	if err := c.DoJSON(ctx, http.MethodDelete, "/wiki/api/v2/attachments/att0", nil, nil); !atlassian.IsStatus(err, 404) {
		t.Errorf("ない添付を消す = %v, want 404", err)
	}
	if n := s.Count(http.MethodPut, "/wiki/rest/api/content/"+p+"/child/attachment"); n != 3 {
		t.Errorf("上げた回数 = %d", n)
	}
}

// 本物で 410 になった v1 の API（2026-12-23 に確かめた）は、偽の Confluence でも 410。
func TestFakeV1Gone(t *testing.T) {
	s := New(t)
	c := client(s, cred)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "")
	a := s.AddAttachment(p, "a.png", []byte("a"), "")

	tests := []struct {
		method, path string
	}{
		{http.MethodGet, "/wiki/rest/api/content/" + p + "?expand=body.storage,version,space"},
		{http.MethodPut, "/wiki/rest/api/content/" + p},
		{http.MethodPost, "/wiki/rest/api/content"},
		{http.MethodDelete, "/wiki/rest/api/content/" + a},
		{http.MethodGet, "/wiki/rest/api/content/" + p + "/child/page"},
		{http.MethodGet, "/wiki/rest/api/content/" + p + "/child/attachment?expand=metadata"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			var body any
			if tt.method == http.MethodPut || tt.method == http.MethodPost {
				body = map[string]any{"type": "page"}
			}
			err := c.DoJSON(ctx, tt.method, tt.path, body, nil)
			if !atlassian.IsStatus(err, http.StatusGone) || !strings.Contains(err.Error(), "deprecated endpoint has been removed") {
				t.Errorf("err = %v, want 410", err)
			}
		})
	}
	if len(s.Attachments(p)) != 1 {
		t.Error("410 の DELETE で添付が消えた")
	}
}

func TestFakeAuthAndFailures(t *testing.T) {
	s := New(t)
	ctx := context.Background()
	p := s.AddPage("", "ページ", "")
	path := "/wiki/api/v2/pages/" + p
	if err := client(s, atlassian.Credentials{Email: Email, Token: "wrong"}).GetJSON(ctx, path, nil); !atlassian.IsStatus(err, 401) {
		t.Errorf("違うトークン = %v, want 401", err)
	}
	c := client(s, cred)
	s.Fail(http.MethodGet, "/wiki/api/v2/pages/*", 500)
	if err := c.GetJSON(ctx, path, nil); !atlassian.IsStatus(err, 500) {
		t.Errorf("Fail = %v, want 500", err)
	}
	s.ClearFailures()
	if err := c.GetJSON(ctx, path, nil); err != nil {
		t.Errorf("ClearFailures のあと = %v", err)
	}
	if w := s.Writes(); len(w) != 0 {
		t.Errorf("書き込み = %+v", w)
	}
}
