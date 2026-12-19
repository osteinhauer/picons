// Package notify verschickt Pushover-Nachrichten.
package notify

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"quarrymen/picons/internal/config"
)

// PushoverURL ist der API-Endpunkt (in Tests ersetzbar).
var PushoverURL = "https://api.pushover.net/1/messages.json"

// Send schickt eine Nachricht. priority überschreibt die konfigurierte Priorität, wenn != nil.
func Send(ctx context.Context, hc *http.Client, p config.Pushover, title, message string, priority *int) error {
	prio := p.Priority
	if priority != nil {
		prio = *priority
	}
	form := url.Values{
		"token":    {p.Token},
		"user":     {p.User},
		"title":    {title},
		"message":  {message},
		"priority": {strconv.Itoa(prio)},
	}
	if prio == 2 { // Notfall-Priorität verlangt retry/expire
		form.Set("retry", "300")
		form.Set("expire", "3600")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, PushoverURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("Pushover nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Pushover: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
