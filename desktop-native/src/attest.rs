//! Decision-record attestation, byte-compatible with `docket/attest.py`.
//!
//! The signature is HMAC-SHA256 over canonical JSON of every field except
//! `signature`: keys sorted, no whitespace, non-ASCII kept raw, integral floats
//! written as integers and other floats rounded to 12 decimals. Floats are
//! formatted the way Python's `repr` does, so a record signed by the Python
//! server verifies here and the reverse.

use hmac::{Hmac, KeyInit, Mac};
use serde_json::Value;
use sha2::{Digest, Sha256};

pub const SIGNATURE_FIELD: &str = "signature";
pub const ALGORITHM: &str = "hmac-sha256";

type HmacSha256 = Hmac<Sha256>;

/// Public fingerprint of a signing key, never the key itself.
pub fn key_id(key: &str) -> String {
    let digest = Sha256::digest(key.as_bytes());
    hex::encode(digest)[..12].to_string()
}

/// Canonical bytes of `value`. `legacy` skips numeric normalisation, matching
/// records signed before the server normalised numbers.
pub fn canonical_bytes(value: &Value, legacy: bool) -> Vec<u8> {
    let mut out = String::new();
    write_value(value, legacy, &mut out);
    out.into_bytes()
}

fn write_value(value: &Value, legacy: bool, out: &mut String) {
    match value {
        Value::Null => out.push_str("null"),
        Value::Bool(true) => out.push_str("true"),
        Value::Bool(false) => out.push_str("false"),
        Value::Number(n) => {
            if let Some(i) = n.as_i64() {
                out.push_str(&i.to_string());
            } else if let Some(u) = n.as_u64() {
                out.push_str(&u.to_string());
            } else {
                let f = n.as_f64().unwrap_or(0.0);
                out.push_str(&float_text(f, legacy));
            }
        }
        Value::String(s) => write_string(s, out),
        Value::Array(items) => {
            out.push('[');
            for (index, item) in items.iter().enumerate() {
                if index > 0 {
                    out.push(',');
                }
                write_value(item, legacy, out);
            }
            out.push(']');
        }
        Value::Object(map) => {
            // serde_json's map is ordered by key (BTreeMap), UTF-8 byte order
            // equals Python's code point order. Sort explicitly anyway so the
            // result never depends on the `preserve_order` feature.
            let mut keys: Vec<&String> = map.keys().collect();
            keys.sort();
            out.push('{');
            for (index, key) in keys.into_iter().enumerate() {
                if index > 0 {
                    out.push(',');
                }
                write_string(key, out);
                out.push(':');
                write_value(&map[key.as_str()], legacy, out);
            }
            out.push('}');
        }
    }
}

fn write_string(s: &str, out: &mut String) {
    out.push('"');
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            '\u{08}' => out.push_str("\\b"),
            '\u{0c}' => out.push_str("\\f"),
            c if (c as u32) < 0x20 => out.push_str(&format!("\\u{:04x}", c as u32)),
            c => out.push(c),
        }
    }
    out.push('"');
}

fn float_text(f: f64, legacy: bool) -> String {
    if legacy {
        return python_float_repr(f);
    }
    if f.is_finite() && f.fract() == 0.0 {
        let text = format!("{f:.0}");
        return if text == "-0" { "0".into() } else { text };
    }
    // Python: round(value, 12). `{:.12}` rounds the exact binary value, as
    // Python does, and parsing it back gives the nearest double.
    let rounded: f64 = format!("{f:.12}").parse().unwrap_or(f);
    python_float_repr(rounded)
}

/// Shortest round-trip text laid out the way Python's `repr(float)` does.
pub fn python_float_repr(f: f64) -> String {
    if f == 0.0 {
        return if f.is_sign_negative() {
            "-0.0".into()
        } else {
            "0.0".into()
        };
    }
    if !f.is_finite() {
        return if f.is_nan() {
            "NaN".into()
        } else if f > 0.0 {
            "Infinity".into()
        } else {
            "-Infinity".into()
        };
    }
    let sci = format!("{:e}", f.abs());
    let (mantissa, exp) = sci.split_once('e').unwrap_or((sci.as_str(), "0"));
    let exp: i32 = exp.parse().unwrap_or(0);
    let digits: String = mantissa.chars().filter(|c| *c != '.').collect();
    let sign = if f < 0.0 { "-" } else { "" };
    let decpt = exp + 1;
    let len = digits.len() as i32;
    let body = if !(-3..=16).contains(&decpt) {
        let mut text = String::new();
        text.push_str(&digits[..1]);
        if len > 1 {
            text.push('.');
            text.push_str(&digits[1..]);
        }
        let e = decpt - 1;
        text.push_str(&format!("e{}{:02}", if e < 0 { '-' } else { '+' }, e.abs()));
        text
    } else if decpt <= 0 {
        format!("0.{}{}", "0".repeat((-decpt) as usize), digits)
    } else if decpt >= len {
        format!("{}{}.0", digits, "0".repeat((decpt - len) as usize))
    } else {
        format!(
            "{}.{}",
            &digits[..decpt as usize],
            &digits[decpt as usize..]
        )
    };
    format!("{sign}{body}")
}

fn body_without_signature(record: &Value) -> Value {
    match record {
        Value::Object(map) => Value::Object(
            map.iter()
                .filter(|(k, _)| k.as_str() != SIGNATURE_FIELD)
                .map(|(k, v)| (k.clone(), v.clone()))
                .collect(),
        ),
        other => other.clone(),
    }
}

fn mac_hex(key: &str, bytes: &[u8]) -> String {
    let mut mac = <HmacSha256 as KeyInit>::new_from_slice(key.as_bytes())
        .expect("hmac accepts any key length");
    mac.update(bytes);
    hex::encode(mac.finalize().into_bytes())
}

/// Constant-time comparison of two ASCII strings of any length.
fn ct_eq(a: &str, b: &str) -> bool {
    let (a, b) = (a.as_bytes(), b.as_bytes());
    let mut diff = a.len() ^ b.len();
    for i in 0..a.len().max(b.len()) {
        diff |= (*a.get(i).unwrap_or(&0) ^ *b.get(i).unwrap_or(&0)) as usize;
    }
    diff == 0
}

pub fn sign_record(record: &Value, key: &str) -> Result<Value, String> {
    if key.is_empty() {
        return Err("a signing key is required".into());
    }
    let body = body_without_signature(record);
    let digest = mac_hex(key, &canonical_bytes(&body, false));
    let mut signed = record.clone();
    if let Value::Object(map) = &mut signed {
        map.insert(
            SIGNATURE_FIELD.into(),
            serde_json::json!({"alg": ALGORITHM, "key_id": key_id(key), "value": digest}),
        );
    }
    Ok(signed)
}

/// Same verdicts and messages as `verify_record` in the Python package.
pub fn verify_record(record: &Value, key: &str) -> (bool, String) {
    let Some(signature) = record.get(SIGNATURE_FIELD).and_then(Value::as_object) else {
        return (false, "record is not signed".into());
    };
    let alg = signature.get("alg").and_then(Value::as_str);
    if alg != Some(ALGORITHM) {
        let shown = match signature.get("alg") {
            Some(Value::String(s)) => format!("'{s}'"),
            Some(other) => other.to_string(),
            None => "None".into(),
        };
        return (false, format!("unsupported signature algorithm {shown}"));
    }
    if key.is_empty() {
        return (false, "a signing key is required".into());
    }
    let expected_key_id = key_id(key);
    let claimed = signature.get("key_id").and_then(Value::as_str);
    if claimed != Some(expected_key_id.as_str()) {
        return (
            false,
            format!(
                "signature was made with a different key ({}, expected '{}')",
                claimed
                    .map(|c| format!("'{c}'"))
                    .unwrap_or_else(|| "None".into()),
                expected_key_id
            ),
        );
    }
    let body = body_without_signature(record);
    let value = signature.get("value").and_then(Value::as_str).unwrap_or("");
    let current = mac_hex(key, &canonical_bytes(&body, false));
    if ct_eq(value, &current) {
        return (
            true,
            format!("valid {ALGORITHM} signature, key {expected_key_id}"),
        );
    }
    // Records signed before numeric normalisation still verify unchanged.
    let legacy = mac_hex(key, &canonical_bytes(&body, true));
    if ct_eq(value, &legacy) {
        return (
            true,
            format!("valid {ALGORITHM} signature, key {expected_key_id}"),
        );
    }
    (
        false,
        "signature does not match the record; it was edited after signing".into(),
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn python_float_layout() {
        for (f, want) in [
            (0.222637, "0.222637"),
            (1e-5, "1e-05"),
            (0.0001, "0.0001"),
            (0.00001234, "1.234e-05"),
            (1.0, "1.0"),
            (179.0, "179.0"),
            (123456789.5, "123456789.5"),
            (1e16, "1e+16"),
            (1.5e22, "1.5e+22"),
            (-0.5, "-0.5"),
            (0.1 + 0.2, "0.30000000000000004"),
        ] {
            assert_eq!(python_float_repr(f), want, "{f}");
        }
    }

    #[test]
    fn normalises_numbers_like_the_server() {
        let v = json!({"a": 179.0, "b": 0.1234567890123456, "c": 3, "d": -0.0});
        let text = String::from_utf8(canonical_bytes(&v, false)).unwrap();
        assert_eq!(text, r#"{"a":179,"b":0.123456789012,"c":3,"d":0}"#);
    }

    #[test]
    fn sign_then_verify_and_detect_edits() {
        let record = json!({"release": "r", "n": 1.5, "label": "ünï\n\"q\""});
        let signed = sign_record(&record, "k").unwrap();
        assert!(verify_record(&signed, "k").0);
        let (ok, msg) = verify_record(&signed, "other");
        assert!(!ok && msg.contains("different key"), "{msg}");
        let mut edited = signed.clone();
        edited["n"] = json!(1.6);
        let (ok, msg) = verify_record(&edited, "k");
        assert!(!ok && msg.contains("edited after signing"), "{msg}");
        assert_eq!(
            verify_record(&record, "k"),
            (false, "record is not signed".into())
        );
    }

    #[test]
    fn key_id_is_twelve_hex_chars() {
        let id = key_id("x");
        assert_eq!(id.len(), 12);
        assert!(id.chars().all(|c| c.is_ascii_hexdigit()));
    }
}
