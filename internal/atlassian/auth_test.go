package atlassian

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cr1315/atlassian-tools/internal/netrc"
)

func TestLookupNetrc(t *testing.T) {
	lines := []netrc.Line{
		{Machine: "a.atlassian.net", Login: "me@a.example", Password: "a1"},
		{Machine: "B.Atlassian.NET", Login: "me@b.example", Password: "b1"},
		{Machine: "c.atlassian.net", Login: "first@c.example", Password: "c1"},
		{Machine: "c.atlassian.net", Login: "second@c.example", Password: "c2"},
	}
	tests := []struct {
		name     string
		host     string
		login    string
		wantPass string
		wantOK   bool
	}{
		{"machine だけで当てる", "a.atlassian.net", "", "a1", true},
		{"machine の大文字・小文字は区別しない", "b.atlassian.net", "", "b1", true},
		{"同じ machine は先の方", "c.atlassian.net", "", "c1", true},
		{"login も合わせる", "c.atlassian.net", "second@c.example", "c2", true},
		{"login の大文字・小文字は区別する", "c.atlassian.net", "Second@c.example", "", false},
		{"login が合わない", "a.atlassian.net", "other@a.example", "", false},
		{"machine がない", "d.atlassian.net", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := LookupNetrc(lines, tt.host, tt.login)
			if ok != tt.wantOK || got.Password != tt.wantPass {
				t.Errorf("= %v %v, want password %q %v", got, ok, tt.wantPass, tt.wantOK)
			}
		})
	}
	if _, ok := LookupNetrc(nil, "a.atlassian.net", ""); ok {
		t.Error(".netrc がないのに当たった")
	}
}

// fakePrompter は端末の代わり。呼ばれた順に、渡したラベルを覚える。
type fakePrompter struct {
	terminal bool
	email    string
	token    string
	err      error
	asked    []string
}

func (p *fakePrompter) IsTerminal() bool { return p.terminal }

func (p *fakePrompter) Prompt(label string) (string, error) {
	p.asked = append(p.asked, "email")
	return p.email, p.err
}

func (p *fakePrompter) PromptSecret(label string) (string, error) {
	p.asked = append(p.asked, "token")
	return p.token, p.err
}

func TestResolveCredentials(t *testing.T) {
	lines := []netrc.Line{
		{Machine: "x.atlassian.net", Login: "first@x.example", Password: "netrc-1"},
		{Machine: "x.atlassian.net", Login: "second@x.example", Password: "netrc-2"},
	}
	tests := []struct {
		name      string
		host      string
		email     string
		prompt    *fakePrompter
		want      Credentials
		wantAsked string // 求めた入力（"email,token" など）
		wantErr   string // エラーに含まれること
	}{
		{"-e なし：machine の最初の行", "x.atlassian.net", "", &fakePrompter{}, Credentials{"first@x.example", "netrc-1"}, "", ""},
		{"-e あり：login も合う行", "x.atlassian.net", "second@x.example", &fakePrompter{}, Credentials{"second@x.example", "netrc-2"}, "", ""},
		{"-e なし・行なし：メール、トークンの順に求める", "y.atlassian.net", "", &fakePrompter{terminal: true, email: " me@y.example ", token: " tok\n"}, Credentials{"me@y.example", "tok"}, "email,token", ""},
		{"-e あり・行なし：トークンだけ求める", "x.atlassian.net", "third@x.example", &fakePrompter{terminal: true, token: "tok"}, Credentials{"third@x.example", "tok"}, "token", ""},
		{"端末でない", "y.atlassian.net", "", &fakePrompter{}, Credentials{}, "", "端末でない"},
		{"端末でない（-e あり）", "x.atlassian.net", "third@x.example", &fakePrompter{}, Credentials{}, "", "third@x.example"},
		{"Prompter がない", "y.atlassian.net", "", nil, Credentials{}, "", "端末でない"},
		{"メールアドレスが空", "y.atlassian.net", "", &fakePrompter{terminal: true, email: " ", token: "tok"}, Credentials{}, "email", "メールアドレスが空"},
		{"トークンが空", "y.atlassian.net", "", &fakePrompter{terminal: true, email: "me@y.example", token: ""}, Credentials{}, "email,token", "トークンが空"},
		{"入力を読めない", "y.atlassian.net", "", &fakePrompter{terminal: true, err: errors.New("EOF")}, Credentials{}, "email", "読めません"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Prompter
			if tt.prompt != nil {
				p = tt.prompt
			}
			got, err := ResolveCredentials(tt.host, tt.email, lines, p)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want に %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("= %#v, want %#v（Token %q, want %q）", got, tt.want, got.Token, tt.want.Token)
			}
			if tt.prompt != nil {
				if asked := strings.Join(tt.prompt.asked, ","); asked != tt.wantAsked {
					t.Errorf("求めた入力 = %q, want %q", asked, tt.wantAsked)
				}
			}
		})
	}
}

func TestCredentialsHidesToken(t *testing.T) {
	c := Credentials{Email: "me@x.example", Token: "s3cr3t-token"}
	for _, format := range []string{"%v", "%+v", "%s", "%#v"} {
		for _, v := range []any{c, &c, []Credentials{c}, struct{ C Credentials }{c}} {
			got := fmt.Sprintf(format, v)
			if strings.Contains(got, c.Token) {
				t.Errorf("Sprintf(%q, %T) = %q にトークンが出ている", format, v, got)
			}
			if !strings.Contains(got, c.Email) {
				t.Errorf("Sprintf(%q, %T) = %q にメールアドレスがない", format, v, got)
			}
		}
	}
}
