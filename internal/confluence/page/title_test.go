package page

import "testing"

func TestParseTitle(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantTitle string
		wantRest  string
		wantOK    bool
	}{
		{"ふつう", "<title>手順</title>\n<p>x</p>", "手順", "<p>x</p>", true},
		{"改行は 1 つだけ除く", "<title>手順</title>\n\n<p>x</p>", "手順", "\n<p>x</p>", true},
		{"CRLF", "<title>手順</title>\r\n<p>x</p>", "手順", "<p>x</p>", true},
		{"BOM と空白", "\uFEFF \n<title>手順</title><p>x</p>", "手順", "<p>x</p>", true},
		{"属性", `<title lang="ja">手順</title><p>x</p>`, "手順", "<p>x</p>", true},
		{"参照", "<title>A &amp; B &lt;C&gt; &quot;D&quot; &apos;E&apos; &#12354;&#x3042; &nbsp;</title>", `A & B <C> "D" 'E' ああ &nbsp;`, "", true},
		{"空白を詰める", "<title>  A \n\t B  </title>", "A B", "", true},
		{"空", "<title></title><p>x</p>", "", "<p>x</p>", true},
		{"h1 は本文", "<h1>見出し</h1><p>x</p>", "", "<h1>見出し</h1><p>x</p>", false},
		{"BOM だけ除く", "\uFEFF<p>x</p>", "", "<p>x</p>", false},
		{"閉じていない", "<title>手順<p>x</p>", "", "<title>手順<p>x</p>", false},
		{"先頭ではない", "<p>x</p><title>手順</title>", "", "<p>x</p><title>手順</title>", false},
		{"titlex は別の要素", "<titlex>手順</titlex>", "", "<titlex>手順</titlex>", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			title, rest, ok := ParseTitle(tt.in)
			if title != tt.wantTitle || rest != tt.wantRest || ok != tt.wantOK {
				t.Errorf("= (%q, %q, %v), want (%q, %q, %v)", title, rest, ok, tt.wantTitle, tt.wantRest, tt.wantOK)
			}
		})
	}
}

func TestHTMLDecodeInvalid(t *testing.T) {
	for _, in := range []string{"&#0;", "&#xD800;", "&#x110000;", "&#99999999999;"} {
		if got := HTMLDecode(in); got != in {
			t.Errorf("HTMLDecode(%q) = %q, want そのまま", in, got)
		}
	}
}

func TestFormatTitleRoundTrip(t *testing.T) {
	for _, title := range []string{`A & B <C> "D" 'E'`, "日産の Sonar を通す：指摘の潰し方", ""} {
		got, _, ok := ParseTitle(FormatTitle(title) + "<p>x</p>")
		if !ok || got != title {
			t.Errorf("往復 %q → %q (%v)", title, got, ok)
		}
	}
	if got := FormatTitle(`A & 'B'`); got != "<title>A &amp; &#39;B&#39;</title>\n" {
		t.Errorf("FormatTitle = %q", got)
	}
}
