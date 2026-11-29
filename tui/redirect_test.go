package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Go's http.Client follows 307 and 308 redirects and re-sends the request body. The body of a
// check or ship carries the Flagsmith admin token and the signing key, so a redirect to another
// host would hand both over. The API server refuses redirects for the same reason.
func TestTokenNeverFollowsARedirect(t *testing.T) {
	var elsewhereHits atomic.Int32
	var leaked atomic.Value
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhereHits.Add(1)
		body, _ := io.ReadAll(r.Body)
		leaked.Store(string(body))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer elsewhere.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	client := newClient(redirector.URL)
	target := Target{Base: "https://flags.example", Environment: "env", Token: "tok-secret-value", Config: "x"}

	_, err := client.check(context.Background(), target)
	if hits := elsewhereHits.Load(); hits != 0 {
		t.Fatalf("the redirect target was contacted %d time(s); body it received: %v", hits, leaked.Load())
	}
	if err == nil {
		t.Fatal("a redirected request must be an error, not a silent success")
	}
	if !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("the error should name the redirect so the user can fix the URL, got: %v", err)
	}

	if _, err := client.ship(context.Background(), target, "signing-secret"); err == nil || elsewhereHits.Load() != 0 {
		t.Fatalf("ship followed a redirect: err=%v hits=%d", err, elsewhereHits.Load())
	}
}
