package atlassian

import (
	"strings"

	"github.com/cr1315/atlassian-tools/internal/netrc"
)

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
