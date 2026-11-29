//! Signed-record ledger: browse, filter, import and verify decision records.

use crate::app::{App, heading, plural};
use crate::ledger::{Entry, Verification};
use crate::model::{RecordView, state_label};
use crate::shortcuts::{self, Action};
use crate::theme::Palette;
use crate::widgets::{
    self, badge, card, muted, primary_button, section_title, selectable_card, short_time,
    signed_pct,
};
use eframe::egui::{self, RichText};

const FILTER_ID: &str = "ledger-filter";

/// Entry ids that pass the filter, newest first.
pub fn visible_ids(app: &App) -> Vec<String> {
    let needle = app.ledger_filter.trim().to_lowercase();
    app.ledger
        .entries
        .iter()
        .rev()
        .filter(|e| needle.is_empty() || haystack(e).contains(&needle))
        .map(|e| e.id.clone())
        .collect()
}

fn haystack(entry: &Entry) -> String {
    let v = RecordView::from_value(&entry.record);
    let key = v
        .signature
        .as_ref()
        .map(|s| s.key_id.clone())
        .unwrap_or_default();
    format!(
        "{} {} {} {} {} {}",
        v.release, v.environment, v.actor, v.aggregate.state, entry.id, key
    )
    .to_lowercase()
}

fn verdict_badge(ui: &mut egui::Ui, p: &Palette, v: Option<&Verification>, signed: bool) {
    match v {
        Some(Verification::Valid(_)) => badge(ui, p, "valid", "VERIFIED"),
        Some(Verification::Invalid(_)) => badge(ui, p, "invalid", "NOT VALID"),
        None | Some(Verification::Unchecked) if signed => badge(ui, p, "manual", "UNCHECKED"),
        _ => badge(ui, p, "unreachable", "UNSIGNED"),
    }
}

pub fn show(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let ctx = ui.ctx().clone();
    ui.horizontal(|ui| {
        ui.label(heading(p, "Ledger"));
        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
            let hint = shortcuts::shortcut_for(Action::VerifyAll)
                .map(|s| ctx.format_shortcut(&s))
                .unwrap_or_default();
            if ui
                .add(primary_button(p, "Verify all"))
                .on_hover_text(format!(
                    "{hint}  ·  checked on this machine with the signing key"
                ))
                .clicked()
            {
                app.run(Action::VerifyAll);
            }
        });
    });
    ui.label(
        muted(
            p,
            format!(
                "{}  ·  append-only, one record per line, shared with the CLI",
                app.ledger.path.display()
            ),
        )
        .size(12.5),
    );
    ui.add_space(8.0);

    summary(app, ui, p);
    controls(app, ui, p);
    ui.add_space(10.0);

    if app.ledger.entries.is_empty() {
        card(ui, p, |ui| {
            ui.label(RichText::new("The ledger is empty").size(18.0).strong());
            ui.add_space(4.0);
            ui.label("Every release you ship from Docket is written here as a signed record. You can also drop a record or ledger file onto this window, or import one by path.");
            ui.add_space(10.0);
            if ui.button("Add the demo record").clicked() {
                app.add_demo_record();
            }
        });
        return;
    }

    let ids = visible_ids(app);
    if let Some(selected) = &app.selected_entry {
        if !ids.contains(selected) {
            app.selected_entry = ids.first().cloned();
        }
    } else {
        app.selected_entry = ids.first().cloned();
    }
    if ids.is_empty() {
        ui.label(muted(
            p,
            format!("No record matches “{}”.", app.ledger_filter),
        ));
        return;
    }

    if ui.available_width() > 880.0 {
        egui::Panel::left("ledger-list")
            .resizable(true)
            .default_size(370.0)
            .size_range(280.0..=520.0)
            .frame(egui::Frame::new())
            .show(ui, |ui| {
                egui::ScrollArea::vertical()
                    .id_salt("ledger-list-scroll")
                    .show(ui, |ui| list(app, ui, p, &ids));
            });
        egui::CentralPanel::default()
            .frame(egui::Frame::new().inner_margin(egui::Margin {
                left: 14,
                ..Default::default()
            }))
            .show(ui, |ui| {
                egui::ScrollArea::vertical()
                    .id_salt("ledger-detail-scroll")
                    .show(ui, |ui| detail(app, ui, p));
            });
    } else {
        egui::ScrollArea::vertical()
            .id_salt("ledger-stack")
            .show(ui, |ui| {
                list(app, ui, p, &ids);
                ui.add_space(10.0);
                detail(app, ui, p);
            });
    }
}

fn summary(app: &App, ui: &mut egui::Ui, p: &Palette) {
    let total = app.ledger.entries.len();
    let (mut valid, mut invalid, mut unsigned) = (0, 0, 0);
    for e in &app.ledger.entries {
        match app.verification.get(&e.id) {
            Some(Verification::Valid(_)) => valid += 1,
            Some(Verification::Invalid(_)) => invalid += 1,
            _ => {}
        }
        if e.record.get("signature").is_none() {
            unsigned += 1;
        }
    }
    let unchecked = total - valid - invalid;
    ui.horizontal_wrapped(|ui| {
        ui.label(format!("{total} record{}", plural(total)));
        ui.label(RichText::new(format!("{valid} verified")).color(p.good));
        ui.label(
            RichText::new(format!("{invalid} not valid")).color(if invalid > 0 {
                p.bad
            } else {
                p.muted
            }),
        );
        ui.label(muted(
            p,
            format!("{unchecked} unchecked  ·  {unsigned} unsigned"),
        ));
    });
    if !app.ledger.warnings.is_empty() {
        ui.add_space(4.0);
        egui::CollapsingHeader::new(
            RichText::new(format!(
                "⚠ {} unreadable line{} skipped (file untouched)",
                app.ledger.warnings.len(),
                plural(app.ledger.warnings.len())
            ))
            .color(p.warn),
        )
        .id_salt("ledger-warnings")
        .show(ui, |ui| {
            for w in &app.ledger.warnings {
                ui.label(RichText::new(w).monospace().size(12.5));
            }
        });
    }
}

fn controls(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    ui.horizontal_wrapped(|ui| {
        let filter = ui.add(
            egui::TextEdit::singleline(&mut app.ledger_filter)
                .id(egui::Id::unique(FILTER_ID))
                .hint_text("Filter records")
                .desired_width(250.0),
        );
        if app.focus_filter {
            filter.request_focus();
            app.focus_filter = false;
        }
        ui.add(
            egui::TextEdit::singleline(&mut app.signing_key)
                .password(!app.reveal_secrets)
                .hint_text("Signing key")
                .desired_width(210.0),
        );
        ui.checkbox(&mut app.reveal_secrets, "show");
        ui.add(
            egui::TextEdit::singleline(&mut app.import_path)
                .hint_text("Path to import")
                .desired_width(250.0),
        );
        if ui
            .add_enabled(
                !app.import_path.trim().is_empty(),
                egui::Button::new("Import"),
            )
            .clicked()
        {
            let path = std::path::PathBuf::from(app.import_path.trim());
            app.import_file(&path);
        }
    });
    let _ = p;
}

fn list(app: &mut App, ui: &mut egui::Ui, p: &Palette, ids: &[String]) {
    section_title(ui, p, "Records, newest first");
    ui.add_space(4.0);
    for id in ids {
        let Some(entry) = app.ledger.entries.iter().find(|e| &e.id == id) else {
            continue;
        };
        let view = RecordView::from_value(&entry.record);
        let verification = app.verification.get(id).cloned();
        let selected = app.selected_entry.as_deref() == Some(id.as_str());
        let label = format!(
            "{} {} {}",
            view.release,
            view.aggregate.state,
            short_time(&view.generated_at)
        );
        let r = selectable_card(ui, p, selected, ("entry", id.clone()), &label, |ui| {
            ui.horizontal_wrapped(|ui| {
                badge(
                    ui,
                    p,
                    &view.aggregate.state,
                    &state_label(&view.aggregate.state),
                );
                verdict_badge(ui, p, verification.as_ref(), view.signature.is_some());
            });
            ui.label(
                RichText::new(crate::model::sanitize(&view.release, 60))
                    .strong()
                    .size(15.5),
            );
            ui.label(
                muted(
                    p,
                    format!(
                        "{}  ·  {}  ·  {}",
                        short_time(&view.generated_at),
                        view.environment,
                        view.actor
                    ),
                )
                .size(12.5),
            );
        });
        if r.clicked() {
            app.selected_entry = Some(id.clone());
        }
        ui.add_space(6.0);
    }
}

fn detail(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let Some(id) = app.selected_entry.clone() else {
        return;
    };
    let Some(entry) = app.ledger.entries.iter().find(|e| e.id == id).cloned() else {
        return;
    };
    let view = RecordView::from_value(&entry.record);
    let verification = app.verification.get(&id).cloned();

    ui.horizontal_wrapped(|ui| {
        badge(
            ui,
            p,
            &view.aggregate.state,
            &state_label(&view.aggregate.state),
        );
        ui.label(RichText::new(&view.release).size(19.0).strong());
        verdict_badge(ui, p, verification.as_ref(), view.signature.is_some());
    });
    ui.add_space(8.0);

    card(ui, p, |ui| {
        section_title(ui, p, "Signature");
        ui.add_space(4.0);
        match &view.signature {
            None => {
                ui.label("This record is not signed, so it proves nothing about who made it or whether it was edited.");
            }
            Some(sig) => {
                egui::Grid::new("sig")
                    .num_columns(2)
                    .spacing([16.0, 4.0])
                    .show(ui, |ui| {
                        ui.label(muted(p, "algorithm"));
                        ui.label(&sig.alg);
                        ui.end_row();
                        ui.label(muted(p, "key id"));
                        ui.label(RichText::new(&sig.key_id).monospace());
                        ui.end_row();
                        ui.label(muted(p, "value"));
                        ui.label(RichText::new(&sig.value).monospace().size(12.5));
                        ui.end_row();
                    });
                ui.add_space(6.0);
                ui.horizontal_wrapped(|ui| {
                    if ui
                        .button("Verify here")
                        .on_hover_text("HMAC checked on this machine; the key never leaves it")
                        .clicked()
                    {
                        if app.signing_key.is_empty() {
                            app.notify(
                                crate::app::NoticeKind::Error,
                                "Enter the signing key above to verify.",
                                vec![],
                            );
                        } else {
                            let result =
                                crate::ledger::verify_offline(&entry.record, &app.signing_key);
                            app.verification.insert(id.clone(), result);
                        }
                    }
                    if ui
                        .add_enabled(
                            app.busy.verifying == 0,
                            egui::Button::new("Verify with the API"),
                        )
                        .on_hover_text(
                            "POST /api/v1/verify, sends the record and key to the Docket API",
                        )
                        .clicked()
                    {
                        app.verify_via_api(&id);
                    }
                });
            }
        }
        match &verification {
            Some(Verification::Valid(m)) => {
                ui.add_space(6.0);
                ui.label(RichText::new(format!("✔ {m}")).color(p.good));
            }
            Some(Verification::Invalid(m)) => {
                ui.add_space(6.0);
                ui.label(RichText::new(format!("✘ {m}")).color(p.bad));
            }
            _ => {}
        }
    });
    ui.add_space(10.0);

    card(ui, p, |ui| {
        section_title(ui, p, "Decision");
        ui.add_space(4.0);
        egui::Grid::new("meta")
            .num_columns(2)
            .spacing([16.0, 4.0])
            .show(ui, |ui| {
                for (k, v) in [
                    ("generated", short_time(&view.generated_at)),
                    ("environment", view.environment.clone()),
                    ("actor", view.actor.clone()),
                    ("tool", view.tool.clone()),
                    ("fingerprint", entry.id.clone()),
                ] {
                    ui.label(muted(p, k));
                    ui.label(RichText::new(v).monospace().size(13.5));
                    ui.end_row();
                }
            });
        ui.add_space(10.0);
        section_title(ui, p, "Experiments");
        for exp in &view.experiments {
            ui.add_space(6.0);
            ui.horizontal_wrapped(|ui| {
                let state = exp
                    .verdict
                    .as_ref()
                    .map(|v| v.state.clone())
                    .unwrap_or_else(|| "unreachable".into());
                badge(ui, p, &state, &state_label(&state));
                ui.label(RichText::new(format!("#{}  {}", exp.id, exp.label)).strong());
            });
            if let Some(v) = &exp.verdict
                && let Some(w) = &v.winner
                && let Some(inf) = v.inference.get(w)
            {
                ui.label(format!(
                    "{w}: lift {} (95% interval {} to {}), chance to win {}",
                    signed_pct(inf.lift),
                    signed_pct(inf.ci_low),
                    signed_pct(inf.ci_high),
                    widgets::plain_pct(inf.chance_to_win)
                ));
            }
            if let Some(m) = &exp.mutation {
                ui.label(muted(
                    p,
                    format!(
                        "mutation: feature {} set to “{}” at {}%  (experiment completed)",
                        m.feature, m.winner, m.allocation
                    ),
                ));
            }
        }
    });
    ui.add_space(10.0);

    egui::CollapsingHeader::new("Raw record")
        .id_salt(("raw", id.clone()))
        .show(ui, |ui| {
            let pretty = serde_json::to_string_pretty(&entry.record).unwrap_or_default();
            ui.horizontal(|ui| {
                if ui.button("Copy JSON").clicked() {
                    ui.ctx().copy_text(pretty.clone());
                }
                if ui.button("Copy fingerprint").clicked() {
                    ui.ctx().copy_text(entry.id.clone());
                }
            });
            ui.label(RichText::new(pretty).monospace().size(12.5));
        });
}
