package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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
	c         *atlassian.Client
	spaceKeys map[string]string // spaceId → スペースのキー（GET spaces/{id} の結果を覚えておく）
}

// New は c で Confluence に要求を送る Client を作る。
func New(c *atlassian.Client) *Client { return &Client{c: c, spaceKeys: map[string]string{}} }

// Site は要求を送るサイト（meta.json の site に書く）。
func (c *Client) Site() atlassian.Site { return c.c.Site }

// Content はページかフォルダ。Body はページのときだけ（ストレージ形式）。
type Content struct {
	Kind     Kind
	ID       string
	Title    string
	SpaceKey string
	SpaceID  string // v2 でページ・フォルダを作るときに要る数値の ID
	Version  int
	Body     string
}

// Child は直下の子。Kind はページ・フォルダのほか、whiteboard・database・embed などもある。
type Child struct {
	Kind  Kind
	ID    string
	Title string
}

// ---- v2 の JSON ----

// v2Content は v2 の pages/{id}・folders/{id} の形（使うところだけ）。
type v2Content struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	SpaceID string `json:"spaceId"`
	Version struct {
		Number int `json:"number"`
	} `json:"version"`
	Body struct {
		Storage struct {
			Value string `json:"value"`
		} `json:"storage"`
	} `json:"body"`
}

func (v *v2Content) content(k Kind) *Content {
	c := &Content{Kind: k, ID: v.ID, Title: v.Title, SpaceID: v.SpaceID, Version: v.Version.Number}
	if k == KindPage {
		c.Body = v.Body.Storage.Value
	}
	return c
}

type storage struct {
	Representation string `json:"representation"`
	Value          string `json:"value"`
}

type version struct {
	Number  int    `json:"number"`
	Message string `json:"message,omitempty"`
}

// ---- ページとフォルダ ----

// Get はページかフォルダを読む（本文・版・スペースも）。種類を先に convert-ids-to-types で調べる。
// ページとフォルダ以外（ホワイトボードなど）は、Kind と ID だけを返す。
func (c *Client) Get(ctx context.Context, id string) (*Content, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	kind, err := c.kindOf(ctx, id)
	if err != nil {
		return nil, err
	}
	var path string
	switch kind {
	case KindPage:
		path = "/wiki/api/v2/pages/" + id + "?body-format=storage"
	case KindFolder:
		path = "/wiki/api/v2/folders/" + id
	default:
		return &Content{Kind: kind, ID: id}, nil
	}
	var v v2Content
	if err := c.c.GetJSON(ctx, path, &v); err != nil {
		return nil, err
	}
	out := v.content(kind)
	if out.SpaceKey, err = c.spaceKey(ctx, out.SpaceID); err != nil {
		return nil, err
	}
	return out, nil
}

// kindOf は id の種類（page・folder・whiteboard など）。
// 資料の enum に folder はないが、本物は folder を返す（2026-12-23 に確かめた）。
func (c *Client) kindOf(ctx context.Context, id string) (Kind, error) {
	var out struct {
		Results map[string]string `json:"results"`
	}
	in := map[string][]string{"contentIds": {id}}
	if err := c.c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/content/convert-ids-to-types", in, &out); err != nil {
		return "", err
	}
	t := out.Results[id]
	if t == "" {
		return "", fmt.Errorf("%s が見つかりません（ない ID か、見る権限がありません）", id)
	}
	return Kind(t), nil
}

// spaceKey は数値の spaceId をスペースのキーにする（v2 のページ・フォルダは spaceId しか返さない）。
func (c *Client) spaceKey(ctx context.Context, spaceID string) (string, error) {
	if spaceID == "" {
		return "", nil
	}
	if k, ok := c.spaceKeys[spaceID]; ok {
		return k, nil
	}
	if err := checkID(spaceID); err != nil {
		return "", err
	}
	var v struct {
		Key string `json:"key"`
	}
	if err := c.c.GetJSON(ctx, "/wiki/api/v2/spaces/"+spaceID, &v); err != nil {
		return "", err
	}
	c.spaceKeys[spaceID] = v.Key
	return v.Key, nil
}

// CreatePage は parentID（ページかフォルダ）の下にページを作る（v2。spaceID は数値の ID）。
// v2 の作成には版のメッセージを渡す欄がないので、メッセージは送らない。
func (c *Client) CreatePage(ctx context.Context, spaceID, parentID, title, body string) (*Content, error) {
	in := map[string]any{
		"spaceId":  spaceID,
		"status":   "current",
		"title":    title,
		"parentId": parentID,
		"body":     storage{Representation: "storage", Value: body},
	}
	var v v2Content
	if err := c.c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/pages", in, &v); err != nil {
		return nil, titleClash(err, "ページ", title)
	}
	return v.content(KindPage), nil
}

// UpdatePage はページのタイトルと本文を置き換える（v2）。newVersion は今の版 + 1。
func (c *Client) UpdatePage(ctx context.Context, id, title string, newVersion int, message, body string) (*Content, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	in := map[string]any{
		"id":      id,
		"status":  "current",
		"title":   title,
		"body":    storage{Representation: "storage", Value: body},
		"version": version{Number: newVersion, Message: message},
	}
	var v v2Content
	if err := c.c.DoJSON(ctx, http.MethodPut, "/wiki/api/v2/pages/"+id, in, &v); err != nil {
		return nil, titleClash(err, "ページ", title)
	}
	return v.content(KindPage), nil
}

// CreateFolder は parentID（ページかフォルダ）の下にフォルダを作る（v2。spaceID は数値の ID）。
// フォルダの名前を変える API はない（v1 の PUT は消え、v2 の資料にもない）。
func (c *Client) CreateFolder(ctx context.Context, spaceID, parentID, title string) (*Content, error) {
	in := map[string]string{"spaceId": spaceID, "parentId": parentID, "title": title}
	var v v2Content
	if err := c.c.DoJSON(ctx, http.MethodPost, "/wiki/api/v2/folders", in, &v); err != nil {
		return nil, titleClash(err, "フォルダ", title)
	}
	return v.content(KindFolder), nil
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
// 本物の v1 の文言：ページは「A page with this title already exists」、フォルダは「A folder exists with the same title」。
// v2 のページの文言は、本物でまだ確かめていない。
func titleClash(err error, what, title string) error {
	var he *atlassian.HTTPError
	if errors.As(err, &he) && he.Status == http.StatusBadRequest &&
		(strings.Contains(he.Body, "already exists") || strings.Contains(he.Body, "exists with the same title")) {
		return fmt.Errorf("同じスペースに、同じタイトル「%s」の%sがあります（Confluence では、スペースの中で%sのタイトルは重複できません）: %w", title, what, what, err)
	}
	return err
}
