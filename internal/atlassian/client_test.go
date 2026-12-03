package atlassian

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var testCred = Credentials{Email: "me@x.example", Token: "s3cr3t-token"}

// newTestClient は h に向けた Client を作る。待った時間は sleeps に入り、実際には待たない。
func newTestClient(t *testing.T, h http.HandlerFunc) (c *Client, sleeps *[]time.Duration) {
	t.Helper()
	ts := httptest.NewTLSServer(h)
	t.Cleanup(ts.Close)
	c = NewClient(Site(ts.URL), testCred, "atc/test")
	c.HTTP = ts.Client()
	var mu sync.Mutex
	sleeps = &[]time.Duration{}
	c.sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()
		*sleeps = append(*sleeps, d)
		return ctx.Err()
	}
	return c, sleeps
}

func TestClientHeaders(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != testCred.Email || p != testCred.Token {
			t.Errorf("Basic 認証 = %q %v", u, ok)
		}
		if got := r.Header.Get("User-Agent"); got != "atc/test" {
			t.Errorf("User-Agent = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		if r.Method == http.MethodPut {
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q", got)
			}
			b, _ := io.ReadAll(r.Body)
			if string(b) != `{"title":"t"}` {
				t.Errorf("本文 = %s", b)
			}
		}
		fmt.Fprint(w, `{"id":"1"}`)
	})
	var got struct{ ID string }
	if err := c.GetJSON(context.Background(), "/wiki/rest/api/content/1", &got); err != nil || got.ID != "1" {
		t.Fatalf("GetJSON = %+v, %v", got, err)
	}
	if err := c.DoJSON(context.Background(), http.MethodPut, "/wiki/rest/api/content/1", map[string]string{"title": "t"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestClientHTTPError(t *testing.T) {
	long := strings.Repeat("あ", 1000) // 3000 バイト
	c, sleeps := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/404":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, "{\n  \"message\": \"No content found\"\n}")
		case "/long":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, long)
		case "/500":
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	ctx := context.Background()

	err := c.GetJSON(ctx, "/404", nil)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 404 || he.Method != http.MethodGet || he.Body != `{ "message": "No content found" }` {
		t.Fatalf("err = %#v", err)
	}
	if !IsStatus(err, 404) || IsStatus(err, 409) || IsStatus(errors.New("x"), 404) {
		t.Error("IsStatus が違う")
	}
	if strings.Contains(err.Error(), testCred.Token) {
		t.Errorf("エラーにトークンが出ている: %v", err)
	}

	err = c.GetJSON(ctx, "/long", nil)
	if !errors.As(err, &he) || len(he.Body) > errBodyLimit || !strings.HasPrefix(long, he.Body) || len(he.Body) < errBodyLimit-3 {
		t.Errorf("本文の先頭 %d バイト（want %d まで、UTF-8 の切れ目で切る）", len(he.Body), errBodyLimit)
	}

	if !IsStatus(c.GetJSON(ctx, "/500", nil), 500) {
		t.Error("500 が HTTPError でない")
	}
	if len(*sleeps) != 0 {
		t.Errorf("429 でないのに待った: %v", *sleeps)
	}
}

func TestClientRetry429(t *testing.T) {
	date := time.Now().Add(30 * time.Second).UTC().Format(http.TimeFormat)
	tests := []struct {
		name       string
		retryAfter []string // 429 を返すときの Retry-After（"-" はヘッダーなし）。尽きたら 200
		wantSleeps []time.Duration
		wantReqs   int
		wantErr    string
	}{
		{"Retry-After の秒だけ待つ", []string{"3"}, []time.Duration{3 * time.Second}, 2, ""},
		{"Retry-After がなければ 1・2・4 秒", []string{"-", "-", "-"}, []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second}, 4, ""},
		{"5 回まで待つ", []string{"-", "-", "-", "-", "-"}, []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}, 6, ""},
		{"6 回目で止める", []string{"-", "-", "-", "-", "-", "-"}, []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}, 6, "5 回待って"},
		{"60 秒を超えたら待たずに止める", []string{"61"}, nil, 1, "1m1s 待つように"},
		{"60 秒ちょうどは待つ", []string{"60"}, []time.Duration{60 * time.Second}, 2, ""},
		{"HTTP の日時", []string{date}, nil, 2, ""}, // 待った時間は下で見る
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex
			var bodies []string
			c, sleeps := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				b, _ := io.ReadAll(r.Body)
				bodies = append(bodies, string(b))
				if n := len(bodies); n <= len(tt.retryAfter) {
					if ra := tt.retryAfter[n-1]; ra != "-" {
						w.Header().Set("Retry-After", ra)
					}
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				fmt.Fprint(w, `{}`)
			})
			err := c.DoJSON(context.Background(), http.MethodPost, "/wiki/rest/api/content", map[string]int{"n": 1}, nil)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !IsStatus(err, 429) {
					t.Fatalf("err = %v, want に %q（429 の HTTPError を包む）", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if len(bodies) != tt.wantReqs {
				t.Errorf("要求の数 = %d, want %d", len(bodies), tt.wantReqs)
			}
			for i, b := range bodies {
				if b != `{"n":1}` {
					t.Errorf("%d 回目の本文 = %q（送り直しでも同じ本文を送る）", i+1, b)
				}
			}
			if tt.name == "HTTP の日時" {
				if len(*sleeps) != 1 || (*sleeps)[0] < 25*time.Second || (*sleeps)[0] > 30*time.Second {
					t.Errorf("待った時間 = %v, want 30 秒くらい", *sleeps)
				}
				return
			}
			if fmt.Sprint(*sleeps) != fmt.Sprint(tt.wantSleeps) {
				t.Errorf("待った時間 = %v, want %v", *sleeps, tt.wantSleeps)
			}
		})
	}
}

func TestClientRetryNeedsGetBody(t *testing.T) {
	n := 0
	c, sleeps := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		w.WriteHeader(http.StatusTooManyRequests)
	})
	// 送り直せない本文（GetBody が付かない Reader）
	req, err := c.NewRequest(context.Background(), http.MethodPut, "/wiki/x", io.MultiReader(strings.NewReader("a")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Do(req)
	if err == nil || !strings.Contains(err.Error(), "送り直せません") || n != 1 || len(*sleeps) != 0 {
		t.Errorf("err = %v, 要求 %d 回, 待ち %v", err, n, *sleeps)
	}
}

func TestClientWaitHonorsContext(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	c.sleep = nil // 本物の待ち方
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := c.GetJSON(ctx, "/wiki/x", nil)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 900*time.Millisecond {
		t.Errorf("err = %v（%v かかった）, want 1 秒待たずに context の終わり", err, time.Since(start))
	}
}

func TestClientOnlyTalksToSite(t *testing.T) {
	hit := false
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { hit = true })
	for _, path := range []string{"//evil.example/x", "https://evil.example/x", "wiki/x"} {
		if _, err := c.NewRequest(context.Background(), http.MethodGet, path, nil); err == nil {
			t.Errorf("NewRequest(%q) がエラーにならない", path)
		}
	}
	req, _ := http.NewRequest(http.MethodGet, "https://evil.example/wiki/x", nil)
	if _, err := c.Do(req); err == nil || !strings.Contains(err.Error(), "以外には要求を送りません") {
		t.Errorf("err = %v", err)
	}
	if hit {
		t.Error("要求が届いた")
	}
}

func TestClientHidesToken(t *testing.T) {
	c := NewClient("https://x.atlassian.net", testCred, "atc/test")
	for _, format := range []string{"%v", "%+v", "%s", "%#v"} {
		for _, v := range []any{c, *c} {
			if got := fmt.Sprintf(format, v); strings.Contains(got, testCred.Token) {
				t.Errorf("Sprintf(%q, %T) = %q にトークンが出ている", format, v, got)
			}
		}
	}
}
