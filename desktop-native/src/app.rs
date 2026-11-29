//! Application state, background jobs and the window chrome.
//!
//! Network calls run on worker threads and report back over a channel, so the
//! UI thread never blocks. Every user action, whether a click, a shortcut or a
//! command-palette entry, goes through `App::run`, so the three always behave alike.

use crate::api::{Api, ApiFailure, Shipped, Target};
use crate::ledger::{self, Ledger, Verification};
use crate::model::{DemoSnapshot, ReleaseResult};
use crate::profile::{self, FieldError, Paths, Profile};
use crate::scale;
use crate::shortcuts::{self, Action};
use crate::theme::{self, ThemeChoice};
use crate::widgets;
use eframe::egui::{self, Key, Modifiers, RichText};
use std::collections::HashMap;
use std::sync::mpsc::{Receiver, Sender, channel};
use std::time::{Duration, Instant};

pub const BUNDLED_DEMO: &str = include_str!("../assets/demo.json");

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Screen {
    Release,
    Ledger,
    Profile,
}

pub enum Source {
    Live {
        at: String,
    },
    /// `bundled` is true when the API could not be reached and the copy shipped in the app was used.
    Demo {
        note: String,
        bundled: bool,
    },
}

pub struct Loaded {
    pub result: ReleaseResult,
    pub source: Source,
    pub shipped: bool,
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum NoticeKind {
    Info,
    Ok,
    Error,
}

pub struct Notice {
    pub kind: NoticeKind,
    pub text: String,
    pub details: Vec<String>,
    pub at: Instant,
}

pub enum Msg {
    Health(Result<(), ApiFailure>),
    Check(Result<ReleaseResult, ApiFailure>),
    Ship(Result<Shipped, ApiFailure>),
    Verify {
        id: String,
        result: Result<(bool, String), ApiFailure>,
    },
    Demo {
        snapshot: DemoSnapshot,
        bundled: bool,
        error: Option<String>,
    },
}

#[derive(Default)]
pub struct Busy {
    pub check: bool,
    pub ship: bool,
    pub demo: bool,
    pub health: bool,
    pub verifying: usize,
}

impl Busy {
    pub fn any(&self) -> bool {
        self.check || self.ship || self.demo || self.health || self.verifying > 0
    }
}

#[derive(Default)]
pub struct PaletteState {
    pub open: bool,
    pub query: String,
    pub selected: usize,
}

pub struct Capture {
    pub path: std::path::PathBuf,
    pub frames: u32,
    pub requested: bool,
    /// Hold the screenshot until the automatic live check has finished.
    pub wait_for_check: bool,
}

pub struct App {
    pub ctx: egui::Context,
    pub paths: Paths,
    pub profile: Profile,
    pub draft: Profile,
    pub draft_errors: Vec<FieldError>,
    pub profile_load_error: Option<String>,
    pub first_run: bool,
    pub screen: Screen,
    pub token: String,
    pub signing_key: String,
    pub reveal_secrets: bool,
    pub ledger: Ledger,
    pub verification: HashMap<String, Verification>,
    pub selected_entry: Option<String>,
    pub ledger_filter: String,
    pub import_path: String,
    pub focus_filter: bool,
    pub loaded: Option<Loaded>,
    pub selected_case: usize,
    pub tx: Sender<Msg>,
    pub rx: Receiver<Msg>,
    pub busy: Busy,
    pub health: Option<Result<(), String>>,
    pub notice: Option<Notice>,
    pub ship_open: bool,
    pub ship_ack: bool,
    pub ship_error: Option<String>,
    pub last_shipped: Option<Shipped>,
    pub palette: PaletteState,
    pub help_open: bool,
    pub capture: Option<Capture>,
}

impl App {
    pub fn new(cc: &eframe::CreationContext<'_>) -> App {
        let paths = Paths::discover();
        let (profile, first_run, load_error) = match profile::load(&paths.profile_file()) {
            Ok(Some(p)) => (p, false, None),
            Ok(None) => (Profile::default(), true, None),
            Err(e) => (Profile::default(), true, Some(e)),
        };
        let ledger = Ledger::open(&paths.ledger_file()).unwrap_or_else(|e| Ledger {
            path: paths.ledger_file(),
            entries: vec![],
            warnings: vec![e],
        });
        let (tx, rx) = channel();
        let mut app = App {
            ctx: cc.egui_ctx.clone(),
            draft: profile.clone(),
            draft_errors: vec![],
            profile_load_error: load_error.clone(),
            profile,
            first_run,
            screen: if first_run {
                Screen::Profile
            } else {
                Screen::Release
            },
            token: String::new(),
            signing_key: String::new(),
            reveal_secrets: false,
            selected_entry: ledger.entries.last().map(|e| e.id.clone()),
            ledger,
            verification: HashMap::new(),
            ledger_filter: String::new(),
            import_path: String::new(),
            focus_filter: false,
            loaded: None,
            selected_case: 0,
            tx,
            rx,
            busy: Busy::default(),
            health: None,
            notice: None,
            ship_open: false,
            ship_ack: false,
            ship_error: None,
            last_shipped: None,
            palette: PaletteState::default(),
            help_open: false,
            capture: None,
            paths,
        };
        if let Some(e) = load_error {
            app.notify(
                NoticeKind::Error,
                "Your saved profile could not be read",
                vec![
                    e,
                    "Starting fresh. The old file is kept as profile.json.bad when you save."
                        .into(),
                ],
            );
        }
        theme::install_fonts(&cc.egui_ctx);
        // Zoom is owned by `scale` (automatic window factor times the user's zoom).
        cc.egui_ctx.options_mut(|o| o.zoom_with_keyboard = false);
        theme::apply(&cc.egui_ctx, app.profile.theme);
        app.apply_env_hooks();
        app
    }

    /// Test and screenshot hooks, all opt-in through environment variables.
    fn apply_env_hooks(&mut self) {
        if let Ok(theme) = std::env::var("DOCKET_THEME") {
            let choice: ThemeChoice =
                serde_json::from_str(&format!("\"{theme}\"")).unwrap_or(ThemeChoice::Dark);
            self.profile.theme = choice;
            self.draft.theme = choice;
            theme::apply(&self.ctx, choice);
        }
        // Development hooks for repeatable live runs. The values stay in memory like any
        // typed secret. There is deliberately no auto-ship hook: shipping is a human act.
        if let Ok(token) = std::env::var("DOCKET_DEV_TOKEN") {
            self.token = token;
        }
        if let Ok(key) = std::env::var("DOCKET_DEV_SIGNING_KEY") {
            self.signing_key = key;
        }
        let autocheck = std::env::var("DOCKET_AUTOCHECK").is_ok();
        if autocheck {
            self.run_check();
        }
        if std::env::var("DOCKET_AUTODEMO").is_ok() {
            self.load_bundled_demo("loaded at start by DOCKET_AUTODEMO");
        }
        match std::env::var("DOCKET_SCREEN").as_deref() {
            Ok("release") => self.screen = Screen::Release,
            Ok("ledger") => self.screen = Screen::Ledger,
            Ok("profile") => self.screen = Screen::Profile,
            _ => {}
        }
        match std::env::var("DOCKET_OVERLAY").as_deref() {
            Ok("help") => self.help_open = true,
            Ok("palette") => self.palette.open = true,
            Ok("ship") => self.ship_open = true,
            _ => {}
        }
        if let Ok(path) = std::env::var("DOCKET_SHOT") {
            self.capture = Some(Capture {
                wait_for_check: autocheck,
                path: path.into(),
                frames: 0,
                requested: false,
            });
        }
    }

    pub fn pal(&self) -> theme::Palette {
        self.profile.theme.palette()
    }

    pub fn notify(&mut self, kind: NoticeKind, text: &str, details: Vec<String>) {
        self.notice = Some(Notice {
            kind,
            text: text.into(),
            details,
            at: Instant::now(),
        });
    }

    pub fn fail(&mut self, what: &str, failure: &ApiFailure) {
        let mut details = vec![];
        if let ApiFailure::Http {
            details: rows,
            code,
            ..
        } = failure
        {
            details.push(format!("code: {code}"));
            details.extend(
                rows.iter()
                    .map(|(field, message)| format!("{field}: {message}")),
            );
        }
        self.notify(
            NoticeKind::Error,
            &format!("{what}: {}", failure.headline()),
            details,
        );
    }

    // ---- theme -----------------------------------------------------------------

    pub fn set_theme(&mut self, choice: ThemeChoice) {
        self.profile.theme = choice;
        self.draft.theme = choice;
        theme::apply(&self.ctx, choice);
        if !self.first_run
            && let Err(e) = profile::save(&self.paths.profile_file(), &self.profile)
        {
            self.notify(NoticeKind::Error, "Could not remember the theme", vec![e]);
        }
    }

    // ---- profile ---------------------------------------------------------------

    pub fn save_profile(&mut self) {
        let mut candidate = self.draft.clone();
        candidate.theme = self.profile.theme;
        candidate.ui_scale = self.profile.ui_scale;
        candidate.adopt_config_hints();
        self.draft_errors = candidate.validate();
        if !self.draft_errors.is_empty() {
            self.draft = candidate;
            let n = self.draft_errors.len();
            self.notify(
                NoticeKind::Error,
                &format!("{n} field{} need attention", if n == 1 { "" } else { "s" }),
                vec![],
            );
            return;
        }
        let file = self.paths.profile_file();
        if self.profile_load_error.is_some() {
            // Keep the unreadable file for the user instead of silently overwriting it.
            let _ = std::fs::rename(&file, file.with_extension("json.bad"));
            self.profile_load_error = None;
        }
        match profile::save(&file, &candidate) {
            Ok(()) => {
                self.profile = candidate.clone();
                self.draft = candidate;
                let was_first = self.first_run;
                self.first_run = false;
                self.notify(
                    NoticeKind::Ok,
                    "Profile saved",
                    vec![file.display().to_string()],
                );
                if was_first {
                    self.screen = Screen::Release;
                }
            }
            Err(e) => self.notify(NoticeKind::Error, "Could not save the profile", vec![e]),
        }
    }

    // ---- jobs --------------------------------------------------------------------

    fn spawn(&self, work: impl FnOnce(Api) -> Msg + Send + 'static, api_base: &str) {
        let api = Api::new(api_base);
        let tx = self.tx.clone();
        let ctx = self.ctx.clone();
        std::thread::spawn(move || {
            let message = work(api);
            let _ = tx.send(message);
            ctx.request_repaint();
        });
    }

    pub fn target(&self) -> Result<Target, String> {
        if self.first_run {
            return Err("Save your profile first.".into());
        }
        if self.token.trim().is_empty() {
            return Err(
                "Enter your Flagsmith token in the profile. It stays in memory and is never saved."
                    .into(),
            );
        }
        let events = self.profile.events_url.trim();
        Ok(Target {
            base: self.profile.flagsmith_base.clone(),
            environment: self.profile.environment.clone(),
            token: self.token.clone(),
            config: self.profile.config.clone(),
            events_url: (!events.is_empty()).then(|| events.to_string()),
        })
    }

    pub fn test_connection(&mut self) {
        if self.busy.health {
            return;
        }
        self.busy.health = true;
        self.health = None;
        let base = self.draft.api_base.clone();
        self.spawn(|api| Msg::Health(api.health()), &base);
    }

    pub fn run_check(&mut self) {
        if self.busy.check {
            return;
        }
        let target = match self.target() {
            Ok(t) => t,
            Err(e) => {
                self.notify(NoticeKind::Error, &e, vec![]);
                if self.first_run || self.token.trim().is_empty() {
                    self.screen = Screen::Profile;
                }
                return;
            }
        };
        self.busy.check = true;
        let base = self.profile.api_base.clone();
        self.spawn(move |api| Msg::Check(api.check(&target)), &base);
    }

    pub fn load_demo(&mut self) {
        if self.busy.demo {
            return;
        }
        self.busy.demo = true;
        let base = self.profile.api_base.clone();
        self.spawn(
            |api| match api.demo() {
                Ok(snapshot) => Msg::Demo {
                    snapshot,
                    bundled: false,
                    error: None,
                },
                Err(e) => Msg::Demo {
                    snapshot: serde_json::from_str(BUNDLED_DEMO).unwrap_or_default(),
                    bundled: true,
                    error: Some(e.headline()),
                },
            },
            &base,
        );
    }

    fn load_bundled_demo(&mut self, note: &str) {
        let snapshot: DemoSnapshot = serde_json::from_str(BUNDLED_DEMO).unwrap_or_default();
        self.loaded = Some(Loaded {
            result: snapshot.release,
            source: Source::Demo {
                note: format!("{} ({note})", snapshot.source),
                bundled: true,
            },
            shipped: false,
        });
        self.selected_case = 0;
    }

    pub fn open_ship(&mut self) {
        match &self.loaded {
            Some(l)
                if matches!(l.source, Source::Live { .. })
                    && l.result.state == "cleared"
                    && !l.shipped =>
            {
                self.ship_open = true;
                self.ship_ack = false;
                self.ship_error = None;
            }
            Some(l) if matches!(l.source, Source::Demo { .. }) => self.notify(
                NoticeKind::Info,
                "A demo snapshot can't be shipped. Run a live check first.",
                vec![],
            ),
            Some(l) if l.shipped => self.notify(
                NoticeKind::Info,
                "This release was already shipped.",
                vec![],
            ),
            Some(l) => {
                let state = crate::model::state_label(&l.result.state);
                self.notify(
                    NoticeKind::Info,
                    &format!("The docket is {state}, so it can't ship."),
                    vec![],
                )
            }
            None => self.notify(
                NoticeKind::Info,
                "Check the release first (Ctrl/Cmd+R).",
                vec![],
            ),
        }
    }

    pub fn confirm_ship(&mut self) {
        if self.busy.ship {
            return;
        }
        self.ship_error = None;
        let required = profile::summarize_config(&self.profile.config)
            .map(|s| s.require_signature)
            .unwrap_or(false);
        if required && self.signing_key.is_empty() {
            self.ship_error = Some("This release requires a signing key.".into());
            return;
        }
        let target = match self.target() {
            Ok(t) => t,
            Err(e) => {
                self.ship_error = Some(e);
                return;
            }
        };
        // The dialog stays open while the request runs and owns any failure.
        self.busy.ship = true;
        let (key, actor) = (self.signing_key.clone(), self.profile.actor.clone());
        let base = self.profile.api_base.clone();
        self.spawn(move |api| Msg::Ship(api.ship(&target, &key, &actor)), &base);
    }

    pub fn verify_via_api(&mut self, id: &str) {
        let Some(entry) = self.ledger.entries.iter().find(|e| e.id == id) else {
            return;
        };
        if self.signing_key.is_empty() {
            self.notify(
                NoticeKind::Error,
                "Enter the signing key to verify.",
                vec![],
            );
            return;
        }
        let (record, key, id) = (
            entry.record.clone(),
            self.signing_key.clone(),
            id.to_string(),
        );
        self.busy.verifying += 1;
        let base = self.profile.api_base.clone();
        self.spawn(
            move |api| Msg::Verify {
                result: api.verify(&record, &key),
                id,
            },
            &base,
        );
    }

    pub fn verify_offline_all(&mut self) {
        if self.signing_key.is_empty() {
            self.notify(
                NoticeKind::Error,
                "Enter the signing key to verify.",
                vec![],
            );
            return;
        }
        let (mut ok, mut bad) = (0, 0);
        for entry in &self.ledger.entries {
            let result = ledger::verify_offline(&entry.record, &self.signing_key);
            match result {
                Verification::Valid(_) => ok += 1,
                _ => bad += 1,
            }
            self.verification.insert(entry.id.clone(), result);
        }
        let kind = if bad == 0 {
            NoticeKind::Ok
        } else {
            NoticeKind::Info
        };
        self.notify(
            kind,
            &format!("Verified offline: {ok} valid, {bad} not valid"),
            vec![],
        );
    }

    pub fn import_file(&mut self, path: &std::path::Path) {
        match self.ledger.import(path) {
            Ok((added, skipped)) => {
                if let Some(last) = self.ledger.entries.last() {
                    self.selected_entry = Some(last.id.clone());
                }
                self.notify(
                    NoticeKind::Ok,
                    &format!(
                        "Imported {added} record{}, skipped {skipped} duplicate{}",
                        plural(added),
                        plural(skipped)
                    ),
                    vec![],
                );
            }
            Err(e) => self.notify(NoticeKind::Error, "Import failed", vec![e]),
        }
    }

    pub fn add_demo_record(&mut self) {
        let snapshot: DemoSnapshot = serde_json::from_str(BUNDLED_DEMO).unwrap_or_default();
        match self.ledger.append(snapshot.record) {
            Ok(added) => {
                self.selected_entry = self.ledger.entries.last().map(|e| e.id.clone());
                let text = if added {
                    "Added the demo record"
                } else {
                    "The demo record is already in the ledger"
                };
                self.notify(
                    NoticeKind::Ok,
                    text,
                    vec!["It is signed with the project's demo key, not yours.".into()],
                );
            }
            Err(e) => self.notify(NoticeKind::Error, "Could not write the ledger", vec![e]),
        }
    }

    // ---- messages ------------------------------------------------------------------

    fn handle(&mut self, message: Msg) {
        match message {
            Msg::Health(result) => {
                self.busy.health = false;
                self.health = Some(result.map_err(|e| e.headline()));
            }
            Msg::Check(result) => {
                self.busy.check = false;
                match result {
                    Ok(result) => {
                        let state = crate::model::state_label(&result.state);
                        let kind = check_notice_kind(&result.state);
                        self.loaded = Some(Loaded {
                            result,
                            source: Source::Live {
                                at: widgets::clock_utc(),
                            },
                            shipped: false,
                        });
                        self.selected_case = 0;
                        self.last_shipped = None;
                        self.notify(kind, &format!("Release checked: {state}"), vec![]);
                    }
                    Err(e) => self.fail("Check failed", &e),
                }
            }
            Msg::Ship(result) => {
                self.busy.ship = false;
                match result {
                    Ok(shipped) => {
                        self.ship_open = false;
                        self.finish_ship(shipped);
                    }
                    Err(ApiFailure::Http {
                        docket: Some(docket),
                        message,
                        ..
                    }) => {
                        self.ship_open = false;
                        self.loaded = Some(Loaded {
                            result: *docket,
                            source: Source::Live {
                                at: widgets::clock_utc(),
                            },
                            shipped: false,
                        });
                        self.notify(
                            NoticeKind::Error,
                            &format!("Not shipped: {message}"),
                            vec!["Nothing was changed in Flagsmith.".into()],
                        );
                    }
                    Err(e) => self.ship_error = Some(format!("Ship failed: {}", e.headline())),
                }
            }
            Msg::Verify { id, result } => {
                self.busy.verifying = self.busy.verifying.saturating_sub(1);
                let outcome = match result {
                    Ok((true, message)) => Verification::Valid(message),
                    Ok((false, message)) => Verification::Invalid(message),
                    Err(e) => Verification::Invalid(e.headline()),
                };
                self.verification.insert(id, outcome);
            }
            Msg::Demo {
                snapshot,
                bundled,
                error,
            } => {
                self.busy.demo = false;
                let note = match (&error, bundled) {
                    (Some(e), true) => format!("{} (offline copy: {e})", snapshot.source),
                    _ => snapshot.source.clone(),
                };
                self.loaded = Some(Loaded {
                    result: snapshot.release,
                    source: Source::Demo { note, bundled },
                    shipped: false,
                });
                self.selected_case = 0;
                self.notify(
                    NoticeKind::Info,
                    if bundled {
                        "Loaded the demo snapshot built into the app"
                    } else {
                        "Loaded the demo snapshot from the API"
                    },
                    vec![],
                );
            }
        }
    }

    fn finish_ship(&mut self, shipped: Shipped) {
        let signed = shipped.record.get("signature").is_some();
        let id = ledger::fingerprint(&shipped.record);
        let stored = self.ledger.append(shipped.record.clone());
        if let Some(l) = &mut self.loaded {
            l.shipped = true;
        }
        if signed && !self.signing_key.is_empty() {
            let result = ledger::verify_offline(&shipped.record, &self.signing_key);
            self.verification.insert(id.clone(), result);
        }
        self.selected_entry = Some(id);
        self.last_shipped = Some(shipped);
        match stored {
            Ok(_) => self.notify(
                NoticeKind::Ok,
                if signed {
                    "Shipped. Signed record added to the ledger."
                } else {
                    "Shipped. Unsigned record added to the ledger."
                },
                vec![],
            ),
            Err(e) => self.notify(
                NoticeKind::Error,
                "Shipped, but the record could not be written to the ledger",
                vec![e, "Copy it from the release screen now.".into()],
            ),
        }
    }

    // ---- actions ---------------------------------------------------------------------

    pub fn run(&mut self, action: Action) {
        match action {
            Action::GoRelease => self.screen = Screen::Release,
            Action::GoLedger => self.screen = Screen::Ledger,
            Action::GoProfile => self.screen = Screen::Profile,
            Action::SaveProfile => {
                if self.screen == Screen::Profile {
                    self.save_profile();
                }
            }
            Action::RunCheck => {
                self.screen = Screen::Release;
                self.run_check();
            }
            Action::ShipRelease => {
                self.screen = Screen::Release;
                self.open_ship();
            }
            Action::LoadDemo => {
                // Navigate when the user asks, never when the result arrives.
                self.screen = Screen::Release;
                self.load_demo();
            }
            Action::VerifyAll => {
                self.screen = Screen::Ledger;
                self.verify_offline_all();
            }
            Action::NextTheme => {
                let next = self.profile.theme.next();
                self.set_theme(next);
                self.notify(
                    NoticeKind::Info,
                    &format!("Theme: {}", next.label()),
                    vec![],
                );
            }
            Action::FocusFilter => {
                self.screen = Screen::Ledger;
                self.focus_filter = true;
            }
            Action::Palette => {
                self.palette = PaletteState {
                    open: !self.palette.open,
                    ..Default::default()
                };
            }
            Action::Help => self.help_open = !self.help_open,
            Action::ZoomIn => self.set_zoom(scale::step_user(self.profile.ui_scale, 1)),
            Action::ZoomOut => self.set_zoom(scale::step_user(self.profile.ui_scale, -1)),
            Action::ZoomReset => self.set_zoom(1.0),
            Action::Fullscreen => {
                let now = self.ctx.input(|i| i.viewport().fullscreen.unwrap_or(false));
                self.ctx
                    .send_viewport_cmd(egui::ViewportCommand::Fullscreen(!now));
            }
        }
    }

    pub fn set_zoom(&mut self, scale_value: f32) {
        let value = scale::clamp_user(scale_value);
        self.profile.ui_scale = value;
        self.draft.ui_scale = value;
        if !self.first_run
            && let Err(e) = profile::save(&self.paths.profile_file(), &self.profile)
        {
            self.notify(NoticeKind::Error, "Could not remember the zoom", vec![e]);
            return;
        }
        self.notify(
            NoticeKind::Info,
            &format!("Zoom {:.0}%", value * 100.0),
            vec![],
        );
    }

    /// Automatic window-size factor times the user's zoom. `content_rect` is in points at the
    /// current zoom, so points times zoom is the width in device-independent pixels, which does
    /// not depend on the zoom being chosen.
    fn apply_scale(&self, ctx: &egui::Context) {
        let width_dp = ctx.content_rect().width() * ctx.zoom_factor();
        let target = scale::effective(width_dp, self.profile.ui_scale);
        if (target - ctx.zoom_factor()).abs() > 0.01 {
            ctx.set_zoom_factor(target);
        }
    }

    pub fn any_overlay(&self) -> bool {
        self.palette.open || self.help_open || self.ship_open
    }

    /// One cancel gesture closes exactly one surface: the one drawn on top.
    /// A ship request in flight cannot be cancelled, so Esc leaves its dialog alone.
    fn close_top_overlay(&mut self) {
        if self.ship_open {
            if !self.busy.ship {
                self.ship_open = false;
                self.ship_error = None;
            }
        } else if self.palette.open {
            self.palette.open = false;
        } else if self.help_open {
            self.help_open = false;
        }
    }

    /// Arrow-key list navigation, only when no text field wants the keys.
    fn arrow_navigation(&mut self, ctx: &egui::Context) {
        if ctx.egui_wants_keyboard_input() || self.any_overlay() {
            return;
        }
        let (down, up) = ctx.input_mut(|i| {
            (
                i.consume_key(Modifiers::NONE, Key::ArrowDown),
                i.consume_key(Modifiers::NONE, Key::ArrowUp),
            )
        });
        let step: i32 = if down {
            1
        } else if up {
            -1
        } else {
            return;
        };
        match self.screen {
            Screen::Release => {
                if let Some(l) = &self.loaded {
                    let last = l.result.cases.len().saturating_sub(1) as i32;
                    self.selected_case = (self.selected_case as i32 + step).clamp(0, last) as usize;
                }
            }
            Screen::Ledger => {
                let ids = crate::view_ledger::visible_ids(self);
                if ids.is_empty() {
                    return;
                }
                let current = self
                    .selected_entry
                    .as_ref()
                    .and_then(|s| ids.iter().position(|i| i == s))
                    .unwrap_or(0) as i32;
                let next = (current + step).clamp(0, ids.len() as i32 - 1) as usize;
                self.selected_entry = Some(ids[next].clone());
            }
            Screen::Profile => {}
        }
    }

    fn capture_step(&mut self, ctx: &egui::Context) {
        // Wait for in-flight work, and for the automatic live check's result, but never forever:
        // after ~60 s the screenshot is taken anyway so a failure is captured too.
        let waiting = self.busy.any()
            || self
                .capture
                .as_ref()
                .is_some_and(|c| c.wait_for_check && self.loaded.is_none());
        let Some(capture) = &mut self.capture else {
            return;
        };
        capture.frames += 1;
        let settled = (!waiting && capture.frames >= 14) || capture.frames >= 1200;
        if settled && !capture.requested {
            capture.requested = true;
            let path = capture.path.clone();
            let ctx2 = ctx.clone();
            ctx.send_viewport_cmd(egui::ViewportCommand::Screenshot(
                egui::ScreenshotCallback::new(move |image| {
                    let (w, h) = (image.size[0] as u32, image.size[1] as u32);
                    let raw: Vec<u8> = image.pixels.iter().flat_map(|c| c.to_array()).collect();
                    match image::RgbaImage::from_raw(w, h, raw) {
                        Some(img) => match img.save(&path) {
                            Ok(()) => println!("screenshot saved: {} ({w}x{h})", path.display()),
                            Err(e) => eprintln!("screenshot failed: {e}"),
                        },
                        None => eprintln!("screenshot failed: bad pixel buffer"),
                    }
                    ctx2.send_viewport_cmd(egui::ViewportCommand::Close);
                }),
            ));
        }
        ctx.request_repaint_after(Duration::from_millis(50));
    }
}

/// A finished check is good news only when the release is cleared. A blocked or not-ready
/// verdict is information, so it must not be drawn in the success colour.
pub fn check_notice_kind(state: &str) -> NoticeKind {
    if state == "cleared" {
        NoticeKind::Ok
    } else {
        NoticeKind::Info
    }
}

pub fn plural(n: usize) -> &'static str {
    if n == 1 { "" } else { "s" }
}

impl eframe::App for App {
    fn logic(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        while let Ok(message) = self.rx.try_recv() {
            self.handle(message);
        }
        if self.any_overlay() && ctx.input_mut(|i| i.consume_key(Modifiers::NONE, Key::Escape)) {
            self.close_top_overlay();
        }
        for action in ctx.input_mut(shortcuts::detect) {
            self.run(action);
        }
        self.apply_scale(ctx);
        self.arrow_navigation(ctx);
        let dropped: Vec<_> = ctx.input(|i| {
            i.raw
                .dropped_files
                .iter()
                .map(|f| f.path().to_path_buf())
                .collect()
        });
        for path in dropped {
            self.screen = Screen::Ledger;
            self.import_file(&path);
        }
        if let Some(n) = &self.notice {
            if n.kind != NoticeKind::Error && n.at.elapsed() > Duration::from_secs(8) {
                self.notice = None;
            } else if n.kind != NoticeKind::Error {
                ctx.request_repaint_after(Duration::from_secs(1));
            }
        }
        if self.busy.any() {
            ctx.request_repaint_after(Duration::from_millis(100));
        }
        self.capture_step(ctx);
    }

    fn ui(&mut self, ui: &mut egui::Ui, _frame: &mut eframe::Frame) {
        let p = self.pal();
        crate::chrome::sidebar(self, ui, &p);
        crate::chrome::status_bar(self, ui, &p);
        egui::CentralPanel::default()
            .frame(
                egui::Frame::new()
                    .fill(p.surface)
                    .inner_margin(egui::Margin::symmetric(24, 18)),
            )
            .show(ui, |ui| {
                // On a very wide window the content stays a readable column, centred.
                let rect = ui.available_rect_before_wrap();
                let side = scale::side_margin(rect.width(), scale::MAX_CONTENT);
                let column = egui::Rect::from_min_max(
                    egui::pos2(rect.left() + side, rect.top()),
                    egui::pos2(rect.right() - side, rect.bottom()),
                );
                ui.scope_builder(egui::UiBuilder::new().max_rect(column), |ui| {
                    crate::chrome::error_banner(self, ui, &p);
                    match self.screen {
                        Screen::Release => crate::view_release::show(self, ui, &p),
                        Screen::Ledger => crate::view_ledger::show(self, ui, &p),
                        Screen::Profile => crate::view_profile::show(self, ui, &p),
                    }
                });
            });
        let ctx = ui.ctx().clone();
        crate::chrome::overlays(self, &ctx, &p);
    }
}

pub fn heading(p: &theme::Palette, text: &str) -> RichText {
    // ASCII themes get a shell prompt: `> Release_`.
    let text = if p.style.ascii {
        format!("> {text}_")
    } else {
        text.to_string()
    };
    RichText::new(text).size(26.0).strong().color(p.text)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_a_cleared_check_is_reported_as_success() {
        assert!(check_notice_kind("cleared") == NoticeKind::Ok);
        for state in ["blocked", "not_ready", "unreachable", ""] {
            assert!(check_notice_kind(state) == NoticeKind::Info, "{state}");
        }
    }
}
