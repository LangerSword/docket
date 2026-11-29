package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type signedFixture struct {
	Key    string          `json:"key"`
	Record json.RawMessage `json:"record"`
}

// testdata/python_signed.json was signed by the real Python package (docket/attest.py).
func loadFixture(t *testing.T) signedFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/python_signed.json")
	if err != nil {
		t.Fatal(err)
	}
	var f signedFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func semantic(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("not json: %v\n%s", err, raw)
	}
	return v
}

// The signature covers every field except `signature`. A record that loses even one field on its
// way through the TUI can no longer be verified, and verify would call a genuine record forged.
func TestSignedRecordSurvivesDecodeAndEncodeUnchanged(t *testing.T) {
	f := loadFixture(t)
	var record Record
	if err := json.Unmarshal(f.Record, &record); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	want, got := semantic(t, f.Record), semantic(t, out)
	if !reflect.DeepEqual(want, got) {
		wantMap, gotMap := want.(map[string]any), got.(map[string]any)
		var lost []string
		for k := range wantMap {
			if _, ok := gotMap[k]; !ok {
				lost = append(lost, k)
			}
		}
		t.Fatalf("the record changed on the way through the TUI; top-level fields lost: %v", lost)
	}
}

func TestWriteSavesTheRecordExactlyAsSigned(t *testing.T) {
	f := loadFixture(t)
	var record Record
	if err := json.Unmarshal(f.Record, &record); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	m := demoModel(t)
	m.record = &record
	next, _ := m.writeRecord()
	m = next.(Model)
	if m.err != "" {
		t.Fatalf("write failed: %s", m.err)
	}
	saved, err := os.ReadFile("docket-record.json")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(semantic(t, f.Record), semantic(t, saved)) {
		t.Fatalf("docket-record.json is not the signed record:\n%s", saved)
	}
}
