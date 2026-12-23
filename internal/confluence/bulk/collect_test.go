package bulk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectArchives(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{
		"a.page.zip", "b.page.zip", "c.FOLDER.ZIP", "1.page.zip", "[1].page.zip", // アーカイブ
		"plain.zip", "note.txt", // アーカイブでない
		filepath.Join("sub", "d.page.zip"),
		filepath.Join("noarchive", "plain.zip"),
	} {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "x.page.zip"), 0o755); err != nil { // アーカイブの名前のフォルダ
		t.Fatal(err)
	}
	at := func(n string) string { return filepath.Join(dir, n) }
	allTop := []string{"1.page.zip", "[1].page.zip", "a.page.zip", "b.page.zip", "c.FOLDER.ZIP"} // 名前の順

	tests := []struct {
		name    string
		args    []string
		want    []string // dir からの相対
		wantErr string
	}{
		{"ファイル", []string{at("a.page.zip")}, []string{"a.page.zip"}, ""},
		{"ファイル 2 つは引数の順", []string{at("b.page.zip"), at("a.page.zip")}, []string{"b.page.zip", "a.page.zip"}, ""},
		{"フォルダは直下のアーカイブだけ（名前の順）", []string{dir}, allTop, ""},
		{"フォルダの末尾の区切り", []string{dir + string(filepath.Separator)}, allTop, ""},
		{"パターン", []string{at("*.page.zip")}, []string{"1.page.zip", "[1].page.zip", "a.page.zip", "b.page.zip"}, ""},
		{"パターン * はアーカイブでないものを飛ばす", []string{at("*")}, allTop, ""},
		{"深いところはパターンで", []string{at(filepath.Join("*", "*.page.zip"))}, []string{filepath.Join("sub", "d.page.zip")}, ""},
		{"実在する名前はパターンとして読まない", []string{at("[1].page.zip")}, []string{"[1].page.zip"}, ""},
		{"重複は最初の 1 回だけ", []string{at("a.page.zip"), dir, at("a.page.zip")}, []string{"a.page.zip", "1.page.zip", "[1].page.zip", "b.page.zip", "c.FOLDER.ZIP"}, ""},
		{"ただの .zip のファイル", []string{at("plain.zip")}, nil, ".page.zip"},
		{"ないファイル", []string{at("none.page.zip")}, nil, "開けません"},
		{"アーカイブのないフォルダ", []string{at("noarchive")}, nil, "直下に、アーカイブ"},
		{"当たらないパターン", []string{at("*.none")}, nil, "当たるアーカイブ"},
		{"アーカイブでないものだけに当たるパターン", []string{at("*.txt")}, nil, "当たるアーカイブ"},
		{"読めないパターン", []string{at("[")}, nil, "パターンを読めません"},
		{"1 つでも誤りなら止める", []string{at("a.page.zip"), at("none.page.zip")}, nil, "開けません"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CollectArchives(tt.args)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("err = %v, want に %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var rel []string
			for _, p := range got {
				r, err := filepath.Rel(dir, p)
				if err != nil {
					t.Fatal(err)
				}
				rel = append(rel, r)
			}
			if strings.Join(rel, "|") != strings.Join(tt.want, "|") {
				t.Errorf("= %v, want %v", rel, tt.want)
			}
		})
	}
}
