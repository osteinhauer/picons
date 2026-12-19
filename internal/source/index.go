package source

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"quarrymen/picons/internal/match"
)

// Set ist ein Eintrag aus picon_info.txt.
type Set struct {
	Path        string `json:"path"`
	Example     string `json:"example"`
	Date        string `json:"date"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Author      string `json:"author"`
	Color       string `json:"color"`
	Resolution  string `json:"resolution"`
	Uploader    string `json:"uploader"`
}

// Index ist der Inhalt von picon_info.txt.
type Index []Set

// IndexURL ist die URL von picon_info.txt.
func IndexURL(server string) string { return server + "picons/picon_info.txt" }

// FetchIndex lädt und parst picon_info.txt.
func FetchIndex(ctx context.Context, f *Fetcher, server string) (Index, error) {
	url := IndexURL(server)
	body, err := f.Get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("Picon-Index %s nicht ladbar: %w", url, err)
	}
	idx, err := ParseIndex(string(body))
	if err != nil {
		return nil, fmt.Errorf("Picon-Index %s nicht lesbar: %w", url, err)
	}
	if len(idx) == 0 {
		return nil, fmt.Errorf("Picon-Index %s ist leer", url)
	}
	return idx, nil
}

// ParseIndex parst picon_info.txt (Semikolon-getrennt, 9 Spalten).
// Zeilen mit falscher Spaltenzahl werden übergangen.
func ParseIndex(text string) (Index, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = ';'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var idx Index
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rec) < 9 {
			continue
		}
		idx = append(idx, Set{
			Path: rec[0], Example: rec[1], Date: rec[2], Description: rec[3], Type: rec[4],
			Author: rec[5], Color: rec[6], Resolution: rec[7], Uploader: rec[8],
		})
	}
	return idx, nil
}

// NormPath vereinheitlicht Pfade für den Vergleich.
func NormPath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "/")
	return strings.Replace(p, "picons/uploader/", "picons/", 1)
}

// Find sucht ein Set nach Pfad.
func (idx Index) Find(path string) (Set, bool) {
	want := NormPath(path)
	for _, s := range idx {
		if NormPath(s.Path) == want {
			return s, true
		}
	}
	return Set{}, false
}

// Similar liefert bis zu n Sets mit ähnlichem Pfad.
func (idx Index) Similar(path string, n int) []Set {
	paths := make([]string, len(idx))
	byPath := map[string]Set{}
	for i, s := range idx {
		paths[i] = NormPath(s.Path)
		byPath[paths[i]] = s
	}
	want := NormPath(path)
	found := match.Similar(want, paths, n)
	// Sets desselben Uploaders als Ersatz, falls nichts ähnlich genug ist
	if len(found) == 0 {
		prefix := want
		if i := strings.LastIndex(prefix, "/"); i > 0 {
			prefix = prefix[:i+1]
		}
		for _, p := range paths {
			if strings.HasPrefix(p, prefix) && len(found) < n {
				found = append(found, p)
			}
		}
	}
	out := make([]Set, 0, len(found))
	for _, p := range found {
		out = append(out, byPath[p])
	}
	return out
}
