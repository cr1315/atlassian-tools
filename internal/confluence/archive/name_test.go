package archive

import (
	"strings"
	"testing"
)

func TestParseName(t *testing.T) {
	tests := []struct {
		in      string
		want    Name
		wantErr bool
	}{
		{"330137615_promote.page.zip", Name{KindPage, "330137615", "promote"}, false},
		{`C:\out\330137615_promote.PAGE.ZIP`, Name{KindPage, "330137615", "promote"}, false},
		{"out/01_overview.page.zip", Name{KindPage, "01", "overview"}, false},
		{"777_設計.folder.zip", Name{KindFolder, "777", "設計"}, false},
		{"sonar.page.zip", Name{KindPage, "", "sonar"}, false},
		{"2026_plan.page.zip", Name{KindPage, "2026", "plan"}, false}, // 数字で始まる名前は Prefix に入る（ID としては使わない）
		{"330137615_promote.zip", Name{}, true},                       // 種類が分からない
		{"promote.tar.gz", Name{}, true},
		{".page.zip", Name{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseName(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("= %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSafeName(t *testing.T) {
	tests := map[string]string{
		`日産の Sonar を通す：指摘の潰し方`:  "日産の_Sonar_を通す：指摘の潰し方",
		`a/b\c:d*e?f"g<h>i|j`:   "a_b_c_d_e_f_g_h_i_j",
		"  前後  ":                "前後",
		strings.Repeat("あ", 70): strings.Repeat("あ", 60),
	}
	for in, want := range tests {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFileNameRoundTrip(t *testing.T) {
	name := FileName(KindFolder, "777", "設計 / 方針")
	if name != "777_設計_方針.folder.zip" {
		t.Fatalf("FileName = %q", name)
	}
	got, err := ParseName(name)
	if err != nil || got != (Name{KindFolder, "777", "設計_方針"}) {
		t.Errorf("ParseName(%q) = %+v, %v", name, got, err)
	}
}
