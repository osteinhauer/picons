// Package match bildet Sender auf Dateinamen ab und sucht Ähnliches.
package match

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"quarrymen/picons/internal/config"
	"quarrymen/picons/internal/webif"
)

var (
	whitespace  = regexp.MustCompile(`\s+`)
	sidName     = regexp.MustCompile(`^[0-9]+[a-zA-Z] SID 0x[0-9a-zA-Z]+$`)
	dotsInParen = regexp.MustCompile(`^\(\.+\)$`)
)

// FileByName ist der Dateiname nach Sendername.
func FileByName(name string) string {
	return strings.ReplaceAll(name, "/", "") + ".png"
}

// FileByRef ist der Dateiname nach Service-Referenz.
func FileByRef(ref string) string {
	return strings.TrimSuffix(strings.ReplaceAll(ref, ":", "_"), "_") + ".png"
}

// Filename liefert den Dateinamen eines Senders für den Schlüsseltyp einer Quelle.
func Filename(s webif.Service, key config.Key) string {
	if key == config.KeyRef {
		return FileByRef(s.Ref)
	}
	return FileByName(s.Name)
}

// TargetFiles liefert die Dateinamen, unter denen ein Picon gespeichert wird.
func TargetFiles(s webif.Service, saveAs string) []string {
	switch saveAs {
	case "name":
		return []string{FileByName(s.Name)}
	case "ref":
		return []string{FileByRef(s.Ref)}
	default:
		return []string{FileByRef(s.Ref), FileByName(s.Name)}
	}
}

// Skip meldet, ob ein Sender übersprungen wird, und warum.
func Skip(s webif.Service) (bool, string) {
	switch {
	case strings.TrimSpace(strings.ReplaceAll(s.Name, ".", "")) == "":
		return true, "Name besteht nur aus Punkten"
	case sidName.MatchString(s.Name):
		return true, "Name ist eine SID"
	case dotsInParen.MatchString(s.Name):
		return true, "Name ist (...)"
	}
	return false, ""
}

// Collapse fasst Leerraum zusammen und trimmt. Bei Dateinamen wird nur der
// Name vor ".png" bereinigt, damit " Das Erste HD .png" zu "Das Erste HD.png" wird.
func Collapse(s string) string {
	stem, ext := s, ""
	if len(s) >= 4 && strings.EqualFold(s[len(s)-4:], ".png") {
		stem, ext = s[:len(s)-4], s[len(s)-4:]
	}
	return strings.TrimSpace(whitespace.ReplaceAllString(stem, " ")) + ext
}

// Compact: klein, ohne Leerraum, "-" und "_" im Namen vor ".png".
// "ZDF info HD.png" und "ZDF-info HD.png" werden zu "zdfinfohd.png".
func Compact(s string) string {
	stem, ext := s, ""
	if len(s) >= 4 && strings.EqualFold(s[len(s)-4:], ".png") {
		stem, ext = s[:len(s)-4], ".png"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(stem) {
		if unicode.IsSpace(r) || r == '-' || r == '_' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String() + ext
}

// Fold ist Collapse plus Kleinschreibung.
func Fold(s string) string {
	return strings.ToLower(Collapse(s))
}

// Similar liefert bis zu n Kandidaten, die query ähneln, beste zuerst.
func Similar(query string, candidates []string, n int) []string {
	q := squash(query)
	if q == "" {
		return nil
	}
	type scored struct {
		s     string
		score int
	}
	var hits []scored
	limit := max(2, len([]rune(q))/3)
	for _, c := range candidates {
		cs := squash(c)
		if cs == "" {
			continue
		}
		// Score = Editierdistanz; ist einer im anderen enthalten (z.B. "ALT_Xplore"
		// ↔ "Xplore"), zählt die Längendifferenz nur zu einem Drittel.
		score := levenshtein(q, cs)
		contains := min(len(cs), len(q)) >= 3 && (strings.Contains(cs, q) || strings.Contains(q, cs))
		if contains {
			score = min(score, 1+abs(len(cs)-len(q))/3)
		}
		if score > limit && !contains {
			continue
		}
		hits = append(hits, scored{c, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score < hits[j].score
		}
		return hits[i].s < hits[j].s
	})
	out := make([]string, 0, n)
	for i := 0; i < len(hits) && i < n; i++ {
		out = append(out, hits[i].s)
	}
	return out
}

// squash: klein, ohne .png, nur Buchstaben und Ziffern.
func squash(s string) string {
	s = strings.ToLower(strings.TrimSuffix(s, ".png"))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
