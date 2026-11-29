//! Profile screen. On a first run this is the landing page.

use crate::app::{App, heading};
use crate::profile::{self, HOSTED_API, LOCAL_API, Profile, SAMPLE_CONFIG};
use crate::shortcuts::{self, Action};
use crate::theme::Palette;
use crate::widgets::{card, field_error, keycap, muted, primary_button, section_title};
use eframe::egui::{self, RichText};

fn labeled(ui: &mut egui::Ui, p: &Palette, label: &str, help: &str) {
    ui.label(RichText::new(label).strong());
    if !help.is_empty() {
        ui.label(muted(p, help).size(12.5));
    }
}

fn text(ui: &mut egui::Ui, value: &mut String, hint: &str) -> egui::Response {
    ui.add(
        egui::TextEdit::singleline(value)
            .hint_text(hint)
            .desired_width(f32::INFINITY),
    )
}

pub fn show(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let ctx = ui.ctx().clone();
    let errors = app.draft_errors.clone();
    let err = |field: &str| Profile::error_for(&errors, field);

    egui::ScrollArea::vertical().id_salt("profile-scroll").show(ui, |ui| {
        ui.set_max_width(780.0);
        if app.first_run {
            ui.label(heading(p, "Welcome to Docket"));
            ui.label(muted(p, "Tell Docket where your release lives. Three steps, about a minute.").size(15.0));
            ui.add_space(4.0);
            ui.label(muted(p, "1  Connect to a Docket API     2  Describe the release     3  Add your secrets (memory only)").size(13.5));
        } else {
            ui.label(heading(p, "Profile"));
            ui.label(muted(p, "Saved on this machine. Secrets are never saved.").size(14.0));
        }
        ui.add_space(12.0);

        if let Some(e) = &app.profile_load_error {
            ui.label(RichText::new(format!("⚠ Saved profile unreadable: {e}")).color(p.warn));
            ui.add_space(8.0);
        }

        card(ui, p, |ui| {
            section_title(ui, p, "1 · Docket API");
            ui.add_space(6.0);
            labeled(ui, p, "API base URL", "The hosted API needs an https Flagsmith. For a Flagsmith on your own machine, run the API locally.");
            text(ui, &mut app.draft.api_base, HOSTED_API);
            field_error(ui, p, err("api_base"));
            ui.horizontal_wrapped(|ui| {
                if ui.button("Use hosted API").clicked() {
                    app.draft.api_base = HOSTED_API.into();
                }
                if ui.button("Use local API (127.0.0.1:8765)").clicked() {
                    app.draft.api_base = LOCAL_API.into();
                }
                if ui.add_enabled(!app.busy.health, egui::Button::new("Test connection")).clicked() {
                    app.test_connection();
                }
                match &app.health {
                    Some(Ok(())) => {
                        ui.label(RichText::new("✔ reachable").color(p.good));
                    }
                    Some(Err(e)) => {
                        ui.label(RichText::new(format!("✘ {e}")).color(p.bad));
                    }
                    None => {}
                }
            });
            if let Some(warning) = Profile::transport_warning(&app.draft.api_base) {
                ui.label(RichText::new(format!("⚠ {warning}")).color(p.warn).size(13.0));
            }
        });
        ui.add_space(12.0);

        card(ui, p, |ui| {
            section_title(ui, p, "2 · Release");
            ui.add_space(6.0);
            labeled(ui, p, "Flagsmith base URL", "");
            text(ui, &mut app.draft.flagsmith_base, "https://flagsmith.example.com");
            field_error(ui, p, err("flagsmith_base"));
            ui.add_space(6.0);
            labeled(ui, p, "Environment key", "Letters, digits, - and _");
            text(ui, &mut app.draft.environment, "9MNW9c7eiUCbKiD7tdsAzX");
            field_error(ui, p, err("environment"));
            ui.add_space(6.0);
            labeled(ui, p, "Your name in the record", "Stored as the actor on every decision you ship.");
            text(ui, &mut app.draft.actor, "your name");
            field_error(ui, p, err("actor"));
            ui.add_space(6.0);
            labeled(ui, p, "Events URL (optional)", "Where metric events are checked.");
            text(ui, &mut app.draft.events_url, "");
            field_error(ui, p, err("events_url"));
            ui.add_space(8.0);
            labeled(ui, p, "Release config (TOML)", "The same file the CLI reads: [release], [[experiment]], guardrails.");
            egui::ScrollArea::vertical().id_salt("config-scroll").max_height(260.0).show(ui, |ui| {
                ui.add(egui::TextEdit::multiline(&mut app.draft.config).code_editor().desired_rows(12).desired_width(f32::INFINITY));
            });
            field_error(ui, p, err("config"));
            match profile::summarize_config(&app.draft.config) {
                Ok(s) => {
                    let list: Vec<String> = s.experiments.iter().map(|(id, label)| format!("{id} {label}")).collect();
                    ui.label(RichText::new(format!(
                        "✔ {} · {} experiment{} ({}) · signature {}",
                        s.release,
                        s.experiments.len(),
                        crate::app::plural(s.experiments.len()),
                        list.join(", "),
                        if s.require_signature { "required" } else { "optional" }
                    )).color(p.good).size(13.0));
                }
                Err(e) if !app.draft.config.trim().is_empty() => {
                    ui.label(RichText::new(format!("✘ {e}")).color(p.bad).size(13.0));
                }
                Err(_) => {}
            }
            ui.horizontal_wrapped(|ui| {
                if ui.button("Load sample release").clicked() {
                    app.draft.config = SAMPLE_CONFIG.into();
                }
                if ui.button("Fill URL and environment from config").clicked() {
                    app.draft.flagsmith_base.clear();
                    app.draft.environment.clear();
                    app.draft.adopt_config_hints();
                }
                if ui.button("Clear").clicked() {
                    app.draft.config.clear();
                }
            });
        });
        ui.add_space(12.0);

        card(ui, p, |ui| {
            section_title(ui, p, "3 · Secrets, this session only");
            ui.add_space(6.0);
            ui.label(muted(p, "Held in memory until you quit. Never written to disk or logs. They travel only inside the request body to the API above.").size(13.0));
            ui.add_space(6.0);
            labeled(ui, p, "Flagsmith token", "");
            ui.add(egui::TextEdit::singleline(&mut app.token).password(!app.reveal_secrets).desired_width(f32::INFINITY));
            ui.add_space(6.0);
            labeled(ui, p, "Signing key (optional until you ship)", "Signs the decision record with HMAC-SHA256.");
            ui.add(egui::TextEdit::singleline(&mut app.signing_key).password(!app.reveal_secrets).desired_width(f32::INFINITY));
            ui.checkbox(&mut app.reveal_secrets, "Show secrets");
        });
        ui.add_space(14.0);

        let dirty = {
            let mut a = app.draft.clone();
            a.theme = app.profile.theme;
            a != app.profile
        };
        ui.horizontal(|ui| {
            let label = if app.first_run { "Save and start" } else { "Save profile" };
            if ui.add(primary_button(p, label)).clicked() {
                app.save_profile();
            }
            if let Some(s) = shortcuts::shortcut_for(Action::SaveProfile) {
                keycap(ui, p, &ctx.format_shortcut(&s));
            }
            if !app.first_run && ui.add_enabled(dirty, egui::Button::new("Revert")).clicked() {
                let theme = app.profile.theme;
                app.draft = app.profile.clone();
                app.draft.theme = theme;
                app.draft_errors.clear();
            }
            if dirty && !app.first_run {
                ui.label(RichText::new("unsaved changes").color(p.warn));
            }
        });
        ui.add_space(24.0);
    });
}
