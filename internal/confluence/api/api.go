package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
)

// Kind はコンテンツの種類。Confluence の type の文字列のまま。
type Kind string

const (
	KindPage   Kind = "page"
	KindFolder Kind = "folder"
)

// Client は Confluence の REST API。
type Client struct {
	c *atlassian.Client
}

// New は c で Confluence に要求を送る Client を作る。
func New(c *atlassian.Client) *Client { return &Client{c: c} }

// Site は要求を送るサイト（page.json の site に書く）。
func (c *Client) Site() atlassian.Site { return c.c.Site }

// Content はページかフォルダ。Body はページのときだけ（ストレージ形式）。
type Content struct {
	Kind     Kind
	ID       string
	Title    string
	SpaceKey string
	SpaceID  string // v2 でフォルダを作るときに要る数値の ID
	Version  int
	Body     string
}

// Child は直下の子。Kind はページ・フォルダのほか、whiteboard・database・embed などもある。
type Child struct {
	Kind  Kind
	ID    string
	Title string
}

// ---- v1 の JSON ----

type v1Content struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	Space struct {
		ID  int    `json:"id"`
		Key string `json:"key"`
	} `json:"space"`
	Version struct {
		Number int `json:"number"`
	} `json:"version"`
	Body struct {
		Storage struct {
			Value string `json:"value"`
		} `json:"storage"`
	} `json:"body"`
}

func (v *v1Content) content() *Content {
	c := &Content{Kind: Kind(v.Type), ID: v.ID, Title: v.Title, SpaceKey: v.Space.Key, Version: v.Version.Number}
	if v.Space.ID != 0 {
		c.SpaceID = strconv.Itoa(v.Space.ID)
	}
	if c.Kind == KindPage {
		c.Body = v.Body.Storage.Value
	}
	return c
}

type storage struct {
	Value          string `json:"value"`
	Representation string `json:"representation"`
}

type version struct {
	Number  int    `json:"number"`
	Message string `json:"message,omitempty"`
}

// ---- ページとフォルダ ----

// Get はページかフォルダを読む（v1。本文・版・スペースも）。ない ID は 404 の HTTPError。
func (c *Client) Get(ctx context.Context, id string) (*Content, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	var v v1Content
	if err := c.c.GetJSON(ctx, "/wiki/rest/api/content/"+id+"?expand=body.storage,version,space", &v); err != nil {
		return nil, err
	}
	return v.content(), nil
}

// CreatePage は parentID（ページかフォルダ）の下にページを作る（v1）。
func (c *Client) CreatePage(ctx context.Context, spaceKey, parentID, title, body, message string) (*Content, error) {
	in := map[string]any{
		"type":      "page",
		"title":     title,
		"space":     map[string]string{"key": spaceKey},
		"ancestors": []map[string]string{{"id": parentID}},
		"body":      map[string]any{"storage": storage{Value: body, Representation: "storage"}},
	}
	if message != "" {
		in["version"] = version{Number: 1, Message: message}
	}
	var v v1Content
	if err := c.c.DoJSON(ctx, http.MethodPost, "/wiki/rest/api/content", in, &v); err != nil {
		return nil, titleClash(err, "ページ", title)
	}
	return v.content(), nil
}

// UpdatePage はページのタイトルと本文を置き換える（v1）。newVersion は今の版 + 1。
func (c *Client) UpdatePage(ctx context.Context, id, title string, newVersion int, message, body string) (*Content, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	in := map[string]any{
		"type":    "page",
		"title":   title,
		"version": version{Number: newVersion, Message: message},
		"body":    map[string]any{"storage": storage{Value: body, Representation: "storage"}},
	}
	var v v1Content
	if err := c.c.DoJSON(ctx, http.MethodPut, "/wiki/rest/api/content/"+id, in, &v); err != nil {
		return nil, titleClash(err, "ページ", title)
	}
	return v.content(), nil
}

// CreateFolder は parentID（ページかフォルダ）の下にフォルダを作る（v2。spaceID は数値の ID）。
func (c *Client) CreateFolder(ctx context.Context, spaceID, parentID, title string) (*Content, error) {
	in := map[string]string{"spaceId": spaceID, "parentId": parentID, "title": title}
	var v struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		SpaceID string `json:"spaceId"`
		Version struct {
			Number int `json:"number"`
		} `json:"version"`
	}
	if err := c.c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/folders", in, &v); err != nil {
		return nil, titleClash(err, "フォルダ", title)
	}
	return &Content{Kind: KindFolder, ID: v.ID, Title: v.Title, SpaceID: v.SpaceID, Version: v.Version.Number}, nil
}

// RenameFolder はフォルダのタイトルを変える。v2 に更新の API がないので、v1 の PUT を使う
// （changelog/20261201_initial_commit/10_requirement.md の 8 章）。newVersion は今の版 + 1。
func (c *Client) RenameFolder(ctx context.Context, id, title string, newVersion int) error {
	if err := checkID(id); err != nil {
		return err
	}
	in := map[string]any{"type": "folder", "title": title, "version": version{Number: newVersion}}
	return c.c.DoJSON(ctx, http.MethodPut, "/wiki/rest/api/content/"+id, in, nil)
}

// Children は直下の子を、Confluence での並び（画面の左のツリーと同じ）で返す（v2 の direct-children）。
// kind は親の種類（ページかフォルダ）。
func (c *Client) Children(ctx context.Context, kind Kind, id string) ([]Child, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	var path string
	switch kind {
	case KindPage:
		path = "/wiki/api/v2/pages/" + id + "/direct-children?limit=250"
	case KindFolder:
		path = "/wiki/api/v2/folders/" + id + "/direct-children?limit=250"
	default:
		return nil, fmt.Errorf("%s（%s）の子は読めません。ページかフォルダだけです", id, kind)
	}
	type child struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Title string `json:"title"`
	}
	all, err := atlassian.PaginateV2[child](ctx, c.c, path)
	if err != nil {
		return nil, err
	}
	out := make([]Child, len(all))
	for i, ch := range all {
		out[i] = Child{Kind: Kind(ch.Type), ID: ch.ID, Title: ch.Title}
	}
	return out, nil
}

// checkID は、パスに埋める ID が数字だけか（URL のパスを壊さないため）。
func checkID(id string) error {
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return fmt.Errorf("ID の形が違います: %q", id)
	}
	return nil
}

// titleClash は、タイトルの重複の 400 を、分かるメッセージにする。
// 本物の文言：ページは「A page with this title already exists」、フォルダは「A folder exists with the same title」。
func titleClash(err error, what, title string) error {
	var he *atlassian.HTTPError
	if errors.As(err, &he) && he.Status == http.StatusBadRequest &&
		(strings.Contains(he.Body, "already exists") || strings.Contains(he.Body, "exists with the same title")) {
		return fmt.Errorf("同じスペースに、同じタイトル「%s」の%sがあります（Confluence では、スペースの中で%sのタイトルは重複できません）: %w", title, what, what, err)
	}
	return err
}
