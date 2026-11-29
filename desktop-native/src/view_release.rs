//! Release detail: the docket verdict, each experiment's evidence and every audit check.

use crate::app::{App, Loaded, Source, heading};
use crate::model::{Case, Check, Verdict, state_label};
use crate::shortcuts::{self, Action};
use crate::theme::Palette;
use crate::widgets::{
    self, badge, card, muted, plain_pct, primary_button, section_title, selectable_card, signed_pct,
};
use eframe::egui::{self, RichText};

pub fn show(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let ctx = ui.ctx().clone();
    let key = |a: Action| {
        shortcuts::shortcut_for(a)
            .map(|s| ctx.format_shortcut(&s))
            .unwrap_or_default()
    };

    ui.horizontal(|ui| {
        ui.label(heading(p, "Release"));
        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
            let can_ship = matches!(&app.loaded, Some(l) if matches!(l.source, Source::Live { .. }) && l.result.state == "cleared" && !l.shipped);
            if ui.add_enabled(can_ship && !app.busy.ship, egui::Button::new("Ship…").min_size(egui::vec2(0.0, 32.0))).on_hover_text(format!("{}  ·  always asks to confirm", key(Action::ShipRelease))).clicked() {
                app.run(Action::ShipRelease);
            }
            if ui.add_enabled(!app.busy.demo, egui::Button::new("Load demo").min_size(egui::vec2(0.0, 32.0))).on_hover_text(key(Action::LoadDemo)).clicked() {
                app.run(Action::LoadDemo);
            }
            if ui.add_enabled(!app.busy.check, primary_button(p, "Check release")).on_hover_text(key(Action::RunCheck)).clicked() {
                app.run(Action::RunCheck);
            }
        });
    });
    ui.add_space(8.0);

    if app.last_shipped.is_some() {
        shipped_card(app, ui, p);
        ui.add_space(10.0);
    }

    if app.loaded.is_none() {
        empty(app, ui, p);
        return;
    }
    if app.token.trim().is_empty()
        && !app.first_run
        && matches!(&app.loaded, Some(l) if matches!(l.source, Source::Demo { .. }))
    {
        ui.label(muted(p, "Viewing a demo snapshot. Add your Flagsmith token in the profile to check a live release.").size(13.0));
        ui.add_space(6.0);
    }

    let (result_state, header_text) = {
        let l = app.loaded.as_ref().unwrap();
        (l.result.state.clone(), header_line(l))
    };
    header(app, ui, p, &result_state, &header_text);
    ui.add_space(10.0);

    let wide = ui.available_width() > 880.0;
    let cases: Vec<Case> = app.loaded.as_ref().unwrap().result.cases.clone();
    if cases.is_empty() {
        ui.label(muted(p, "The release has no experiments."));
        return;
    }
    app.selected_case = app.selected_case.min(cases.len() - 1);

    if wide {
        egui::Panel::left("cases")
            .resizable(true)
            .default_size(310.0)
            .size_range(240.0..=460.0)
            .frame(egui::Frame::new())
            .show(ui, |ui| {
                egui::ScrollArea::vertical()
                    .id_salt("cases-scroll")
                    .show(ui, |ui| case_list(app, ui, p, &cases));
            });
        egui::CentralPanel::default()
            .frame(egui::Frame::new().inner_margin(egui::Margin {
                left: 14,
                ..Default::default()
            }))
            .show(ui, |ui| {
                egui::ScrollArea::vertical()
                    .id_salt("detail-scroll")
                    .show(ui, |ui| case_detail(ui, p, &cases[app.selected_case]));
            });
    } else {
        egui::ScrollArea::vertical()
            .id_salt("stack-scroll")
            .show(ui, |ui| {
                case_list(app, ui, p, &cases);
                ui.add_space(10.0);
                case_detail(ui, p, &cases[app.selected_case]);
            });
    }
}

fn header_line(l: &Loaded) -> String {
    match &l.source {
        Source::Live { at } => format!("Live check at {at}"),
        Source::Demo { note, bundled } => format!(
            "Demo snapshot{}: {note}",
            if *bundled { " (built in)" } else { "" }
        ),
    }
}

fn empty(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    card(ui, p, |ui| {
        ui.label(RichText::new("No release loaded yet").size(18.0).strong());
        ui.add_space(4.0);
        if app.first_run {
            ui.label("Save your profile first, or open the demo to see what a docket looks like.");
        } else {
            ui.label(format!(
                "Check {} against {} to see whether every experiment is ready to ship.",
                crate::profile::summarize_config(&app.profile.config)
                    .map(|s| s.release)
                    .unwrap_or_else(|_| "your release".into()),
                app.profile.flagsmith_base
            ));
        }
        if app.token.trim().is_empty() && !app.first_run {
            ui.add_space(10.0);
            ui.label(RichText::new("Flagsmith token").strong());
            ui.add(
                egui::TextEdit::singleline(&mut app.token)
                    .password(true)
                    .hint_text("kept in memory, never saved")
                    .desired_width(360.0),
            );
        }
        ui.add_space(10.0);
        ui.horizontal(|ui| {
            if !app.first_run
                && ui
                    .add_enabled(!app.busy.check, primary_button(p, "Check release"))
                    .clicked()
            {
                app.run(Action::RunCheck);
            }
            if ui
                .add_enabled(
                    !app.busy.demo,
                    egui::Button::new("Open demo").min_size(egui::vec2(0.0, 32.0)),
                )
                .clicked()
            {
                app.run(Action::LoadDemo);
            }
            if app.first_run && ui.button("Set up profile").clicked() {
                app.run(Action::GoProfile);
            }
        });
    });
}

fn header(app: &App, ui: &mut egui::Ui, p: &Palette, state: &str, source_line: &str) {
    let loaded = app.loaded.as_ref().unwrap();
    card(ui, p, |ui| {
        ui.horizontal_wrapped(|ui| {
            badge(ui, p, state, &state_label(state));
            ui.label(RichText::new(&loaded.result.release).size(20.0).strong());
            if loaded.shipped {
                badge(ui, p, "cleared", "SHIPPED");
            }
        });
        ui.label(muted(p, source_line).size(13.0));
        if !loaded.result.reasons.is_empty() {
            ui.add_space(6.0);
            for reason in &loaded.result.reasons {
                ui.horizontal_wrapped(|ui| {
                    ui.label(RichText::new("•").color(p.muted));
                    ui.label(reason);
                });
            }
        }
    });
}

fn shipped_card(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let Some(shipped) = app.last_shipped.clone() else {
        return;
    };
    let mut open_ledger = false;
    card(ui, p, |ui| {
        ui.horizontal(|ui| {
            badge(ui, p, "cleared", "SHIPPED");
            ui.label(RichText::new("Decision record").strong());
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                if ui.button("Open in ledger").clicked() {
                    open_ledger = true;
                }
                if ui.button("Copy markdown").clicked() {
                    ui.ctx().copy_text(shipped.markdown.clone());
                }
            });
        });
        if !shipped.markdown.is_empty() {
            ui.add_space(6.0);
            ui.label(
                RichText::new(shipped.markdown.trim_end())
                    .monospace()
                    .size(13.0),
            );
        }
    });
    if open_ledger {
        app.run(Action::GoLedger);
    }
}

fn case_list(app: &mut App, ui: &mut egui::Ui, p: &Palette, cases: &[Case]) {
    section_title(ui, p, "Experiments");
    ui.add_space(4.0);
    for (i, case) in cases.iter().enumerate() {
        let summary = case.verdict.as_ref().and_then(|v| {
            v.winner.as_ref().and_then(|w| {
                v.inference
                    .get(w)
                    .map(|inf| format!("{w}: {}", signed_pct(inf.lift)))
            })
        });
        let label = format!("{} {} {}", case.id, case.label, state_label(&case.state));
        let r = selectable_card(
            ui,
            p,
            app.selected_case == i,
            ("case", case.id),
            &label,
            |ui| {
                ui.horizontal_wrapped(|ui| {
                    badge(ui, p, &case.state, &state_label(&case.state));
                    ui.label(
                        RichText::new(format!("#{}", case.id))
                            .color(p.muted)
                            .monospace(),
                    );
                });
                ui.label(RichText::new(&case.label).strong().size(15.5));
                if let Some(s) = summary {
                    ui.label(muted(p, s).size(13.0));
                }
                let blocking = case.checks.iter().filter(|c| c.status == "block").count();
                let warning = case.checks.iter().filter(|c| c.status == "warn").count();
                if blocking + warning > 0 {
                    ui.label(
                        RichText::new(format!("{blocking} blocking, {warning} warning checks"))
                            .color(if blocking > 0 { p.bad } else { p.warn })
                            .size(13.0),
                    );
                }
            },
        );
        if r.clicked() {
            app.selected_case = i;
        }
        ui.add_space(6.0);
    }
}

fn case_detail(ui: &mut egui::Ui, p: &Palette, case: &Case) {
    ui.horizontal_wrapped(|ui| {
        badge(ui, p, &case.state, &state_label(&case.state));
        ui.label(
            RichText::new(format!("#{}  {}", case.id, case.label))
                .size(19.0)
                .strong(),
        );
    });
    ui.add_space(8.0);
    match &case.verdict {
        None => {
            card(ui, p, |ui| {
                ui.label(RichText::new("No verdict").strong().color(p.warn));
                ui.label("Docket could not read this experiment's results. Check the experiment id and that results are being computed.");
            });
        }
        Some(verdict) => verdict_card(ui, p, verdict),
    }
    ui.add_space(10.0);
    checks_card(ui, p, &case.checks);
}

fn verdict_card(ui: &mut egui::Ui, p: &Palette, v: &Verdict) {
    card(ui, p, |ui| {
        section_title(ui, p, "Verdict");
        ui.add_space(4.0);
        for reason in &v.reasons {
            ui.horizontal_wrapped(|ui| {
                ui.label(RichText::new("•").color(p.muted));
                ui.label(reason);
            });
        }
        if let Some(extra) = v.more_traffic_needed.as_ref().filter(|x| !x.is_null()) {
            ui.label(RichText::new(format!("More traffic needed: {extra}")).color(p.warn));
        }
        ui.add_space(8.0);
        section_title(ui, p, "Arms");
        ui.add_space(4.0);
        egui::Grid::new(("arms", v.as_of.clone()))
            .num_columns(4)
            .spacing([22.0, 6.0])
            .striped(true)
            .show(ui, |ui| {
                for h in ["Arm", "Visitors", "Conversions", "Rate"] {
                    ui.label(muted(p, h).size(13.0));
                }
                ui.end_row();
                for (name, arm) in &v.arms {
                    let leading = v.winner.as_deref() == Some(name.as_str());
                    ui.label(
                        RichText::new(if leading {
                            format!("{name}  (leading)")
                        } else {
                            name.clone()
                        })
                        .strong(),
                    );
                    ui.label(format!("{}", arm.n as i64));
                    ui.label(format!("{}", arm.total as i64));
                    ui.label(plain_pct(arm.mean));
                    ui.end_row();
                }
            });
        if !v.inference.is_empty() {
            ui.add_space(10.0);
            section_title(ui, p, "Lift against control");
            for (name, inf) in &v.inference {
                ui.add_space(6.0);
                ui.horizontal_wrapped(|ui| {
                    ui.label(RichText::new(name).strong());
                    ui.label(format!("lift {}", signed_pct(inf.lift)));
                    ui.label(muted(
                        p,
                        format!(
                            "95% interval {} to {}",
                            signed_pct(inf.ci_low),
                            signed_pct(inf.ci_high)
                        ),
                    ));
                    ui.label(muted(
                        p,
                        format!("chance to win {}", plain_pct(inf.chance_to_win)),
                    ));
                });
                let color = if v.winner.as_deref() == Some(name.as_str()) {
                    p.state_color(&v.state)
                } else {
                    p.muted
                };
                widgets::interval_bar(ui, p, color, inf.lift, inf.ci_low, inf.ci_high);
                let caption = if p.style.ascii {
                    "| zero effect    [===] 95% interval    * lift"
                } else {
                    "the grey line marks zero effect"
                };
                ui.label(muted(p, caption).size(12.0));
            }
        }
        ui.add_space(8.0);
        ui.horizontal_wrapped(|ui| {
            if let Some(srm) = v.srm_p {
                ui.label(muted(p, format!("sample-ratio p-value {srm:.3}")).size(13.0));
            }
            if let Some(as_of) = &v.as_of {
                ui.label(
                    muted(p, format!("results as of {}", widgets::short_time(as_of))).size(13.0),
                );
            }
        });
    });
}

fn severity(status: &str) -> u8 {
    match status {
        "block" => 0,
        "warn" => 1,
        "manual" => 2,
        _ => 3,
    }
}

fn check_row(ui: &mut egui::Ui, p: &Palette, c: &Check) {
    ui.horizontal_top(|ui| {
        ui.allocate_ui(egui::vec2(86.0, 22.0), |ui| {
            badge(ui, p, &c.status, &c.status.to_uppercase())
        });
        ui.vertical(|ui| {
            ui.label(RichText::new(&c.name).strong());
            ui.label(RichText::new(&c.detail).size(13.5));
            if !c.fix.is_empty() {
                ui.label(muted(p, format!("fix: {}", c.fix)).size(13.0));
            }
        });
    });
}

fn checks_card(ui: &mut egui::Ui, p: &Palette, checks: &[Check]) {
    let mut sorted: Vec<&Check> = checks.iter().collect();
    sorted.sort_by_key(|c| severity(&c.status));
    let passing = sorted.iter().filter(|c| c.status == "pass").count();
    let attention: Vec<&&Check> = sorted.iter().filter(|c| c.status != "pass").collect();
    card(ui, p, |ui| {
        section_title(ui, p, "Audit checks");
        ui.label(
            muted(
                p,
                format!(
                    "{} checks: {} pass, {} need attention",
                    checks.len(),
                    passing,
                    attention.len()
                ),
            )
            .size(13.0),
        );
        ui.add_space(6.0);
        for c in &attention {
            check_row(ui, p, c);
            ui.add_space(4.0);
        }
        if passing > 0 {
            egui::CollapsingHeader::new(format!(
                "{passing} passing check{}",
                crate::app::plural(passing)
            ))
            .default_open(attention.is_empty())
            .show(ui, |ui| {
                for c in sorted.iter().filter(|c| c.status == "pass") {
                    check_row(ui, p, c);
                    ui.add_space(4.0);
                }
            });
        }
    });
}
