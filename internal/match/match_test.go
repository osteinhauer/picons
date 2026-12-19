package match

import (
	"reflect"
	"testing"

	"quarrymen/picons/internal/config"
	"quarrymen/picons/internal/webif"
)

func TestFilenames(t *testing.T) {
	tests := []struct {
		name, ref     string
		byName, byRef string
	}{
		{"Das Erste HD", "1:0:19:283D:3FB:1:C00000:0:0:0:", "Das Erste HD.png", "1_0_19_283D_3FB_1_C00000_0_0_0.png"},
		{"AC/DC Radio", "1:0:2:1:2:3:0:0:0:0:", "ACDC Radio.png", "1_0_2_1_2_3_0_0_0_0.png"},
		{"ohne Doppelpunkt", "1:0:1:A:B:C:0:0:0:0", "ohne Doppelpunkt.png", "1_0_1_A_B_C_0_0_0_0.png"},
	}
	for _, tt := range tests {
		s := webif.Service{Name: tt.name, Ref: tt.ref}
		if got := Filename(s, config.KeyName); got != tt.byName {
			t.Errorf("Filename(%q, name) = %q, want %q", tt.name, got, tt.byName)
		}
		if got := Filename(s, config.KeyRef); got != tt.byRef {
			t.Errorf("Filename(%q, ref) = %q, want %q", tt.ref, got, tt.byRef)
		}
	}
}

func TestTargetFiles(t *testing.T) {
	s := webif.Service{Name: "ZDF HD", Ref: "1:0:19:2B66:3F3:1:C00000:0:0:0:"}
	tests := map[string][]string{
		"name": {"ZDF HD.png"},
		"ref":  {"1_0_19_2B66_3F3_1_C00000_0_0_0.png"},
		"all":  {"1_0_19_2B66_3F3_1_C00000_0_0_0.png", "ZDF HD.png"},
	}
	for saveAs, want := range tests {
		if got := TargetFiles(s, saveAs); !reflect.DeepEqual(got, want) {
			t.Errorf("TargetFiles(%s) = %v, want %v", saveAs, got, want)
		}
	}
}

func TestSkip(t *testing.T) {
	tests := map[string]bool{
		".":            true,
		"...":          true,
		" . ":          true,
		"(...)":        true,
		"(.)":          true,
		"1a SID 0x2F":  true,
		"12B SID 0xff": true,
		"Das Erste HD": false,
		".1.":          false,
		"(ARD)":        false,
		"SID 0x2F":     false,
	}
	for name, want := range tests {
		got, reason := Skip(webif.Service{Name: name})
		if got != want {
			t.Errorf("Skip(%q) = %v (%s), want %v", name, got, reason, want)
		}
		if got && reason == "" {
			t.Errorf("Skip(%q): Grund fehlt", name)
		}
	}
}

func TestCollapseFold(t *testing.T) {
	if got := Collapse("  ZDF   neo\tHD "); got != "ZDF neo HD" {
		t.Errorf("Collapse = %q", got)
	}
	if got := Fold("  ZDF   NEO "); got != "zdf neo" {
		t.Errorf("Fold = %q", got)
	}
	for in, want := range map[string]string{
		" Das Erste HD .png": "Das Erste HD.png",
		"ZDF  HD.png":        "ZDF HD.png",
		"Kika  hd.PNG":       "Kika hd.PNG",
		".png":               ".png",
	} {
		if got := Collapse(in); got != want {
			t.Errorf("Collapse(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompact(t *testing.T) {
	for in, want := range map[string]string{
		"ZDF info HD.png":  "zdfinfohd.png",
		"ZDF-info HD.png":  "zdfinfohd.png",
		"ZDFinfo HD.png":   "zdfinfohd.png",
		"zdf_neo HD.PNG":   "zdfneohd.png",
		" Das  Erste HD ":  "daserstehd",
		"Sky Sport 1+.png": "skysport1+.png",
	} {
		if got := Compact(in); got != want {
			t.Errorf("Compact(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSimilar(t *testing.T) {
	files := []string{"Xplore.png", "E!.png", "T+.png", "Das Erste HD.png", "Das Erste.png", "ZDF HD.png", "zdf_neo HD.png"}
	got := Similar("ALT_Xplore.png", files, 3)
	if len(got) == 0 || got[0] != "Xplore.png" {
		t.Errorf("Similar(ALT_Xplore) = %v, want Xplore.png zuerst", got)
	}
	for _, g := range got {
		if g == "E!.png" || g == "T+.png" {
			t.Errorf("Similar(ALT_Xplore) enthält Rauschen %q", g)
		}
	}
	got = Similar("Das Erstee HD", files, 2)
	if len(got) == 0 || got[0] != "Das Erste HD.png" {
		t.Errorf("Similar(Das Erstee HD) = %v", got)
	}
	if got := Similar("völlig anders", files, 3); len(got) != 0 {
		t.Errorf("Similar(völlig anders) = %v, want nichts", got)
	}
}
