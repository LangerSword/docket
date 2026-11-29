//! Contract test against a real Docket API (the Python server in `../server`).
//!
//! Skipped unless `DOCKET_LIVE_API` names a base URL, e.g.
//!   DOCKET_LIVE_API=http://127.0.0.1:8765 cargo test --test live_api
//! It needs no Flagsmith: health, demo and verify do not call it.

use docket_desktop::api::{Api, ApiFailure};
use docket_desktop::attest::sign_record;
use serde_json::json;

fn api() -> Option<Api> {
    std::env::var("DOCKET_LIVE_API")
        .ok()
        .filter(|v| !v.is_empty())
        .map(|v| Api::new(&v))
}

#[test]
fn health_and_demo_decode_from_the_real_server() {
    let Some(api) = api() else { return };
    api.health().expect("health");
    let demo = api.demo().expect("demo");
    assert!(!demo.release.cases.is_empty());
    assert!(demo.record.get("signature").is_some());
}

#[test]
fn server_verifies_a_record_signed_by_rust_and_rejects_an_edit() {
    let Some(api) = api() else { return };
    let record = json!({
        "tool": "docket", "release": "live-contract", "environment": "e",
        "aggregate": {"state": "cleared", "exit_code": 0},
        "experiments": [{"id": 1, "label": "x", "verdict": {"state": "winner", "arms": {"red": {"n": 804, "total": 179.0, "mean": 0.222637}}}}],
        "actor": "rust", "generated_at": "2026-11-29T00:00:00+00:00",
    });
    let signed = sign_record(&record, "live-key").unwrap();
    let (ok, message) = api.verify(&signed, "live-key").unwrap();
    assert!(ok, "server rejected a Rust signature: {message}");

    let mut edited = signed.clone();
    edited["experiments"][0]["verdict"]["arms"]["red"]["total"] = json!(180.0);
    let (ok, message) = api.verify(&edited, "live-key").unwrap();
    assert!(!ok);
    assert!(message.contains("edited after signing"), "{message}");

    let (ok, message) = api.verify(&signed, "other-key").unwrap();
    assert!(!ok && message.contains("different key"), "{message}");
}

#[test]
fn validation_failures_surface_as_structured_errors() {
    let Some(api) = api() else { return };
    // Empty signing key violates the schema (min_length=1) and must come back as 422 details.
    match api.verify(&json!({"a": 1}), "").unwrap_err() {
        ApiFailure::Http {
            status,
            code,
            details,
            ..
        } => {
            assert_eq!((status, code.as_str()), (422, "validation_error"));
            assert!(!details.is_empty());
        }
        other => panic!("{other:?}"),
    }
}
