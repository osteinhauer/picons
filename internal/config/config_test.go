package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadMissingFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "gibts-nicht.yaml")
	cfg, err := Load(p, false)
	if err != nil {
		t.Fatalf("fehlende Default-Config darf kein Fehler sein: %v", err)
	}
	if cfg.Host != "localhost" || len(cfg.Sources) != 2 {
		t.Errorf("Defaults falsch: %+v", cfg)
	}
	if _, err := Load(p, true); err == nil {
		t.Error("ausdrücklich angegebene, fehlende Config muss ein Fehler sein")
	}
}

func TestLoadOverridesAndValidate(t *testing.T) {
	p := write(t, `
host: vuuno4kse
timeout: 5s
save_as: ref
sources:
  - path: /picons/A/set/
  - path: picons/B/set
    key: ref
    lookup: probe
pushover:
  token: t
  user: u
  threshold: 50
`)
	cfg, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "vuuno4kse" || cfg.Timeout != 5*time.Second || cfg.SaveAs != "ref" || cfg.Concurrency != 4 {
		t.Errorf("Werte falsch: %+v", cfg)
	}
	if len(cfg.Sources) != 2 || cfg.Sources[0].Path != "picons/A/set" || cfg.Sources[0].Key != KeyName || cfg.Sources[0].Lookup != LookupListing {
		t.Errorf("Quelle 1 falsch: %+v", cfg.Sources)
	}
	if cfg.Sources[1].Key != KeyRef || cfg.Sources[1].Lookup != LookupProbe {
		t.Errorf("Quelle 2 falsch: %+v", cfg.Sources[1])
	}
	if !cfg.Pushover.Enabled() || cfg.Pushover.Threshold != 50 {
		t.Errorf("Pushover falsch: %+v", cfg.Pushover)
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	if _, err := Load(write(t, "hosst: x\n"), true); err == nil || !strings.Contains(err.Error(), "hosst") {
		t.Errorf("Tippfehler muss gemeldet werden, err=%v", err)
	}
}

func TestValidateErrors(t *testing.T) {
	cfg := Default()
	cfg.SaveAs = "beides"
	cfg.Concurrency = 0
	cfg.Sources = []Source{{Path: "x", Key: "id"}}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("Fehler erwartet")
	}
	for _, want := range []string{"save_as", "concurrency", "key"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Fehlermeldung ohne %q: %v", want, err)
		}
	}
}
