package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func run(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = Main(context.Background(), args, strings.NewReader(""), &out, &errOut, "1.2.3")
	return code, out.String(), errOut.String()
}

func TestCLI(t *testing.T) {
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
		{"知らないコマンド", []string{"upload"}, ExitUsage, "", "知らないコマンド"},
		{"まだない import", []string{"import", "a.page.zip"}, ExitError, "", "まだ作っていません"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := run(tt.args...)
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
