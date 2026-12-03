package archive

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type zipEntry struct {
	name    string
	data    string
	nonUTF8 bool        // Info-ZIP の zip のように、UTF-8 の印を付けない
	mode    fs.FileMode // 0 ならふつうのファイル
}

func makeZip(t *testing.T, dir, name string, entries ...zipEntry) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, NonUTF8: e.nonUTF8}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

// files は dir の中のファイルを「相対パス=中身」で並べる。
func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, _ := os.ReadFile(p)
		out = append(out, filepath.ToSlash(rel)+"="+string(b))
		return nil
	})
	slices.Sort(out)
	return out
}

func TestUnpack(t *testing.T) {
	child := zipEntry{name: "children/02_子.page.zip", data: "zip"}
	tests := []struct {
		name         string
		file         string
		entries      []zipEntry
		wantKind     Kind
		wantFiles    string // ページのフォルダの中身
		wantChildren string
		wantWarn     string
		wantErr      string
	}{
		{
			"直下", "1_a.page.zip",
			[]zipEntry{{name: "page.xhtml", data: "<p/>"}, {name: "図 1.png", data: "png"}, child, {name: "children/01_資料.FOLDER.ZIP", data: "z"}},
			KindPage, "page.xhtml=<p/>,図 1.png=png", "01_資料.FOLDER.ZIP,02_子.page.zip", "", "",
		},
		{
			"直下のフォルダ 1 つの中（子はその中）", "a.page.zip",
			[]zipEntry{{name: "X/"}, {name: "X/page.xhtml", data: "x"}, {name: "X/page.json", data: "{}"}, {name: "X/children/02_子.page.zip", data: "zip"}},
			KindPage, "page.json={},page.xhtml=x", "02_子.page.zip", "", "",
		},
		{
			"直下のフォルダ 1 つの中（子はその隣）", "a.page.zip",
			[]zipEntry{{name: "X/page.xhtml", data: "x"}, child},
			KindPage, "page.xhtml=x", "02_子.page.zip", "", "",
		},
		{
			"children/ の中のアーカイブ以外は警告", "a.page.zip",
			[]zipEntry{{name: "page.xhtml"}, {name: "children/memo.txt"}, {name: "children/a.zip"}, {name: "children/d/b.page.zip"}},
			KindPage, "page.xhtml=", "", "children/memo.txt", "",
		},
		{
			"ページのフォルダの外は警告", "a.page.zip",
			[]zipEntry{{name: "X/page.xhtml"}, {name: "README.txt"}},
			KindPage, "page.xhtml=", "", "README.txt", "",
		},
		{
			"UTF-8 の印のない名前も UTF-8 として読む", "a.page.zip",
			[]zipEntry{{name: "page.xhtml", nonUTF8: true}, {name: "日本語の図.png", data: "j", nonUTF8: true}},
			KindPage, "page.xhtml=,日本語の図.png=j", "", "", "",
		},
		{
			"\\ 区切り", "a.page.zip",
			[]zipEntry{{name: `X\page.xhtml`, data: "x"}, {name: `X\a.png`, data: "a"}},
			KindPage, "a.png=a,page.xhtml=x", "", "", "",
		},
		{
			"フォルダ", "5_資料.folder.zip",
			[]zipEntry{{name: "folder.json", data: "{}"}, child},
			KindFolder, "folder.json={}", "02_子.page.zip", "", "",
		},
		{
			"フォルダ（直下のフォルダの中）", "資料.folder.zip",
			[]zipEntry{{name: "F/folder.json", data: "{}"}, {name: "F/children/02_子.page.zip", data: "zip"}},
			KindFolder, "folder.json={}", "02_子.page.zip", "", "",
		},
		{
			"フォルダ（folder.json なし）", "資料.folder.zip",
			[]zipEntry{child},
			KindFolder, "", "02_子.page.zip", "", "",
		},
		{"page.xhtml がない", "a.page.zip", []zipEntry{{name: "a.png"}}, 0, "", "", "", "page.xhtml がありません"},
		{"children/ の中は数えない", "a.page.zip", []zipEntry{{name: "children/page.xhtml"}}, 0, "", "", "", "page.xhtml がありません"},
		{"深すぎる", "a.page.zip", []zipEntry{{name: "a/b/page.xhtml"}}, 0, "", "", "", "page.xhtml がありません"},
		{"2 つある", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "X/page.xhtml"}}, 0, "", "", "", "2 つあります"},
		{"フォルダの中に page.xhtml", "a.folder.zip", []zipEntry{{name: "folder.json"}, {name: "page.xhtml"}}, 0, "", "", "", "種類"},
		{"外に出る名前", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "../evil.png"}}, 0, "", "", "", "外に出る"},
		{"中で外に出る名前", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "x/../../evil.png"}}, 0, "", "", "", "外に出る"},
		{"絶対パス", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "/etc/evil"}}, 0, "", "", "", "外に出る"},
		{"ドライブ", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: `C:\evil`}}, 0, "", "", "", "外に出る"},
		{"シンボリックリンク", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "link", data: "/etc/passwd", mode: fs.ModeSymlink | 0o777}}, 0, "", "", "", "シンボリックリンク"},
		{"UTF-8 でない名前", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "\x93\xfa\x96\x7b.png", nonUTF8: true}}, 0, "", "", "", "UTF-8 ではありません"},
		{"同じ名前", "a.page.zip", []zipEntry{{name: "page.xhtml"}, {name: "./page.xhtml"}}, 0, "", "", "", "同じ名前"},
		{"ただの .zip", "a.zip", []zipEntry{{name: "page.xhtml"}}, 0, "", "", "", ".page.zip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			zp := makeZip(t, t.TempDir(), tt.file, tt.entries...)
			tmp := t.TempDir()
			u, err := Unpack(zp, tmp)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want に %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if u.Kind != tt.wantKind {
				t.Errorf("Kind = %v", u.Kind)
			}
			if got := strings.Join(files(t, u.Dir), ","); got != tt.wantFiles {
				t.Errorf("ページのフォルダ = %s, want %s", got, tt.wantFiles)
			}
			if got := strings.Join(u.ChildNames(), ","); got != tt.wantChildren {
				t.Errorf("子 = %s, want %s", got, tt.wantChildren)
			}
			for _, c := range u.Children {
				if b, err := os.ReadFile(c); err != nil || len(b) == 0 {
					t.Errorf("子のアーカイブ %s = %q, %v", c, b, err)
				}
			}
			if w := strings.Join(u.Warnings, "\n"); tt.wantWarn == "" && w != "" || !strings.Contains(w, tt.wantWarn) {
				t.Errorf("警告 = %q, want に %q", w, tt.wantWarn)
			}
		})
	}
}

func TestPackRoundTrip(t *testing.T) {
	src := t.TempDir()
	for name, data := range map[string]string{"page.xhtml": "<title>t</title>\n<p/>", "page.json": "{}", "図 a;b,c.png": "png"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	work := t.TempDir()
	c1 := makeZip(t, work, "01_子.page.zip", zipEntry{name: "page.xhtml"})
	c2 := makeZip(t, work, "02_資料.folder.zip", zipEntry{name: "folder.json"})
	out := filepath.Join(work, "1_親.page.zip")
	if err := Pack(src, []string{c1, c2}, out); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "children/") && f.Method != zip.Store {
			t.Errorf("%s が圧縮されている", f.Name)
		}
		if f.Name == "図 a;b,c.png" && (f.NonUTF8 || f.Flags&0x800 == 0) {
			t.Errorf("%s に UTF-8 の印がない", f.Name)
		}
	}
	_ = zr.Close()

	u, err := Unpack(out, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(files(t, u.Dir), ","); got != "page.json={},page.xhtml=<title>t</title>\n<p/>,図 a;b,c.png=png" {
		t.Errorf("往復 = %s", got)
	}
	if got := strings.Join(u.ChildNames(), ","); got != "01_子.page.zip,02_資料.folder.zip" {
		t.Errorf("子 = %s", got)
	}
	inner, err := Unpack(u.Children[1], t.TempDir())
	if err != nil || inner.Kind != KindFolder {
		t.Errorf("子のアーカイブ = %+v, %v", inner, err)
	}

	if err := os.Mkdir(filepath.Join(src, "children"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "children", "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(work, "bad.page.zip")
	if err := Pack(src, nil, bad); err == nil || !strings.Contains(err.Error(), "children/") {
		t.Errorf("ページのフォルダの中の children/ = %v", err)
	}
	if _, err := os.Stat(bad); err == nil {
		t.Error("失敗したのにアーカイブが残っている")
	}
	if err := Pack(t.TempDir(), []string{c1, c1}, filepath.Join(work, "dup.page.zip")); err == nil {
		t.Error("同じ名前の子が通った")
	}
}
