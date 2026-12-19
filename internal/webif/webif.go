// Package webif liest die Senderliste aus dem OpenWebif der Box.
package webif

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	sRefTV    = "1:7:1:0:0:0:0:0:0:0:(type+==+1)+||+(type+==+17)+||+(type+==+22)+||+(type+==+24)+||+(type+==+25)+||+(type+==+27)+||+(type+==+31)+ORDER+BY+name"
	sRefRadio = "1:7:2:0:0:0:0:0:0:0:(type+==+2)+||+(type+==+10)+ORDER+BY+name"
)

// Kind unterscheidet TV und Radio.
type Kind string

const (
	TV    Kind = "TV"
	Radio Kind = "Radio"
)

// Service ist ein Sender der Box.
type Service struct {
	Name string `json:"name"`
	Ref  string `json:"ref"`
	Kind Kind   `json:"kind"`
}

// Client spricht mit dem OpenWebif.
type Client struct {
	BaseURL  string
	Username string
	Password string
	HTTP     *http.Client
}

// New baut einen Client. host darf mit oder ohne http:// angegeben werden.
func New(host, username, password string, hc *http.Client) *Client {
	base := strings.TrimRight(host, "/")
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	return &Client{BaseURL: base, Username: username, Password: password, HTTP: hc}
}

// Services liefert alle TV- und Radiosender.
func (c *Client) Services(ctx context.Context) ([]Service, error) {
	tv, err := c.fetch(ctx, sRefTV, TV)
	if err != nil {
		return nil, err
	}
	radio, err := c.fetch(ctx, sRefRadio, Radio)
	if err != nil {
		return nil, err
	}
	all := append(tv, radio...)
	if len(all) == 0 {
		return nil, fmt.Errorf("OpenWebif %s liefert keine Sender – Kanalliste leer?", c.BaseURL)
	}
	return all, nil
}

func (c *Client) fetch(ctx context.Context, sRef string, kind Kind) ([]Service, error) {
	url := c.BaseURL + "/api/getservices?sRef=" + sRef
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("OpenWebif-URL ungültig: %w", err)
	}
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("OpenWebif %s nicht erreichbar: %w", c.BaseURL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("OpenWebif-Antwort nicht lesbar: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, fmt.Errorf("OpenWebif %s: Anmeldung fehlgeschlagen (401) – username/password prüfen", c.BaseURL)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("OpenWebif %s: HTTP %d", c.BaseURL, resp.StatusCode)
	}

	var payload struct {
		Services []struct {
			Servicereference string `json:"servicereference"`
			Servicename      string `json:"servicename"`
		} `json:"services"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("OpenWebif-Antwort (%s) ist kein gültiges JSON: %w", kind, err)
	}
	if payload.Services == nil {
		return nil, fmt.Errorf("OpenWebif-Antwort (%s) enthält kein Feld services", kind)
	}
	out := make([]Service, 0, len(payload.Services))
	for _, s := range payload.Services {
		out = append(out, Service{Name: s.Servicename, Ref: s.Servicereference, Kind: kind})
	}
	return out, nil
}
