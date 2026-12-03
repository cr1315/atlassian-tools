package cli

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cr1315/atlassian-tools/internal/netrc"
	"github.com/cr1315/atlassian-tools/internal/testutil/fakeconfluence"
)

type harness struct {
	t   *testing.T
	s   *fakeconfluence.Server
	tmp string // 作業フォルダの置き場所（終わったら空のはず）
}

// newHarness は偽の Confluence と、その認証を書いた .netrc（NETRC）を用意する。
func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, s: fakeconfluence.New(t), tmp: t.TempDir()}
	host := strings.TrimPrefix(h.s.Site(), "https://")
	rc := filepath.Join(t.TempDir(), "netrc")
	if err := os.WriteFile(rc, []byte("machine "+host+"\n  login "+fakeconfluence.Email+"\n  password "+fakeconfluence.Token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NETRC", rc)
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, h.tmp)
	}
	return h
}

func (h *harness) runCtx(ctx context.Context, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	e := &env{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, version: "1.2.3", http: h.s.Client(), netrc: netrc.Read}
	code = run(ctx, args, e)
	if strings.Contains(out.String()+errOut.String(), fakeconfluence.Token) {
		h.t.Errorf("出力にトークンが出ている: %s", errOut.String())
	}
	if left, _ := os.ReadDir(h.tmp); len(left) != 0 {
		h.t.Errorf("作業フォルダが残っている: %v", left)
	}
	return code, out.String(), errOut.String()
}

func (h *harness) run(args ...string) (int, string, string) {
	return h.runCtx(context.Background(), args...)
}

func TestCLI(t *testing.T) {
	h := newHarness(t)
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string // 標準出力に含まれること
		wantErr  string // 標準エラー出力に含まれること
	}{
		{"引数なし", nil, ExitUsage, "", "使い方"},
		{"版", []string{"--version"}, ExitOK, "atc 1.2.3", ""},
		{"使い方", []string{"--help"}, ExitOK, "使い方", ""},
		{"コマンドの使い方", []string{"import", "-h"}, ExitOK, "使い方", ""},
		{"知らないコマンド", []string{"upload"}, ExitUsage, "", "知らないコマンド"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := h.run(tt.args...)
			if code != tt.wantCode {
				t.Errorf("終わり方 = %d, want %d", code, tt.wantCode)
			}
			if !strings.Contains(out, tt.wantOut) {
				t.Errorf("標準出力 = %q, want に %q", out, tt.wantOut)
			}
			if !strings.Contains(errOut, tt.wantErr) {
				t.Errorf("標準エラー出力 = %q, want に %q", errOut, tt.wantErr)
			}
		})
	}
}

func TestCLIUsageErrors(t *testing.T) {
	h := newHarness(t)
	p := h.s.AddPage("", "ページ", "")
	url := h.s.PageURL(p)
	dir := t.TempDir()
	zip := filepath.Join(dir, "a.page.zip")
	zip2 := filepath.Join(dir, "b.page.zip")
	for _, z := range []string{zip, zip2, filepath.Join(dir, "plain.zip")} {
		if err := os.WriteFile(z, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"import：アーカイブがない", []string{"import", "-p", url}, "アーカイブを指定"},
		{"import：-u も -p もない", []string{"import", zip}, "-u（更新するページの URL）か -p"},
		{"import：-u と -p", []string{"import", zip, "-u", url, "-p", url}, "一緒に使えません"},
		{"import：-u でアーカイブが 2 つ", []string{"import", zip, zip2, "-u", url}, "-u はアーカイブが 1 つ"},
		{"import：-t でアーカイブが 2 つ", []string{"import", "-p", url, zip, zip2, "-t", "x"}, "-t はアーカイブが 1 つ"},
		{"import：ただの .zip", []string{"import", filepath.Join(dir, "plain.zip"), "-p", url}, ".page.zip"},
		{"import：ないアーカイブ", []string{"import", filepath.Join(dir, "none.page.zip"), "-p", url}, "開けません"},
		{"import：ID だけ", []string{"import", zip, "-p", p}, "ID だけでは"},
		{"import：短縮 URL", []string{"import", zip, "-u", h.s.Site() + "/wiki/x/AbC"}, "短縮 URL"},
		{"import：知らないオプション", []string{"import", zip, "-p", url, "--recursive"}, "unknown flag"},
		{"export：URL がない", []string{"export", "-r"}, "URL か、-p"},
		{"export：URL と -p", []string{"export", url, "-p", url}, "一緒に使えません"},
		{"export：URL が 2 つ", []string{"export", url, url}, "1 つだけ"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h.s.ResetRequests()
			code, _, errOut := h.run(tt.args...)
			if code != ExitUsage || !strings.Contains(errOut, tt.wantErr) {
				t.Errorf("= %d %q, want %d と %q", code, errOut, ExitUsage, tt.wantErr)
			}
			if n := len(h.s.Requests()); n != 0 {
				t.Errorf("引数の誤りなのに Confluence に %d 回問い合わせた", n)
			}
		})
	}
}

func TestCLINoCredentials(t *testing.T) {
	h := newHarness(t)
	empty := filepath.Join(t.TempDir(), "netrc")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NETRC", empty)
	p := h.s.AddPage("", "ページ", "")
	code, _, errOut := h.run("export", h.s.PageURL(p), "-o", t.TempDir())
	if code != ExitError || !strings.Contains(errOut, "端末でない") {
		t.Errorf("= %d %q", code, errOut)
	}
}

func TestCLIExportImport(t *testing.T) {
	h := newHarness(t)
	s := h.s
	root := s.AddPage("", "スペース", "")
	p := s.AddPage(root, "親", "<p>親</p>")
	child := s.AddPage(p, "子", `<p>子</p><ac:image><ri:attachment ri:filename="図.png" /></ac:image>`)
	s.AddAttachment(child, "図.png", []byte("png"), "")
	f := s.AddFolder(p, "資料")
	s.AddPage(f, "孫", "<p>孫</p>")
	s.AddOther("whiteboard", p, "ボード")

	// export（オプションは URL の後ろでもよい）
	out := filepath.Join(t.TempDir(), "新しいフォルダ")
	code, stdout, errOut := h.run("export", s.PageURL(p), "--recursive", "-o", out)
	if code != ExitOK {
		t.Fatalf("export = %d %s", code, errOut)
	}
	if stdout != "" {
		t.Errorf("標準出力に出した: %q", stdout)
	}
	if !strings.Contains(errOut, "ボード") {
		t.Errorf("ホワイトボードの警告がない: %s", errOut)
	}
	zip := filepath.Join(out, p+"_親.page.zip")
	if _, err := os.Stat(zip); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := h.run("export", s.PageURL(p), "-o", out); code != ExitError || !strings.Contains(errOut, "-f") {
		t.Errorf("同じ名前 = %d %s", code, errOut)
	}

	// そのまま -u で取り込む：新しいページもフォルダもできない
	s.ResetRequests()
	if code, _, errOut := h.run("import", zip, "-u", s.PageURL(p), "-m", "往復"); code != ExitOK {
		t.Fatalf("import -u = %d %s", code, errOut)
	}
	if n := s.Count(http.MethodPost, "*"); n != 0 {
		t.Errorf("作った: %d", n)
	}
	if got, _ := s.Get(p); got.Version != 2 || got.Message != "往復" || got.Body != "<p>親</p>" {
		t.Errorf("親 = %+v", got)
	}

	// -p で別の親（フォルダ）の下に：子の 2 つのアーカイブを書き出して、取り込む
	out2 := t.TempDir()
	if code, _, errOut := h.run("export", "-p", s.PageURL(p), "-o", out2, "-r"); code != ExitOK {
		t.Fatalf("export -p = %d %s", code, errOut)
	}
	zs, _ := filepath.Glob(filepath.Join(out2, "*.zip"))
	if len(zs) != 2 {
		t.Fatalf("export -p の出力 = %v", zs)
	}
	// 同じスペースの別の親の下には、同じタイトルのページは作れない（Confluence の決まり）。分かるメッセージで止まる
	dest := s.AddFolder(root, "移し先")
	args := append([]string{"import", "-p", s.FolderURL(dest), "--no-prune"}, zs...)
	code, _, errOut = h.run(args...)
	if code != ExitError || !strings.Contains(errOut, "同じタイトル「子」のページ") {
		t.Errorf("同じスペースに同じタイトルのページ = %d %s", code, errOut)
	}
}

func TestCLIImportCreates(t *testing.T) {
	h := newHarness(t)
	s := h.s
	root := s.AddPage("", "スペース", "")
	src := s.AddPage(root, "元", "<p>x</p>")
	out := t.TempDir()
	if code, _, errOut := h.run("export", s.PageURL(src), "-o", out); code != ExitOK {
		t.Fatal(errOut)
	}
	zip := filepath.Join(out, src+"_元.page.zip")
	dest := s.AddFolder(root, "移し先")
	// -t で別のタイトルにして、フォルダの下に作る
	if code, _, errOut := h.run("import", zip, "-p", s.FolderURL(dest), "-t", "写し"); code != ExitOK {
		t.Fatalf("import -p = %d %s", code, errOut)
	}
	kids := s.Children(dest)
	if len(kids) != 1 || kids[0].Title != "写し" || kids[0].Body != "<p>x</p>" {
		t.Errorf("作った = %+v", kids)
	}
	if got, _ := s.Get(src); got.Version != 1 {
		t.Errorf("元のページが変わった: %+v", got)
	}
}

func TestCLIFailures(t *testing.T) {
	h := newHarness(t)
	s := h.s
	p := s.AddPage("", "ページ", "")

	s.Fail(http.MethodGet, "/wiki/rest/api/content/*", 500)
	code, _, errOut := h.run("export", s.PageURL(p), "-o", t.TempDir())
	if code != ExitError || !strings.Contains(errOut, "500") {
		t.Errorf("HTTP のエラー = %d %s", code, errOut)
	}
	s.ClearFailures()

	if code, _, errOut := h.run("export", "-p", s.PageURL(p), "-o", t.TempDir()); code != ExitOK || !strings.Contains(errOut, "書き出す子がありません") {
		t.Errorf("子のないページ = %d %s", code, errOut)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code, _, errOut := h.runCtx(ctx, "export", s.PageURL(p), "-o", t.TempDir()); code != ExitError || !strings.Contains(errOut, "中断しました") {
		t.Errorf("中断 = %d %s", code, errOut)
	}
}
