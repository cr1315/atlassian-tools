package netrc

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Line
	}{
		{
			name: "複数行に分けて書く",
			in:   "machine a.atlassian.net\n  login me@a.example\n  password tok=en==\n",
			want: []Line{{"a.atlassian.net", "me@a.example", "tok=en=="}},
		},
		{
			name: "1 行に書く・同じ machine が 2 つ",
			in:   "machine a login x password 1\nmachine a login y password 2\n",
			want: []Line{{"a", "x", "1"}, {"a", "y", "2"}},
		},
		{
			name: "足りない行は飛ばす",
			in:   "machine a login x\nmachine b login y password 2\n",
			want: []Line{{"b", "y", "2"}},
		},
		{
			name: "macdef は空の行まで読み飛ばす",
			in:   "macdef init\nmachine evil login e password e\n\nmachine b login y password 2\n",
			want: []Line{{"b", "y", "2"}},
		},
		{
			name: "default が行の最後なら、そこから後ろは読まない",
			in:   "machine a login x password 1\ndefault\nlogin d password d\nmachine b login y password 2\n",
			want: []Line{{"a", "x", "1"}},
		},
		{
			// go コマンドと同じ。default の行は machine がないので使わないが、後ろの machine は読む
			name: "default の後ろに同じ行で続きがあると、後ろも読む",
			in:   "machine a login x password 1\ndefault login d password d\nmachine b login y password 2\n",
			want: []Line{{"a", "x", "1"}, {"b", "y", "2"}},
		},
		{
			name: "CRLF",
			in:   "machine a\r\nlogin x\r\npassword 1\r\n",
			want: []Line{{"a", "x", "1"}},
		},
		{name: "空", in: "", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parse(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("= %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "netrc")
	if err := os.WriteFile(path, []byte("machine a login x password 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		netrc   string
		want    []Line
		wantErr bool
	}{
		{name: "NETRC のファイル", netrc: path, want: []Line{{"a", "x", "1"}}},
		{name: "ファイルがない", netrc: filepath.Join(dir, "none"), want: nil},
		{name: "フォルダは読めない", netrc: dir, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NETRC", tt.netrc)
			got, err := Read()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("= %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestPathHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("NETRC", "")
	t.Setenv("HOME", home)        // Unix
	t.Setenv("USERPROFILE", home) // Windows
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".netrc"); got != want {
		t.Errorf("= %q, want %q", got, want)
	}
}

func TestLineHidesPassword(t *testing.T) {
	l := Line{"a", "x", "secret-token"}
	for _, format := range []string{"%v", "%+v", "%s", "%#v"} {
		if s := fmt.Sprintf(format, l); strings.Contains(s, "secret-token") {
			t.Errorf("%s で password が出ている: %s", format, s)
		}
	}
}
