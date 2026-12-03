package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"strings"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
)

// Attachment はページの添付（今の版）。
type Attachment struct {
	ID        string
	Title     string // ファイル名。大文字・小文字を区別する
	MediaType string
	Comment   string // atc が上げたものなら「sha256:<16 進>」
	download  string // _links.download（/wiki からの相対）
}

// Attachments はページのすべての添付（v1。ページ送りをたどる）。
func (c *Client) Attachments(ctx context.Context, pageID string) ([]Attachment, error) {
	if err := checkID(pageID); err != nil {
		return nil, err
	}
	type att struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Metadata struct {
			MediaType string `json:"mediaType"`
			Comment   string `json:"comment"`
		} `json:"metadata"`
		Links struct {
			Download string `json:"download"`
		} `json:"_links"`
	}
	all, err := atlassian.PaginateV1[att](ctx, c.c, "/wiki/rest/api/content/"+pageID+"/child/attachment?limit=100&expand=metadata")
	if err != nil {
		return nil, err
	}
	out := make([]Attachment, len(all))
	for i, a := range all {
		out[i] = Attachment{ID: a.ID, Title: a.Title, MediaType: a.Metadata.MediaType, Comment: a.Metadata.Comment, download: a.Links.Download}
	}
	return out, nil
}

// Download は添付の中身を w に書く。Confluence はメディアのホストに 302 で飛ばす。
// 別のドメインへ飛ぶときは、http.Client が Authorization を付けない。
func (c *Client) Download(ctx context.Context, a Attachment, w io.Writer) error {
	if !strings.HasPrefix(a.download, "/") {
		return fmt.Errorf("添付 %s の取得先がありません", a.Title)
	}
	req, err := c.c.NewRequest(ctx, http.MethodGet, "/wiki"+a.download, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "*/*")
	resp, err := c.c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err := io.Copy(w, resp.Body); err != nil {
		return fmt.Errorf("添付 %s を読めません: %w", a.Title, err)
	}
	return nil
}

// UploadAttachment は添付を上げる（v1）。同じ名前があれば新しい版になる。comment は印。
// 429 で送り直せるように、本文はメモリに組み立てる。
func (c *Client) UploadAttachment(ctx context.Context, pageID, name string, data []byte, comment string) error {
	if err := checkID(pageID); err != nil {
		return err
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", multipart.FileContentDisposition("file", name))
	h.Set("Content-Type", mediaType(name))
	fw, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := fw.Write(data); err != nil {
		return err
	}
	for _, kv := range [][2]string{{"comment", comment}, {"minorEdit", "true"}} {
		if err := mw.WriteField(kv[0], kv[1]); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}

	req, err := c.c.NewRequest(ctx, http.MethodPut, "/wiki/rest/api/content/"+pageID+"/child/attachment", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Atlassian-Token", "no-check")
	resp, err := c.c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// DeleteAttachment は添付を消す（v1。本物ではゴミ箱に入る）。
func (c *Client) DeleteAttachment(ctx context.Context, id string) error {
	if !strings.HasPrefix(id, "att") || checkID(strings.TrimPrefix(id, "att")) != nil {
		return fmt.Errorf("添付の ID の形が違います: %q", id)
	}
	return c.c.DoJSON(ctx, http.MethodDelete, "/wiki/rest/api/content/"+id, nil, nil)
}

// mediaType は拡張子からの MIME の型（Go の組み込みの表。なければ application/octet-stream）。
func mediaType(name string) string {
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		return t
	}
	return "application/octet-stream"
}
