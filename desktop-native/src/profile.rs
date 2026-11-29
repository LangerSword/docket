//! First-run profile: where Docket and Flagsmith live and which release to judge.
//!
//! Persisted as JSON in the platform config directory. Secrets (the Flagsmith
//! token and the signing key) are deliberately not part of this struct and are
//! never written to disk, matching the API's in-memory-token design.

use crate::theme::ThemeChoice;
use serde::{Deserialize, Serialize};
use std::path::{Path, PathBuf};

pub const HOSTED_API: &str = "https://o4a2j9qqle.execute-api.ap-south-1.amazonaws.com/Prod";
pub const LOCAL_API: &str = "http://127.0.0.1:8765";
pub const SAMPLE_CONFIG: &str = include_str!("../assets/demo.toml");

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Profile {
    /// Docket API base URL.
    pub api_base: String,
    /// Flagsmith base URL the API should call.
    pub flagsmith_base: String,
    pub environment: String,
    pub actor: String,
    pub events_url: String,
    /// Release TOML (`docket.release.toml`).
    pub config: String,
    pub theme: ThemeChoice,
    /// The user's own zoom, multiplied with the automatic window-size factor.
    #[serde(default = "default_scale")]
    pub ui_scale: f32,
}

fn default_scale() -> f32 {
    1.0
}

impl Default for Profile {
    fn default() -> Self {
        Profile {
            api_base: HOSTED_API.into(),
            flagsmith_base: String::new(),
            environment: String::new(),
            actor: whoami(),
            events_url: String::new(),
            config: String::new(),
            theme: ThemeChoice::Dark,
            ui_scale: 1.0,
        }
    }
}

fn whoami() -> String {
    std::env::var("USER")
        .or_else(|_| std::env::var("USERNAME"))
        .ok()
        .filter(|s| !s.is_empty() && s.len() <= 100)
        .unwrap_or_else(|| "desktop".into())
}

#[derive(Debug, Clone, PartialEq)]
pub struct FieldError {
    pub field: &'static str,
    pub message: String,
}

/// What the release TOML says, for a live preview while editing.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct ConfigSummary {
    pub release: String,
    pub require_signature: bool,
    pub experiments: Vec<(i64, String)>,
    pub flagsmith_base: Option<String>,
    pub environment: Option<String>,
}

pub fn summarize_config(text: &str) -> Result<ConfigSummary, String> {
    let raw: toml::Table = text
        .parse()
        .map_err(|e: toml::de::Error| format!("TOML error: {}", e.message()))?;
    let release = raw.get("release").and_then(|v| v.as_table());
    let rows = raw
        .get("experiment")
        .and_then(|v| v.as_array())
        .filter(|rows| !rows.is_empty())
        .ok_or("release config has no [[experiment]] entries")?;
    let mut experiments = Vec::new();
    for row in rows {
        let table = row
            .as_table()
            .ok_or("every [[experiment]] must be a table")?;
        let id = table
            .get("id")
            .and_then(|v| v.as_integer())
            .ok_or("every [[experiment]] needs an integer id")?;
        let label = table
            .get("label")
            .and_then(|v| v.as_str())
            .map(str::to_string)
            .unwrap_or_else(|| format!("experiment {id}"));
        experiments.push((id, label));
    }
    let flagsmith = raw.get("flagsmith").and_then(|v| v.as_table());
    Ok(ConfigSummary {
        release: release
            .and_then(|r| r.get("name"))
            .and_then(|v| v.as_str())
            .unwrap_or("release")
            .to_string(),
        require_signature: release
            .and_then(|r| r.get("require_signature"))
            .and_then(|v| v.as_bool())
            .unwrap_or(false),
        experiments,
        flagsmith_base: flagsmith
            .and_then(|f| f.get("base"))
            .and_then(|v| v.as_str())
            .map(str::to_string),
        environment: flagsmith
            .and_then(|f| f.get("environment"))
            .and_then(|v| v.as_str())
            .map(str::to_string),
    })
}

/// Mirrors `server/security.py::validate_base` for everything checkable
/// without DNS. The server stays the authority on private addresses.
pub fn check_base_url(raw: &str, allow_plain_http: bool) -> Result<(), String> {
    let raw = raw.trim();
    if raw.is_empty() || raw.len() > 300 {
        return Err("URL is empty or longer than 300 characters".into());
    }
    let (scheme, rest) = raw
        .split_once("://")
        .ok_or("URL must start with http:// or https://")?;
    if scheme != "http" && scheme != "https" {
        return Err("URL must use http or https".into());
    }
    if scheme == "http" && !allow_plain_http {
        return Err("a public Docket API needs an https:// Flagsmith URL".into());
    }
    let authority = rest.split(['/', '?', '#']).next().unwrap_or("");
    if authority.contains('@') {
        return Err("URL must not contain credentials".into());
    }
    if authority.is_empty() {
        return Err("URL has no host".into());
    }
    if rest.contains('?') || rest.contains('#') {
        return Err("URL must not contain a query or fragment".into());
    }
    if let Some((_, port)) = authority.rsplit_once(':')
        && !authority.ends_with(']')
        && port.parse::<u16>().map(|p| p == 0).unwrap_or(true)
    {
        return Err("URL has an invalid port".into());
    }
    Ok(())
}

pub fn is_local_api(api_base: &str) -> bool {
    let host = api_base
        .trim()
        .split("://")
        .nth(1)
        .unwrap_or("")
        .split(['/', ':'])
        .next()
        .unwrap_or("");
    matches!(host, "localhost" | "127.0.0.1" | "[::1]")
}

impl Profile {
    /// A non-local API over plain http would send tokens and keys unencrypted.
    pub fn transport_warning(api_base: &str) -> Option<&'static str> {
        let base = api_base.trim().to_ascii_lowercase();
        (base.starts_with("http://") && !is_local_api(&base)).then_some(
            "This API URL is not https. Your token and signing key would travel unencrypted.",
        )
    }

    /// All problems at once, so the form can mark every bad field.
    pub fn validate(&self) -> Vec<FieldError> {
        let mut errors = Vec::new();
        let mut push =
            |field: &'static str, message: String| errors.push(FieldError { field, message });

        if let Err(m) = check_base_url(&self.api_base, true) {
            push("api_base", m);
        }
        // A local API may reach a private Flagsmith over http; a hosted one may not.
        let local = is_local_api(&self.api_base);
        if let Err(m) = check_base_url(&self.flagsmith_base, local) {
            push("flagsmith_base", m);
        }
        let env = self.environment.trim();
        if env.is_empty() {
            push("environment", "environment key is required".into());
        } else if env.len() > 200
            || !env
                .chars()
                .all(|c| c.is_ascii_alphanumeric() || c == '_' || c == '-')
        {
            push(
                "environment",
                "use letters, digits, '-' and '_' only (max 200)".into(),
            );
        }
        if self.actor.trim().is_empty() || self.actor.len() > 100 {
            push("actor", "actor is required (max 100 characters)".into());
        }
        let events = self.events_url.trim();
        if !events.is_empty() {
            if events.len() > 300 {
                push(
                    "events_url",
                    "events URL is longer than 300 characters".into(),
                );
            } else if let Err(m) = check_base_url(events, true) {
                push("events_url", m);
            }
        }
        if self.config.trim().is_empty() {
            push("config", "paste or load a release config".into());
        } else if self.config.len() > 120_000 {
            push("config", "config is larger than 120,000 characters".into());
        } else if let Err(m) = summarize_config(&self.config) {
            push("config", m);
        }
        errors
    }

    pub fn error_for(errors: &[FieldError], field: &str) -> Option<String> {
        errors
            .iter()
            .find(|e| e.field == field)
            .map(|e| e.message.clone())
    }

    /// Fill empty fields from the release TOML's `[flagsmith]` table.
    pub fn adopt_config_hints(&mut self) {
        if let Ok(summary) = summarize_config(&self.config) {
            if self.flagsmith_base.trim().is_empty()
                && let Some(base) = summary.flagsmith_base
            {
                self.flagsmith_base = base;
            }
            if self.environment.trim().is_empty()
                && let Some(env) = summary.environment
            {
                self.environment = env;
            }
        }
    }
}

/// The marker whose presence next to the executable turns portable mode on.
pub const PORTABLE_MARKER: &str = "docket-portable";

/// The folder beside the program where portable mode keeps profiles and the ledger. The terminal UI
/// uses the same marker and folder, so the two programs side by side share one ledger.
pub fn portable_dir_for(exe_dir: &Path, env_flag: bool) -> Option<PathBuf> {
    let marked = exe_dir.join(PORTABLE_MARKER).is_file();
    (env_flag || marked).then(|| exe_dir.join("docket-data"))
}

/// Portable mode for this run: `DOCKET_PORTABLE` set (and not `0`), or the marker beside the executable.
pub fn portable_dir() -> Option<PathBuf> {
    let exe = std::env::current_exe().ok()?;
    let flag = std::env::var_os("DOCKET_PORTABLE").is_some_and(|v| !v.is_empty() && v != "0");
    portable_dir_for(exe.parent()?, flag)
}

/// Where the app keeps its files. `DOCKET_DESKTOP_HOME` moves everything into
/// one directory, which keeps tests and portable installs self-contained.
#[derive(Debug, Clone)]
pub struct Paths {
    pub config_dir: PathBuf,
    pub data_dir: PathBuf,
}

impl Paths {
    pub fn discover() -> Paths {
        if let Some(home) = std::env::var_os("DOCKET_DESKTOP_HOME").filter(|v| !v.is_empty()) {
            let home = PathBuf::from(home);
            return Paths {
                config_dir: home.clone(),
                data_dir: home,
            };
        }
        if let Some(dir) = portable_dir() {
            return Paths {
                config_dir: dir.clone(),
                data_dir: dir,
            };
        }
        match directories::ProjectDirs::from("in", "langersword", "Docket") {
            Some(dirs) => Paths {
                config_dir: dirs.config_dir().to_path_buf(),
                data_dir: dirs.data_dir().to_path_buf(),
            },
            None => {
                let fallback = std::env::temp_dir().join("docket-desktop");
                Paths {
                    config_dir: fallback.clone(),
                    data_dir: fallback,
                }
            }
        }
    }

    pub fn profile_file(&self) -> PathBuf {
        self.config_dir.join("profile.json")
    }

    pub fn ledger_file(&self) -> PathBuf {
        self.data_dir.join("ledger.jsonl")
    }
}

pub fn load(path: &Path) -> Result<Option<Profile>, String> {
    match std::fs::read_to_string(path) {
        Ok(text) => serde_json::from_str(&text)
            .map(Some)
            .map_err(|e| format!("{}: {e}", path.display())),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(None),
        Err(e) => Err(format!("{}: {e}", path.display())),
    }
}

/// Write via a temp file and rename so a crash never leaves a half profile.
pub fn save(path: &Path, profile: &Profile) -> Result<(), String> {
    let dir = path.parent().ok_or("profile path has no parent")?;
    std::fs::create_dir_all(dir).map_err(|e| format!("{}: {e}", dir.display()))?;
    let tmp = path.with_extension("json.tmp");
    let text = serde_json::to_string_pretty(profile).map_err(|e| e.to_string())?;
    std::fs::write(&tmp, text).map_err(|e| format!("{}: {e}", tmp.display()))?;
    std::fs::rename(&tmp, path).map_err(|e| format!("{}: {e}", path.display()))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn valid() -> Profile {
        let mut p = Profile {
            api_base: LOCAL_API.into(),
            flagsmith_base: "http://localhost:8000".into(),
            environment: "9MNW9c7eiUCbKiD7tdsAzX".into(),
            actor: "me".into(),
            events_url: String::new(),
            config: SAMPLE_CONFIG.into(),
            theme: ThemeChoice::Dark,
            ui_scale: 1.0,
        };
        p.theme = ThemeChoice::Light;
        p
    }

    #[test]
    fn sample_config_summarises() {
        let s = summarize_config(SAMPLE_CONFIG).unwrap();
        assert_eq!(s.release, "checkout-nov-2026");
        assert!(s.require_signature);
        assert_eq!(
            s.experiments,
            vec![(16, "checkout CTA".into()), (17, "express checkout".into())]
        );
        assert_eq!(s.environment.as_deref(), Some("9MNW9c7eiUCbKiD7tdsAzX"));
    }

    #[test]
    fn config_errors_match_the_server_wording() {
        assert!(
            summarize_config("[release]\nname='x'")
                .unwrap_err()
                .contains("no [[experiment]]")
        );
        assert!(
            summarize_config("[[experiment]]\nlabel='x'")
                .unwrap_err()
                .contains("integer id")
        );
        assert!(
            summarize_config("= nope")
                .unwrap_err()
                .starts_with("TOML error")
        );
    }

    #[test]
    fn valid_profile_has_no_errors_and_empty_one_has_many() {
        assert!(valid().validate().is_empty());
        let fields: Vec<_> = Profile {
            api_base: String::new(),
            actor: String::new(),
            ..Profile::default()
        }
        .validate()
        .into_iter()
        .map(|e| e.field)
        .collect();
        for f in [
            "api_base",
            "flagsmith_base",
            "environment",
            "actor",
            "config",
        ] {
            assert!(fields.contains(&f), "missing {f}: {fields:?}");
        }
    }

    #[test]
    fn hosted_api_rejects_plain_http_flagsmith_but_local_api_allows_it() {
        let mut p = valid();
        p.api_base = HOSTED_API.into();
        assert!(p.validate().iter().any(|e| e.field == "flagsmith_base"));
        p.api_base = LOCAL_API.into();
        assert!(p.validate().is_empty());
    }

    #[test]
    fn url_rules() {
        for bad in [
            "",
            "ftp://x",
            "https://u:p@x",
            "https://x?q=1",
            "https://x#f",
            "https://",
            "https://x:0",
            "https://x:99999",
            "nohost",
        ] {
            assert!(check_base_url(bad, true).is_err(), "{bad}");
        }
        for good in [
            "https://flags.example",
            "http://127.0.0.1:8000",
            "https://x.y/z/",
            "http://[::1]:8000",
        ] {
            assert!(check_base_url(good, true).is_ok(), "{good}");
        }
    }

    #[test]
    fn profiles_saved_before_zoom_and_new_themes_still_load() {
        let old = r#"{"api_base":"http://127.0.0.1:8765","flagsmith_base":"http://localhost:8000",
            "environment":"e","actor":"me","events_url":"","config":"","theme":"light"}"#;
        let p: Profile = serde_json::from_str(old).unwrap();
        assert_eq!(p.ui_scale, 1.0);
        assert_eq!(p.theme, ThemeChoice::Light);
        let future = old.replace("\"light\"", "\"hologram\"");
        assert_eq!(
            serde_json::from_str::<Profile>(&future).unwrap().theme,
            ThemeChoice::Dark
        );
    }

    #[test]
    fn warns_only_for_remote_plain_http_apis() {
        assert!(Profile::transport_warning("http://api.example.com").is_some());
        assert!(Profile::transport_warning("HTTP://api.example.com").is_some());
        assert!(Profile::transport_warning("http://127.0.0.1:8765").is_none());
        assert!(Profile::transport_warning("http://localhost:8765/").is_none());
        assert!(Profile::transport_warning(HOSTED_API).is_none());
    }

    #[test]
    fn environment_pattern_matches_the_server() {
        let mut p = valid();
        p.environment = "bad key!".into();
        assert!(p.validate().iter().any(|e| e.field == "environment"));
    }

    #[test]
    fn adopts_hints_only_into_empty_fields() {
        let mut p = Profile {
            config: SAMPLE_CONFIG.into(),
            ..Profile::default()
        };
        p.adopt_config_hints();
        assert_eq!(p.flagsmith_base, "http://localhost:8000");
        p.environment = "mine".into();
        p.adopt_config_hints();
        assert_eq!(p.environment, "mine");
    }

    #[test]
    fn save_then_load_round_trips_and_holds_no_secrets() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join("nested/profile.json");
        assert_eq!(load(&path).unwrap(), None);
        save(&path, &valid()).unwrap();
        assert_eq!(load(&path).unwrap().unwrap(), valid());
        let text = std::fs::read_to_string(&path).unwrap();
        assert!(!text.contains("token") && !text.contains("signing"));
        std::fs::write(&path, "{not json").unwrap();
        assert!(load(&path).is_err());
    }

    #[test]
    fn portable_mode_follows_the_marker_or_the_environment() {
        let dir = tempfile::tempdir().unwrap();
        assert_eq!(portable_dir_for(dir.path(), false), None);
        assert_eq!(
            portable_dir_for(dir.path(), true),
            Some(dir.path().join("docket-data"))
        );
        // A directory named like the marker is not the marker.
        std::fs::create_dir(dir.path().join(PORTABLE_MARKER)).unwrap();
        assert_eq!(portable_dir_for(dir.path(), false), None);
        std::fs::remove_dir(dir.path().join(PORTABLE_MARKER)).unwrap();
        std::fs::write(dir.path().join(PORTABLE_MARKER), "").unwrap();
        assert_eq!(
            portable_dir_for(dir.path(), false),
            Some(dir.path().join("docket-data"))
        );
    }
}
