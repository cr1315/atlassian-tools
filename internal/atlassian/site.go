package atlassian

import (
	"fmt"
	"net/url"
	"strings"
)

// Site は「https://<ホスト名>」。ホスト名は小文字にそろえる。
type Site string

// ParseSite は URL からサイトを取り出す。パス・クエリは捨てる。https だけを受け付ける。
func ParseSite(s string) (Site, error) {
	s = trimRef(s)
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("サイトの URL の形が違います（https://<ホスト名>）: %q", s)
	}
	return Site("https://" + strings.ToLower(u.Host)), nil
}

// Host はホスト名（認証のマップを引くときのキー）。
func (s Site) Host() string { return strings.TrimPrefix(string(s), "https://") }

// trimRef は前後の空白と「"」を取り除く（貼り付けた URL によく付いてくる）。
func trimRef(s string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(s), `"`))
}
