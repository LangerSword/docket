package main

// Decision-record attestation, byte-compatible with docket/attest.py (and the Rust desktop app).
//
// The signature is HMAC-SHA256 over canonical JSON of every field except `signature`: keys sorted,
// no whitespace, non-ASCII kept raw, integral floats written as integers and other floats rounded
// to 12 decimals and formatted the way Python's repr does. A record signed by the Python server
// therefore verifies here, and the other way round.

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	signatureField = "signature"
	signatureAlg   = "hmac-sha256"
)

// keyID is the public fingerprint of a signing key, never the key itself.
func keyID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:12]
}

func decodeObject(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("record is not an object")
	}
	return obj, nil
}

func canonicalOf(v any, legacy bool) []byte {
	var b strings.Builder
	writeCanonical(&b, v, legacy)
	return []byte(b.String())
}

func writeCanonical(b *strings.Builder, v any, legacy bool) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case json.Number:
		b.WriteString(numberText(t.String(), legacy))
	case string:
		writeCanonicalString(b, t)
	case []any:
		b.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonical(b, item, legacy)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys) // UTF-8 byte order equals Python's code point order
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonicalString(b, k)
			b.WriteByte(':')
			writeCanonical(b, t[k], legacy)
		}
		b.WriteByte('}')
	default:
		b.WriteString(fmt.Sprint(t))
	}
}

func writeCanonicalString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// numberText formats one JSON number token. Integer literals stay integers (Python ints are
// arbitrary precision, so the text is kept); float literals follow the server's normalisation.
func numberText(token string, legacy bool) string {
	if !strings.ContainsAny(token, ".eE") {
		if token == "-0" {
			return "0"
		}
		return token
	}
	f, err := strconv.ParseFloat(token, 64)
	if err != nil {
		return token
	}
	if legacy {
		return pyFloatRepr(f)
	}
	if !math.IsInf(f, 0) && !math.IsNaN(f) && f == math.Trunc(f) {
		text := strconv.FormatFloat(f, 'f', 0, 64)
		if text == "-0" {
			return "0"
		}
		return text
	}
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(f, 'f', 12, 64), 64)
	if err != nil {
		rounded = f
	}
	return pyFloatRepr(rounded)
}

// pyFloatRepr lays out the shortest round-trip digits the way Python's repr(float) does.
func pyFloatRepr(f float64) string {
	switch {
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	sci := strconv.FormatFloat(math.Abs(f), 'e', -1, 64)
	mantissa, expText, _ := strings.Cut(sci, "e")
	exp, _ := strconv.Atoi(expText)
	digits := strings.Replace(mantissa, ".", "", 1)
	decpt, n := exp+1, len(digits)
	sign := ""
	if f < 0 {
		sign = "-"
	}
	var body string
	switch {
	case decpt > 16 || decpt < -3:
		body = digits[:1]
		if n > 1 {
			body += "." + digits[1:]
		}
		e, esign := decpt-1, "+"
		if e < 0 {
			e, esign = -e, "-"
		}
		body += fmt.Sprintf("e%s%02d", esign, e)
	case decpt <= 0:
		body = "0." + strings.Repeat("0", -decpt) + digits
	case decpt >= n:
		body = digits + strings.Repeat("0", decpt-n) + ".0"
	default:
		body = digits[:decpt] + "." + digits[decpt:]
	}
	return sign + body
}

func macHex(key string, data []byte) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}

func macEqual(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}

// verifyRecord returns the same verdicts and messages as verify_record in the Python package.
func verifyRecord(raw []byte, key string) (bool, string) {
	record, err := decodeObject(raw)
	if err != nil {
		return false, "record is not valid JSON: " + err.Error()
	}
	sig, ok := record[signatureField].(map[string]any)
	if !ok {
		return false, "record is not signed"
	}
	if alg, _ := sig["alg"].(string); alg != signatureAlg {
		shown := "None"
		if s, isString := sig["alg"].(string); isString {
			shown = "'" + s + "'"
		} else if sig["alg"] != nil {
			shown = fmt.Sprint(sig["alg"])
		}
		return false, "unsupported signature algorithm " + shown
	}
	if key == "" {
		return false, "a signing key is required"
	}
	expectedKeyID := keyID(key)
	if claimed, _ := sig["key_id"].(string); claimed != expectedKeyID {
		shown := "None"
		if claimed != "" {
			shown = "'" + claimed + "'"
		}
		return false, fmt.Sprintf("signature was made with a different key (%s, expected '%s')", shown, expectedKeyID)
	}
	delete(record, signatureField)
	value, _ := sig["value"].(string)
	if macEqual(value, macHex(key, canonicalOf(record, false))) {
		return true, fmt.Sprintf("valid %s signature, key %s", signatureAlg, expectedKeyID)
	}
	// Records signed before numeric normalisation still verify unchanged.
	if macEqual(value, macHex(key, canonicalOf(record, true))) {
		return true, fmt.Sprintf("valid %s signature, key %s", signatureAlg, expectedKeyID)
	}
	return false, "signature does not match the record; it was edited after signing"
}

// fingerprint identifies a record by content, stable across number formatting, for dedupe.
func fingerprint(raw []byte) string {
	record, err := decodeObject(raw)
	if err != nil {
		sum := sha256.Sum256(raw)
		return hex.EncodeToString(sum[:])[:12]
	}
	sum := sha256.Sum256(canonicalOf(record, false))
	return hex.EncodeToString(sum[:])[:12]
}
