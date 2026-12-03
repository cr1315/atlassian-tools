package atlassian

import (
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
