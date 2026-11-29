//! Append-only ledger of signed decision records.
//!
//! Same file format as `docket/ledger.py`: one JSON object per line, so the
//! Python CLI and this app read and extend the same ledger. Bad lines are
//! reported with their line number and skipped; they are never rewritten.

use crate::attest::{canonical_bytes, verify_record};
use serde_json::Value;
use sha2::{Digest, Sha256};
use std::io::Write;
use std::path::{Path, PathBuf};

#[derive(Debug, Clone)]
pub struct Entry {
    pub record: Value,
    /// Short content fingerprint, stable across number formatting.
    pub id: String,
}

#[derive(Debug, Clone, PartialEq)]
pub enum Verification {
    Unchecked,
    Valid(String),
    Invalid(String),
}

pub fn fingerprint(record: &Value) -> String {
    hex::encode(Sha256::digest(canonical_bytes(record, false)))[..12].to_string()
}

#[derive(Debug)]
pub struct Ledger {
    pub path: PathBuf,
    pub entries: Vec<Entry>,
    /// One line per unreadable ledger line, for display.
    pub warnings: Vec<String>,
}

pub fn parse_lines(text: &str, origin: &str) -> (Vec<Value>, Vec<String>) {
    let mut records = Vec::new();
    let mut warnings = Vec::new();
    for (index, line) in text.lines().enumerate() {
        let line = line.trim();
        if line.is_empty() {
            continue;
        }
        match serde_json::from_str::<Value>(line) {
            Ok(v) if v.is_object() => records.push(v),
            Ok(_) => warnings.push(format!("{origin}:{}: record is not an object", index + 1)),
            Err(e) => warnings.push(format!("{origin}:{}: invalid JSON: {e}", index + 1)),
        }
    }
    (records, warnings)
}

impl Ledger {
    pub fn open(path: &Path) -> Result<Ledger, String> {
        let text = match std::fs::read_to_string(path) {
            Ok(t) => t,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => String::new(),
            Err(e) => return Err(format!("{}: {e}", path.display())),
        };
        let (records, warnings) = parse_lines(&text, &path.display().to_string());
        let entries = records
            .into_iter()
            .map(|r| Entry {
                id: fingerprint(&r),
                record: r,
            })
            .collect();
        Ok(Ledger {
            path: path.to_path_buf(),
            entries,
            warnings,
        })
    }

    pub fn contains(&self, record: &Value) -> bool {
        let id = fingerprint(record);
        self.entries.iter().any(|e| e.id == id)
    }

    /// Append one record. Returns `Ok(false)` when an identical record is already stored.
    pub fn append(&mut self, record: Value) -> Result<bool, String> {
        if !record.is_object() {
            return Err("record is not an object".into());
        }
        if self.contains(&record) {
            return Ok(false);
        }
        if let Some(dir) = self.path.parent() {
            std::fs::create_dir_all(dir).map_err(|e| format!("{}: {e}", dir.display()))?;
        }
        let mut file = std::fs::OpenOptions::new()
            .create(true)
            .append(true)
            .open(&self.path)
            .map_err(|e| format!("{}: {e}", self.path.display()))?;
        // Keep the file line-oriented even if a previous writer left no final newline.
        let needs_break = std::fs::read(&self.path)
            .map(|b| !b.is_empty() && b.last() != Some(&b'\n'))
            .unwrap_or(false);
        let mut line = String::new();
        if needs_break {
            line.push('\n');
        }
        line.push_str(&serde_json::to_string(&record).map_err(|e| e.to_string())?);
        line.push('\n');
        file.write_all(line.as_bytes()).map_err(|e| e.to_string())?;
        file.sync_all().map_err(|e| e.to_string())?;
        self.entries.push(Entry {
            id: fingerprint(&record),
            record,
        });
        Ok(true)
    }

    /// Import a JSONL ledger or a single record file. Returns (added, skipped_duplicates).
    pub fn import(&mut self, path: &Path) -> Result<(usize, usize), String> {
        let text = std::fs::read_to_string(path).map_err(|e| format!("{}: {e}", path.display()))?;
        let origin = path.display().to_string();
        let records = match serde_json::from_str::<Value>(&text) {
            Ok(v) if v.is_object() => vec![v],
            Ok(Value::Array(items)) if items.iter().all(Value::is_object) => items,
            _ => {
                let (records, warnings) = parse_lines(&text, &origin);
                if records.is_empty() {
                    return Err(warnings
                        .first()
                        .cloned()
                        .unwrap_or_else(|| format!("{origin}: no records found")));
                }
                self.warnings.extend(warnings);
                records
            }
        };
        let (mut added, mut skipped) = (0, 0);
        for record in records {
            if self.append(record)? {
                added += 1;
            } else {
                skipped += 1;
            }
        }
        Ok((added, skipped))
    }
}

pub fn verify_offline(record: &Value, key: &str) -> Verification {
    let (ok, message) = verify_record(record, key);
    if ok {
        Verification::Valid(message)
    } else {
        Verification::Invalid(message)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::attest::sign_record;
    use serde_json::json;

    fn record(n: i64) -> Value {
        json!({"tool": "docket", "release": format!("r{n}"), "generated_at": "2026-11-29T00:00:00+00:00",
               "environment": "e", "aggregate": {"state": "cleared", "exit_code": 0}, "experiments": [], "actor": "t"})
    }

    #[test]
    fn append_persists_and_reopens_in_order() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("sub/ledger.jsonl");
        let mut ledger = Ledger::open(&path).unwrap();
        assert!(ledger.entries.is_empty());
        assert!(
            ledger
                .append(sign_record(&record(1), "k").unwrap())
                .unwrap()
        );
        assert!(ledger.append(record(2)).unwrap());
        let reopened = Ledger::open(&path).unwrap();
        let names: Vec<_> = reopened
            .entries
            .iter()
            .map(|e| e.record["release"].as_str().unwrap().to_string())
            .collect();
        assert_eq!(names, ["r1", "r2"]);
        assert_eq!(std::fs::read_to_string(&path).unwrap().lines().count(), 2);
    }

    #[test]
    fn duplicates_are_refused_even_with_different_number_formatting() {
        let dir = tempfile::tempdir().unwrap();
        let mut ledger = Ledger::open(&dir.path().join("l.jsonl")).unwrap();
        let a: Value = serde_json::from_str(r#"{"n": 179.0}"#).unwrap();
        let b: Value = serde_json::from_str(r#"{"n": 179}"#).unwrap();
        assert!(ledger.append(a).unwrap());
        assert!(!ledger.append(b).unwrap());
        assert_eq!(ledger.entries.len(), 1);
    }

    #[test]
    fn bad_lines_are_reported_with_numbers_and_kept_on_disk() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("l.jsonl");
        std::fs::write(
            &path,
            format!("{}\n\nnot json\n[1]\n{}", record(1), record(2)),
        )
        .unwrap();
        let mut ledger = Ledger::open(&path).unwrap();
        assert_eq!(ledger.entries.len(), 2);
        assert_eq!(ledger.warnings.len(), 2);
        assert!(ledger.warnings[0].contains(":3: invalid JSON"));
        assert!(ledger.warnings[1].contains(":4: record is not an object"));
        // No trailing newline in the file: the next append must not glue lines together.
        ledger.append(record(3)).unwrap();
        let reopened = Ledger::open(&path).unwrap();
        assert_eq!(reopened.entries.len(), 3);
        assert!(std::fs::read_to_string(&path).unwrap().contains("not json"));
    }

    #[test]
    fn import_accepts_single_record_array_and_jsonl() {
        let dir = tempfile::tempdir().unwrap();
        let mut ledger = Ledger::open(&dir.path().join("l.jsonl")).unwrap();
        let single = dir.path().join("one.json");
        std::fs::write(&single, serde_json::to_string_pretty(&record(1)).unwrap()).unwrap();
        assert_eq!(ledger.import(&single).unwrap(), (1, 0));
        let array = dir.path().join("many.json");
        std::fs::write(
            &array,
            serde_json::to_string(&json!([record(1), record(2)])).unwrap(),
        )
        .unwrap();
        assert_eq!(ledger.import(&array).unwrap(), (1, 1));
        let lines = dir.path().join("lines.jsonl");
        std::fs::write(&lines, format!("{}\n{}\n", record(3), record(4))).unwrap();
        assert_eq!(ledger.import(&lines).unwrap(), (2, 0));
        assert_eq!(ledger.entries.len(), 4);
        let junk = dir.path().join("junk.txt");
        std::fs::write(&junk, "hello").unwrap();
        assert!(ledger.import(&junk).is_err());
    }

    #[test]
    fn offline_verification_reports_valid_and_invalid() {
        let signed = sign_record(&record(1), "k").unwrap();
        assert!(matches!(
            verify_offline(&signed, "k"),
            Verification::Valid(_)
        ));
        assert!(matches!(
            verify_offline(&signed, "nope"),
            Verification::Invalid(_)
        ));
        assert!(
            matches!(verify_offline(&record(1), "k"), Verification::Invalid(m) if m == "record is not signed")
        );
    }
}
