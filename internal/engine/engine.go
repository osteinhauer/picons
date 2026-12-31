// Package engine führt den Abgleich aus: Index prüfen, Sender holen,
// Picons suchen, laden und schreiben.
package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"quarrymen/picons/internal/config"
	"quarrymen/picons/internal/match"
	"quarrymen/picons/internal/source"
	"quarrymen/picons/internal/webif"
)

// MinQueriesForBrokenCheck: ab so vielen Anfragen ohne Treffer gilt eine Quelle als kaputt.
const MinQueriesForBrokenCheck = 20

// LastrunFile liegt im Picon-Verzeichnis.
const LastrunFile = ".picons-update.lastrun"

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// Status eines Senders.
type Status string

const (
	Found   Status = "gefunden"
	Missing Status = "fehlt"
	Skipped Status = "übersprungen"
	Error   Status = "fehler"
)

// Write-Zustände einer Datei.
const (
	WriteNew       = "neu"
	WriteUpdated   = "aktualisiert"
	WriteUnchanged = "unverändert"
)

// Written ist eine geschriebene Datei.
type Written struct {
	File  string `json:"file"`
	State string `json:"state"`
}

// Result ist das Ergebnis für einen Sender.
type Result struct {
	Name       string           `json:"name"`
	Ref        string           `json:"ref"`
	Kind       webif.Kind       `json:"kind"`
	Status     Status           `json:"status"`
	Reason     string           `json:"reason,omitempty"`
	Source     string           `json:"source,omitempty"`
	Stage      string           `json:"stage,omitempty"`
	RemoteFile string           `json:"remote_file,omitempty"`
	URL        string           `json:"url,omitempty"`
	Attempts   []source.Attempt `json:"attempts,omitempty"`
	Written    []Written        `json:"written,omitempty"`

	gone bool // gelistet, aber Download lieferte 404: später erneut versuchen
}

// SourceStat fasst eine Quelle zusammen.
type SourceStat struct {
	Path    string `json:"path"`
	Key     string `json:"key"`
	Lookup  string `json:"lookup"`
	Date    string `json:"date"`
	Files   int    `json:"files,omitempty"`
	Queries int64  `json:"queries"`
	Hits    int64  `json:"hits"`
	Broken  bool   `json:"broken"`
}

// Summary zählt die Ergebnisse.
type Summary struct {
	Total     int `json:"total"`
	Found     int `json:"found"`
	Missing   int `json:"missing"`
	Skipped   int `json:"skipped"`
	Errors    int `json:"errors"`
	New       int `json:"new"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
}

// Summarize zählt Ergebnisse.
func Summarize(results []Result) Summary {
	var s Summary
	s.Total = len(results)
	for _, r := range results {
		switch r.Status {
		case Found:
			s.Found++
		case Missing:
			s.Missing++
		case Skipped:
			s.Skipped++
		case Error:
			s.Errors++
		}
		for _, w := range r.Written {
			switch w.State {
			case WriteNew:
				s.New++
			case WriteUpdated:
				s.Updated++
			case WriteUnchanged:
				s.Unchanged++
			}
		}
	}
	return s
}

// Engine hält alles, was ein Lauf braucht.
type Engine struct {
	Cfg      config.Config
	Fetcher  *source.Fetcher
	WebIF    *webif.Client
	Log      *slog.Logger
	Progress func(done, total int) // optional

	// Verzeichnislisten: so oft erneut laden, wenn sie leer oder geschrumpft
	// sind (0 = nicht warten), erste Wartezeit (danach verdoppelt).
	ListingRetries int
	ListingBackoff time.Duration
	// AcceptShrink: geschrumpfte Verzeichnislisten übernehmen (run --force).
	AcceptShrink bool
	// 404 für Dateien, die in der Verzeichnisliste stehen (Set wird gerade neu
	// aufgebaut): so viele Nachläufe, erste Wartezeit (danach verdoppelt).
	NotFoundRetries int
	NotFoundBackoff time.Duration

	writeMu sync.Mutex
}

// State ist das Ergebnis von Prepare.
type State struct {
	Index     source.Index
	Services  []webif.Service
	Resolvers []source.Resolver
	Sets      []source.Set
	queries   []atomic.Int64
	hits      []atomic.Int64
}

// Prepare prüft die Quellen gegen den Index, lädt die Senderliste und die
// Verzeichnislisten. Jeder Fehler hier ist fatal.
func (e *Engine) Prepare(ctx context.Context) (*State, error) {
	idx, err := source.FetchIndex(ctx, e.Fetcher, e.Cfg.Server)
	if err != nil {
		return nil, err
	}
	st := &State{Index: idx}
	for _, src := range e.Cfg.Sources {
		set, ok := idx.Find(src.Path)
		if !ok {
			return nil, MissingSourceError(idx, src.Path)
		}
		e.Log.Info("Quelle", "pfad", src.Path, "key", src.Key, "lookup", src.Lookup, "stand", set.Date)
		st.Sets = append(st.Sets, set)
	}

	st.Services, err = e.WebIF.Services(ctx)
	if err != nil {
		return nil, err
	}
	e.Log.Info("Senderliste geladen", "sender", len(st.Services), "host", e.WebIF.BaseURL)

	counts := ReadListingCounts(e.Cfg.PiconDir)
	for i, src := range e.Cfg.Sources {
		r := source.New(src, e.Cfg.Server, e.Fetcher)
		prev, known := counts[src.Path]
		if err := e.prepareListing(ctx, r, st.Sets[i].Date, prev, known); err != nil {
			return nil, err
		}
		if files := r.Files(); files != nil {
			e.Log.Info("Verzeichnisliste geladen", "pfad", src.Path, "dateien", len(files))
		}
		st.Resolvers = append(st.Resolvers, r)
	}
	st.queries = make([]atomic.Int64, len(st.Resolvers))
	st.hits = make([]atomic.Int64, len(st.Resolvers))
	return st, nil
}

// MissingSourceError beschreibt eine Quelle, die nicht im Index steht, mit Vorschlägen.
func MissingSourceError(idx source.Index, path string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Quelle %q steht nicht im Picon-Index – Pfad geändert?", path)
	if sim := idx.Similar(path, 5); len(sim) > 0 {
		b.WriteString("\n  ähnliche Sets im Index:")
		for _, s := range sim {
			fmt.Fprintf(&b, "\n    %s  (Stand %s)", source.NormPath(s.Path), s.Date)
		}
	}
	return errors.New(b.String())
}

// Stats liefert die Quellenstatistik nach Process.
func (st *State) Stats() []SourceStat {
	out := make([]SourceStat, len(st.Resolvers))
	for i, r := range st.Resolvers {
		src := r.Source()
		q, h := st.queries[i].Load(), st.hits[i].Load()
		out[i] = SourceStat{
			Path: src.Path, Key: string(src.Key), Lookup: string(src.Lookup), Date: st.Sets[i].Date,
			Files: len(r.Files()), Queries: q, Hits: h,
			Broken: q >= MinQueriesForBrokenCheck && h == 0,
		}
	}
	return out
}

// Process bearbeitet alle Sender parallel. write=false sucht nur.
// Ein Fehler ist fatal (z.B. Schreibfehler); Probleme einzelner Sender
// stehen im Result.
func (e *Engine) Process(ctx context.Context, st *State, write bool) ([]Result, error) {
	if write {
		if err := os.MkdirAll(e.Cfg.PiconDir, 0o755); err != nil {
			return nil, fmt.Errorf("Picon-Verzeichnis %s nicht anlegbar: %w", e.Cfg.PiconDir, err)
		}
	}
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]Result, len(st.Services))
	jobs := make(chan int)
	var (
		wg      sync.WaitGroup
		done    atomic.Int64
		fatal   error
		fatalMu sync.Mutex
	)
	for w := 0; w < e.Cfg.Concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				r, err := e.ProcessOne(ctx, st, st.Services[i], write)
				results[i] = r
				if err != nil {
					fatalMu.Lock()
					if fatal == nil {
						fatal = err
						cancel()
					}
					fatalMu.Unlock()
				}
				if e.Progress != nil {
					e.Progress(int(done.Add(1)), len(st.Services))
				}
			}
		}()
	}
	for i := range st.Services {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if fatal != nil {
		return results, fatal
	}
	if err := parent.Err(); err != nil {
		return results, fmt.Errorf("abgebrochen: %w", err)
	}
	return results, e.retryGone(parent, st, results)
}

// retryGone lädt Dateien nach, die trotz Eintrag in der Verzeichnisliste 404
// lieferten. Erst nach allen Sendern und mit gemeinsamer Wartezeit, damit
// viele 404 den Lauf nicht pro Sender verlängern.
func (e *Engine) retryGone(ctx context.Context, st *State, results []Result) error {
	wait := e.NotFoundBackoff
	for attempt := 1; attempt <= e.NotFoundRetries; attempt++ {
		var gone []int
		for i := range results {
			if results[i].gone {
				gone = append(gone, i)
			}
		}
		if len(gone) == 0 {
			return nil
		}
		e.Log.Warn("gelistete Dateien nicht ladbar (404), neuer Versuch", "sender", len(gone), "versuch", attempt+1, "warte", wait)
		select {
		case <-ctx.Done():
			return fmt.Errorf("abgebrochen: %w", ctx.Err())
		case <-time.After(wait):
		}
		for _, i := range gone {
			if err := e.store(ctx, &results[i], st.Services[i], nil); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("abgebrochen: %w", err)
			}
		}
		wait *= 2
	}
	return nil
}

// ProcessOne sucht (und schreibt) das Picon eines Senders.
func (e *Engine) ProcessOne(ctx context.Context, st *State, svc webif.Service, write bool) (Result, error) {
	r := Result{Name: svc.Name, Ref: svc.Ref, Kind: svc.Kind}
	if skip, reason := match.Skip(svc); skip {
		r.Status, r.Reason = Skipped, reason
		return r, nil
	}
	for i, res := range st.Resolvers {
		src := res.Source()
		st.queries[i].Add(1)
		hit, attempts, err := res.Find(ctx, match.Filename(svc, src.Key))
		r.Attempts = append(r.Attempts, attempts...)
		if err != nil {
			r.Status, r.Reason = Error, err.Error()
			e.Log.Warn("Suche fehlgeschlagen", "sender", svc.Name, "quelle", src.Path, "fehler", err)
			return r, nil
		}
		if hit == nil {
			continue
		}
		st.hits[i].Add(1)
		r.Status, r.Source, r.Stage, r.RemoteFile, r.URL = Found, src.Path, hit.Stage, hit.File, hit.URL
		e.Log.Debug("gefunden", "sender", svc.Name, "quelle", src.Path, "datei", hit.File, "stufe", hit.Stage)
		if !write {
			return r, nil
		}
		err = e.store(ctx, &r, svc, hit.Data)
		return r, err
	}
	r.Status = Missing
	e.Log.Debug("fehlt", "sender", svc.Name, "ref", svc.Ref)
	return r, nil
}

// store lädt r.URL (falls data nil ist), prüft und schreibt das Picon.
// Downloadprobleme stehen in r, nur Schreibfehler werden zurückgegeben.
func (e *Engine) store(ctx context.Context, r *Result, svc webif.Service, data []byte) error {
	r.Status, r.Reason, r.gone = Found, "", false
	if data == nil {
		var err error
		if data, err = e.Fetcher.Get(ctx, r.URL); err != nil {
			r.Status, r.Reason = Error, "Download: "+err.Error()
			r.gone = errors.Is(err, source.ErrNotFound)
			e.Log.Warn("Download fehlgeschlagen", "sender", svc.Name, "url", r.URL, "fehler", err)
			return nil
		}
	}
	if !bytes.HasPrefix(data, pngMagic) {
		r.Status, r.Reason = Error, "Download ist keine PNG-Datei"
		e.Log.Warn("keine PNG-Datei", "sender", svc.Name, "url", r.URL)
		return nil
	}
	for _, name := range match.TargetFiles(svc, e.Cfg.SaveAs) {
		state, err := e.writeFile(name, data)
		if err != nil {
			return fmt.Errorf("Schreiben von %s fehlgeschlagen: %w", filepath.Join(e.Cfg.PiconDir, name), err)
		}
		r.Written = append(r.Written, Written{File: name, State: state})
	}
	return nil
}

// writeFile schreibt nur bei Änderung, atomar über Temp-Datei und rename.
func (e *Engine) writeFile(name string, data []byte) (string, error) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()

	path := filepath.Join(e.Cfg.PiconDir, name)
	state := WriteNew
	old, err := os.ReadFile(path)
	switch {
	case err == nil && bytes.Equal(old, data):
		return WriteUnchanged, nil
	case err == nil:
		state = WriteUpdated
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	tmp, err := os.CreateTemp(e.Cfg.PiconDir, ".picon-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // nach rename wirkungslos
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return state, nil
}

// LastrunKey ist der Fingerabdruck eines Laufs: Stand aller Quellen,
// Senderliste und relevante Config.
func LastrunKey(cfg config.Config, st *State) string {
	type src struct{ Path, Key, Lookup, Date string }
	payload := struct {
		Sources  []src
		SaveAs   string
		PiconDir string
		Services []webif.Service
	}{SaveAs: cfg.SaveAs, PiconDir: filepath.Clean(cfg.PiconDir), Services: st.Services}
	for i, s := range cfg.Sources {
		payload.Sources = append(payload.Sources, src{s.Path, string(s.Key), string(s.Lookup), st.Sets[i].Date})
	}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ReadLastrun liest den gespeicherten Fingerabdruck ("" wenn keiner da ist).
func ReadLastrun(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, LastrunFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// WriteLastrun speichert den Fingerabdruck.
func WriteLastrun(dir, key string) error {
	return os.WriteFile(filepath.Join(dir, LastrunFile), []byte(key+"\n"), 0o644)
}
