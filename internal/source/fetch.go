package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// ErrNotFound: der Server meldet 404. Wird nie wiederholt.
var ErrNotFound = errors.New("nicht gefunden (HTTP 404)")

// HTTPError ist eine Antwort mit unerwartetem Status.
type HTTPError struct {
	URL    string
	Status int
}

func (e *HTTPError) Error() string { return fmt.Sprintf("HTTP %d für %s", e.Status, e.URL) }

// Fetcher lädt URLs mit Retry für vorübergehende Fehler
// (Netzwerk, 429, 5xx). 404 und andere 4xx werden nicht wiederholt.
type Fetcher struct {
	HTTP      *http.Client
	Retries   int
	Backoff   time.Duration
	UserAgent string
	Log       *slog.Logger
}

// Get lädt url und liefert den Body bei HTTP 200.
func (f *Fetcher) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= f.Retries; attempt++ {
		if attempt > 0 {
			wait := f.Backoff << (attempt - 1)
			f.logger().Debug("wiederhole", "url", url, "versuch", attempt+1, "warte", wait, "fehler", lastErr)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		body, status, err := f.do(ctx, url)
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
		case status == http.StatusOK:
			return body, nil
		case status == http.StatusNotFound:
			return nil, ErrNotFound
		case status == http.StatusTooManyRequests || status >= 500:
			lastErr = &HTTPError{URL: url, Status: status}
		default:
			return nil, &HTTPError{URL: url, Status: status}
		}
	}
	return nil, fmt.Errorf("nach %d Versuchen aufgegeben: %w", f.Retries+1, lastErr)
}

func (f *Fetcher) do(ctx context.Context, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	if f.UserAgent != "" {
		req.Header.Set("User-Agent", f.UserAgent)
	}
	start := time.Now()
	resp, err := f.HTTP.Do(req)
	if err != nil {
		f.logger().Debug("GET", "url", url, "fehler", err)
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	f.logger().Debug("GET", "url", url, "status", resp.StatusCode, "bytes", len(body), "dauer", time.Since(start).Round(time.Millisecond))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func (f *Fetcher) logger() *slog.Logger {
	if f.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return f.Log
}
