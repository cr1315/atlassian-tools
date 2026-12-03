package atlassian

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cr1315/atlassian-tools/internal/netrc"
)

// Credentials は Basic 認証のメールアドレスと API トークン。
// %v・%+v・%s・%#v で出しても、トークンは伏せる。
type Credentials struct {
	Email string
	Token string
}

// String はトークンを伏せる。
func (c Credentials) String() string { return fmt.Sprintf("{%s ***}", c.Email) }

// GoString はトークンを伏せる（%#v）。
func (c Credentials) GoString() string {
	return fmt.Sprintf("atlassian.Credentials{Email:%q, Token:\"***\"}", c.Email)
}

// Prompter は端末での入力。① cli が golang.org/x/term で作り、テストでは差し替える。
type Prompter interface {
	// IsTerminal は、入力を求められるか（標準入力と標準エラー出力が端末か）。
	IsTerminal() bool
	// Prompt は、入力を画面に出して 1 行読む。
	Prompt(label string) (string, error)
	// PromptSecret は、入力を画面に出さずに 1 行読む。
	PromptSecret(label string) (string, error)
}

// LookupNetrc は .netrc の行から、host の最初の行を探す（changelog/20261201_initial_commit/10_requirement.md の 3.5）。
//
//   - machine の大文字・小文字は区別しない
//   - login が空でなければ、login も同じ（大文字・小文字も同じ）行だけを見る（curl と同じ）
func LookupNetrc(lines []netrc.Line, host, login string) (netrc.Line, bool) {
	for _, l := range lines {
		if strings.EqualFold(l.Machine, host) && (login == "" || l.Login == login) {
			return l, true
		}
	}
	return netrc.Line{}, false
}

// ResolveCredentials は host の認証を決める（changelog/20261201_initial_commit/10_requirement.md の 3.5）。
//
//   - email（-e）が空：machine が合う最初の行。なければメールアドレス、トークンの順に入力を求める
//   - email がある：machine と login が合う最初の行のトークン。なければトークンの入力を求める
//
// 端末でなければ（prompt が nil のときも）入力を求めずに止まる。入力が空でも止まる。
func ResolveCredentials(host, email string, lines []netrc.Line, prompt Prompter) (Credentials, error) {
	if l, ok := LookupNetrc(lines, host, email); ok {
		return Credentials{Email: l.Login, Token: l.Password}, nil
	}
	if prompt == nil || !prompt.IsTerminal() {
		if email == "" {
			return Credentials{}, fmt.Errorf("%s の認証が .netrc にありません。端末でないので入力も求められません（.netrc に machine %s login <メールアドレス> password <API トークン> の行を書いてください）", host, host)
		}
		return Credentials{}, fmt.Errorf("%s・%s の認証が .netrc にありません。端末でないので入力も求められません（.netrc に machine %s login %s password <API トークン> の行を書いてください）", host, email, host, email)
	}
	if email == "" {
		s, err := prompt.Prompt(fmt.Sprintf("%s のメールアドレス: ", host))
		if err != nil {
			return Credentials{}, fmt.Errorf("メールアドレスを読めません: %w", err)
		}
		if email = strings.TrimSpace(s); email == "" {
			return Credentials{}, errors.New("メールアドレスが空です")
		}
	}
	s, err := prompt.PromptSecret(fmt.Sprintf("%s の API トークン（%s）: ", host, email))
	if err != nil {
		return Credentials{}, fmt.Errorf("API トークンを読めません: %w", err)
	}
	token := strings.TrimSpace(s)
	if token == "" {
		return Credentials{}, errors.New("API トークンが空です")
	}
	return Credentials{Email: email, Token: token}, nil
}
