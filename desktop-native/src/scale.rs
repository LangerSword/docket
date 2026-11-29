//! Display scaling for any window size, from a small window to a 4K fullscreen.
//!
//! egui already honours the OS pixel ratio. This adds two things on top:
//! an automatic factor that grows the UI with the window width (so a 4K
//! fullscreen is not a postage-stamp UI), and a capped content column so lines
//! do not stretch across an ultrawide. The user's own zoom multiplies both.

/// Window width, in device-independent pixels, at which the UI is drawn at 1x.
pub const REFERENCE_WIDTH: f32 = 1280.0;
/// Widest the content column grows, in points at the current zoom.
pub const MAX_CONTENT: f32 = 1240.0;
pub const MIN_AUTO: f32 = 0.85;
pub const MAX_AUTO: f32 = 2.0;
pub const MIN_USER: f32 = 0.7;
pub const MAX_USER: f32 = 2.0;

/// Automatic factor for a window `width_dp` device-independent pixels wide, in 5% steps.
/// `width_dp` is points times the current zoom, so the result does not depend on the
/// zoom it produces and cannot oscillate.
pub fn auto_scale(width_dp: f32) -> f32 {
    ((width_dp / REFERENCE_WIDTH).clamp(MIN_AUTO, MAX_AUTO) * 20.0).round() / 20.0
}

/// The user's zoom, kept to 10% steps inside the supported range.
pub fn clamp_user(scale: f32) -> f32 {
    ((scale.clamp(MIN_USER, MAX_USER)) * 10.0).round() / 10.0
}

pub fn step_user(current: f32, direction: i32) -> f32 {
    clamp_user(clamp_user(current) + direction as f32 * 0.1)
}

/// Combined zoom factor to hand to egui.
pub fn effective(width_dp: f32, user: f32) -> f32 {
    auto_scale(width_dp) * clamp_user(user)
}

/// Blank space to leave on each side of a content column capped at `max` points.
pub fn side_margin(available: f32, max: f32) -> f32 {
    ((available - max) / 2.0).max(0.0)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn auto_scale_grows_with_the_window_and_stays_in_range() {
        assert_eq!(auto_scale(1280.0), 1.0);
        assert_eq!(auto_scale(1920.0), 1.5);
        assert_eq!(auto_scale(2560.0), 2.0);
        assert_eq!(
            auto_scale(3840.0),
            2.0,
            "capped so a 4K window is not absurdly large"
        );
        assert_eq!(
            auto_scale(600.0),
            0.85,
            "small windows shrink a little but stay legible"
        );
    }

    #[test]
    fn auto_scale_is_stable_under_its_own_zoom() {
        // The window is 2400 dp wide. Whatever zoom we pick, points * zoom is still 2400.
        let first = auto_scale(2400.0);
        let points = 2400.0 / first;
        assert_eq!(auto_scale(points * first), first);
    }

    #[test]
    fn user_zoom_steps_clamp_and_round() {
        assert_eq!(step_user(1.0, 1), 1.1);
        assert_eq!(step_user(1.0, -1), 0.9);
        assert_eq!(step_user(2.0, 1), 2.0);
        assert_eq!(step_user(0.7, -1), 0.7);
        assert_eq!(clamp_user(9.0), 2.0);
        assert_eq!(clamp_user(0.0), 0.7);
        let mut s = 1.0;
        for _ in 0..30 {
            s = step_user(s, 1);
        }
        assert_eq!(s, 2.0);
    }

    #[test]
    fn effective_multiplies_auto_by_user() {
        assert!((effective(1920.0, 1.2) - 1.8).abs() < 1e-6);
    }

    #[test]
    fn content_column_centres_only_when_wider_than_the_cap() {
        assert_eq!(side_margin(1000.0, MAX_CONTENT), 0.0);
        assert_eq!(side_margin(1640.0, MAX_CONTENT), 200.0);
    }
}
