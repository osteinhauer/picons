package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"quarrymen/picons/internal/source"
)

// ListingsFile merkt sich pro Quelle Stand und Dateizahl der letzten
// plausiblen Verzeichnisliste. Liegt im Picon-Verzeichnis.
const ListingsFile = ".picons-update.listings.json"

// MinListingRatio: Bei unverändertem Stand muss eine Verzeichnisliste mindestens
// diesen Anteil der zuletzt gesehenen Dateien enthalten, sonst gilt sie als
// unvollständig (Set wird auf dem Server gerade neu befüllt).
const MinListingRatio = 0.8

// MaxListingBackoff begrenzt die Wartezeit zwischen zwei Versuchen.
const MaxListingBackoff = 5 * time.Minute

// ListingCount ist Stand und Dateizahl einer Verzeichnisliste.
type ListingCount struct {
	Date  string `json:"date"`
	Files int    `json:"files"`
}

// ListingCounts: Quellpfad → letzte plausible Verzeichnisliste.
type ListingCounts map[string]ListingCount

// ReadListingCounts liest die gemerkten Dateizahlen (leer, wenn keine da sind).
func ReadListingCounts(dir string) ListingCounts {
	out := ListingCounts{}
	data, err := os.ReadFile(filepath.Join(dir, ListingsFile))
	if err != nil {
		return out
	}
	_ = json.Unmarshal(data, &out) // kaputte Datei: wie keine
	return out
}

// WriteListingCounts merkt sich Stand und Dateizahl aller Verzeichnislisten.
func WriteListingCounts(dir string, st *State) error {
	counts := ListingCounts{}
	for i, r := range st.Resolvers {
		if files := r.Files(); files != nil {
			counts[r.Source().Path] = ListingCount{Date: st.Sets[i].Date, Files: len(files)}
		}
	}
	data, err := json.MarshalIndent(counts, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, ListingsFile+".tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, ListingsFile))
}

// ErrShrunkListing: die Verzeichnisliste ist bei gleichem Stand deutlich kleiner als zuletzt.
var ErrShrunkListing = errors.New("Verzeichnisliste unvollständig")

// ListingError: Verzeichnisliste auch nach allen Versuchen unplausibel.
type ListingError struct {
	Path     string
	Attempts int
	Err      error
}

func (e *ListingError) Error() string {
	return fmt.Sprintf("Quelle %s: Verzeichnisliste nach %d Versuchen unplausibel – Server vorübergehend gestört? %v", e.Path, e.Attempts, e.Err)
}

func (e *ListingError) Unwrap() error { return e.Err }

// prepareListing lädt die Verzeichnisliste von r und prüft sie gegen prev.
// Leer oder bei gleichem Stand geschrumpft: mit Backoff erneut versuchen.
func (e *Engine) prepareListing(ctx context.Context, r source.Resolver, date string, prev ListingCount, known bool) error {
	path := r.Source().Path
	wait := e.ListingBackoff
	for attempt := 0; ; attempt++ {
		err := r.Prepare(ctx)
		if err == nil && r.Files() != nil { // probe hat keine Liste
			err = e.checkListing(len(r.Files()), date, prev, known)
		}
		if err == nil || !(errors.Is(err, source.ErrEmptyListing) || errors.Is(err, ErrShrunkListing)) {
			return err
		}
		if attempt >= e.ListingRetries {
			if e.ListingRetries == 0 {
				return err
			}
			return &ListingError{Path: path, Attempts: attempt + 1, Err: err}
		}
		e.Log.Warn("Verzeichnisliste unplausibel, neuer Versuch", "pfad", path, "versuch", attempt+2, "warte", wait, "grund", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, MaxListingBackoff)
	}
}

// checkListing vergleicht die Dateizahl mit der letzten plausiblen Liste.
func (e *Engine) checkListing(files int, date string, prev ListingCount, known bool) error {
	if !known || e.AcceptShrink || prev.Date != date || prev.Files == 0 {
		return nil
	}
	if float64(files) >= MinListingRatio*float64(prev.Files) {
		return nil
	}
	return fmt.Errorf("%w: %d PNG-Dateien statt zuletzt %d bei gleichem Stand %s (run --force übernimmt die neue Anzahl)",
		ErrShrunkListing, files, prev.Files, date)
}
