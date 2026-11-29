//! Records signed by the real Python package (`docket/attest.py`) must verify
//! here byte for byte. The fixture was produced by `sign_record` and
//! `canonical_bytes` from the repo, including awkward floats and unicode.
use docket_desktop::attest::{canonical_bytes, verify_record};
use serde_json::Value;

fn fixture() -> Value {
    serde_json::from_str(include_str!("fixtures/python_signed.json")).unwrap()
}

#[test]
fn canonical_json_matches_python_exactly() {
    let f = fixture();
    let mut body = f["record"].clone();
    body.as_object_mut().unwrap().remove("signature");
    let ours = String::from_utf8(canonical_bytes(&body, false)).unwrap();
    assert_eq!(ours, f["canonical"].as_str().unwrap());
}

#[test]
fn python_signature_verifies_and_tampering_fails() {
    let f = fixture();
    let key = f["key"].as_str().unwrap();
    let (ok, msg) = verify_record(&f["record"], key);
    assert!(ok, "{msg}");
    let mut edited = f["record"].clone();
    edited["probe"]["whole"] = Value::from(180);
    assert!(!verify_record(&edited, key).0);
    assert!(!verify_record(&f["record"], "wrong-key").0);
}

#[test]
fn survives_a_json_round_trip_through_another_runtime() {
    // JavaScript writes 179 where Python wrote 179.0; both must verify.
    let f = fixture();
    let text = serde_json::to_string(&f["record"])
        .unwrap()
        .replace("179.0", "179");
    let reparsed: Value = serde_json::from_str(&text).unwrap();
    assert!(verify_record(&reparsed, f["key"].as_str().unwrap()).0);
}
