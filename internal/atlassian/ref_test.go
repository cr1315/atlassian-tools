package atlassian

import (
	"testing"
)

func TestResolveRef(t *testing.T) {
	tests := []struct {
		in       string
		wantSite Site
		wantID   string
		wantErr  bool
	}{
		{"330137615", "", "", true},     // ID だけ
		{` "330137615" `, "", "", true}, // ID だけ（引用符つき）
		{"https://X.atlassian.net/wiki/spaces/NF/pages/330137615/promote", "https://x.atlassian.net", "330137615", false},
		{` "https://x.atlassian.net/wiki/spaces/NF/pages/330137615" `, "https://x.atlassian.net", "330137615", false},
		{"https://x.atlassian.net/wiki/spaces/NF/pages/edit-v2/330137615", "https://x.atlassian.net", "330137615", false},
		{"https://x.atlassian.net/wiki/spaces/NF/pages/123abc/456", "https://x.atlassian.net", "456", false},
		{"https://x.atlassian.net/wiki/spaces/NF/folder/777?atlOrigin=1", "https://x.atlassian.net", "777", false},
		{"https://x.atlassian.net/wiki/pages/viewpage.action?pageId=42", "https://x.atlassian.net", "42", false},
		{"https://x.atlassian.net/wiki/spaces/NF/pages/330137615/promote#section-1", "https://x.atlassian.net", "330137615", false},
		{"https://x.atlassian.net/wiki/x/AbCd", "", "", true},           // 短縮 URL
		{"https://x.atlassian.net/jira/browse/NF-1", "", "", true},      // Confluence ではない
		{"http://x.atlassian.net/wiki/spaces/NF/pages/1", "", "", true}, // https だけ
		{"promote", "", "", true},
		{"https://x.atlassian.net/wiki/spaces/NF/overview", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ResolveRef(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (got.Site != tt.wantSite || got.ID != tt.wantID) {
				t.Errorf("= %+v, want {%s %s}", got, tt.wantSite, tt.wantID)
			}
		})
	}
}

func TestParseSite(t *testing.T) {
	got, err := ParseSite(" https://PRD.atlassian.net/wiki/home ")
	if err != nil || got != "https://prd.atlassian.net" || got.Host() != "prd.atlassian.net" {
		t.Errorf("= %q %q, %v", got, got.Host(), err)
	}
	if _, err := ParseSite("prd.atlassian.net"); err == nil {
		t.Error("スキームのない URL がエラーにならない")
	}
}
