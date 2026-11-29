//! Seven themes built from one token set.
//!
//! A theme is a palette plus a *style*. Tokens are semantic (surface, elevated
//! surface, element and its hover / active / selected states, border variants)
//! instead of per-widget colours, so a new widget inherits every interaction
//! state. The style decides how those tokens are drawn: rounded and flat,
//! square and boxed, or ASCII with a pixel font and hard shadows.
//! Every colour pairing is checked against WCAG contrast in the tests below.

use eframe::egui::{
    self, Color32, CornerRadius, FontData, FontDefinitions, FontFamily, FontId, Stroke, TextStyle,
    epaint::Shadow,
};
use serde::{Deserialize, Serialize};
use std::sync::Arc;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum ThemeChoice {
    Light,
    Contrast,
    Midnight,
    Terminal,
    Amber,
    Pixel,
    #[serde(other)]
    Dark,
}

/// Which typeface family the theme uses for all text.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Face {
    Sans,
    Mono,
    Pixel,
}

pub const PIXEL_FAMILY: &str = "pixel";
const PIXEL_FONT: &[u8] = include_bytes!("../assets/fonts/VT323-Regular.ttf");

impl ThemeChoice {
    pub const ALL: [ThemeChoice; 7] = [
        ThemeChoice::Dark,
        ThemeChoice::Light,
        ThemeChoice::Contrast,
        ThemeChoice::Midnight,
        ThemeChoice::Terminal,
        ThemeChoice::Amber,
        ThemeChoice::Pixel,
    ];

    pub fn label(self) -> &'static str {
        match self {
            ThemeChoice::Dark => "Dark",
            ThemeChoice::Light => "Light",
            ThemeChoice::Contrast => "High contrast",
            ThemeChoice::Midnight => "Midnight",
            ThemeChoice::Terminal => "Terminal",
            ThemeChoice::Amber => "Amber CRT",
            ThemeChoice::Pixel => "Pixel",
        }
    }

    pub fn next(self) -> ThemeChoice {
        let all = Self::ALL;
        let at = all.iter().position(|t| *t == self).unwrap_or(0);
        all[(at + 1) % all.len()]
    }

    pub fn palette(self) -> Palette {
        let smooth = Style {
            radius: 6,
            face: Face::Sans,
            boxed: false,
            hard_shadow: false,
            ascii: false,
            stroke_w: 1.0,
        };
        let terminal = Style {
            radius: 0,
            face: Face::Mono,
            boxed: true,
            hard_shadow: false,
            ascii: true,
            stroke_w: 1.0,
        };
        let pixel = Style {
            radius: 0,
            face: Face::Pixel,
            boxed: true,
            hard_shadow: true,
            ascii: true,
            stroke_w: 2.0,
        };
        match self {
            ThemeChoice::Dark => Palette {
                surface: hex(0x121316),
                elevated: hex(0x1a1c20),
                element: hex(0x23262b),
                element_hover: hex(0x2c3036),
                element_active: hex(0x363b42),
                element_selected: hex(0x3a2f1d),
                border: hex(0x6b7079),
                border_variant: hex(0x272a2f),
                focus: hex(0xff9d4d),
                text: hex(0xece8df),
                muted: hex(0xa3a29b),
                accent: hex(0xff9d4d),
                on_accent: hex(0x14110a),
                good: hex(0x62d48c),
                warn: hex(0xe8c547),
                bad: hex(0xff6f61),
                dark: true,
                style: smooth,
            },
            ThemeChoice::Light => Palette {
                surface: hex(0xf6f3ec),
                elevated: hex(0xfffdf8),
                element: hex(0xece7dc),
                element_hover: hex(0xe3ddd0),
                element_active: hex(0xd9d2c3),
                element_selected: hex(0xf3dcb8),
                border: hex(0x8f8878),
                border_variant: hex(0xd8d2c3),
                focus: hex(0xa64b00),
                text: hex(0x1d1c1a),
                muted: hex(0x5b5953),
                accent: hex(0xa64b00),
                on_accent: hex(0xffffff),
                good: hex(0x17683a),
                warn: hex(0x7d5500),
                bad: hex(0xb3261e),
                dark: false,
                style: smooth,
            },
            ThemeChoice::Contrast => Palette {
                surface: hex(0x000000),
                elevated: hex(0x0a0a0a),
                element: hex(0x1a1a1a),
                element_hover: hex(0x2c2c2c),
                element_active: hex(0x3d3d3d),
                element_selected: hex(0x3d3500),
                border: hex(0xffffff),
                border_variant: hex(0x9a9a9a),
                focus: hex(0xffd400),
                text: hex(0xffffff),
                muted: hex(0xdcdcdc),
                accent: hex(0xffd400),
                on_accent: hex(0x000000),
                good: hex(0x5dff95),
                warn: hex(0xffd400),
                bad: hex(0xff8a80),
                dark: true,
                style: Style {
                    stroke_w: 1.5,
                    ..smooth
                },
            },
            ThemeChoice::Midnight => Palette {
                surface: hex(0x0b1020),
                elevated: hex(0x121a30),
                element: hex(0x1a2440),
                element_hover: hex(0x243158),
                element_active: hex(0x2e3e72),
                element_selected: hex(0x1d3b63),
                border: hex(0x6577b0),
                border_variant: hex(0x222c4a),
                focus: hex(0x5ec8ff),
                text: hex(0xe6ecff),
                muted: hex(0xa3b0d6),
                accent: hex(0x5ec8ff),
                on_accent: hex(0x04121c),
                good: hex(0x5fe0a0),
                warn: hex(0xf0c860),
                bad: hex(0xff8294),
                dark: true,
                style: Style {
                    radius: 8,
                    ..smooth
                },
            },
            ThemeChoice::Terminal => Palette {
                surface: hex(0x040a05),
                elevated: hex(0x08120a),
                element: hex(0x0e1f12),
                element_hover: hex(0x15301b),
                element_active: hex(0x1d4326),
                element_selected: hex(0x14391c),
                border: hex(0x2f9a4a),
                border_variant: hex(0x14301a),
                focus: hex(0x6dff8a),
                text: hex(0xb8ffc4),
                muted: hex(0x7fd892),
                accent: hex(0x6dff8a),
                on_accent: hex(0x021006),
                good: hex(0x6dff8a),
                warn: hex(0xffe36d),
                bad: hex(0xff8576),
                dark: true,
                style: terminal,
            },
            ThemeChoice::Amber => Palette {
                surface: hex(0x0a0600),
                elevated: hex(0x120b02),
                element: hex(0x1d1304),
                element_hover: hex(0x2b1c06),
                element_active: hex(0x3a2709),
                element_selected: hex(0x3a2a0c),
                border: hex(0xa8741a),
                border_variant: hex(0x2a1c08),
                focus: hex(0xffb000),
                text: hex(0xffd68a),
                muted: hex(0xcf9f55),
                accent: hex(0xffb000),
                on_accent: hex(0x140a00),
                good: hex(0xb4e86a),
                warn: hex(0xffd24d),
                bad: hex(0xff7a5c),
                dark: true,
                style: terminal,
            },
            // PICO-8 inspired: navy ground, orange accent, hard 2px edges.
            ThemeChoice::Pixel => Palette {
                surface: hex(0x1d2b53),
                elevated: hex(0x141f42),
                element: hex(0x26376e),
                element_hover: hex(0x31468a),
                element_active: hex(0x3d56a3),
                element_selected: hex(0x5a2a52),
                border: hex(0x9a8fb5),
                border_variant: hex(0x3a4a80),
                focus: hex(0xffec27),
                text: hex(0xfff1e8),
                muted: hex(0xc2c3c7),
                accent: hex(0xffa300),
                on_accent: hex(0x1a0f00),
                good: hex(0x00e436),
                warn: hex(0xffec27),
                bad: hex(0xff77a8),
                dark: true,
                style: pixel,
            },
        }
    }
}

const fn hex(rgb: u32) -> Color32 {
    Color32::from_rgb((rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8)
}

/// How a palette is drawn.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Style {
    pub radius: u8,
    pub face: Face,
    /// Sections are boxed with a border (otherwise flat, separated by a hairline).
    pub boxed: bool,
    /// Solid offset shadow instead of a blur, for the pixel look.
    pub hard_shadow: bool,
    /// ASCII chrome: `[ BADGE ]` labels, a text interval bar, `>` markers.
    pub ascii: bool,
    pub stroke_w: f32,
}

#[derive(Debug, Clone, Copy)]
pub struct Palette {
    pub surface: Color32,
    pub elevated: Color32,
    pub element: Color32,
    pub element_hover: Color32,
    pub element_active: Color32,
    pub element_selected: Color32,
    pub border: Color32,
    pub border_variant: Color32,
    pub focus: Color32,
    pub text: Color32,
    pub muted: Color32,
    pub accent: Color32,
    pub on_accent: Color32,
    pub good: Color32,
    pub warn: Color32,
    pub bad: Color32,
    pub dark: bool,
    pub style: Style,
}

impl Palette {
    /// Colour for any release, case, verdict or check state. Callers always
    /// pair it with a text label, so colour is never the only signal.
    pub fn state_color(&self, state: &str) -> Color32 {
        match state {
            "cleared" | "winner" | "pass" | "valid" => self.good,
            "not_ready" | "collecting" | "inconclusive" | "warn" | "manual" => self.warn,
            "blocked" | "losing" | "broken" | "guardrail" | "block" | "invalid" => self.bad,
            _ => self.muted,
        }
    }

    pub fn radius(&self) -> CornerRadius {
        CornerRadius::same(self.style.radius)
    }

    pub fn hard_shadow(&self) -> Shadow {
        Shadow {
            offset: [4, 4],
            blur: 0,
            spread: 0,
            color: Color32::BLACK,
        }
    }
}

/// Register the pixel face once. It falls back to the default fonts for glyphs it lacks
/// (✔ ✘ ⚠ and friends).
pub fn install_fonts(ctx: &egui::Context) {
    let mut fonts = FontDefinitions::default();
    let mut data = FontData::from_static(PIXEL_FONT);
    // VT323 is drawn small for its em square; scale it so 15 pt text reads like 15 pt.
    data.tweak.scale = 1.3;
    fonts.font_data.insert("vt323".into(), Arc::new(data));
    let mut chain = vec!["vt323".to_string()];
    chain.extend(
        fonts
            .families
            .get(&FontFamily::Proportional)
            .cloned()
            .unwrap_or_default(),
    );
    fonts
        .families
        .insert(FontFamily::Name(PIXEL_FAMILY.into()), chain);
    ctx.set_fonts(fonts);
}

fn text_styles(face: Face) -> std::collections::BTreeMap<TextStyle, FontId> {
    let (family, body, small, heading, mono) = match face {
        Face::Sans => (FontFamily::Proportional, 15.0, 12.5, 24.0, 13.5),
        Face::Mono => (FontFamily::Monospace, 14.0, 12.0, 22.0, 13.5),
        Face::Pixel => (
            FontFamily::Name(PIXEL_FAMILY.into()),
            16.0,
            13.5,
            26.0,
            16.0,
        ),
    };
    [
        (TextStyle::Heading, FontId::new(heading, family.clone())),
        (TextStyle::Body, FontId::new(body, family.clone())),
        (TextStyle::Button, FontId::new(body, family.clone())),
        (TextStyle::Small, FontId::new(small, family.clone())),
        (
            TextStyle::Monospace,
            FontId::new(
                mono,
                if face == Face::Pixel {
                    family
                } else {
                    FontFamily::Monospace
                },
            ),
        ),
    ]
    .into()
}

pub fn apply(ctx: &egui::Context, choice: ThemeChoice) {
    let p = choice.palette();
    let mut v = if p.dark {
        egui::Visuals::dark()
    } else {
        egui::Visuals::light()
    };
    let radius = p.radius();
    let w = p.style.stroke_w;

    v.panel_fill = p.surface;
    v.window_fill = p.elevated;
    v.extreme_bg_color = p.elevated;
    v.faint_bg_color = p.elevated;
    v.code_bg_color = p.element;
    v.window_stroke = Stroke::new(w, p.border);
    v.window_corner_radius = CornerRadius::same(if p.style.radius == 0 {
        0
    } else {
        p.style.radius + 4
    });
    v.menu_corner_radius = radius;
    v.hyperlink_color = p.accent;
    v.warn_fg_color = p.warn;
    v.error_fg_color = p.bad;
    v.selection.bg_fill = p.element_selected;
    v.selection.stroke = Stroke::new(1.5, p.focus);
    v.override_text_color = Some(p.text);
    if p.style.hard_shadow {
        v.window_shadow = p.hard_shadow();
        v.popup_shadow = p.hard_shadow();
    }

    v.widgets.noninteractive.bg_fill = p.surface;
    v.widgets.noninteractive.weak_bg_fill = p.surface;
    v.widgets.noninteractive.bg_stroke = Stroke::new(1.0, p.border_variant);
    v.widgets.noninteractive.fg_stroke = Stroke::new(1.0, p.text);
    for (wv, fill, stroke) in [
        (
            &mut v.widgets.inactive,
            p.element,
            if p.style.boxed {
                p.border
            } else {
                p.border_variant
            },
        ),
        (&mut v.widgets.hovered, p.element_hover, p.border),
        (&mut v.widgets.active, p.element_active, p.focus),
        (&mut v.widgets.open, p.element_active, p.border),
    ] {
        wv.bg_fill = fill;
        wv.weak_bg_fill = fill;
        wv.bg_stroke = Stroke::new(w, stroke);
        wv.fg_stroke = Stroke::new(1.0, p.text);
        wv.corner_radius = radius;
    }
    v.widgets.noninteractive.corner_radius = radius;
    ctx.set_visuals(v);

    ctx.global_style_mut(|s| {
        // Quick, functional transitions (~100 ms) and a 200 ms tooltip delay, so sweeping the
        // pointer across controls leaves no trail.
        s.animation_time = 0.1;
        s.interaction.tooltip_delay = 0.2;
        s.spacing.item_spacing = egui::vec2(10.0, 8.0);
        s.spacing.button_padding = egui::vec2(12.0, 6.0);
        // 28 px keeps every control above the 24 px minimum target size (WCAG 2.2, 2.5.8).
        s.spacing.interact_size.y = 28.0;
        s.spacing.window_margin = egui::Margin::same(14);
        s.text_styles = text_styles(p.style.face);
    });
}

/// WCAG 2.x relative luminance and contrast ratio.
pub fn contrast_ratio(a: Color32, b: Color32) -> f64 {
    fn channel(c: u8) -> f64 {
        let c = c as f64 / 255.0;
        if c <= 0.03928 {
            c / 12.92
        } else {
            ((c + 0.055) / 1.055).powf(2.4)
        }
    }
    fn lum(c: Color32) -> f64 {
        0.2126 * channel(c.r()) + 0.7152 * channel(c.g()) + 0.0722 * channel(c.b())
    }
    let (hi, lo) = (lum(a).max(lum(b)), lum(a).min(lum(b)));
    (hi + 0.05) / (lo + 0.05)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn every_text_pairing_meets_wcag_aa_and_contrast_theme_meets_aaa() {
        for choice in ThemeChoice::ALL {
            let p = choice.palette();
            let floor = if choice == ThemeChoice::Contrast {
                7.0
            } else {
                4.5
            };
            let mut pairs = vec![];
            for (bg_name, bg) in [
                ("surface", p.surface),
                ("elevated", p.elevated),
                ("element", p.element),
                ("hover", p.element_hover),
                ("selected", p.element_selected),
            ] {
                pairs.push((format!("text on {bg_name}"), p.text, bg));
            }
            for (bg_name, bg) in [
                ("surface", p.surface),
                ("elevated", p.elevated),
                ("element", p.element),
            ] {
                for (name, fg) in [
                    ("muted", p.muted),
                    ("accent", p.accent),
                    ("good", p.good),
                    ("warn", p.warn),
                    ("bad", p.bad),
                ] {
                    pairs.push((format!("{name} on {bg_name}"), fg, bg));
                }
            }
            pairs.push(("on_accent on accent".into(), p.on_accent, p.accent));
            for (name, fg, bg) in pairs {
                let ratio = contrast_ratio(fg, bg);
                assert!(
                    ratio >= floor,
                    "{choice:?}: {name} is {ratio:.2}, need {floor}"
                );
            }
            // Non-text UI (focus ring, control border) needs 3:1 (WCAG 1.4.11).
            for (name, fg) in [("focus", p.focus), ("border", p.border)] {
                for (bg_name, bg) in [("surface", p.surface), ("elevated", p.elevated)] {
                    let ratio = contrast_ratio(fg, bg);
                    assert!(
                        ratio >= 3.0,
                        "{choice:?}: {name} on {bg_name} is {ratio:.2}, need 3"
                    );
                }
            }
        }
    }

    #[test]
    fn contrast_ratio_known_values() {
        assert!((contrast_ratio(Color32::BLACK, Color32::WHITE) - 21.0).abs() < 1e-9);
        assert!((contrast_ratio(Color32::WHITE, Color32::WHITE) - 1.0).abs() < 1e-9);
    }

    #[test]
    fn switcher_visits_every_theme_once_then_wraps() {
        let mut t = ThemeChoice::Dark;
        let mut seen = vec![t];
        for _ in 0..ThemeChoice::ALL.len() {
            t = t.next();
            seen.push(t);
        }
        assert_eq!(seen[..ThemeChoice::ALL.len()], ThemeChoice::ALL);
        assert_eq!(seen.last(), Some(&ThemeChoice::Dark));
    }

    #[test]
    fn labels_and_saved_names_are_unique() {
        let mut labels: Vec<_> = ThemeChoice::ALL.iter().map(|t| t.label()).collect();
        labels.sort();
        labels.dedup();
        assert_eq!(labels.len(), ThemeChoice::ALL.len());
        let mut names: Vec<_> = ThemeChoice::ALL
            .iter()
            .map(|t| serde_json::to_string(t).unwrap())
            .collect();
        names.sort();
        names.dedup();
        assert_eq!(names.len(), ThemeChoice::ALL.len());
        for t in ThemeChoice::ALL {
            let back: ThemeChoice =
                serde_json::from_str(&serde_json::to_string(&t).unwrap()).unwrap();
            assert_eq!(back, t);
        }
    }

    #[test]
    fn unknown_saved_theme_falls_back_to_dark() {
        let t: ThemeChoice = serde_json::from_str("\"solarized\"").unwrap();
        assert_eq!(t, ThemeChoice::Dark);
        assert_eq!(
            serde_json::to_string(&ThemeChoice::Contrast).unwrap(),
            "\"contrast\""
        );
    }

    #[test]
    fn styles_differ_where_the_design_says_they_do() {
        assert!(!ThemeChoice::Dark.palette().style.boxed);
        assert!(ThemeChoice::Terminal.palette().style.ascii);
        let pixel = ThemeChoice::Pixel.palette().style;
        assert!(
            pixel.hard_shadow
                && pixel.ascii
                && pixel.boxed
                && pixel.face == Face::Pixel
                && pixel.radius == 0
        );
    }

    #[test]
    fn states_map_to_distinct_meaning() {
        let p = ThemeChoice::Dark.palette();
        assert_eq!(p.state_color("cleared"), p.good);
        assert_eq!(p.state_color("not_ready"), p.warn);
        assert_eq!(p.state_color("guardrail"), p.bad);
        assert_eq!(p.state_color("unreachable"), p.muted);
    }

    #[test]
    fn pixel_font_is_a_real_ttf() {
        assert_eq!(&PIXEL_FONT[..4], &[0, 1, 0, 0]);
        assert!(PIXEL_FONT.len() > 100_000);
    }
}
