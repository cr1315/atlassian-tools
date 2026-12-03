package atlassian

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Ref はページかフォルダの指定。
type Ref struct {
	Site Site
	ID   string
}

var (
	reDigits  = regexp.MustCompile(`^[0-9]+$`)
	reSegment = regexp.MustCompile(`^[a-z0-9-]+$`) // edit-v2 のように読み飛ばす部分
)

// ResolveRef はページかフォルダの URL を読む（changelog/20261201_initial_commit/10_requirement.md の 3.2）。
//
//   - https://<ホスト>/wiki/.../pages/<数字>/... か .../folder/<数字>：pages と folder のうち先に出てくる方の後ろで、
//     最初の数字だけの部分。英小文字・数字・「-」だけの部分（edit-v2、123abc）は読み飛ばす
//   - https://<ホスト>/wiki/...?pageId=<数字>
//
// ID だけ（数字だけ）は、サイトが決まらないので受け付けない。
// 短縮 URL（/wiki/x/...）は ID が読めないので受け付けない。
func ResolveRef(s string) (Ref, error) {
	s = trimRef(s)
	if reDigits.MatchString(s) {
		return Ref{}, fmt.Errorf("ID だけでは指定できません。ページを開いたときのアドレス欄の URL を使ってください: %q", s)
	}

	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Ref{}, fmt.Errorf("ページの URL ではありません: %q", s)
	}
	site := Site("https://" + strings.ToLower(u.Host))
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 || parts[0] != "wiki" {
		return Ref{}, fmt.Errorf("URL が Confluence のもの（/wiki/...）ではありません: %q", s)
	}
	if len(parts) > 1 && parts[1] == "x" {
		return Ref{}, fmt.Errorf("短縮 URL（/wiki/x/...）からは ID が読めません。ページを開いたときのアドレス欄の URL を使ってください: %q", s)
	}

	for i, p := range parts {
		if p != "pages" && p != "folder" {
			continue
		}
		for _, q := range parts[i+1:] {
			if reDigits.MatchString(q) {
				return Ref{Site: site, ID: q}, nil
			}
			if !reSegment.MatchString(q) {
				break
			}
		}
		break // 先に出てきた方だけを見る
	}
	if id := u.Query().Get("pageId"); reDigits.MatchString(id) {
		return Ref{Site: site, ID: id}, nil
	}
	return Ref{}, fmt.Errorf("URL からページかフォルダの ID が読めません: %q", s)
}
