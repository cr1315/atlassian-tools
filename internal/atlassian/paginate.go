package atlassian

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// 一覧の応答（Confluence の v1 と v2 で同じ形）。
type listPage[T any] struct {
	Results []T `json:"results"`
	Links   struct {
		Next string `json:"next"`
		Base string `json:"base"`
	} `json:"_links"`
}

// PaginateV1 は v1 の一覧（start・limit）を、_links.next をたどって全件読む。
// path は最初のページ（limit を付けておく）。
//
// v1 の next は /rest/api/... の形で、_links.base（https://<ホスト>/wiki）につなぐ
// （changelog/20261201_initial_commit/20_design.md の 3.2）。
func PaginateV1[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	return paginate[T](ctx, c, path, func(p *listPage[T]) (string, error) {
		u, err := url.Parse(p.Links.Base)
		if err != nil {
			return "", fmt.Errorf("一覧の _links.base を読めません: %q", p.Links.Base)
		}
		return strings.TrimSuffix(u.Path, "/") + p.Links.Next, nil
	})
}

// PaginateV2 は v2 の一覧（カーソル）を、_links.next をたどって全件読む。
//
// v2 の next は /wiki/api/v2/... の形で、ホストにつなぐ
// （changelog/20261201_initial_commit/20_design.md の 3.2）。
func PaginateV2[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	return paginate[T](ctx, c, path, func(p *listPage[T]) (string, error) {
		return p.Links.Next, nil
	})
}

func paginate[T any](ctx context.Context, c *Client, path string, next func(*listPage[T]) (string, error)) ([]T, error) {
	var all []T
	seen := map[string]bool{}
	for path != "" {
		if seen[path] {
			return nil, fmt.Errorf("一覧の次のページが前と同じです（終わりません）: %s", path)
		}
		seen[path] = true

		var p listPage[T]
		if err := c.GetJSON(ctx, path, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Results...)
		if p.Links.Next == "" {
			break
		}
		n, err := next(&p)
		if err != nil {
			return nil, err
		}
		path = n
	}
	return all, nil
}
