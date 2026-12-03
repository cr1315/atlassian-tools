// Copyright 2019 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package netrc は .netrc を読む。
//
// Go 本体の cmd/go/internal/auth/netrc.go（go1.27.4）を写したもの。読み方は go コマンドと同じにする。
// 直すときは元の実装に合わせ、この道具だけの読み方を足さない。元から変えたのは次のことだけ。
//
//   - 名前を公開した（netrcLine → Line、parseNetrc → Parse、netrcPath → Path、readNetrc → Read）
//   - Read は一度だけ読んで覚えておく（sync.OnceValues）のをやめた。テストで NETRC を替えられるように
//   - Line は %v で出しても password を伏せる（String・GoString）
package netrc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Line は machine・login・password がそろった 1 件。
type Line struct {
	Machine  string
	Login    string
	Password string
}

// String は password を伏せる。
func (l Line) String() string {
	return "machine " + l.Machine + " login " + l.Login + " password ***"
}

// GoString は %#v でも password を伏せる。
func (l Line) GoString() string {
	return `netrc.Line{Machine:"` + l.Machine + `", Login:"` + l.Login + `", Password:"***"}`
}

// Parse は .netrc の中身を読む。machine・login・password がそろった行だけを返す。
func Parse(data string) []Line {
	// See https://www.gnu.org/software/inetutils/manual/html_node/The-_002enetrc-file.html
	// for documentation on the .netrc format.
	var nrc []Line
	var l Line
	inMacro := false
	for line := range strings.SplitSeq(data, "\n") {
		if inMacro {
			if line == "" {
				inMacro = false
			}
			continue
		}

		f := strings.Fields(line)
		i := 0
		for ; i < len(f)-1; i += 2 {
			// Reset at each "machine" token.
			// “The auto-login process searches the .netrc file for a machine token
			// that matches […]. Once a match is made, the subsequent .netrc tokens
			// are processed, stopping when the end of file is reached or another
			// machine or a default token is encountered.”
			switch f[i] {
			case "machine":
				l = Line{Machine: f[i+1]}
			case "default":
				break //nolint:staticcheck // SA4011。Go 本体のまま残す（何もしない。元と見比べやすいように書き換えない）
			case "login":
				l.Login = f[i+1]
			case "password":
				l.Password = f[i+1]
			case "macdef":
				// “A macro is defined with the specified name; its contents begin with
				// the next .netrc line and continue until a null line (consecutive
				// new-line characters) is encountered.”
				inMacro = true
			}
			if l.Machine != "" && l.Login != "" && l.Password != "" {
				nrc = append(nrc, l)
				l = Line{}
			}
		}

		if i < len(f) && f[i] == "default" {
			// “There can be only one default token, and it must be after all machine tokens.”
			break
		}
	}

	return nrc
}

// Path は .netrc の場所。NETRC → （Windows なら、あれば）ホームの _netrc → ホームの .netrc。
func Path() (string, error) {
	if env := os.Getenv("NETRC"); env != "" {
		return env, nil
	}
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	// Prioritize _netrc on Windows for compatibility.
	if runtime.GOOS == "windows" {
		legacyPath := filepath.Join(dir, "_netrc")
		_, err := os.Stat(legacyPath)
		if err == nil {
			return legacyPath, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}

	}
	// Use the .netrc file (fall back to it if we're on Windows).
	return filepath.Join(dir, ".netrc"), nil
}

// Read は Path の .netrc を読む。ファイルがなければ nil, nil。
func Read() ([]Line, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			err = nil
		}
		return nil, err
	}

	return Parse(string(data)), nil
}
