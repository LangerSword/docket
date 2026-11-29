//! Shared pieces: badges, sections, the interval bar. Each one asks the palette's
//! style how to draw itself, so the same screen is flat and rounded in Dark,
//! boxed and square in Terminal, and ASCII with hard shadows in Pixel.

use crate::theme::Palette;
use eframe::egui::{self, Color32, CornerRadius, Frame, Margin, RichText, Sense, Stroke, Ui, Vec2};

pub fn tint(color: Color32, alpha: u8) -> Color32 {
    Color32::from_rgba_unmultiplied(color.r(), color.g(), color.b(), alpha)
}

pub fn muted(p: &Palette, text: impl Into<String>) -> RichText {
    RichText::new(text.into()).color(p.muted)
}

/// A state label. The text always names the state, colour only reinforces it.
/// Smooth themes draw a pill; ASCII themes draw `[ BLOCKED ]`.
pub fn badge(ui: &mut Ui, p: &Palette, state: &str, text: &str) {
    let color = p.state_color(state);
    if p.style.ascii {
        ui.label(
            RichText::new(format!("[ {text} ]"))
                .color(color)
                .strong()
                .size(13.5),
        );
        return;
    }
    Frame::new()
        .fill(tint(color, 38))
        .stroke(Stroke::new(1.0, color))
        .corner_radius(CornerRadius::same(12))
        .inner_margin(Margin::symmetric(9, 2))
        .show(ui, |ui| {
            ui.label(RichText::new(text).color(color).strong().size(12.5));
        });
}

/// A grouped block. Boxed themes draw a bordered panel (with a hard shadow in Pixel);
/// flat themes group with whitespace and a single hairline, never a box in a box.
pub fn card<R>(ui: &mut Ui, p: &Palette, add: impl FnOnce(&mut Ui) -> R) -> R {
    if !p.style.boxed {
        ui.add_space(4.0);
        ui.separator();
        ui.add_space(6.0);
        let result = add(ui);
        ui.add_space(6.0);
        return result;
    }
    let mut frame = Frame::new()
        .fill(p.elevated)
        .stroke(Stroke::new(p.style.stroke_w, p.border))
        .corner_radius(p.radius())
        .inner_margin(Margin::same(14));
    if p.style.hard_shadow {
        frame = frame.shadow(p.hard_shadow());
    }
    let result = frame
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            add(ui)
        })
        .inner;
    ui.add_space(6.0);
    result
}

/// Clickable, keyboard-focusable row card. Hover and selection paint in the current
/// frame, with no easing in.
pub fn selectable_card(
    ui: &mut Ui,
    p: &Palette,
    selected: bool,
    id_salt: impl std::hash::Hash + std::fmt::Debug,
    label: &str,
    add: impl FnOnce(&mut Ui),
) -> egui::Response {
    // Reserve a paint slot behind the content, fill it once we know the hover state.
    let background = ui.painter().add(egui::Shape::Noop);
    let inner = Frame::new().inner_margin(Margin::same(10)).show(ui, |ui| {
        ui.set_width(ui.available_width());
        add(ui);
    });
    let rect = inner.response.rect;
    let response = ui.interact(rect, ui.scope_id().with(id_salt), Sense::click());
    let label = label.to_string();
    response.widget_info(|| {
        egui::WidgetInfo::selected(egui::Role::Button, true, selected, label.clone())
    });

    let radius = p.radius();
    let fill = if selected {
        p.element_selected
    } else if response.hovered() {
        p.element_hover
    } else if p.style.boxed {
        p.elevated
    } else {
        Color32::TRANSPARENT
    };
    ui.painter()
        .set(background, egui::Shape::rect_filled(rect, radius, fill));
    if p.style.boxed {
        let color = if selected { p.focus } else { p.border_variant };
        ui.painter().rect_stroke(
            rect,
            radius,
            Stroke::new(p.style.stroke_w, color),
            egui::StrokeKind::Inside,
        );
    } else if selected {
        // Flat themes mark the selection with a bar on the left edge.
        let bar = egui::Rect::from_min_size(rect.min, Vec2::new(3.0, rect.height()));
        ui.painter()
            .rect_filled(bar, CornerRadius::same(2), p.focus);
    }
    if response.has_focus() {
        ui.painter().rect_stroke(
            rect.expand(2.0),
            CornerRadius::same(p.style.radius.saturating_add(2)),
            Stroke::new(2.0, p.focus),
            egui::StrokeKind::Outside,
        );
    }
    if response.hovered() {
        ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
    }
    response
}

pub fn primary_button(p: &Palette, text: &str) -> egui::Button<'static> {
    egui::Button::new(RichText::new(text.to_string()).strong().color(p.on_accent))
        .fill(p.accent)
        .corner_radius(p.radius())
        .min_size(Vec2::new(0.0, 32.0))
}

pub fn section_title(ui: &mut Ui, p: &Palette, text: &str) {
    let text = if p.style.ascii {
        format!("== {} ==", text.to_uppercase())
    } else {
        text.to_uppercase()
    };
    ui.label(RichText::new(text).color(p.muted).size(12.5).strong());
}

pub fn field_error(ui: &mut Ui, p: &Palette, message: Option<String>) {
    if let Some(message) = message {
        ui.label(
            RichText::new(format!("⚠ {message}"))
                .color(p.bad)
                .size(13.0),
        );
    }
}

/// Keycap chip for shortcut hints.
pub fn keycap(ui: &mut Ui, p: &Palette, text: &str) {
    Frame::new()
        .fill(p.element)
        .stroke(Stroke::new(1.0, p.border_variant))
        .corner_radius(CornerRadius::same(p.style.radius.min(4)))
        .inner_margin(Margin::symmetric(6, 1))
        .show(ui, |ui| {
            ui.label(RichText::new(text).color(p.muted).monospace().size(12.0));
        });
}

/// `+127.2%` style, for lifts and interval ends.
pub fn signed_pct(value: f64) -> String {
    format!("{:+.1}%", value * 100.0)
}

pub fn plain_pct(value: f64) -> String {
    format!("{:.1}%", value * 100.0)
}

/// Range shown by the interval bar: always includes zero and the lift, with 8% padding.
fn bar_range(lift: f64, low: f64, high: f64) -> (f64, f64) {
    let lo = low.min(0.0).min(lift);
    let hi = high.max(0.0).max(lift);
    let pad = ((hi - lo) * 0.08).max(1e-9);
    (lo - pad, hi + pad)
}

/// The interval as text: `-----|----[=====*=====]----` where `|` is zero effect,
/// `[===]` the interval and `*` the lift. Also what a screen reader would want.
pub fn ascii_interval(lift: f64, low: f64, high: f64, width: usize) -> String {
    let (lo, hi) = bar_range(lift, low, high);
    let at = |v: f64| {
        (((v - lo) / (hi - lo)) * (width as f64 - 1.0))
            .round()
            .clamp(0.0, width as f64 - 1.0) as usize
    };
    let mut cells = vec!['-'; width];
    let (a, b) = (at(low), at(high));
    for cell in cells.iter_mut().take(b + 1).skip(a) {
        *cell = '=';
    }
    cells[a] = '[';
    cells[b] = ']';
    cells[at(0.0)] = '|';
    cells[at(lift)] = '*';
    cells.into_iter().collect()
}

/// Draw an interval on a number line with a zero marker and a lift tick.
/// `lift`, `low`, `high` are fractions (1.27 means +127%).
pub fn interval_bar(ui: &mut Ui, p: &Palette, color: Color32, lift: f64, low: f64, high: f64) {
    let summary = format!(
        "lift {} with interval {} to {}",
        signed_pct(lift),
        signed_pct(low),
        signed_pct(high)
    );
    if p.style.ascii {
        let chars = ((ui.available_width() / 9.0) as usize).clamp(24, 56);
        let response = ui.label(
            RichText::new(ascii_interval(lift, low, high, chars))
                .monospace()
                .color(color),
        );
        response
            .widget_info(|| egui::WidgetInfo::labeled(egui::Role::Label, true, summary.clone()));
        return;
    }
    if ![lift, low, high]
        .iter()
        .all(|v| v.is_finite() && v.abs() < 1e6)
    {
        ui.label(muted(p, "interval not drawn: values are out of range"));
        return;
    }
    let width = ui.available_width().clamp(160.0, 520.0);
    let (rect, response) = ui.allocate_exact_size(Vec2::new(width, 26.0), Sense::hover());
    response.widget_info(|| egui::WidgetInfo::labeled(egui::Role::Label, true, summary.clone()));
    let (lo, hi) = bar_range(lift, low, high);
    let x = |v: f64| rect.left() + ((v - lo) / (hi - lo)) as f32 * rect.width();
    let mid = rect.center().y;
    let painter = ui.painter();
    painter.line_segment(
        [egui::pos2(rect.left(), mid), egui::pos2(rect.right(), mid)],
        Stroke::new(1.0, p.border_variant),
    );
    let span = egui::Rect::from_min_max(
        egui::pos2(x(low), mid - 6.0),
        egui::pos2(x(high), mid + 6.0),
    );
    painter.rect_filled(span, CornerRadius::same(3), tint(color, 90));
    painter.rect_stroke(
        span,
        CornerRadius::same(3),
        Stroke::new(1.0, color),
        egui::StrokeKind::Inside,
    );
    // Zero line: where "no effect" sits.
    painter.line_segment(
        [
            egui::pos2(x(0.0), rect.top()),
            egui::pos2(x(0.0), rect.bottom()),
        ],
        Stroke::new(1.5, p.muted),
    );
    painter.line_segment(
        [
            egui::pos2(x(lift), mid - 10.0),
            egui::pos2(x(lift), mid + 10.0),
        ],
        Stroke::new(3.0, color),
    );
}

/// An 8x8 check-in-a-box, drawn pixel by pixel for the Pixel theme's logo.
pub const SPRITE: [&str; 8] = [
    "########", "#......#", "#.....##", "#....#.#", "#.#.#..#", "#..#...#", "#......#", "########",
];

pub fn pixel_sprite(ui: &mut Ui, color: Color32, pixel: f32) {
    let (rect, _) =
        ui.allocate_exact_size(Vec2::splat(pixel * SPRITE.len() as f32), Sense::hover());
    for (row, line) in SPRITE.iter().enumerate() {
        for (col, cell) in line.chars().enumerate() {
            if cell == '#' {
                let min = rect.min + Vec2::new(col as f32 * pixel, row as f32 * pixel);
                ui.painter().rect_filled(
                    egui::Rect::from_min_size(min, Vec2::splat(pixel)),
                    CornerRadius::ZERO,
                    color,
                );
            }
        }
    }
}

/// `2026-11-29T14:02:11.123+00:00` → `2026-11-29 14:02:11 UTC`.
pub fn short_time(iso: &str) -> String {
    // `get` returns None when byte 19 falls inside a multibyte character; the text is untrusted.
    let Some(head) = iso.get(..19) else {
        return iso.to_string();
    };
    let head = head.replace('T', " ");
    let utc = iso.ends_with('Z') || iso.ends_with("+00:00");
    if utc { format!("{head} UTC") } else { head }
}

pub fn clock_utc() -> String {
    let secs = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0);
    format!(
        "{:02}:{:02}:{:02} UTC",
        (secs / 3600) % 24,
        (secs / 60) % 60,
        secs % 60
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn formats() {
        assert_eq!(signed_pct(1.2720372), "+127.2%");
        assert_eq!(signed_pct(-0.05), "-5.0%");
        assert_eq!(plain_pct(0.222637), "22.3%");
        assert_eq!(
            short_time("2026-11-27T17:58:00.444045+00:00"),
            "2026-11-27 17:58:00 UTC"
        );
        assert_eq!(
            short_time("2026-11-27T17:54:31.805244Z"),
            "2026-11-27 17:54:31 UTC"
        );
        assert_eq!(
            short_time("2026-11-27T17:58:00+05:30"),
            "2026-11-27 17:58:00"
        );
        assert_eq!(short_time("n/a"), "n/a");
    }

    #[test]
    fn short_time_never_panics_on_untrusted_text() {
        // Ledger records are imported from files, so generated_at can be anything. A byte slice
        // at 19 splits these characters.
        for text in [
            "2026-11-29T00:00:0é+00:00",
            "日本語日本語日本語日本語日本語日本語",
            &"é".repeat(40),
            "2026-11-29T00:00:00\u{202e}+00:00",
            "",
        ] {
            let _ = short_time(text);
        }
        assert_eq!(
            short_time("2026-11-29T00:00:00+00:00"),
            "2026-11-29 00:00:00 UTC"
        );
    }

    #[test]
    fn interval_text_survives_absurd_numbers() {
        for (lift, low, high) in [
            (1e308, -1e308, 1e308),
            (f64::MAX, f64::MIN, f64::MAX),
            (f64::NAN, 0.0, 1.0),
            (0.0, f64::INFINITY, 1.0),
        ] {
            assert_eq!(ascii_interval(lift, low, high, 30).chars().count(), 30);
        }
    }

    #[test]
    fn ascii_interval_places_zero_interval_and_lift() {
        // The real demo numbers: lift +127.2%, interval +71.0% to +183.4%.
        let bar = ascii_interval(1.272, 0.710, 1.834, 40);
        assert_eq!(bar.chars().count(), 40);
        let at = |c: char| bar.chars().position(|x| x == c).unwrap();
        assert!(
            at('|') < at('['),
            "zero sits left of an all-positive interval: {bar}"
        );
        assert!(
            at('[') < at('*') && at('*') < at(']'),
            "lift sits inside the interval: {bar}"
        );
        assert!(bar.contains('='));
    }

    #[test]
    fn ascii_interval_when_the_interval_crosses_zero() {
        let bar = ascii_interval(0.05, -0.10, 0.20, 36);
        let at = |c: char| bar.chars().position(|x| x == c).unwrap();
        assert!(at('[') < at('|') && at('|') < at(']'), "{bar}");
        assert_eq!(bar.chars().filter(|c| *c == '*').count(), 1);
    }

    #[test]
    fn ascii_interval_survives_a_degenerate_interval() {
        let bar = ascii_interval(0.0, 0.0, 0.0, 30);
        assert_eq!(bar.chars().count(), 30);
        assert!(bar.contains('*'));
    }

    #[test]
    fn sprite_is_an_8x8_grid_with_a_checkmark() {
        assert_eq!(SPRITE.len(), 8);
        assert!(
            SPRITE
                .iter()
                .all(|row| row.chars().count() == 8 && row.chars().all(|c| c == '#' || c == '.'))
        );
        let lit: usize = SPRITE
            .iter()
            .map(|r| r.chars().filter(|c| *c == '#').count())
            .sum();
        assert!(lit > 24 && lit < 64);
    }
}
