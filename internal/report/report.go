// Package report speichert das Ergebnis eines Laufs und gibt es aus.
package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"quarrymen/picons/internal/engine"
)

// File liegt im Picon-Verzeichnis.
const File = ".picons-update.report.json"

// Report ist das Ergebnis eines Laufs.
type Report struct {
	Version    string              `json:"version"`
	Command    string              `json:"command"`
	Started    time.Time           `json:"started"`
	Finished   time.Time           `json:"finished"`
	Host       string              `json:"host"`
	PiconDir   string              `json:"picon_dir"`
	ExitCode   int                 `json:"exit_code"`
	ExitReason string              `json:"exit_reason,omitempty"`
	Summary    engine.Summary      `json:"summary"`
	Sources    []engine.SourceStat `json:"sources,omitempty"`
	Services   []engine.Result     `json:"services,omitempty"`
}

// Write speichert den Report atomar in dir.
func Write(dir string, r Report) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return err
	}
	data := bytes.TrimRight(buf.Bytes(), "\n")
	tmp, err := os.CreateTemp(dir, ".report-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, File))
}

// Read lädt den Report aus dir.
func Read(dir string) (Report, error) {
	var r Report
	data, err := os.ReadFile(filepath.Join(dir, File))
	if err != nil {
		return r, fmt.Errorf("kein Report gefunden (%w) – lief picons-update run schon?", err)
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("Report %s ungültig: %w", filepath.Join(dir, File), err)
	}
	return r, nil
}

// Filter wählt Sender für die Ausgabe.
type Filter string

const (
	FilterProblems Filter = "problems" // fehlend + Fehler
	FilterMissing  Filter = "missing"
	FilterErrors   Filter = "errors"
	FilterSkipped  Filter = "skipped"
	FilterAll      Filter = "all"
)

// Select liefert die Sender, die zum Filter passen.
func Select(results []engine.Result, f Filter) []engine.Result {
	var out []engine.Result
	for _, r := range results {
		keep := false
		switch f {
		case FilterAll:
			keep = true
		case FilterMissing:
			keep = r.Status == engine.Missing
		case FilterErrors:
			keep = r.Status == engine.Error
		case FilterSkipped:
			keep = r.Status == engine.Skipped
		default:
			keep = r.Status == engine.Missing || r.Status == engine.Error
		}
		if keep {
			out = append(out, r)
		}
	}
	return out
}

// Print gibt den Report im Format table, csv oder json aus.
func Print(w io.Writer, r Report, format string, f Filter) error {
	services := Select(r.Services, f)
	switch format {
	case "json":
		r.Services = services
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false) // "&" in Pfaden lesbar lassen
		return enc.Encode(r)
	case "csv":
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"status", "typ", "sender", "ref", "quelle", "datei", "grund"})
		for _, s := range services {
			_ = cw.Write([]string{string(s.Status), string(s.Kind), s.Name, s.Ref, s.Source, s.RemoteFile, s.Reason})
		}
		cw.Flush()
		return cw.Error()
	case "table", "":
		PrintSummary(w, r)
		if len(services) == 0 {
			return nil
		}
		fmt.Fprintln(w)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "STATUS\tTYP\tSENDER\tREF\tDETAIL")
		for _, s := range services {
			detail := s.Reason
			if s.Status == engine.Found {
				detail = s.RemoteFile + " (" + s.Stage + ")"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.Status, s.Kind, s.Name, s.Ref, detail)
		}
		return tw.Flush()
	default:
		return fmt.Errorf("Format %q unbekannt (table|csv|json)", format)
	}
}

// PrintSummary gibt die Zusammenfassung aus.
func PrintSummary(w io.Writer, r Report) {
	s := r.Summary
	if !r.Started.IsZero() {
		fmt.Fprintf(w, "%s am %s, Dauer %s, Exit %d\n", r.Command, r.Started.Local().Format("02.01.2006 15:04"),
			r.Finished.Sub(r.Started).Round(time.Second), r.ExitCode)
	}
	if r.ExitReason != "" {
		fmt.Fprintf(w, "Grund: %s\n", r.ExitReason)
	}
	fmt.Fprintf(w, "%d Sender: %d gefunden · %d fehlen · %d übersprungen · %d Fehler\n",
		s.Total, s.Found, s.Missing, s.Skipped, s.Errors)
	if s.New+s.Updated+s.Unchanged > 0 {
		fmt.Fprintf(w, "Dateien: %d neu · %d aktualisiert · %d unverändert\n", s.New, s.Updated, s.Unchanged)
	}
	for i, src := range r.Sources {
		flag := ""
		if src.Broken {
			flag = "  ⚠ keine Treffer – Quelle kaputt?"
		}
		files := ""
		if src.Files > 0 {
			files = fmt.Sprintf(", %d Dateien", src.Files)
		}
		fmt.Fprintf(w, "Quelle %d: %s [%s/%s, Stand %s%s] %d/%d Treffer%s\n",
			i+1, src.Path, src.Key, src.Lookup, src.Date, files, src.Hits, src.Queries, flag)
	}
}

// Describe beschreibt einen Sender ausführlich (für lookup).
func Describe(w io.Writer, r engine.Result) {
	fmt.Fprintf(w, "%s  [%s]\n", r.Name, r.Kind)
	fmt.Fprintf(w, "  ref:     %s\n", r.Ref)
	fmt.Fprintf(w, "  status:  %s", r.Status)
	if r.Reason != "" {
		fmt.Fprintf(w, " (%s)", r.Reason)
	}
	fmt.Fprintln(w)
	if r.Status == engine.Found {
		fmt.Fprintf(w, "  treffer: %s  →  %s\n", r.RemoteFile, r.URL)
	}
	if len(r.Attempts) > 0 {
		fmt.Fprintln(w, "  versuche:")
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, a := range r.Attempts {
			fmt.Fprintf(tw, "    %s\t%s\t%q\t%s\n", shortPath(a.Source), a.Stage, a.File, a.Result)
		}
		tw.Flush()
	}
}

func shortPath(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 && len(p)-i > 1 {
		p = p[i+1:]
	}
	if len([]rune(p)) > 40 {
		p = string([]rune(p)[:37]) + "…"
	}
	return p
}
