package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultAPI = "http://127.0.0.1:8765"

type Client struct {
	Base string
	HTTP *http.Client
}

func newClient(base string) *Client {
	if strings.TrimSpace(base) == "" {
		base = defaultAPI
	}
	return &Client{
		Base: strings.TrimRight(base, "/"),
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
			// Never follow a redirect. A 307 or 308 makes Go re-send the request body, and the
			// body carries the admin token and the signing key. The API server refuses
			// redirects for the same reason.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type Target struct {
	API         string `json:"-"`
	Base        string `json:"base"`
	Environment string `json:"environment"`
	Token       string `json:"token"`
	Config      string `json:"config"`
	EventsURL   string `json:"events_url,omitempty"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"details"`
	Docket *Docket `json:"docket,omitempty"`
}

func (e APIError) Error() string {
	if e.Message == "" {
		return "Docket API request failed"
	}
	if len(e.Details) == 0 {
		return e.Message
	}
	parts := make([]string, 0, len(e.Details))
	for _, detail := range e.Details {
		parts = append(parts, strings.TrimSpace(detail.Field+" "+detail.Message))
	}
	return strings.TrimSpace(e.Message + ": " + strings.Join(parts, "; "))
}

func (c *Client) check(ctx context.Context, target Target) (Docket, error) {
	var envelope struct {
		Data Docket `json:"data"`
	}
	err := c.post(ctx, "/api/v1/release/check", target, &envelope)
	return envelope.Data, err
}

func (c *Client) ship(ctx context.Context, target Target, signingKey string) (Record, error) {
	body := map[string]any{
		"base":        target.Base,
		"environment": target.Environment,
		"token":       target.Token,
		"config":      target.Config,
		"events_url":  target.EventsURL,
		"confirm":     true,
		"signing_key": signingKey,
		"actor":       "tui",
	}
	var envelope struct {
		Data Record `json:"data"`
	}
	err := c.post(ctx, "/api/v1/release/ship", body, &envelope)
	return envelope.Data, err
}

func (c *Client) verify(ctx context.Context, record any, signingKey string) (bool, string, error) {
	body := map[string]any{"record": record, "signing_key": signingKey}
	var response struct {
		Data struct {
			Valid   bool   `json:"valid"`
			Message string `json:"message"`
		} `json:"data"`
	}
	if err := c.post(ctx, "/api/v1/verify", body, &response); err != nil {
		return false, "", err
	}
	return response.Data.Valid, response.Data.Message, nil
}

func (c *Client) post(ctx context.Context, path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://langersword.github.io")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the Docket API at %s: %w", c.Base, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return fmt.Errorf("the Docket API at %s redirected the request (HTTP %d) and Docket does not follow redirects; check the API URL (http versus https, a trailing path)", c.Base, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var envelope struct {
			Error APIError `json:"error"`
		}
		if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Message != "" {
			return envelope.Error
		}
		return fmt.Errorf("Docket API returned %s", resp.Status)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("Docket API returned invalid JSON: %w", err)
	}
	return nil
}

func endpoint(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return "not connected"
	}
	return strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
}
