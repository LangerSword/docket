//! Window chrome: navigation, status bar, error banner and the overlays.

use crate::app::{App, NoticeKind, Screen, heading};
use crate::model::state_label;
use crate::shortcuts::{self, Action};
use crate::theme::{Palette, ThemeChoice};
use crate::widgets::{self, keycap, muted};
use eframe::egui::{
    self, Align, Align2, Color32, CornerRadius, Frame, Key, Layout, Margin, Modifiers, RichText,
    Stroke,
};

fn shortcut_text(ctx: &egui::Context, action: Action) -> String {
    shortcuts::shortcut_for(action)
        .map(|s| ctx.format_shortcut(&s))
        .unwrap_or_default()
}

fn nav_item(
    ui: &mut egui::Ui,
    p: &Palette,
    selected: bool,
    label: String,
    hint: String,
) -> egui::Response {
    let label = if p.style.ascii {
        format!("{} {label}", if selected { ">" } else { " " })
    } else {
        label
    };
    let button = egui::Button::new(RichText::new(label).size(15.5).strong())
        .shortcut_text(RichText::new(hint).color(p.muted).size(12.0))
        .fill(if selected {
            p.element_selected
        } else {
            Color32::TRANSPARENT
        })
        .stroke(if selected {
            Stroke::new(1.5, p.focus)
        } else {
            Stroke::NONE
        })
        .corner_radius(p.radius());
    ui.add_sized([ui.available_width(), 36.0], button)
}

/// One click per theme: a swatch showing each theme's own surface and accent.
/// Called inside a bottom-up layout, so the swatch row is drawn first and the label above it.
fn theme_chips(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let current = app.profile.theme;
    let mut chosen = None;
    ui.horizontal(|ui| {
        ui.spacing_mut().item_spacing = egui::vec2(4.0, 0.0);
        for theme in ThemeChoice::ALL {
            let swatch = theme.palette();
            // 24 px is the WCAG 2.2 minimum target size.
            let (rect, response) =
                ui.allocate_exact_size(egui::vec2(24.0, 24.0), egui::Sense::click());
            let name = theme.label();
            let selected = theme == current;
            response.widget_info(|| {
                egui::WidgetInfo::selected(
                    egui::Role::Button,
                    true,
                    selected,
                    format!("Theme {name}"),
                )
            });
            let radius = CornerRadius::same(if swatch.style.radius == 0 { 0 } else { 6 });
            let painter = ui.painter();
            painter.rect_filled(rect, radius, swatch.surface);
            painter.rect_filled(rect.shrink(7.0), CornerRadius::ZERO, swatch.accent);
            let (width, color) = if selected {
                (2.5, p.focus)
            } else if response.hovered() {
                (1.5, p.border)
            } else {
                (1.0, p.border_variant)
            };
            painter.rect_stroke(
                rect,
                radius,
                Stroke::new(width, color),
                egui::StrokeKind::Inside,
            );
            if response.has_focus() {
                painter.rect_stroke(
                    rect.expand(2.0),
                    radius,
                    Stroke::new(2.0, p.focus),
                    egui::StrokeKind::Outside,
                );
            }
            if response.on_hover_text(name).clicked() {
                chosen = Some(theme);
            }
        }
    });
    ui.add_space(2.0);
    ui.label(muted(p, format!("Theme: {}", current.label())).size(12.5));
    if let Some(theme) = chosen {
        app.set_theme(theme);
    }
}

pub fn sidebar(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let ctx = ui.ctx().clone();
    egui::Panel::left("nav")
        .exact_size(232.0)
        .resizable(false)
        .frame(
            Frame::new()
                .fill(p.elevated)
                .stroke(Stroke::new(1.0, p.border_variant))
                .inner_margin(Margin::symmetric(12, 16)),
        )
        .show(ui, |ui| {
            ui.horizontal(|ui| {
                if p.style.face == crate::theme::Face::Pixel {
                    widgets::pixel_sprite(ui, p.accent, 3.0);
                }
                ui.label(RichText::new("Docket").size(24.0).strong().color(p.text));
            });
            ui.label(muted(p, "release decisions, signed"));
            ui.add_space(16.0);
            let items = [
                (Screen::Release, "Release".to_string(), Action::GoRelease),
                (
                    Screen::Ledger,
                    format!("Ledger {}", app.ledger.entries.len()),
                    Action::GoLedger,
                ),
                (Screen::Profile, "Profile".to_string(), Action::GoProfile),
            ];
            for (screen, label, action) in items {
                if nav_item(
                    ui,
                    p,
                    app.screen == screen,
                    label,
                    shortcut_text(&ctx, action),
                )
                .clicked()
                {
                    app.run(action);
                }
            }
            ui.with_layout(Layout::bottom_up(Align::LEFT), |ui| {
                ui.label(muted(p, format!("v{}", env!("CARGO_PKG_VERSION"))).size(12.0));
                ui.add_space(6.0);
                if ui
                    .add_sized(
                        [ui.available_width(), 30.0],
                        egui::Button::new("Shortcuts")
                            .shortcut_text(RichText::new("F1").color(p.muted)),
                    )
                    .clicked()
                {
                    app.run(Action::Help);
                }
                if ui
                    .add_sized(
                        [ui.available_width(), 30.0],
                        egui::Button::new("Commands").shortcut_text(
                            RichText::new(shortcut_text(&ctx, Action::Palette)).color(p.muted),
                        ),
                    )
                    .clicked()
                {
                    app.run(Action::Palette);
                }
                ui.add_space(6.0);
                theme_chips(app, ui, p);
            });
        });
}

pub fn status_bar(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    egui::Panel::bottom("status")
        .exact_size(32.0)
        .resizable(false)
        .frame(
            Frame::new()
                .fill(p.elevated)
                .stroke(Stroke::new(1.0, p.border_variant))
                .inner_margin(Margin::symmetric(14, 4)),
        )
        .show(ui, |ui| {
            ui.horizontal_centered(|ui| {
                if app.busy.any() {
                    ui.spinner();
                    let what = if app.busy.ship {
                        "Shipping…"
                    } else if app.busy.check {
                        "Checking release…"
                    } else if app.busy.demo {
                        "Loading demo…"
                    } else if app.busy.health {
                        "Testing connection…"
                    } else {
                        "Verifying…"
                    };
                    ui.label(what);
                } else if let Some(n) = &app.notice
                    && n.kind != NoticeKind::Error
                {
                    let color = if n.kind == NoticeKind::Ok {
                        p.good
                    } else {
                        p.text
                    };
                    ui.label(RichText::new(&n.text).color(color));
                }
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    let env = if app.profile.environment.is_empty() {
                        "no environment".to_string()
                    } else {
                        app.profile.environment.clone()
                    };
                    ui.label(muted(p, format!("{}  ·  {}", app.profile.api_base, env)).size(12.5));
                });
            });
        });
}

pub fn error_banner(app: &mut App, ui: &mut egui::Ui, p: &Palette) {
    let Some(notice) = &app.notice else { return };
    if notice.kind != NoticeKind::Error {
        return;
    }
    let (text, details) = (notice.text.clone(), notice.details.clone());
    let mut dismiss = false;
    Frame::new()
        .fill(widgets::tint(p.bad, 30))
        .stroke(Stroke::new(1.0, p.bad))
        .corner_radius(CornerRadius::same(8))
        .inner_margin(Margin::same(12))
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            ui.horizontal_top(|ui| {
                ui.vertical(|ui| {
                    ui.label(RichText::new(format!("⚠ {text}")).color(p.bad).strong());
                    for line in &details {
                        ui.label(RichText::new(line).monospace().size(12.5).color(p.text));
                    }
                });
                ui.with_layout(Layout::right_to_left(Align::TOP), |ui| {
                    if ui.button("Dismiss").clicked() {
                        dismiss = true;
                    }
                });
            });
        });
    ui.add_space(10.0);
    if dismiss {
        app.notice = None;
    }
}

// ---- overlays -------------------------------------------------------------------

enum Item {
    Do(Action),
    Theme(ThemeChoice),
    DemoRecord,
}

fn palette_items(ctx: &egui::Context) -> Vec<(String, String, Item)> {
    let mut seen = Vec::new();
    let mut items = Vec::new();
    for b in shortcuts::bindings() {
        if seen.contains(&b.action) {
            continue;
        }
        seen.push(b.action);
        items.push((
            b.label.to_string(),
            ctx.format_shortcut(&b.shortcut),
            Item::Do(b.action),
        ));
    }
    for t in ThemeChoice::ALL {
        items.push((
            format!("Theme: {}", t.label()),
            String::new(),
            Item::Theme(t),
        ));
    }
    items.push((
        "Add demo record to ledger".into(),
        String::new(),
        Item::DemoRecord,
    ));
    items
}

pub fn overlays(app: &mut App, ctx: &egui::Context, p: &Palette) {
    if app.palette.open {
        palette(app, ctx, p);
    }
    if app.help_open {
        help(app, ctx, p);
    }
    if app.ship_open {
        ship_dialog(app, ctx, p);
    }
}

fn palette(app: &mut App, ctx: &egui::Context, p: &Palette) {
    let items = palette_items(ctx);
    let query = app.palette.query.to_lowercase();
    let visible: Vec<usize> = (0..items.len())
        .filter(|i| items[*i].0.to_lowercase().contains(&query))
        .collect();
    // Take navigation keys before the text field can.
    let (down, up, enter) = ctx.input_mut(|i| {
        (
            i.consume_key(Modifiers::NONE, Key::ArrowDown),
            i.consume_key(Modifiers::NONE, Key::ArrowUp),
            i.consume_key(Modifiers::NONE, Key::Enter),
        )
    });
    if down && !visible.is_empty() {
        app.palette.selected = (app.palette.selected + 1).min(visible.len() - 1);
    }
    if up {
        app.palette.selected = app.palette.selected.saturating_sub(1);
    }
    app.palette.selected = app.palette.selected.min(visible.len().saturating_sub(1));
    let mut chosen: Option<usize> = if enter {
        visible.get(app.palette.selected).copied()
    } else {
        None
    };

    let response = egui::Modal::new(egui::Id::unique("palette")).show(ctx, |ui| {
        ui.set_width(460.0);
        let edit = ui.add(
            egui::TextEdit::singleline(&mut app.palette.query)
                .hint_text("Type a command")
                .desired_width(f32::INFINITY)
                .id(egui::Id::unique("palette-input")),
        );
        if !edit.has_focus() {
            edit.request_focus();
        }
        if edit.changed() {
            app.palette.selected = 0;
        }
        ui.add_space(6.0);
        if visible.is_empty() {
            ui.label(muted(p, "No matching command"));
        }
        egui::ScrollArea::vertical()
            .max_height(320.0)
            .show(ui, |ui| {
                for (row, index) in visible.iter().enumerate() {
                    let (label, hint, _) = &items[*index];
                    let selected = row == app.palette.selected;
                    let button = egui::Button::new(label.as_str())
                        .shortcut_text(RichText::new(hint).color(p.muted))
                        .fill(if selected {
                            p.element_selected
                        } else {
                            Color32::TRANSPARENT
                        })
                        .stroke(if selected {
                            Stroke::new(1.0, p.focus)
                        } else {
                            Stroke::NONE
                        });
                    let r = ui.add_sized([ui.available_width(), 30.0], button);
                    if selected && (down || up) {
                        r.scroll_to_me(None);
                    }
                    if r.clicked() {
                        chosen = Some(*index);
                    }
                }
            });
    });
    if response.should_close() {
        app.palette.open = false;
    }
    if let Some(index) = chosen {
        app.palette.open = false;
        match &items[index].2 {
            Item::Do(action) => app.run(*action),
            Item::Theme(t) => app.set_theme(*t),
            Item::DemoRecord => {
                app.screen = Screen::Ledger;
                app.add_demo_record();
            }
        }
    }
}

fn help(app: &mut App, ctx: &egui::Context, p: &Palette) {
    let mut open = true;
    egui::Window::new("Keyboard shortcuts")
        .open(&mut open)
        .collapsible(false)
        .resizable(false)
        .anchor(Align2::CENTER_CENTER, [0.0, 0.0])
        .show(ctx, |ui| {
            // Group the chords of one action under one label.
            let mut rows: Vec<(&'static str, Vec<String>)> = Vec::new();
            for b in shortcuts::bindings() {
                let text = ctx.format_shortcut(&b.shortcut);
                match rows.iter_mut().find(|(label, _)| *label == b.label) {
                    Some((_, chords)) => chords.push(text),
                    None => rows.push((b.label, vec![text])),
                }
            }
            egui::Grid::new("shortcuts")
                .num_columns(2)
                .spacing([28.0, 8.0])
                .show(ui, |ui| {
                    for (label, chords) in &rows {
                        ui.label(*label);
                        ui.horizontal(|ui| {
                            for (i, chord) in chords.iter().enumerate() {
                                if i > 0 {
                                    ui.label(muted(p, "or"));
                                }
                                keycap(ui, p, chord);
                            }
                        });
                        ui.end_row();
                    }
                    for (label, chord) in [
                        ("Move through cases or records", "↑  ↓"),
                        ("Close the top dialog", "Esc"),
                    ] {
                        ui.label(label);
                        keycap(ui, p, chord);
                        ui.end_row();
                    }
                });
            ui.add_space(8.0);
            ui.label(
                muted(
                    p,
                    "Shipping always asks for confirmation. A shortcut only opens the dialog.",
                )
                .size(13.0),
            );
        });
    if !open {
        app.help_open = false;
    }
}

fn ship_dialog(app: &mut App, ctx: &egui::Context, p: &Palette) {
    let Some(loaded) = &app.loaded else {
        app.ship_open = false;
        return;
    };
    let plan: Vec<(String, String)> = loaded
        .result
        .cases
        .iter()
        .map(|c| {
            (
                format!("#{} {}", c.id, c.label),
                c.verdict
                    .as_ref()
                    .and_then(|v| v.winner.clone())
                    .unwrap_or_else(|| "?".into()),
            )
        })
        .collect();
    let release = loaded.result.release.clone();
    let required = crate::profile::summarize_config(&app.profile.config)
        .map(|s| s.require_signature)
        .unwrap_or(false);
    let env = app.profile.environment.clone();
    let mut confirmed = false;
    let mut cancelled = false;
    let shipping = app.busy.ship;
    let ship_error = app.ship_error.clone();

    let response = egui::Modal::new(egui::Id::unique("ship")).show(ctx, |ui| {
        ui.set_width(480.0);
        ui.label(heading(p, "Ship release").size(22.0));
        ui.label(muted(p, format!("{release}  ·  environment {env}")));
        ui.add_space(8.0);
        ui.label("This completes each experiment and sets the winning variation to 100%:");
        for (case, winner) in &plan {
            ui.horizontal(|ui| {
                ui.label(RichText::new("•").color(p.muted));
                ui.label(RichText::new(case).strong());
                ui.label(muted(p, "ships"));
                ui.label(RichText::new(winner).color(p.good).strong());
            });
        }
        ui.add_space(8.0);
        ui.label(
            RichText::new(if required {
                "Signing key (required by this release)"
            } else {
                "Signing key (optional)"
            })
            .strong(),
        );
        ui.add(
            egui::TextEdit::singleline(&mut app.signing_key)
                .password(!app.reveal_secrets)
                .hint_text("kept in memory, never saved")
                .desired_width(f32::INFINITY),
        );
        ui.add_space(6.0);
        ui.checkbox(
            &mut app.ship_ack,
            format!("I understand this changes live flags in {env}"),
        );
        ui.add_space(10.0);
        if let Some(error) = &ship_error {
            ui.label(RichText::new(format!("⚠ {error}")).color(p.bad));
            ui.add_space(6.0);
        }
        let ready = app.ship_ack && (!required || !app.signing_key.is_empty()) && !shipping;
        ui.horizontal(|ui| {
            let ship = widgets::primary_button(
                p,
                if ship_error.is_some() {
                    "Try again"
                } else {
                    "Ship now"
                },
            );
            if ui.add_enabled(ready, ship).clicked() {
                confirmed = true;
            }
            if ui
                .add_enabled(!shipping, egui::Button::new("Cancel"))
                .clicked()
            {
                cancelled = true;
            }
            if shipping {
                ui.spinner();
                ui.label(muted(p, "Shipping. This can't be cancelled once started.").size(13.0));
            } else if !ready {
                ui.label(
                    muted(
                        p,
                        if app.ship_ack {
                            "Enter the signing key"
                        } else {
                            "Tick the box to continue"
                        },
                    )
                    .size(13.0),
                );
            }
        });
    });
    if confirmed {
        app.confirm_ship();
    } else if cancelled || (response.should_close() && !shipping) {
        app.ship_open = false;
        app.ship_error = None;
    }
}

pub fn state_text(state: &str) -> String {
    state_label(state)
}
