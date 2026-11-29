//! Typed views of the Docket API payloads. Every field is optional on the wire
//! so a server that adds or drops a field never breaks decoding. Signed records
//! are always kept as raw `serde_json::Value` too, so signatures stay verifiable.

use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::collections::BTreeMap;

#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Arm {
    pub n: f64,
    pub total: f64,
    pub mean: f64,
}

#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Inference {
    pub lift: f64,
    pub ci_low: f64,
    pub ci_high: f64,
    pub chance_to_win: f64,
}

#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Verdict {
    pub state: String,
    pub exit_code: i64,
    pub reasons: Vec<String>,
    pub arms: BTreeMap<String, Arm>,
    pub inference: BTreeMap<String, Inference>,
    pub srm_p: Option<f64>,
    pub as_of: Option<String>,
    pub winner: Option<String>,
    pub more_traffic_needed: Option<Value>,
}

#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Check {
    pub name: String,
    /// pass | warn | block | manual
    pub status: String,
    pub detail: String,
    pub fix: String,
}

#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Case {
    pub id: i64,
    pub label: String,
    pub state: String,
    pub blocked: bool,
    pub verdict: Option<Verdict>,
    pub checks: Vec<Check>,
}

#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct ReleaseResult {
    pub release: String,
    /// cleared | not_ready | blocked | unreachable
    pub state: String,
    pub exit_code: i64,
    pub cases: Vec<Case>,
    pub reasons: Vec<String>,
}

#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default)]
pub struct Mutation {
    pub experiment: i64,
    pub label: String,
    pub feature: i64,
    pub feature_state: i64,
    pub winner: String,
    pub value: String,
    pub option: i64,
    pub allocation: f64,
}

#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default)]
pub struct RecordExperiment {
    pub id: i64,
    pub label: String,
    pub verdict: Option<Verdict>,
    pub mutation: Option<Mutation>,
}

#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default)]
pub struct Aggregate {
    pub state: String,
    pub exit_code: i64,
}

#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default)]
pub struct Signature {
    pub alg: String,
    pub key_id: String,
    pub value: String,
}

/// Read-only view of a decision record, for display.
#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default)]
pub struct RecordView {
    pub tool: String,
    pub generated_at: String,
    pub release: String,
    pub environment: String,
    pub aggregate: Aggregate,
    pub experiments: Vec<RecordExperiment>,
    pub actor: String,
    pub signature: Option<Signature>,
}

/// Longest text a single imported field may put on screen.
pub const MAX_FIELD_CHARS: usize = 160;

/// Make untrusted text safe to show: bounded length, no control characters, and no
/// bidirectional overrides (which can make one string read as another).
pub fn sanitize(text: &str, max: usize) -> String {
    let mut out = String::new();
    for (index, c) in text.chars().enumerate() {
        if index >= max {
            out.push('…');
            break;
        }
        let unsafe_char =
            c.is_control() || matches!(c, '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}');
        out.push(if unsafe_char { '·' } else { c });
    }
    out
}

/// Text of a field whatever its JSON type: strings as-is, other values as their JSON text.
fn text_field(value: &Value, key: &str) -> String {
    match value.get(key) {
        None | Some(Value::Null) => String::new(),
        Some(Value::String(s)) => s.clone(),
        Some(other) => other.to_string(),
    }
}

fn typed_field<T: serde::de::DeserializeOwned + Default>(value: &Value, key: &str) -> T {
    value
        .get(key)
        .and_then(|v| serde_json::from_value(v.clone()).ok())
        .unwrap_or_default()
}

impl RecordView {
    /// Decode field by field, so one wrongly-typed field blanks only itself, never the record.
    fn lenient(value: &Value) -> RecordView {
        let experiments = value
            .get("experiments")
            .and_then(Value::as_array)
            .map(|items| {
                items
                    .iter()
                    .map(|item| serde_json::from_value(item.clone()).unwrap_or_default())
                    .collect()
            })
            .unwrap_or_default();
        RecordView {
            tool: text_field(value, "tool"),
            generated_at: text_field(value, "generated_at"),
            release: text_field(value, "release"),
            environment: text_field(value, "environment"),
            actor: text_field(value, "actor"),
            aggregate: typed_field(value, "aggregate"),
            experiments,
            signature: value
                .get("signature")
                .and_then(|v| serde_json::from_value(v.clone()).ok()),
        }
    }

    /// Display view of a record. Ledger records are imported from files, so every text
    /// field is sanitized; the signed original stays untouched in the raw value.
    pub fn from_value(value: &Value) -> RecordView {
        let mut view = RecordView::lenient(value);
        let clean = |s: &mut String| *s = sanitize(s, MAX_FIELD_CHARS);
        for field in [
            &mut view.tool,
            &mut view.generated_at,
            &mut view.release,
            &mut view.environment,
            &mut view.actor,
        ] {
            clean(field);
        }
        if let Some(sig) = &mut view.signature {
            for field in [&mut sig.alg, &mut sig.key_id, &mut sig.value] {
                clean(field);
            }
        }
        for exp in &mut view.experiments {
            clean(&mut exp.label);
            if let Some(m) = &mut exp.mutation {
                clean(&mut m.label);
                clean(&mut m.winner);
                clean(&mut m.value);
            }
            if let Some(v) = &mut exp.verdict {
                v.reasons.iter_mut().for_each(clean);
                if let Some(w) = &mut v.winner {
                    clean(w);
                }
            }
        }
        view
    }
}

/// `GET /api/v1/demo` body (no `data` envelope).
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct DemoSnapshot {
    pub source: String,
    pub release: ReleaseResult,
    pub record: Value,
}

pub fn is_good(state: &str) -> bool {
    matches!(state, "cleared" | "winner" | "pass")
}

pub fn is_bad(state: &str) -> bool {
    matches!(
        state,
        "blocked" | "losing" | "broken" | "guardrail" | "block"
    )
}

/// Human wording for a state, never colour alone.
pub fn state_label(state: &str) -> String {
    match state {
        "" => "UNKNOWN".into(),
        "not_ready" => "NOT READY".into(),
        other => other.replace('_', " ").to_uppercase(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const DEMO: &str = include_str!("../assets/demo.json");

    #[test]
    fn bundled_demo_decodes_with_the_real_shape() {
        let demo: DemoSnapshot = serde_json::from_str(DEMO).unwrap();
        assert_eq!(demo.release.release, "checkout-nov-2026");
        assert_eq!(demo.release.state, "blocked");
        assert_eq!(demo.release.cases.len(), 2);
        let case = &demo.release.cases[1];
        assert_eq!(case.state, "guardrail");
        assert_eq!(case.checks.len(), 11);
        let view = RecordView::from_value(&demo.record);
        assert_eq!(view.aggregate.state, "cleared");
        assert_eq!(view.signature.unwrap().alg, "hmac-sha256");
        assert!(view.experiments[0].mutation.is_some());
    }

    #[test]
    fn hostile_record_text_is_bounded_and_defanged() {
        let hostile = serde_json::json!({
            "release": "A".repeat(200_000),
            "actor": "a\u{0}b\u{7}c\u{202e}d",
            "generated_at": 5,
            "experiments": "not a list",
            "signature": "not an object",
        });
        let view = RecordView::from_value(&hostile);
        assert_eq!(view.release.chars().count(), MAX_FIELD_CHARS + 1);
        assert!(view.release.ends_with('…'));
        assert_eq!(view.actor, "a·b·c·d");
        assert!(view.signature.is_none() && view.experiments.is_empty());
        assert_eq!(
            view.generated_at, "5",
            "a number where text was expected still shows"
        );
        assert_eq!(sanitize("日本語", 10), "日本語");
    }

    #[test]
    fn one_bad_field_does_not_blank_the_record() {
        let value = serde_json::json!({
            "release": "checkout", "environment": "prod", "actor": "me",
            "aggregate": {"state": 7},
            "experiments": [{"id": "not a number", "label": "x"}, {"id": 2, "label": "kept"}],
        });
        let view = RecordView::from_value(&value);
        assert_eq!(view.release, "checkout");
        assert_eq!(view.environment, "prod");
        assert_eq!(view.experiments.len(), 2);
        assert_eq!(view.experiments[1].label, "kept");
    }

    #[test]
    fn state_labels() {
        assert_eq!(state_label("not_ready"), "NOT READY");
        assert_eq!(
            state_label(""),
            "UNKNOWN",
            "a record with no state must not draw an empty badge"
        );
        assert!(is_bad("guardrail") && is_good("cleared") && !is_good("blocked"));
    }
}
