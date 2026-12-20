// Package source findet Picons in den Sets auf dem Picon-Server.
package source

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"quarrymen/picons/internal/config"
	"quarrymen/picons/internal/match"
)

// Stufen des Abgleichs, in dieser Reihenfolge.
const (
	StageExact      = "exakt"
	StageWhitespace = "leerzeichen"
	StageCase       = "gross-klein"
	StageCompact    = "kompakt" // ohne Leerzeichen, - und _; nur bei key: name, nur eindeutig
)

// Attempt ist ein Suchversuch, für Report und Diagnose.
type Attempt struct {
	Source string `json:"source"`
	Stage  string `json:"stage"`
	File   string `json:"file"`
	URL    string `json:"url,omitempty"`
	Result string `json:"result"`
}

// Hit ist ein gefundenes Picon.
type Hit struct {
	File  string
	URL   string
	Stage string
	Data  []byte // bei probe schon geladen, sonst nil
}

// Resolver sucht Picons in einer Quelle.
type Resolver interface {
	Source() config.Source
	// Prepare lädt, was vor der Suche nötig ist (die Verzeichnisliste).
	Prepare(ctx context.Context) error
	// Find sucht file. Kein Treffer: nil, nil. Fehler: vorübergehendes Problem.
	Find(ctx context.Context, file string) (*Hit, []Attempt, error)
	// Files liefert alle Dateien der Quelle, falls bekannt (nur listing).
	Files() []string
}

// New baut den Resolver für eine Quelle.
func New(src config.Source, server string, f *Fetcher) Resolver {
	base := server + EscapePath(src.Path) + "/"
	if src.Lookup == config.LookupProbe {
		return &probe{src: src, base: base, f: f}
	}
	return &listing{src: src, base: base, f: f}
}

// EscapePath escaped jedes Pfadsegment einzeln.
func EscapePath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// ---- listing ----

// ErrEmptyListing: die Verzeichnisliste kam an, enthält aber keine PNG-Dateien.
// Das kann vorübergehend sein (Set wird auf dem Server gerade neu befüllt).
var ErrEmptyListing = errors.New("enthält keine PNG-Dateien")

type listing struct {
	src       config.Source
	base      string
	f         *Fetcher
	files     []string
	exact     map[string]bool
	collapsed map[string]string
	folded    map[string]string
	compact   map[string][]string
}

func (l *listing) Source() config.Source { return l.src }
func (l *listing) Files() []string       { return l.files }

func (l *listing) Prepare(ctx context.Context) error {
	body, err := l.f.Get(ctx, l.base)
	if err != nil {
		return fmt.Errorf("Verzeichnisliste %s nicht ladbar: %w", l.base, err)
	}
	files := ParseListing(string(body))
	if len(files) == 0 {
		return fmt.Errorf("Verzeichnisliste %s %w – liefert der Server noch Verzeichnislisten? (sonst lookup: probe)", l.base, ErrEmptyListing)
	}
	l.files = files
	l.exact = make(map[string]bool, len(files))
	l.collapsed = make(map[string]string, len(files))
	l.folded = make(map[string]string, len(files))
	l.compact = make(map[string][]string, len(files))
	for _, f := range files { // sortiert: bei Mehrdeutigkeit gewinnt der erste
		l.exact[f] = true
		if _, ok := l.collapsed[match.Collapse(f)]; !ok {
			l.collapsed[match.Collapse(f)] = f
		}
		if _, ok := l.folded[match.Fold(f)]; !ok {
			l.folded[match.Fold(f)] = f
		}
		c := match.Compact(f)
		l.compact[c] = append(l.compact[c], f)
	}
	return nil
}

func (l *listing) Find(_ context.Context, file string) (*Hit, []Attempt, error) {
	var attempts []Attempt
	try := func(stage, key string, lookup func(string) (string, bool)) *Hit {
		got, ok := lookup(key)
		a := Attempt{Source: l.src.Path, Stage: stage, File: key, Result: "nicht in Liste"}
		if ok {
			a.Result = "Treffer: " + got
			a.URL = l.base + url.PathEscape(got)
		}
		attempts = append(attempts, a)
		if !ok {
			return nil
		}
		return &Hit{File: got, URL: a.URL, Stage: stage}
	}
	if h := try(StageExact, file, func(k string) (string, bool) { return k, l.exact[k] }); h != nil {
		return h, attempts, nil
	}
	// spätere Stufen tauchen im Report nur auf, wenn sie den Namen verändern –
	// gesucht wird trotzdem, weil sich die Liste-Seite unterscheiden kann
	collapsed, folded := match.Collapse(file), match.Fold(file)
	if h := try(StageWhitespace, collapsed, func(k string) (string, bool) { v, ok := l.collapsed[k]; return v, ok }); h != nil {
		return h, attempts, nil
	}
	if collapsed == file {
		attempts = attempts[:len(attempts)-1]
	}
	if h := try(StageCase, folded, func(k string) (string, bool) { v, ok := l.folded[k]; return v, ok }); h != nil {
		return h, attempts, nil
	}
	if folded == collapsed {
		attempts = attempts[:len(attempts)-1]
	}
	// kompakt nur bei Namen (bei Refs würden "_" entfernt und Refs verwechselbar)
	// und nur, wenn genau eine Datei passt
	if l.src.Key != config.KeyName {
		return nil, attempts, nil
	}
	key := match.Compact(file)
	a := Attempt{Source: l.src.Path, Stage: StageCompact, File: key, Result: "nicht in Liste"}
	switch got := l.compact[key]; len(got) {
	case 0:
	case 1:
		a.Result, a.URL = "Treffer: "+got[0], l.base+url.PathEscape(got[0])
		attempts = append(attempts, a)
		return &Hit{File: got[0], URL: a.URL, Stage: StageCompact}, attempts, nil
	default:
		a.Result = "mehrdeutig: " + strings.Join(got, " | ")
	}
	if key != folded {
		attempts = append(attempts, a)
	}
	return nil, attempts, nil
}

var hrefRe = regexp.MustCompile(`href="([^"]+)"`)

// ParseListing liest die PNG-Dateinamen aus einer HTML-Verzeichnisliste.
func ParseListing(body string) []string {
	seen := map[string]bool{}
	var files []string
	for _, m := range hrefRe.FindAllStringSubmatch(body, -1) {
		href := html.UnescapeString(m[1])
		if strings.Contains(href, "/") || strings.HasPrefix(href, "?") {
			continue
		}
		name, err := url.PathUnescape(href)
		if err != nil || !strings.HasSuffix(strings.ToLower(name), ".png") || seen[name] {
			continue
		}
		seen[name] = true
		files = append(files, name)
	}
	sort.Strings(files)
	return files
}

// ---- probe ----

type probe struct {
	src  config.Source
	base string
	f    *Fetcher
}

func (p *probe) Source() config.Source         { return p.src }
func (p *probe) Files() []string               { return nil }
func (p *probe) Prepare(context.Context) error { return nil }

func (p *probe) Find(ctx context.Context, file string) (*Hit, []Attempt, error) {
	var attempts []Attempt
	candidates := []struct{ stage, file string }{{StageExact, file}}
	if c := match.Collapse(file); c != file {
		candidates = append(candidates, struct{ stage, file string }{StageWhitespace, c})
	}
	for _, c := range candidates {
		u := p.base + url.PathEscape(c.file)
		data, err := p.f.Get(ctx, u)
		a := Attempt{Source: p.src.Path, Stage: c.stage, File: c.file, URL: u}
		switch {
		case err == nil:
			a.Result = "Treffer"
			attempts = append(attempts, a)
			return &Hit{File: c.file, URL: u, Stage: c.stage, Data: data}, attempts, nil
		case errors.Is(err, ErrNotFound):
			a.Result = "404"
			attempts = append(attempts, a)
		default:
			a.Result = "Fehler: " + err.Error()
			attempts = append(attempts, a)
			return nil, attempts, err
		}
	}
	return nil, attempts, nil
}
