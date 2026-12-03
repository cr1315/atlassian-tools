package atlassian

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 速さの上限（429）の扱い（changelog/20261201_initial_commit/10_requirement.md の 8 章）。
const (
	maxRetries    = 5                // 続けて待つ回数
	maxRetryAfter = 60 * time.Second // Retry-After がこれより長ければ、待たずに止める
	errBodyLimit  = 1024             // HTTPError に残す応答の本文の長さ（バイト）
)

// Client は 1 つのサイトに Basic 認証で要求を送る。
type Client struct {
	Site      Site
	HTTP      *http.Client
	UserAgent string

	cred  Credentials
	sleep func(ctx context.Context, d time.Duration) error // テストで差し替える
}

// NewClient は site に cred で要求を送る Client を作る。userAgent は「atc/<版>」の形。
//
// タイムアウトは、応答のヘッダーが来るまでの 60 秒。本文の読み取り（大きな添付）には上限を付けず、
// 止めるのは ctx（Ctrl-C）に任せる。
func NewClient(site Site, cred Credentials, userAgent string) *Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 60 * time.Second
	return &Client{Site: site, HTTP: &http.Client{Transport: t}, UserAgent: userAgent, cred: cred}
}

// String はトークンを伏せる。fmt は公開されていないフィールド（cred）の String を呼ばないので、
// Client にも要る。
func (c Client) String() string { return fmt.Sprintf("{%s %s %v}", c.Site, c.UserAgent, c.cred) }

// GoString はトークンを伏せる（%#v）。
func (c Client) GoString() string {
	return fmt.Sprintf("atlassian.Client{Site:%q, UserAgent:%q, cred:%#v}", c.Site, c.UserAgent, c.cred)
}

// HTTPError は 4xx・5xx の応答。Body は応答の本文の先頭（errBodyLimit まで。こちらの秘密は入らない）。
type HTTPError struct {
	Method string
	URL    string
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("Confluence の応答が %d %s です（%s %s）: %s", e.Status, http.StatusText(e.Status), e.Method, e.URL, e.Body)
}

// NewRequest は Site からの相対の path（/wiki/... の形）で要求を作る。
func (c *Client) NewRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return nil, fmt.Errorf("サイトからの相対のパスではありません: %q", path)
	}
	return http.NewRequestWithContext(ctx, method, string(c.Site)+path, body)
}

// Do は req を送る。2xx・3xx なら応答を返す（本文を閉じるのは呼んだ側）。4xx・5xx は *HTTPError。
//
// 429 は Retry-After（なければ 1・2・4・8・16 秒）だけ待って、続けて maxRetries 回まで送り直す。
// 本文のある要求は、req.GetBody があるときだけ送り直せる（http.NewRequest に bytes・strings の Reader を渡すと付く）。
// 資格情報は、Site と同じスキーム・ホストへの要求にだけ付ける。
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme+"://"+strings.ToLower(req.URL.Host) != string(c.Site) {
		return nil, fmt.Errorf("%s 以外には要求を送りません: %s", c.Site, req.URL.Redacted())
	}
	ctx := req.Context()
	for attempt := 0; ; attempt++ {
		r := req.Clone(ctx)
		if attempt > 0 && req.Body != nil {
			b, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			r.Body = b
		}
		r.SetBasicAuth(c.cred.Email, c.cred.Token)
		if c.UserAgent != "" {
			r.Header.Set("User-Agent", c.UserAgent)
		}
		if r.Header.Get("Accept") == "" {
			r.Header.Set("Accept", "application/json")
		}

		resp, err := c.HTTP.Do(r)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 400 {
			return resp, nil
		}
		herr := newHTTPError(req, resp)
		if resp.StatusCode != http.StatusTooManyRequests {
			return nil, herr
		}
		if req.Body != nil && req.GetBody == nil {
			return nil, fmt.Errorf("混んでいるので断られました。この要求は送り直せません: %w", herr)
		}
		if attempt == maxRetries {
			return nil, fmt.Errorf("混んでいるので断られました（%d 回待って送り直しても同じでした）。少し待ってから、もう一度流してください: %w", maxRetries, herr)
		}
		wait := retryAfter(resp.Header.Get("Retry-After"), attempt, time.Now())
		if wait > maxRetryAfter {
			return nil, fmt.Errorf("混んでいるので断られました（%s 待つように言われました）。待ってから、もう一度流してください: %w", wait, herr)
		}
		if err := c.wait(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (c *Client) wait(ctx context.Context, d time.Duration) error {
	if c.sleep != nil {
		return c.sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// retryAfter は Retry-After（秒か HTTP の日時）を読む。なければ 1・2・4・8・16 秒。
func retryAfter(h string, attempt int, now time.Time) time.Duration {
	h = strings.TrimSpace(h)
	if s, err := strconv.Atoi(h); err == nil {
		return time.Duration(max(s, 0)) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(t.Sub(now), 0)
	}
	return time.Second << attempt
}

func newHTTPError(req *http.Request, resp *http.Response) *HTTPError {
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, errBodyLimit))
	_, _ = io.Copy(io.Discard, resp.Body) // つなぎっぱなしにして使い回せるように、残りを読み捨てる
	body := strings.Join(strings.Fields(strings.ToValidUTF8(string(b), "")), " ")
	return &HTTPError{Method: req.Method, URL: req.URL.Redacted(), Status: resp.StatusCode, Body: body}
}

// DoJSON は in を JSON で送り（nil なら本文なし）、応答の JSON を out に読む（nil なら読み捨てる）。
func (c *Client) DoJSON(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := c.NewRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("応答を読めません（%s %s）: %w", method, path, err)
	}
	return nil
}

// GetJSON は path を GET し、応答の JSON を out に読む。
func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	return c.DoJSON(ctx, http.MethodGet, path, nil, out)
}

// IsStatus は err が、状態が status の HTTPError か。
func IsStatus(err error, status int) bool {
	var he *HTTPError
	return errors.As(err, &he) && he.Status == status
}
