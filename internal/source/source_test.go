package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"quarrymen/picons/internal/config"
)

func TestParseListing(t *testing.T) {
	data, err := os.ReadFile("testdata/listing.html")
	if err != nil {
		t.Fatal(err)
	}
	files := ParseListing(string(data))
	for _, want := range []string{" .png", " N-JOY Reg 1.png", "1+1.png", "Das Erste HD.png", "A&B.png"} {
		if !slices.Contains(files, want) {
			t.Errorf("%q fehlt in %q", want, files)
		}
	}
	for _, bad := range []string{"../", "sub/", "Sky Cinema.jpg"} {
		if slices.Contains(files, bad) {
			t.Errorf("%q gehört nicht in die Liste", bad)
		}
	}
	if !slices.IsSorted(files) {
		t.Error("Liste nicht sortiert")
	}
}

func TestParseIndexAndFind(t *testing.T) {
	text := `picons/NaseDC/by_Name_X_32bit_NaseDC/;bsp.png;17.12.2026;Kanallisten "MB" Picons;Astra;autor;32bit;220x132;NaseDC
kaputte zeile;zu wenig
picons/uploader/LinuxLover2012/SET/;bsp.png;16.06.2026;HD;Astra;autor;32bit;300x130;LinuxLover2012
`
	idx, err := ParseIndex(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx) != 2 {
		t.Fatalf("len = %d, want 2", len(idx))
	}
	if s, ok := idx.Find("picons/NaseDC/by_Name_X_32bit_NaseDC"); !ok || s.Date != "17.12.2026" {
		t.Errorf("Find ohne Slash: %v %v", s, ok)
	}
	if _, ok := idx.Find("/picons/LinuxLover2012/SET/"); !ok {
		t.Error("Find mit uploader/-Präfix im Index schlägt fehl")
	}
	if _, ok := idx.Find("picons/NaseDC/by Name_X_32 Bit_NaseDC"); ok {
		t.Error("alter Pfad darf nicht gefunden werden")
	}
	sim := idx.Similar("picons/NaseDC/by Name_X_32 Bit_NaseDC", 3)
	if len(sim) == 0 || sim[0].Date != "17.12.2026" {
		t.Errorf("Similar = %v", sim)
	}
}

func TestListingStages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<a href="Das%20Erste%20HD.png">x</a><a href="ZDF%20%20neo.png">x</a><a href="ARTE%20HD.png">x</a>`+
			`<a href="ZDFinfo%20HD.png">x</a><a href="Sky%20One.png">x</a><a href="SkyOne.png">x</a>`)
	}))
	defer srv.Close()
	f := &Fetcher{HTTP: srv.Client()}
	r := New(config.Source{Path: "picons/set", Key: config.KeyName, Lookup: config.LookupListing}, srv.URL+"/", f)
	if err := r.Prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ file, hit, stage string }{
		{"Das Erste HD.png", "Das Erste HD.png", StageExact},
		{"ZDF neo.png", "ZDF  neo.png", StageWhitespace},
		{"arte HD.png", "ARTE HD.png", StageCase},
		{" Das Erste HD .png", "Das Erste HD.png", StageWhitespace},
		{" das erste hd .png", "Das Erste HD.png", StageCase},
		{"ZDF info HD.png", "ZDFinfo HD.png", StageCompact},
		{"ZDF-info HD.png", "ZDFinfo HD.png", StageCompact},
		{"Sky-One.png", "", ""}, // mehrdeutig: "Sky One.png" und "SkyOne.png"
		{"gibt es nicht.png", "", ""},
	}
	for _, tt := range tests {
		hit, attempts, err := r.Find(context.Background(), tt.file)
		if err != nil {
			t.Fatal(err)
		}
		if len(attempts) == 0 {
			t.Errorf("%s: keine Versuche protokolliert", tt.file)
		}
		switch {
		case tt.hit == "" && hit != nil:
			t.Errorf("%s: unerwarteter Treffer %v", tt.file, hit)
		case tt.hit != "" && (hit == nil || hit.File != tt.hit || hit.Stage != tt.stage):
			t.Errorf("%s: Treffer %+v, want %s/%s", tt.file, hit, tt.hit, tt.stage)
		}
	}
}

func TestListingCompactOnlyForNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<a href="1_0_12_93_5_85_C00000_0_0_0.png">x</a>`)
	}))
	defer srv.Close()
	r := New(config.Source{Path: "set", Key: config.KeyRef, Lookup: config.LookupListing}, srv.URL+"/", &Fetcher{HTTP: srv.Client()})
	if err := r.Prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	// kompakt wären beide "10129358c00000000.png" – darf bei Refs nicht treffen
	if hit, _, _ := r.Find(context.Background(), "1_0_1_293_5_85_C00000_0_0_0.png"); hit != nil {
		t.Errorf("Ref-Quelle darf nicht kompakt matchen: %+v", hit)
	}
}

func TestListingEmptyIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html>Directory listing denied</html>`)
	}))
	defer srv.Close()
	r := New(config.Source{Path: "x", Key: config.KeyName, Lookup: config.LookupListing}, srv.URL+"/", &Fetcher{HTTP: srv.Client()})
	if err := r.Prepare(context.Background()); !errors.Is(err, ErrEmptyListing) {
		t.Errorf("leere Verzeichnisliste: err = %v, want ErrEmptyListing", err)
	}
}

func TestFetcherRetry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/flaky":
			if calls.Add(1) < 3 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			fmt.Fprint(w, "ok")
		case "/down":
			calls.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		case "/forbidden":
			calls.Add(1)
			w.WriteHeader(http.StatusForbidden)
		default:
			calls.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := &Fetcher{HTTP: srv.Client(), Retries: 2, Backoff: time.Millisecond}
	ctx := context.Background()

	calls.Store(0)
	if body, err := f.Get(ctx, srv.URL+"/flaky"); err != nil || string(body) != "ok" {
		t.Errorf("flaky: %q %v", body, err)
	}

	calls.Store(0)
	_, err := f.Get(ctx, srv.URL+"/down")
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 500 || calls.Load() != 3 {
		t.Errorf("down: err=%v calls=%d, want HTTP 500 nach 3 Versuchen", err, calls.Load())
	}

	calls.Store(0)
	if _, err := f.Get(ctx, srv.URL+"/missing"); !errors.Is(err, ErrNotFound) || calls.Load() != 1 {
		t.Errorf("404: err=%v calls=%d, want ErrNotFound ohne Retry", err, calls.Load())
	}

	calls.Store(0)
	if _, err := f.Get(ctx, srv.URL+"/forbidden"); !errors.As(err, &he) || he.Status != 403 || calls.Load() != 1 {
		t.Errorf("403: err=%v calls=%d, want HTTP 403 ohne Retry", err, calls.Load())
	}
}

func TestProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set/ZDF neo.png":
			fmt.Fprint(w, "png")
		case "/set/kaputt.png":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	r := New(config.Source{Path: "set", Key: config.KeyName, Lookup: config.LookupProbe}, srv.URL+"/", &Fetcher{HTTP: srv.Client(), Retries: 1, Backoff: time.Millisecond})
	ctx := context.Background()

	hit, attempts, err := r.Find(ctx, "ZDF  neo.png")
	if err != nil || hit == nil || hit.Stage != StageWhitespace || string(hit.Data) != "png" || len(attempts) != 2 {
		t.Errorf("ZDF neo: hit=%+v attempts=%d err=%v", hit, len(attempts), err)
	}
	if hit, _, err := r.Find(ctx, "fehlt.png"); hit != nil || err != nil {
		t.Errorf("fehlt: hit=%v err=%v", hit, err)
	}
	if _, _, err := r.Find(ctx, "kaputt.png"); err == nil {
		t.Error("503 muss als Fehler gemeldet werden, nicht als fehlend")
	}
}
