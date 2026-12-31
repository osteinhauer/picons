package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"quarrymen/picons/internal/engine"
	"quarrymen/picons/internal/notify"
	"quarrymen/picons/internal/report"
)

var png = []byte("\x89PNG\r\n\x1a\nfake")

type svc struct{ Name, Ref string }

// fake simuliert OpenWebif, Picon-Server und Pushover in einem Server.
type fake struct {
	t        *testing.T
	srv      *httptest.Server
	tv       []svc
	radio    []svc
	index    []string              // Pfade in picon_info.txt
	sets     map[string][]string   // Pfad → Dateien
	broken   map[string]int        // Datei → HTTP-Status
	gone     map[string]int        // Datei → so oft noch 404
	listings map[string][][]string // Pfad → nächste Antworten der Verzeichnisliste (danach sets)
	date     string                // Stand im Index
	mu       sync.Mutex
	requests map[string]int
	pushes   atomic.Int32
	lastPush url.Values
}

func newFake(t *testing.T) *fake {
	f := &fake{t: t, sets: map[string][]string{}, broken: map[string]int{}, gone: map[string]int{}, listings: map[string][][]string{}, date: "17.12.2026", requests: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	notify.PushoverURL = f.srv.URL + "/pushover"
	retryBackoff = time.Millisecond
	listingBackoff = time.Millisecond
	notFoundBackoff = time.Millisecond
	return f
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests[r.URL.Path]++
	f.mu.Unlock()
	p := r.URL.Path
	switch {
	case p == "/pushover":
		_ = r.ParseForm()
		f.mu.Lock()
		f.lastPush = r.PostForm
		f.mu.Unlock()
		f.pushes.Add(1)
		fmt.Fprint(w, `{"status":1}`)
	case p == "/api/getservices":
		list := f.tv
		if strings.HasPrefix(r.URL.RawQuery, "sRef=1:7:2") {
			list = f.radio
		}
		out := struct {
			Services []map[string]string `json:"services"`
		}{Services: []map[string]string{}}
		for _, s := range list {
			out.Services = append(out.Services, map[string]string{"servicename": s.Name, "servicereference": s.Ref})
		}
		_ = json.NewEncoder(w).Encode(out)
	case p == "/picons/picon_info.txt":
		for _, path := range f.index {
			fmt.Fprintf(w, "%s/;bsp.png;%s;Test-Set;Astra;autor;32bit;220x132;tester\n", path, f.date)
		}
	default:
		for set, files := range f.sets {
			prefix := "/" + set + "/"
			if p == prefix {
				f.mu.Lock()
				if next := f.listings[set]; len(next) > 0 {
					files, f.listings[set] = next[0], next[1:]
				}
				f.mu.Unlock()
				for _, file := range files {
					fmt.Fprintf(w, "<a href=\"%s\">%s</a>\n", url.PathEscape(file), file)
				}
				return
			}
			if strings.HasPrefix(p, prefix) {
				name := strings.TrimPrefix(p, prefix)
				if code, ok := f.broken[name]; ok {
					w.WriteHeader(code)
					return
				}
				f.mu.Lock()
				gone := f.gone[name] > 0
				if gone {
					f.gone[name]--
				}
				f.mu.Unlock()
				if gone {
					http.NotFound(w, r)
					return
				}
				for _, file := range files {
					if file == name {
						_, _ = w.Write(png)
						return
					}
				}
			}
		}
		http.NotFound(w, r)
	}
}

func (f *fake) config(t *testing.T, piconDir string, extra string) string {
	t.Helper()
	cfg := fmt.Sprintf(`host: %s
server: %s/
picon_dir: %s
concurrency: 3
sources:
  - path: picons/A/set1
    key: name
  - path: picons/B/set2
    key: ref
pushover:
  token: tok
  user: usr
  threshold: 0
%s`, f.srv.URL, f.srv.URL, piconDir, extra)
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// execute führt das CLI aus wie main und liefert Exit-Code und Ausgaben.
func execute(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	a := newApp(&stdout, &stderr)
	root := a.rootCmd()
	root.SetArgs(args)
	err := root.Execute()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	code := 1
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
		err = ee.err
	}
	if err != nil {
		fmt.Fprintln(&stderr, "Fehler:", err)
	}
	return code, stdout.String(), stderr.String()
}

func standardFake(t *testing.T) *fake {
	f := newFake(t)
	f.tv = []svc{
		{"Das Erste HD", "1:0:19:283D:3FB:1:C00000:0:0:0:"},
		{"ZDF  HD", "1:0:19:2B66:3F3:1:C00000:0:0:0:"},      // nur mit Leerzeichen-Stufe
		{" Radio Bremen  ", "1:0:1:EEEE:1:1:C00000:0:0:0:"}, // Leerzeichen am Rand
		{"Nur Ref", "1:0:1:AAAA:1:1:C00000:0:0:0:"},         // nur in Quelle 2
		{"Fehlt komplett", "1:0:1:BBBB:1:1:C00000:0:0:0:"},  //
		{".", "1:0:1:CCCC:1:1:C00000:0:0:0:"},               // übersprungen
	}
	f.radio = []svc{{"Radio Eins", "1:0:2:6F:1:1:C00000:0:0:0:"}}
	f.index = []string{"picons/A/set1", "picons/B/set2"}
	f.sets["picons/A/set1"] = []string{"Das Erste HD.png", "ZDF HD.png", "radio eins.png", "Radio Bremen.png"}
	f.sets["picons/B/set2"] = []string{"1_0_1_AAAA_1_1_C00000_0_0_0.png"}
	return f
}

func TestRunHappyPathAndLastrun(t *testing.T) {
	f := standardFake(t)
	dir := t.TempDir()
	cfg := f.config(t, dir, "")

	code, out, errOut := execute("run", "-c", cfg)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	for _, file := range []string{
		"Das Erste HD.png", "1_0_19_283D_3FB_1_C00000_0_0_0.png",
		"ZDF  HD.png", // gespeichert unter dem Namen der Box
		"Nur Ref.png", "1_0_1_AAAA_1_1_C00000_0_0_0.png",
		"Radio Eins.png",
		" Radio Bremen  .png", // gespeichert unter dem Namen der Box
		engine.LastrunFile, report.File,
	} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Errorf("%s fehlt: %v", file, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Fehlt komplett.png")); err == nil {
		t.Error("Fehlt komplett.png darf nicht existieren")
	}
	rep, err := report.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Summary
	if s.Total != 7 || s.Found != 5 || s.Missing != 1 || s.Skipped != 1 || s.Errors != 0 {
		t.Errorf("Summary = %+v", s)
	}
	if f.pushes.Load() != 0 {
		t.Error("threshold 0: keine Pushover-Meldung erwartet")
	}

	// zweiter Lauf: nichts zu tun, Report bleibt
	before, _ := os.ReadFile(filepath.Join(dir, report.File))
	code, out, _ = execute("run", "-c", cfg)
	if code != 0 || !strings.Contains(out, "nichts zu tun") {
		t.Errorf("zweiter Lauf: exit %d, %q", code, out)
	}
	after, _ := os.ReadFile(filepath.Join(dir, report.File))
	if !bytes.Equal(before, after) {
		t.Error("Report darf bei 'nichts zu tun' nicht überschrieben werden")
	}

	// --force: alles unverändert
	code, _, _ = execute("run", "-c", cfg, "--force")
	rep, _ = report.Read(dir)
	if code != 0 || rep.Summary.New != 0 || rep.Summary.Unchanged == 0 {
		t.Errorf("--force: exit %d, summary %+v", code, rep.Summary)
	}

	// geänderte Senderliste: läuft wieder
	f.tv = append(f.tv, svc{"Neu", "1:0:1:DDDD:1:1:C00000:0:0:0:"})
	code, out, _ = execute("run", "-c", cfg)
	if code != 0 || strings.Contains(out, "nichts zu tun") {
		t.Errorf("neue Senderliste: exit %d, %q", code, out)
	}
}

func TestRunSourceNotInIndex(t *testing.T) {
	f := standardFake(t)
	f.index = []string{"picons/A/set1_neu", "picons/B/set2"}
	dir := t.TempDir()
	code, _, errOut := execute("run", "-c", f.config(t, dir, ""))
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut, "steht nicht im Picon-Index") || !strings.Contains(errOut, "picons/A/set1_neu") {
		t.Errorf("Meldung ohne Hinweis/Vorschlag: %s", errOut)
	}
	if f.pushes.Load() != 1 {
		t.Errorf("Pushover bei fatalem Fehler erwartet, got %d", f.pushes.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, engine.LastrunFile)); err == nil {
		t.Error("kein Lastrun bei fatalem Fehler")
	}
}

func TestRunBrokenSourceZeroHits(t *testing.T) {
	f := newFake(t)
	for i := range 25 {
		f.tv = append(f.tv, svc{fmt.Sprintf("Sender %d", i), fmt.Sprintf("1:0:1:%X:1:1:C00000:0:0:0:", i+1)})
	}
	f.index = []string{"picons/A/set1", "picons/B/set2"}
	f.sets["picons/A/set1"] = []string{"etwas ganz anderes.png"}
	f.sets["picons/B/set2"] = []string{"1_0_1_1_1_1_C00000_0_0_0.png"}
	dir := t.TempDir()
	code, out, errOut := execute("run", "-c", f.config(t, dir, ""))
	if code != 2 {
		t.Fatalf("exit %d, want 2\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "picons/A/set1 liefert keine Treffer") {
		t.Errorf("Meldung fehlt: %s", errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, engine.LastrunFile)); err == nil {
		t.Error("kein Lastrun bei kaputter Quelle")
	}
	if f.pushes.Load() != 1 {
		t.Errorf("Pushover erwartet, got %d", f.pushes.Load())
	}
}

func TestRunTransientErrorRetriesAndExit2(t *testing.T) {
	f := standardFake(t)
	f.broken["Das Erste HD.png"] = http.StatusBadGateway
	dir := t.TempDir()
	code, _, _ := execute("run", "-c", f.config(t, dir, ""))
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if n := f.count("/picons/A/set1/Das Erste HD.png"); n != 3 {
		t.Errorf("%d Anfragen, want 3 (1 + 2 Retries)", n)
	}
	rep, err := report.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Summary.Errors != 1 || rep.ExitCode != 2 {
		t.Errorf("Report: %+v exit %d", rep.Summary, rep.ExitCode)
	}
	if _, err := os.Stat(filepath.Join(dir, engine.LastrunFile)); err == nil {
		t.Error("kein Lastrun bei transientem Fehler")
	}
	// andere Picons wurden trotzdem geschrieben
	if _, err := os.Stat(filepath.Join(dir, "Radio Eins.png")); err != nil {
		t.Error("Radio Eins.png fehlt trotz Fehler bei anderem Sender")
	}
}

func TestRunMissingThresholdNotifies(t *testing.T) {
	f := standardFake(t)
	cfg := f.config(t, t.TempDir(), "")
	cfg2 := strings.Replace(mustRead(t, cfg), "threshold: 0", "threshold: 1", 1)
	if err := os.WriteFile(cfg, []byte(cfg2), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := execute("run", "-c", cfg); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if f.pushes.Load() != 1 || !strings.Contains(f.lastPush.Get("message"), "1 Picons fehlen") {
		t.Errorf("Pushover: %d, %v", f.pushes.Load(), f.lastPush)
	}
}

func TestCheckWritesNothing(t *testing.T) {
	f := standardFake(t)
	dir := filepath.Join(t.TempDir(), "picons")
	code, out, _ := execute("check", "-c", f.config(t, dir, ""), "-o", "csv")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out, "fehlt,TV,Fehlt komplett") {
		t.Errorf("CSV ohne fehlenden Sender:\n%s", out)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("check darf nichts anlegen")
	}
	if n := f.count("/picons/A/set1/Das Erste HD.png"); n != 0 {
		t.Error("check darf bei listing keine Picons laden")
	}
}

func TestLookup(t *testing.T) {
	f := standardFake(t)
	f.sets["picons/A/set1"] = append(f.sets["picons/A/set1"], "Fehlt Komplet HD.png")
	cfg := f.config(t, t.TempDir(), "")

	code, out, _ := execute("lookup", "-c", cfg, "fehlt komplett")
	if code != 0 || !strings.Contains(out, "status:  fehlt") || !strings.Contains(out, "Fehlt Komplet HD.png") {
		t.Errorf("lookup: exit %d\n%s", code, out)
	}
	code, out, _ = execute("lookup", "-c", cfg, "1:0:19:283D:3FB:1:C00000:0:0:0:")
	if code != 0 || !strings.Contains(out, "Das Erste HD  [TV]") || !strings.Contains(out, "gefunden") {
		t.Errorf("lookup ref: exit %d\n%s", code, out)
	}
	code, _, errOut := execute("lookup", "-c", cfg, "Das Ersteh HD")
	if code != 1 || !strings.Contains(errOut, "meintest du: Das Erste HD") {
		t.Errorf("lookup unbekannt: exit %d\n%s", code, errOut)
	}
}

func TestInfoSources(t *testing.T) {
	f := standardFake(t)
	cfg := f.config(t, t.TempDir(), "")
	if code, out, _ := execute("info", "-s", "-c", cfg); code != 0 || strings.Count(out, "✓ Verzeichnisliste") != 2 {
		t.Errorf("info -s: exit %d\n%s", code, out)
	}
	f.index = f.index[:1]
	if code, out, _ := execute("info", "-s", "-c", cfg); code != 1 || !strings.Contains(out, "✗") {
		t.Errorf("info -s mit fehlender Quelle: exit %d\n%s", code, out)
	}
}

func TestWebIFUnauthorized(t *testing.T) {
	f := standardFake(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg := f.config(t, t.TempDir(), "")
	code, _, errOut := execute("check", "-c", cfg, "--host", srv.URL)
	if code != 1 || !strings.Contains(errOut, "401") {
		t.Errorf("exit %d\n%s", code, errOut)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *fake) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[path]
}

func TestRunEmptyListingRecoversWithBackoff(t *testing.T) {
	f := standardFake(t)
	// Set wird gerade neu befüllt: erst leer, dann halb voll, dann komplett
	f.listings["picons/A/set1"] = [][]string{{}, {}}
	dir := t.TempDir()
	code, out, errOut := execute("run", "-c", f.config(t, dir, ""))
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if n := strings.Count(errOut, "Verzeichnisliste unplausibel"); n != 2 {
		t.Errorf("%d Wiederholungen geloggt, want 2\n%s", n, errOut)
	}
	if f.pushes.Load() != 0 {
		t.Error("erholte Liste darf nicht melden")
	}
	counts := engine.ReadListingCounts(dir)
	if c := counts["picons/A/set1"]; c.Files != 4 || c.Date != "17.12.2026" {
		t.Errorf("gemerkte Dateizahl = %+v", c)
	}
}

func TestRunEmptyListingGivesUp(t *testing.T) {
	f := standardFake(t)
	f.sets["picons/A/set1"] = nil
	dir := t.TempDir()
	code, _, errOut := execute("run", "-c", f.config(t, dir, ""))
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	want := fmt.Sprintf("nach %d Versuchen unplausibel", listingRetries+1)
	if !strings.Contains(errOut, want) || !strings.Contains(errOut, "keine PNG-Dateien") {
		t.Errorf("Meldung fehlt: %s", errOut)
	}
	if got := f.requests["/picons/A/set1/"]; got != listingRetries+1 {
		t.Errorf("%d Anfragen an die Liste, want %d", got, listingRetries+1)
	}
	if f.pushes.Load() != 1 {
		t.Error("Pushover erwartet")
	}
	if _, err := os.Stat(filepath.Join(dir, engine.LastrunFile)); err == nil {
		t.Error("kein Lastrun bei Fehler")
	}
}

func TestRunShrunkListing(t *testing.T) {
	f := standardFake(t)
	dir := t.TempDir()
	cfg := f.config(t, dir, "")
	if code, out, errOut := execute("run", "-c", cfg); code != 0 {
		t.Fatalf("erster Lauf: exit %d\n%s\n%s", code, out, errOut)
	}
	full := f.sets["picons/A/set1"]

	// halb befüllt, beim zweiten Versuch wieder komplett: läuft durch
	f.listings["picons/A/set1"] = [][]string{full[:1]}
	if code, _, errOut := execute("run", "-c", cfg); code != 0 || !strings.Contains(errOut, "unvollständig: 1 PNG-Dateien statt zuletzt 4") {
		t.Errorf("Erholung: exit %d\n%s", code, errOut)
	}

	// dauerhaft geschrumpft (3 von 4 < 80 %) bei gleichem Stand: Abbruch ohne Schreiben
	f.sets["picons/A/set1"] = full[:3]
	code, _, errOut := execute("run", "-c", cfg)
	if code != 1 || !strings.Contains(errOut, "3 PNG-Dateien statt zuletzt 4") || !strings.Contains(errOut, "run --force") {
		t.Fatalf("geschrumpft: exit %d\n%s", code, errOut)
	}
	if c := engine.ReadListingCounts(dir)["picons/A/set1"]; c.Files != 4 {
		t.Errorf("Dateizahl darf sich bei Abbruch nicht ändern: %+v", c)
	}
	// check prüft auch, wartet aber nicht
	before := f.requests["/picons/A/set1/"]
	if code, _, _ := execute("check", "-c", cfg); code != 1 || f.requests["/picons/A/set1/"] != before+1 {
		t.Errorf("check: exit %d, %d Anfragen", code, f.requests["/picons/A/set1/"]-before)
	}

	// --force übernimmt die kleinere Liste
	if code, out, errOut := execute("run", "-c", cfg, "--force"); code != 0 {
		t.Fatalf("--force: exit %d\n%s\n%s", code, out, errOut)
	}
	if c := engine.ReadListingCounts(dir)["picons/A/set1"]; c.Files != 3 {
		t.Errorf("--force: gemerkte Dateizahl = %+v", c)
	}

	// neuer Stand, stabil kleiner: check übernimmt sofort, run nach allen Versuchen
	f.sets["picons/A/set1"] = full[:1]
	f.date = "24.12.2026"
	if code, _, errOut := execute("check", "-c", cfg); code != 0 || !strings.Contains(errOut, "kleinere Verzeichnisliste übernommen") {
		t.Errorf("check bei neuem Stand: exit %d\n%s", code, errOut)
	}
	if code, out, errOut := execute("run", "-c", cfg); code != 0 {
		t.Fatalf("neuer Stand: exit %d\n%s\n%s", code, out, errOut)
	}
	if c := engine.ReadListingCounts(dir)["picons/A/set1"]; c.Files != 1 || c.Date != "24.12.2026" {
		t.Errorf("neuer Stand: gemerkte Dateizahl = %+v", c)
	}
}

// Neuer Stand und halb befülltes Set: nicht übernehmen, sondern warten.
func TestRunPartialListingWithNewDate(t *testing.T) {
	f := standardFake(t)
	dir := t.TempDir()
	cfg := f.config(t, dir, "")
	if code, out, errOut := execute("run", "-c", cfg); code != 0 {
		t.Fatalf("erster Lauf: exit %d\n%s\n%s", code, out, errOut)
	}
	full := f.sets["picons/A/set1"]
	f.date = "31.12.2026"

	// ändert sich bis zuletzt: Abbruch, gemerkte Dateizahl bleibt
	f.listings["picons/A/set1"] = [][]string{full[:1], full[:1], full[:1], full[:1], full[:1], full[:2]}
	if code, _, errOut := execute("run", "-c", cfg); code != 1 || !strings.Contains(errOut, "unplausibel") {
		t.Errorf("instabil: exit %d\n%s", code, errOut)
	}
	if c := engine.ReadListingCounts(dir)["picons/A/set1"]; c.Files != 4 || c.Date != "17.12.2026" {
		t.Errorf("instabil: gemerkte Dateizahl = %+v", c)
	}

	// erholt sich beim zweiten Versuch
	f.listings["picons/A/set1"] = [][]string{full[:2]}
	if code, out, errOut := execute("run", "-c", cfg); code != 0 || !strings.Contains(errOut, "2 PNG-Dateien statt zuletzt 4") {
		t.Fatalf("Erholung: exit %d\n%s\n%s", code, out, errOut)
	}
	if c := engine.ReadListingCounts(dir)["picons/A/set1"]; c.Files != 4 || c.Date != "31.12.2026" {
		t.Errorf("Erholung: gemerkte Dateizahl = %+v", c)
	}
}

func TestRunRetriesListedFileWith404(t *testing.T) {
	const file = "Das Erste HD.png"
	f := standardFake(t)
	f.gone[file] = 2
	dir := t.TempDir()
	code, out, errOut := execute("run", "-c", f.config(t, dir, ""))
	if code != 0 || !strings.Contains(out, "0 Fehler") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
		t.Error(err)
	}
	if f.pushes.Load() != 0 {
		t.Error("erholter Download darf nicht melden")
	}

	// dauerhaft 404: Fehler, kein Lastrun
	f = standardFake(t)
	f.broken[file] = http.StatusNotFound
	dir = t.TempDir()
	code, _, errOut = execute("run", "-c", f.config(t, dir, ""))
	if code != 2 || !strings.Contains(errOut, "1 Sender mit Fehlern") {
		t.Errorf("dauerhaft: exit %d\n%s", code, errOut)
	}
	if got := f.count("/picons/A/set1/" + file); got != notFoundRetries+1 {
		t.Errorf("%d Anfragen, want %d", got, notFoundRetries+1)
	}
	if _, err := os.Stat(filepath.Join(dir, engine.LastrunFile)); err == nil {
		t.Error("kein Lastrun bei Fehler")
	}
}
