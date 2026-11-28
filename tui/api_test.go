package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientCheckAndShip(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/release/check", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var body Target
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		if body.Environment != "env-key" {
			t.Errorf("environment lost: %q", body.Environment)
		}
		_, _ = w.Write([]byte(`{"data":{"release":"r1","state":"blocked","exit_code":2,"cases":[{"id":4,"label":"checkout","state":"winner","blocked":false,"verdict":{"state":"winner","winner":"red","arms":{"red":{"n":100,"mean":0.2},"control":{"n":100,"mean":0.1}},"inference":{"red":{"lift":1.0,"ci_low":0.5,"ci_high":1.5,"chance_to_win":0.99}}},"checks":[{"name":"results","status":"pass"}]}]}}`))
	})
	mux.HandleFunc("/api/v1/release/ship", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"release":"r1","aggregate":{"state":"cleared","exit_code":0},"signature":{"alg":"hmac-sha256","key_id":"abc","value":"sig"}}}`))
	})
	mux.HandleFunc("/api/v1/verify", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"valid":true,"message":"ok"}}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := newClient(server.URL)
	docket, err := client.check(context.Background(), Target{Base: "https://flagsmith.example", Environment: "env-key", Token: "t", Config: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if docket.State != "blocked" || len(docket.Cases) != 1 || docket.Cases[0].ID != 4 {
		t.Fatalf("unexpected docket: %+v", docket)
	}
	leader, inference, ok := docket.Cases[0].leader()
	if !ok || leader != "red" || inference.Lift == nil || *inference.Lift != 1.0 {
		t.Fatalf("unexpected leader: %q %+v", leader, inference)
	}

	record, err := client.ship(context.Background(), Target{Base: "https://flagsmith.example", Environment: "env-key", Token: "t", Config: "x"}, "key")
	if err != nil {
		t.Fatal(err)
	}
	if record.Signature.KeyID != "abc" || record.Aggregate.State != "cleared" {
		t.Fatalf("unexpected record: %+v", record)
	}

	valid, message, err := client.verify(context.Background(), record, "key")
	if err != nil {
		t.Fatal(err)
	}
	if !valid || message != "ok" {
		t.Fatalf("unexpected verify: %v %q", valid, message)
	}
}

func TestClientErrorIncludesFieldDetail(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/release/check", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"code":"invalid_target","message":"public requests require an HTTPS base URL","details":[{"field":"base","message":"must be https"}]}}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	_, err := newClient(server.URL).check(context.Background(), Target{Base: "http://localhost"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "base") || !strings.Contains(err.Error(), "https") {
		t.Fatalf("error lost the field detail: %v", err)
	}
}
