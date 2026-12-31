package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"quarrymen/picons/internal/config"
	"quarrymen/picons/internal/engine"
	"quarrymen/picons/internal/match"
	"quarrymen/picons/internal/notify"
	"quarrymen/picons/internal/report"
	"quarrymen/picons/internal/source"
	"quarrymen/picons/internal/webif"
)

type app struct {
	configPath  string
	host        string
	user        string
	password    string
	piconDir    string
	concurrency int
	verbose     bool
	quiet       bool

	stdout io.Writer
	stderr io.Writer
	cfg    config.Config
	log    *slog.Logger
	http   *http.Client
}

func newRootCmd() *cobra.Command {
	return newApp(os.Stdout, os.Stderr).rootCmd()
}

func newApp(stdout, stderr io.Writer) *app {
	return &app{stdout: stdout, stderr: stderr}
}

func (a *app) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "picons-update",
		Short: "Picons für Enigma2-Boxen von picons.vuplus-support.org laden",
		Long: `picons-update gleicht die Senderliste einer Enigma2-Box (OpenWebif) mit Picon-Sets
von picons.vuplus-support.org ab und legt die Picons im Picon-Verzeichnis ab.

Exit-Codes: 0 = ok, 1 = fataler Fehler, 2 = Lauf mit Fehlern (Downloads, kaputte Quelle).`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(a.stdout)
	root.SetErr(a.stderr)
	pf := root.PersistentFlags()
	pf.StringVarP(&a.configPath, "config", "c", config.DefaultPath, "Config-Datei")
	pf.StringVarP(&a.host, "host", "H", "", "Box mit OpenWebif (überschreibt host)")
	pf.StringVar(&a.user, "user", "", "OpenWebif-Benutzer (überschreibt username)")
	pf.StringVar(&a.password, "password", "", "OpenWebif-Passwort (überschreibt password)")
	pf.StringVarP(&a.piconDir, "picon-dir", "d", "", "Picon-Verzeichnis (überschreibt picon_dir)")
	pf.IntVarP(&a.concurrency, "concurrency", "j", 0, "parallele Downloads (überschreibt concurrency)")
	pf.BoolVarP(&a.verbose, "verbose", "v", false, "jede Anfrage und jeden Sender loggen")
	pf.BoolVarP(&a.quiet, "quiet", "q", false, "nur Fehler loggen")
	root.MarkFlagsMutuallyExclusive("verbose", "quiet")

	root.AddCommand(a.runCmd(), a.checkCmd(), a.lookupCmd(), a.infoCmd(), a.reportCmd(), a.versionCmd())
	return root
}

// setup lädt Config, Flags, Logger und HTTP-Client.
func (a *app) setup(cmd *cobra.Command) error {
	level := slog.LevelInfo
	switch {
	case a.verbose:
		level = slog.LevelDebug
	case a.quiet:
		level = slog.LevelError
	}
	a.log = slog.New(slog.NewTextHandler(a.stderr, &slog.HandlerOptions{Level: level}))

	cfg, err := config.Load(a.configPath, cmd.Flags().Changed("config"))
	if err != nil {
		return err
	}
	flags := cmd.Flags()
	if flags.Changed("host") {
		cfg.Host = a.host
	}
	if flags.Changed("user") {
		cfg.Username = a.user
	}
	if flags.Changed("password") {
		cfg.Password = a.password
	}
	if flags.Changed("picon-dir") {
		cfg.PiconDir = a.piconDir
	}
	if flags.Changed("concurrency") {
		cfg.Concurrency = a.concurrency
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("Config ungültig:\n%w", err)
	}
	a.cfg = cfg

	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = cfg.Concurrency
	a.http = &http.Client{Timeout: cfg.Timeout, Transport: tr}
	return nil
}

func (a *app) fetcher() *source.Fetcher {
	return &source.Fetcher{HTTP: a.http, Retries: 2, Backoff: retryBackoff, UserAgent: "picons-update/" + version, Log: a.log}
}

func (a *app) engine() *engine.Engine {
	e := &engine.Engine{
		Cfg:     a.cfg,
		Fetcher: a.fetcher(),
		WebIF:   webif.New(a.cfg.Host, a.cfg.Username, a.cfg.Password, a.http),
		Log:     a.log,
	}
	if !a.verbose && !a.quiet && isTerminal(a.stderr) {
		e.Progress = func(done, total int) {
			fmt.Fprintf(a.stderr, "\r  %d/%d Sender", done, total)
			if done == total {
				fmt.Fprint(a.stderr, "\r\033[K")
			}
		}
	}
	return e
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// ---- run ----

func (a *app) runCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Picons laden und ins Picon-Verzeichnis schreiben (für Cron)",
		Long: `Lädt alle Picons und schreibt geänderte Dateien atomar ins Picon-Verzeichnis.
Hat sich seit dem letzten erfolgreichen Lauf nichts geändert (Stand der Quellen,
Senderliste, Config), passiert nichts. Danach liegt ein Report im Picon-Verzeichnis
(siehe "picons-update report").

Ist eine Verzeichnisliste leer oder um mehr als 20 % kleiner als beim letzten Lauf (Set wird auf dem Server gerade neu befüllt), lädt run sie mit
Backoff erneut (30 s bis 5 min, etwa 12 min insgesamt) und bricht erst dann ab.
Bei neuem Stand übernimmt run eine kleinere Liste, wenn sie danach stabil ist.
Gelistete Dateien, die 404 liefern, lädt run am Ende bis zu dreimal nach.
--force übernimmt eine kleinere Liste bewusst.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := a.setup(cmd); err != nil {
				return fatal(err)
			}
			return a.run(cmd.Context(), force)
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "auch laufen, wenn sich nichts geändert hat; kleinere Verzeichnislisten übernehmen")
	return cmd
}

func (a *app) run(ctx context.Context, force bool) error {
	eng := a.engine()
	eng.ListingRetries, eng.ListingBackoff, eng.AcceptShrink = listingRetries, listingBackoff, force
	eng.NotFoundRetries, eng.NotFoundBackoff = notFoundRetries, notFoundBackoff
	rep := report.Report{Version: version, Command: "run", Started: time.Now(), Host: eng.WebIF.BaseURL, PiconDir: a.cfg.PiconDir}

	finish := func(code int, reason string, results []engine.Result, stats []engine.SourceStat) {
		rep.Finished = time.Now()
		rep.ExitCode, rep.ExitReason = code, reason
		rep.Summary, rep.Sources, rep.Services = engine.Summarize(results), stats, results
		if _, err := os.Stat(a.cfg.PiconDir); err == nil {
			if err := report.Write(a.cfg.PiconDir, rep); err != nil {
				a.log.Error("Report nicht schreibbar", "fehler", err)
			}
		}
		a.notify(ctx, code, reason, rep.Summary)
	}

	st, err := eng.Prepare(ctx)
	if err != nil {
		finish(1, err.Error(), nil, nil)
		return fatal(err)
	}

	// Verzeichnislisten sind plausibel: Dateizahlen für den nächsten Vergleich merken
	if err := os.MkdirAll(a.cfg.PiconDir, 0o755); err == nil {
		if err := engine.WriteListingCounts(a.cfg.PiconDir, st); err != nil {
			a.log.Warn("Dateizahlen der Verzeichnislisten nicht schreibbar", "fehler", err)
		}
	}

	key := engine.LastrunKey(a.cfg, st)
	if !force && engine.ReadLastrun(a.cfg.PiconDir) == key {
		fmt.Fprintf(a.stdout, "%s: nichts zu tun – Quellen, Senderliste und Config unverändert seit dem letzten Lauf (--force erzwingt)\n",
			time.Now().Format("02.01.2006 15:04"))
		return nil
	}

	a.log.Info("lade Picons", "sender", len(st.Services), "ziel", a.cfg.PiconDir, "parallel", a.cfg.Concurrency)
	results, err := eng.Process(ctx, st, true)
	stats := st.Stats()
	if err != nil {
		finish(1, err.Error(), results, stats)
		return fatal(err)
	}

	code, reason := assess(engine.Summarize(results), stats)
	if code == 0 {
		if err := engine.WriteLastrun(a.cfg.PiconDir, key); err != nil {
			code, reason = 1, "Lastrun nicht schreibbar: "+err.Error()
		}
	}
	finish(code, reason, results, stats)
	report.PrintSummary(a.stdout, rep)
	if code != 0 {
		return &exitError{code: code, err: errors.New(reason)}
	}
	return nil
}

// assess bewertet einen Lauf: Exit 2 bei Fehlern einzelner Sender oder kaputten Quellen.
func assess(s engine.Summary, stats []engine.SourceStat) (int, string) {
	var reasons []string
	if s.Errors > 0 {
		reasons = append(reasons, fmt.Sprintf("%d Sender mit Fehlern", s.Errors))
	}
	for _, src := range stats {
		if src.Broken {
			reasons = append(reasons, fmt.Sprintf("Quelle %s liefert keine Treffer (%d Anfragen) – Pfad oder Struktur geändert?", src.Path, src.Queries))
		}
	}
	if len(reasons) == 0 {
		return 0, ""
	}
	return 2, strings.Join(reasons, "; ")
}

func (a *app) notify(ctx context.Context, code int, reason string, s engine.Summary) {
	p := a.cfg.Pushover
	if !p.Enabled() {
		return
	}
	var title, msg string
	switch {
	case code != 0:
		title, msg = "picons-update fehlgeschlagen", reason
	case p.Threshold > 0 && s.Missing >= p.Threshold:
		title, msg = "picons", fmt.Sprintf("%d Picons fehlen", s.Missing)
	default:
		return
	}
	if host, err := os.Hostname(); err == nil {
		msg += " (" + host + ")"
	}
	// ein abgebrochener Lauf soll trotzdem noch melden können
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := notify.Send(ctx, a.http, p, title, msg, nil); err != nil {
		a.log.Warn("Pushover fehlgeschlagen", "fehler", err)
		return
	}
	a.log.Info("Pushover gesendet", "titel", title)
}

// ---- check ----

type filterFlags struct{ all, missing, errors, skipped bool }

func (f *filterFlags) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&f.all, "all", false, "alle Sender zeigen")
	cmd.Flags().BoolVar(&f.missing, "missing", false, "nur fehlende Sender")
	cmd.Flags().BoolVar(&f.errors, "errors", false, "nur Sender mit Fehlern")
	cmd.Flags().BoolVar(&f.skipped, "skipped", false, "nur übersprungene Sender")
	cmd.MarkFlagsMutuallyExclusive("all", "missing", "errors", "skipped")
}

func (f filterFlags) filter() report.Filter {
	switch {
	case f.all:
		return report.FilterAll
	case f.missing:
		return report.FilterMissing
	case f.errors:
		return report.FilterErrors
	case f.skipped:
		return report.FilterSkipped
	}
	return report.FilterProblems
}

func addFormat(cmd *cobra.Command, format *string) {
	cmd.Flags().StringVarP(format, "format", "o", "table", "Ausgabeformat: table|csv|json")
}

func (a *app) checkCmd() *cobra.Command {
	var (
		ff     filterFlags
		format string
	)
	cmd := &cobra.Command{
		Use:   "check",
		Short: "prüfen, welche Picons gefunden würden – ohne Download, ohne Schreiben",
		Long: `Gleicht alle Sender mit den Quellen ab und zeigt das Ergebnis. Lädt keine Picons
(außer bei lookup: probe) und schreibt nichts. Standardmäßig werden fehlende Sender und
Fehler gelistet.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := a.setup(cmd); err != nil {
				return fatal(err)
			}
			eng := a.engine()
			rep := report.Report{Version: version, Command: "check", Started: time.Now(), Host: eng.WebIF.BaseURL, PiconDir: a.cfg.PiconDir}
			st, err := eng.Prepare(cmd.Context())
			if err != nil {
				return fatal(err)
			}
			results, err := eng.Process(cmd.Context(), st, false)
			if err != nil {
				return fatal(err)
			}
			rep.Finished = time.Now()
			rep.Services, rep.Sources, rep.Summary = results, st.Stats(), engine.Summarize(results)
			rep.ExitCode, rep.ExitReason = assess(rep.Summary, rep.Sources)
			if err := report.Print(a.stdout, rep, format, ff.filter()); err != nil {
				return fatal(err)
			}
			if rep.ExitCode != 0 {
				return exitCode(rep.ExitCode)
			}
			return nil
		},
	}
	ff.register(cmd)
	addFormat(cmd, &format)
	return cmd
}

// ---- lookup ----

func (a *app) lookupCmd() *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "lookup <sendername|service-ref>",
		Short: "einen Sender diagnostizieren: Versuche, Treffer, ähnliche Dateien",
		Example: `  picons-update lookup "Das Erste HD"
  picons-update lookup 1:0:19:283D:3FB:1:C00000:0:0:0:
  picons-update lookup zdf          # Teilstring, zeigt alle passenden Sender`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.setup(cmd); err != nil {
				return fatal(err)
			}
			return a.lookup(cmd.Context(), args[0], format)
		},
	}
	addFormat(cmd, &format)
	return cmd
}

type lookupResult struct {
	engine.Result
	Suggestions map[string][]string `json:"suggestions,omitempty"`
}

func (a *app) lookup(ctx context.Context, query, format string) error {
	eng := a.engine()
	st, err := eng.Prepare(ctx)
	if err != nil {
		return fatal(err)
	}
	services := findServices(st.Services, query)
	if len(services) == 0 {
		names := make([]string, len(st.Services))
		for i, s := range st.Services {
			names[i] = s.Name
		}
		msg := fmt.Sprintf("kein Sender %q in der Senderliste der Box", query)
		if sim := match.Similar(query, names, 8); len(sim) > 0 {
			msg += "\n  meintest du: " + strings.Join(sim, " · ")
		}
		return fatal(errors.New(msg))
	}

	var out []lookupResult
	for _, svc := range services {
		r, err := eng.ProcessOne(ctx, st, svc, false)
		if err != nil {
			return fatal(err)
		}
		lr := lookupResult{Result: r}
		if r.Status == engine.Missing {
			for _, res := range st.Resolvers {
				// Ähnlichkeit ist nur bei Namen sinnvoll, nicht bei Service-Referenzen
				if files := res.Files(); files != nil && res.Source().Key == config.KeyName {
					if sim := match.Similar(match.Filename(svc, res.Source().Key), files, 6); len(sim) > 0 {
						if lr.Suggestions == nil {
							lr.Suggestions = map[string][]string{}
						}
						lr.Suggestions[res.Source().Path] = sim
					}
				}
			}
		}
		out = append(out, lr)
	}

	switch format {
	case "json":
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false) // "&" in Pfaden lesbar lassen
		return enc.Encode(out)
	case "table", "":
		for i, lr := range out {
			if i > 0 {
				fmt.Fprintln(a.stdout)
			}
			report.Describe(a.stdout, lr.Result)
			for _, res := range st.Resolvers {
				if sim, ok := lr.Suggestions[res.Source().Path]; ok {
					fmt.Fprintf(a.stdout, "  ähnliche Dateien in %s:\n", res.Source().Path)
					for _, s := range sim {
						fmt.Fprintf(a.stdout, "    %s\n", s)
					}
				}
			}
		}
		return nil
	default:
		return fatal(fmt.Errorf("Format %q für lookup unbekannt (table|json)", format))
	}
}

// findServices: exakter Name (ohne Groß/Klein), Ref oder Ref-Dateiname; sonst Teilstring.
func findServices(all []webif.Service, query string) []webif.Service {
	q := match.Fold(query)
	var exact, partial []webif.Service
	for _, s := range all {
		switch {
		case match.Fold(s.Name) == q, s.Ref == query, match.FileByRef(s.Ref) == query, match.FileByRef(s.Ref) == query+".png":
			exact = append(exact, s)
		case strings.Contains(match.Fold(s.Name), q):
			partial = append(partial, s)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	if len(partial) > 25 {
		partial = partial[:25]
	}
	return partial
}

// ---- info ----

func (a *app) infoCmd() *cobra.Command {
	var (
		sources bool
		filter  string
		format  string
	)
	cmd := &cobra.Command{
		Use:   "info",
		Short: "Picon-Sets auf dem Server zeigen oder konfigurierte Quellen prüfen",
		Example: `  picons-update info                  # alle Sets
  picons-update info --filter NaseDC  # Sets filtern
  picons-update info --sources        # konfigurierte Quellen prüfen`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := a.setup(cmd); err != nil {
				return fatal(err)
			}
			idx, err := source.FetchIndex(cmd.Context(), a.fetcher(), a.cfg.Server)
			if err != nil {
				return fatal(err)
			}
			if sources {
				return a.checkSources(cmd.Context(), idx)
			}
			var sets source.Index
			for _, s := range idx {
				if filter == "" || strings.Contains(strings.ToLower(s.Path+" "+s.Description), strings.ToLower(filter)) {
					sets = append(sets, s)
				}
			}
			if format == "json" {
				enc := json.NewEncoder(a.stdout)
				enc.SetIndent("", "  ")
				enc.SetEscapeHTML(false) // "&" in Pfaden lesbar lassen
				return enc.Encode(sets)
			}
			tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "STAND\tAUFLÖSUNG\tFARBE\tBESCHREIBUNG\tPFAD")
			for _, s := range sets {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.Date, s.Resolution, s.Color, s.Description, source.NormPath(s.Path))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVarP(&sources, "sources", "s", false, "konfigurierte Quellen prüfen (Index, Verzeichnisliste)")
	cmd.Flags().StringVar(&filter, "filter", "", "nur Sets, deren Pfad/Beschreibung den Text enthält")
	cmd.Flags().StringVarP(&format, "format", "o", "table", "Ausgabeformat: table|json")
	return cmd
}

func (a *app) checkSources(ctx context.Context, idx source.Index) error {
	ok := true
	for i, src := range a.cfg.Sources {
		fmt.Fprintf(a.stdout, "Quelle %d: %s  [key=%s, lookup=%s]\n", i+1, src.Path, src.Key, src.Lookup)
		set, found := idx.Find(src.Path)
		if !found {
			ok = false
			fmt.Fprintf(a.stdout, "  ✗ %s\n", strings.ReplaceAll(engine.MissingSourceError(idx, src.Path).Error(), "\n", "\n  "))
			continue
		}
		fmt.Fprintf(a.stdout, "  ✓ im Index: %s, Stand %s, %s\n", set.Description, set.Date, set.Resolution)
		r := source.New(src, a.cfg.Server, a.fetcher())
		if src.Lookup == config.LookupProbe {
			fmt.Fprintln(a.stdout, "  – lookup=probe: keine Verzeichnisliste, Prüfung erst beim Lauf (0-Treffer-Regel)")
			continue
		}
		if err := r.Prepare(ctx); err != nil {
			ok = false
			fmt.Fprintf(a.stdout, "  ✗ %v\n", err)
			continue
		}
		fmt.Fprintf(a.stdout, "  ✓ Verzeichnisliste: %d PNG-Dateien\n", len(r.Files()))
	}
	if !ok {
		return exitCode(1)
	}
	return nil
}

// ---- report ----

func (a *app) reportCmd() *cobra.Command {
	var (
		ff     filterFlags
		format string
	)
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Ergebnis des letzten run anzeigen",
		Long:  "Liest " + report.File + " aus dem Picon-Verzeichnis. Standardmäßig werden fehlende Sender und Fehler gelistet.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := a.setup(cmd); err != nil {
				return fatal(err)
			}
			rep, err := report.Read(a.cfg.PiconDir)
			if err != nil {
				return fatal(err)
			}
			if err := report.Print(a.stdout, rep, format, ff.filter()); err != nil {
				return fatal(err)
			}
			return nil
		},
	}
	ff.register(cmd)
	addFormat(cmd, &format)
	return cmd
}

// ---- version ----

func (a *app) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Version anzeigen",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintln(a.stdout, "picons-update", version)
		},
	}
}
