package atlassian

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type item struct {
	ID string `json:"id"`
}

// listHandler は 5 件を 2 件ずつ返す。next は本物と同じ形（v1 は base からの相対、v2 はホストからの相対）。
func listHandler(t *testing.T, v2 bool, paths *[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*paths = append(*paths, r.URL.RequestURI())
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		if c := r.URL.Query().Get("cursor"); c != "" {
			start, _ = strconv.Atoi(c)
		}
		var ids []string
		for i := start; i < min(start+2, 5); i++ {
			ids = append(ids, fmt.Sprintf(`{"id":"%d"}`, i))
		}
		next := ""
		if start+2 < 5 {
			if v2 {
				next = fmt.Sprintf(`/wiki/api/v2/pages/1/direct-children?limit=2&cursor=%d`, start+2)
			} else {
				next = fmt.Sprintf(`/rest/api/content/1/child/page?next=true&limit=2&start=%d`, start+2)
			}
		}
		base := "https://" + r.Host + "/wiki"
		fmt.Fprintf(w, `{"results":[%s],"_links":{"base":%q,"context":"/wiki","next":%q}}`, strings.Join(ids, ","), base, next)
	}
}

func TestPaginate(t *testing.T) {
	ctx := context.Background()

	var paths []string
	c, _ := newTestClient(t, listHandler(t, false, &paths))
	got, err := PaginateV1[item](ctx, c, "/wiki/rest/api/content/1/child/page?limit=2")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[{0} {1} {2} {3} {4}]" {
		t.Errorf("v1 = %v", got)
	}
	want := "/wiki/rest/api/content/1/child/page?limit=2 /wiki/rest/api/content/1/child/page?next=true&limit=2&start=2 /wiki/rest/api/content/1/child/page?next=true&limit=2&start=4"
	if strings.Join(paths, " ") != want {
		t.Errorf("v1 でたどったパス = %v", paths)
	}

	paths = nil
	c, _ = newTestClient(t, listHandler(t, true, &paths))
	got, err = PaginateV2[item](ctx, c, "/wiki/api/v2/pages/1/direct-children?limit=2")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[{0} {1} {2} {3} {4}]" {
		t.Errorf("v2 = %v", got)
	}
	want = "/wiki/api/v2/pages/1/direct-children?limit=2 /wiki/api/v2/pages/1/direct-children?limit=2&cursor=2 /wiki/api/v2/pages/1/direct-children?limit=2&cursor=4"
	if strings.Join(paths, " ") != want {
		t.Errorf("v2 でたどったパス = %v（/wiki が二重になっていないこと）", paths)
	}
}

func TestPaginateErrors(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		body    string
		status  int
		wantErr string
	}{
		{"同じ next が続く", `{"results":[],"_links":{"next":"/wiki/api/v2/x"}}`, 200, "前と同じ"},
		{"next が別のホスト", `{"results":[],"_links":{"next":"https://evil.example/x"}}`, 200, "相対のパスではありません"},
		{"途中で 500", ``, 500, "500"},
		{"JSON でない", `<html>`, 200, "応答を読めません"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			})
			_, err := PaginateV2[item](ctx, c, "/wiki/api/v2/x")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want に %q", err, tt.wantErr)
			}
		})
	}
}
