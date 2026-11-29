//! LIVE and DESTRUCTIVE: ships a release against a real Flagsmith through the real Docket API.
//!
//! Skipped unless DOCKET_LIVE_SHIP=1. It completes the experiments in the given release config and
//! sets the winning variation to 100% in the target environment, so point it at a throwaway demo
//! stack only. A completed experiment cannot be shipped twice, so it is one-shot per experiment.
//!
//!   DOCKET_LIVE_SHIP=1 DOCKET_LIVE_API=http://127.0.0.1:8765 \
//!   DOCKET_LIVE_FLAGSMITH=http://localhost:8000 DOCKET_LIVE_ENV=<environment key> \
//!   DOCKET_LIVE_TOKEN=<admin token> DOCKET_LIVE_CONFIG=<release.toml> \
//!   cargo test --test live_ship -- --nocapture
//!
//! The API server must run with DOCKET_ALLOW_PRIVATE_TARGETS=1 to reach a local Flagsmith.

use docket_desktop::api::{Api, ApiFailure, Target};
use docket_desktop::attest::{key_id, verify_record};
use docket_desktop::ledger::Ledger;
use docket_desktop::model::RecordView;

fn var(name: &str) -> String {
    std::env::var(name).unwrap_or_else(|_| panic!("{name} is required when DOCKET_LIVE_SHIP=1"))
}

#[test]
fn check_ship_verify_and_record_against_a_live_flagsmith() {
    if std::env::var("DOCKET_LIVE_SHIP").as_deref() != Ok("1") {
        return;
    }
    let api = Api::new(&var("DOCKET_LIVE_API"));
    let target = Target {
        base: var("DOCKET_LIVE_FLAGSMITH"),
        environment: var("DOCKET_LIVE_ENV"),
        token: var("DOCKET_LIVE_TOKEN"),
        config: std::fs::read_to_string(var("DOCKET_LIVE_CONFIG")).expect("config file"),
        events_url: None,
    };
    let signing_key = "live-ship-test-key";

    // 1. Check: the release must be cleared before anything is shipped.
    let result = api.check(&target).expect("live check");
    assert_eq!(
        result.state, "cleared",
        "refusing to ship a release that is not cleared: {:?}",
        result.reasons
    );
    let experiments: Vec<i64> = result.cases.iter().map(|c| c.id).collect();
    println!("checked: cleared, experiments {experiments:?}");

    // 2. Ship, signed.
    let shipped = api
        .ship(&target, signing_key, "rust-live-test")
        .expect("live ship");
    let view = RecordView::from_value(&shipped.record);
    assert_eq!(view.aggregate.state, "cleared");
    assert_eq!(view.actor, "rust-live-test");
    assert_eq!(view.experiments.len(), experiments.len());
    for exp in &view.experiments {
        let mutation = exp
            .mutation
            .as_ref()
            .expect("every shipped experiment records its mutation");
        assert_eq!(mutation.allocation, 100.0);
        assert!(!mutation.winner.is_empty());
        println!(
            "shipped experiment {} -> {} at {}%",
            exp.id, mutation.winner, mutation.allocation
        );
    }
    assert!(
        shipped.markdown.contains("Release decision"),
        "markdown: {}",
        shipped.markdown
    );

    // 3. The signature verifies here (Rust) and on the server (Python), and an edit breaks both.
    let signature = view.signature.as_ref().expect("record is signed");
    assert_eq!(signature.alg, "hmac-sha256");
    assert_eq!(signature.key_id, key_id(signing_key));
    let (ok, message) = verify_record(&shipped.record, signing_key);
    assert!(ok, "Rust rejected the server's signature: {message}");
    let (ok, message) = api
        .verify(&shipped.record, signing_key)
        .expect("server verify");
    assert!(ok, "server rejected its own record: {message}");
    let mut edited = shipped.record.clone();
    edited["actor"] = serde_json::json!("someone-else");
    assert!(!verify_record(&edited, signing_key).0);
    assert!(
        !api.verify(&edited, signing_key)
            .expect("server verify of edit")
            .0
    );

    // 4. The ledger keeps it, append-only, and survives a reopen.
    let dir = std::env::temp_dir().join(format!("docket-live-ship-{}", std::process::id()));
    let path = dir.join("ledger.jsonl");
    let mut ledger = Ledger::open(&path).expect("open ledger");
    assert!(ledger.append(shipped.record.clone()).expect("append"));
    assert!(
        !ledger.append(shipped.record.clone()).expect("append again"),
        "same record must be refused"
    );
    let reopened = Ledger::open(&path).expect("reopen");
    assert_eq!(reopened.entries.len(), 1);
    assert!(verify_record(&reopened.entries[0].record, signing_key).0);
    println!(
        "ledger: {} (1 record, verified after reopen)",
        path.display()
    );
    let _ = std::fs::remove_dir_all(&dir);

    // 5. Shipping again must be refused: the experiments are now completed. Nothing changes.
    match api.ship(&target, signing_key, "rust-live-test") {
        Err(ApiFailure::Http {
            status: 409, code, ..
        }) => {
            assert!(
                code == "mutation_refused" || code == "release_blocked",
                "unexpected code {code}"
            );
            println!("second ship refused: 409 {code}");
        }
        other => panic!("a second ship must be refused with 409, got {other:?}"),
    }
}
