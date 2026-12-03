package page

import (
	"regexp"
	"strconv"
	"strings"
)

const bom = "\uFEFF"

var (
	reTitleOpen = regexp.MustCompile(`^<title(?:\s[^>]*)?>`)
	reEntity    = regexp.MustCompile(`&(?:amp|lt|gt|quot|apos|#[0-9]+|#[xX][0-9a-fA-F]+);`)
)

// ParseTitle は page.xhtml の先頭（BOM と空白は飛ばす）の <title>…</title> を読む。
//
//   - ok は、先頭が <title> だったか。文字が空でも true（<title> はタイトルの場所なので、必ず本文から除く）
//   - title は、参照を HTMLDecode で戻し、空白の続きを 1 つに詰め、前後の空白を除いたもの
//   - rest は、<title> と、その直後の改行 1 つ（\n か \r\n）を除いた本文。FormatTitle が足した 1 行を、
//     ちょうど取り除く（書き出して取り込んでも、本文の先頭に改行が増えない）。ok が false なら、BOM だけを除いた本文
//
// 先頭の <h1> はタイトルとして読まない（本文の見出し）。
func ParseTitle(body string) (title, rest string, ok bool) {
	body = strings.TrimPrefix(body, bom)
	s := strings.TrimLeft(body, " \t\r\n")
	loc := reTitleOpen.FindStringIndex(s)
	if loc == nil {
		return "", body, false
	}
	after := s[loc[1]:]
	end := strings.Index(after, "</title>")
	if end < 0 {
		return "", body, false
	}
	title = strings.Join(strings.Fields(HTMLDecode(after[:end])), " ")
	rest = after[end+len("</title>"):]
	if r, ok := strings.CutPrefix(rest, "\r\n"); ok {
		rest = r
	} else {
		rest = strings.TrimPrefix(rest, "\n")
	}
	return title, rest, true
}

// FormatTitle は書き出すときの先頭の 1 行（改行まで）。
func FormatTitle(title string) string {
	return "<title>" + HTMLEscape(title) + "</title>\n"
}

// HTMLDecode は &amp; &lt; &gt; &quot; &apos; と数値の参照（&#12354; &#x3042;）だけを戻す。
// ほかの名前の参照（&nbsp; など）はそのまま残す。html.UnescapeString は &nbsp; なども戻すので使わない。
func HTMLDecode(s string) string {
	return reEntity.ReplaceAllStringFunc(s, func(e string) string {
		switch e {
		case "&amp;":
			return "&"
		case "&lt;":
			return "<"
		case "&gt;":
			return ">"
		case "&quot;":
			return `"`
		case "&apos;":
			return "'"
		}
		num := e[2 : len(e)-1] // 「&#」と「;」を除く
		base := 10
		if num[0] == 'x' || num[0] == 'X' {
			num, base = num[1:], 16
		}
		n, err := strconv.ParseUint(num, base, 32)
		if err != nil || n == 0 || n > 0x10FFFF || (n >= 0xD800 && n <= 0xDFFF) {
			return e // 文字にならない参照は、そのまま残す
		}
		return string(rune(n))
	})
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "'", "&#39;", `"`, "&quot;")

// HTMLEscape は & < > ' " を &amp; &lt; &gt; &#39; &quot; にする（シェル版の jq の @html と同じ）。
func HTMLEscape(s string) string { return escaper.Replace(s) }
