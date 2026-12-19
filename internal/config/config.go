// Package config lädt und prüft die Konfiguration von picons-update.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultPath ist der Ort der Config auf der Box.
const DefaultPath = "/etc/picons-update/config.yaml"

// Key bestimmt, wie die Picons einer Quelle benannt sind.
type Key string

const (
	KeyName Key = "name" // Dateiname = Sendername, z.B. "Das Erste HD.png"
	KeyRef  Key = "ref"  // Dateiname = Service-Referenz, z.B. "1_0_19_283D_3FB_1_C00000_0_0_0.png"
)

// Lookup bestimmt, wie in einer Quelle gesucht wird.
type Lookup string

const (
	LookupListing Lookup = "listing" // Verzeichnisliste einmal laden, lokal abgleichen
	LookupProbe   Lookup = "probe"   // pro Sender eine Anfrage auf Verdacht
)

// Source ist ein Picon-Set auf dem Server.
type Source struct {
	Path   string `yaml:"path"`
	Key    Key    `yaml:"key"`
	Lookup Lookup `yaml:"lookup"`
}

// Pushover konfiguriert Benachrichtigungen.
type Pushover struct {
	Token     string `yaml:"token"`
	User      string `yaml:"user"`
	Priority  int    `yaml:"priority"`
	Threshold int    `yaml:"threshold"`
}

// Enabled meldet, ob Pushover konfiguriert ist.
func (p Pushover) Enabled() bool { return p.Token != "" && p.User != "" }

// Config ist die vollständige Konfiguration.
type Config struct {
	Host        string        `yaml:"host"`
	Username    string        `yaml:"username"`
	Password    string        `yaml:"password"`
	Server      string        `yaml:"server"`
	PiconDir    string        `yaml:"picon_dir"`
	SaveAs      string        `yaml:"save_as"`
	Concurrency int           `yaml:"concurrency"`
	Timeout     time.Duration `yaml:"timeout"`
	Sources     []Source      `yaml:"sources"`
	Pushover    Pushover      `yaml:"pushover"`
}

// DefaultSources sind die Quellen, wenn die Config keine nennt.
func DefaultSources() []Source {
	return []Source{
		{Path: "picons/NaseDC/by_Name_13.0&19.2E_DVB-C_T2_NaseDC_XPicons_transparent_220x132_32bit_NaseDC", Key: KeyName, Lookup: LookupListing},
		{Path: "picons/LinuxLover2012/ASTRA19_LINUXLOVER2012_HD_PICONS_FLUID_300x130_32BIT_KOMPLETT", Key: KeyRef, Lookup: LookupListing},
	}
}

// Default liefert die Konfiguration ohne Config-Datei.
func Default() Config {
	return Config{
		Host:        "localhost",
		Server:      "http://picons.vuplus-support.org/",
		PiconDir:    "/usr/share/enigma2/picon/",
		SaveAs:      "all",
		Concurrency: 4,
		Timeout:     30 * time.Second,
		Sources:     DefaultSources(),
		Pushover:    Pushover{Threshold: 1},
	}
}

// Load liest die Config-Datei über die Defaults. Fehlt die Datei und wurde
// sie nicht ausdrücklich angegeben, gelten nur die Defaults.
func Load(path string, explicit bool) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !explicit {
			return cfg, nil
		}
		return cfg, fmt.Errorf("Config %s nicht lesbar: %w", path, err)
	}
	cfg.Sources = nil
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return cfg, fmt.Errorf("Config %s ungültig: %w", path, err)
	}
	if len(cfg.Sources) == 0 {
		cfg.Sources = DefaultSources()
	}
	return cfg, nil
}

// Validate setzt Defaults pro Quelle und prüft alle Werte.
func (c *Config) Validate() error {
	var errs []error
	if strings.TrimSpace(c.Host) == "" {
		errs = append(errs, errors.New("host fehlt"))
	}
	if !strings.HasPrefix(c.Server, "http://") && !strings.HasPrefix(c.Server, "https://") {
		errs = append(errs, fmt.Errorf("server %q muss mit http:// oder https:// beginnen", c.Server))
	}
	if !strings.HasSuffix(c.Server, "/") {
		c.Server += "/"
	}
	if strings.TrimSpace(c.PiconDir) == "" {
		errs = append(errs, errors.New("picon_dir fehlt"))
	}
	switch c.SaveAs {
	case "name", "ref", "all":
	default:
		errs = append(errs, fmt.Errorf("save_as %q ungültig (name|ref|all)", c.SaveAs))
	}
	if c.Concurrency < 1 || c.Concurrency > 32 {
		errs = append(errs, fmt.Errorf("concurrency %d ungültig (1–32)", c.Concurrency))
	}
	if c.Timeout <= 0 {
		errs = append(errs, fmt.Errorf("timeout %s ungültig", c.Timeout))
	}
	if c.Pushover.Priority < -2 || c.Pushover.Priority > 2 {
		errs = append(errs, fmt.Errorf("pushover.priority %d ungültig (-2–2)", c.Pushover.Priority))
	}
	if c.Pushover.Threshold < 0 {
		errs = append(errs, fmt.Errorf("pushover.threshold %d ungültig (>= 0)", c.Pushover.Threshold))
	}
	if len(c.Sources) == 0 {
		errs = append(errs, errors.New("keine Quellen konfiguriert"))
	}
	for i := range c.Sources {
		s := &c.Sources[i]
		s.Path = strings.Trim(strings.TrimSpace(s.Path), "/")
		if s.Key == "" {
			s.Key = KeyName
		}
		if s.Lookup == "" {
			s.Lookup = LookupListing
		}
		if s.Path == "" {
			errs = append(errs, fmt.Errorf("sources[%d]: path fehlt", i))
		}
		if s.Key != KeyName && s.Key != KeyRef {
			errs = append(errs, fmt.Errorf("sources[%d]: key %q ungültig (name|ref)", i, s.Key))
		}
		if s.Lookup != LookupListing && s.Lookup != LookupProbe {
			errs = append(errs, fmt.Errorf("sources[%d]: lookup %q ungültig (listing|probe)", i, s.Lookup))
		}
	}
	return errors.Join(errs...)
}
