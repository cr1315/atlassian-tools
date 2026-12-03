package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

// terminal は端末での入力（atlassian.Prompter）。問いは標準エラー出力に出す。
type terminal struct {
	in  *os.File
	out *os.File
	r   *bufio.Reader
}

func newTerminal(in, out *os.File) *terminal {
	return &terminal{in: in, out: out, r: bufio.NewReader(in)}
}

// IsTerminal は、標準入力と標準エラー出力の両方が端末か（パイプ・CI では入力を求めない）。
func (t *terminal) IsTerminal() bool {
	return term.IsTerminal(int(t.in.Fd())) && term.IsTerminal(int(t.out.Fd()))
}

func (t *terminal) Prompt(label string) (string, error) {
	fmt.Fprint(t.out, label)
	line, err := t.r.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") { // 最後の行に改行がなくても読む
		return "", err
	}
	return line, nil
}

// PromptSecret は、入力を画面に出さずに読む。
func (t *terminal) PromptSecret(label string) (string, error) {
	fmt.Fprint(t.out, label)
	b, err := term.ReadPassword(int(t.in.Fd()))
	fmt.Fprintln(t.out)
	return string(b), err
}
