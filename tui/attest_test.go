package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type pythonFixture struct {
	Key       string          `json:"key"`
	Record    json.RawMessage `json:"record"`
	Canonical string          `json:"canonical"`
}

func loadPythonFixture(t *testing.T) pythonFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/python_signed.json")
	if err != nil {
		t.Fatal(err)
	}
	var f pythonFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCanonicalJSONMatchesPythonByteForByte(t *testing.T) {
	f := loadPythonFixture(t)
	record, err := decodeObject(f.Record)
	if err != nil {
		t.Fatal(err)
	}
	delete(record, "signature")
	if got := string(canonicalOf(record, false)); got != f.Canonical {
		t.Fatalf("canonical JSON differs from Python's\n got: %s\nwant: %s", got, f.Canonical)
	}
}

func TestPythonSignatureVerifiesAndTamperingFails(t *testing.T) {
	f := loadPythonFixture(t)
	if ok, msg := verifyRecord(f.Record, f.Key); !ok {
		t.Fatalf("a genuine Python-signed record was rejected: %s", msg)
	}
	if ok, msg := verifyRecord(f.Record, "wrong-key"); ok || !strings.Contains(msg, "different key") {
		t.Fatalf("wrong key: ok=%v msg=%q", ok, msg)
	}
	edited := strings.Replace(string(f.Record), `"whole": 179.0`, `"whole": 180.0`, 1)
	if edited == string(f.Record) {
		t.Skip("fixture no longer has the probe value to edit")
	}
	if ok, msg := verifyRecord([]byte(edited), f.Key); ok || !strings.Contains(msg, "edited after signing") {
		t.Fatalf("an edit was not detected: ok=%v msg=%q", ok, msg)
	}
}

func TestSignatureSurvivesAnotherRuntimeRewritingNumbers(t *testing.T) {
	// JavaScript writes 179 where Python wrote 179.0; both must verify.
	f := loadPythonFixture(t)
	rewritten := strings.ReplaceAll(string(f.Record), "179.0", "179")
	if ok, msg := verifyRecord([]byte(rewritten), f.Key); !ok {
		t.Fatalf("number reformatting broke verification: %s", msg)
	}
}

func TestUnsignedAndMalformedRecords(t *testing.T) {
	if ok, msg := verifyRecord([]byte(`{"a":1}`), "k"); ok || msg != "record is not signed" {
		t.Fatalf("%v %q", ok, msg)
	}
	if ok, _ := verifyRecord([]byte(`not json`), "k"); ok {
		t.Fatal("malformed JSON must not verify")
	}
	if ok, _ := verifyRecord([]byte(`[1]`), "k"); ok {
		t.Fatal("a non-object must not verify")
	}
}

func TestPythonFloatLayout(t *testing.T) {
	for f, want := range map[float64]string{
		0.222637: "0.222637", 1e-5: "1e-05", 0.0001: "0.0001", 0.00001234: "1.234e-05",
		1.0: "1.0", 179.0: "179.0", 123456789.5: "123456789.5", 1e16: "1e+16", 1.5e22: "1.5e+22",
		-0.5: "-0.5",
	} {
		if got := pyFloatRepr(f); got != want {
			t.Errorf("pyFloatRepr(%v) = %q, want %q", f, got, want)
		}
	}
}

func TestPythonFloatLayoutRuntimeSum(t *testing.T) {
	// Go folds the constant 0.1+0.2 exactly at compile time; Python adds the floats at runtime.
	a, b := 0.1, 0.2
	if got := pyFloatRepr(a + b); got != "0.30000000000000004" {
		t.Fatalf("got %q", got)
	}
}

func TestNumberNormalisation(t *testing.T) {
	for token, want := range map[string]string{
		"179.0": "179", "0.1234567890123456": "0.123456789012", "3": "3", "-0.0": "0", "-0": "0",
		"1e3": "1000", "12345678901234567890": "12345678901234567890",
	} {
		if got := numberText(token, false); got != want {
			t.Errorf("numberText(%q) = %q, want %q", token, got, want)
		}
	}
}

func TestFingerprintIgnoresNumberFormatting(t *testing.T) {
	if fingerprint([]byte(`{"n": 179.0}`)) != fingerprint([]byte(`{"n":179}`)) {
		t.Fatal("179.0 and 179 are the same record")
	}
	if fingerprint([]byte(`{"n": 1}`)) == fingerprint([]byte(`{"n": 2}`)) {
		t.Fatal("different records collided")
	}
}
