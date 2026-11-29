//! One table drives key handling, the help overlay and the command palette,
//! so the three can never disagree about what a shortcut does.

use eframe::egui::{Key, KeyboardShortcut, Modifiers};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Action {
    GoRelease,
    GoLedger,
    GoProfile,
    SaveProfile,
    RunCheck,
    /// Opens the confirmation dialog. A shortcut never ships a release by itself.
    ShipRelease,
    LoadDemo,
    VerifyAll,
    NextTheme,
    FocusFilter,
    Palette,
    Help,
    ZoomIn,
    ZoomOut,
    ZoomReset,
    Fullscreen,
}

pub struct Binding {
    pub action: Action,
    pub shortcut: KeyboardShortcut,
    pub label: &'static str,
}

const CMD: Modifiers = Modifiers::COMMAND;
const CMD_SHIFT: Modifiers = Modifiers {
    command: true,
    shift: true,
    ..Modifiers::NONE
};

/// Shifted bindings come first so `Cmd+Shift+S` is never read as `Cmd+S`.
pub fn bindings() -> Vec<Binding> {
    let b = |action, modifiers, key, label| Binding {
        action,
        shortcut: KeyboardShortcut::new(modifiers, key),
        label,
    };
    vec![
        b(Action::ShipRelease, CMD_SHIFT, Key::S, "Ship release…"),
        b(
            Action::VerifyAll,
            CMD_SHIFT,
            Key::V,
            "Verify every ledger record",
        ),
        b(Action::GoRelease, CMD, Key::Num1, "Go to release"),
        b(Action::GoLedger, CMD, Key::Num2, "Go to ledger"),
        b(Action::GoProfile, CMD, Key::Num3, "Go to profile"),
        b(Action::GoProfile, CMD, Key::Comma, "Open profile"),
        b(Action::SaveProfile, CMD, Key::S, "Save profile"),
        b(Action::RunCheck, CMD, Key::R, "Check release"),
        b(Action::LoadDemo, CMD, Key::D, "Load demo snapshot"),
        b(Action::NextTheme, CMD, Key::T, "Switch theme"),
        b(Action::FocusFilter, CMD, Key::F, "Filter ledger"),
        b(Action::Palette, CMD, Key::K, "Command palette"),
        b(Action::Help, CMD, Key::Slash, "Keyboard shortcuts"),
        b(Action::Help, Modifiers::NONE, Key::F1, "Keyboard shortcuts"),
        b(Action::ZoomIn, CMD, Key::Equals, "Zoom in"),
        b(Action::ZoomIn, CMD, Key::Plus, "Zoom in"),
        b(Action::ZoomOut, CMD, Key::Minus, "Zoom out"),
        b(Action::ZoomReset, CMD, Key::Num0, "Reset zoom"),
        b(
            Action::Fullscreen,
            Modifiers::NONE,
            Key::F11,
            "Toggle fullscreen",
        ),
    ]
}

/// Consume every shortcut pressed this frame, in table order.
pub fn detect(input: &mut eframe::egui::InputState) -> Vec<Action> {
    let mut found = Vec::new();
    for binding in bindings() {
        if input.consume_shortcut(&binding.shortcut) && !found.contains(&binding.action) {
            found.push(binding.action);
        }
    }
    found
}

/// First shortcut bound to `action`, for display next to buttons and in the palette.
pub fn shortcut_for(action: Action) -> Option<KeyboardShortcut> {
    bindings()
        .into_iter()
        .find(|b| b.action == action)
        .map(|b| b.shortcut)
}

#[cfg(test)]
mod tests {
    use super::*;
    use eframe::egui::{Context, Event, RawInput};

    fn press(key: Key, modifiers: Modifiers) -> Vec<Action> {
        let ctx = Context::default();
        let raw = RawInput {
            events: vec![Event::Key {
                key,
                physical_key: Some(key),
                pressed: true,
                repeat: false,
                modifiers,
            }],
            ..Default::default()
        };
        let mut actions = vec![];
        ctx.run_pass(raw, |ctx| actions = ctx.input_mut(detect))
            .drop_without_applying_deltas();
        actions
    }

    #[test]
    fn every_binding_fires_its_own_action_and_nothing_else() {
        for b in bindings() {
            let got = press(b.shortcut.logical_key, b.shortcut.modifiers);
            assert_eq!(got, vec![b.action], "{}", b.label);
        }
    }

    #[test]
    fn shifted_ship_is_not_read_as_a_plain_shortcut() {
        assert_eq!(press(Key::S, CMD_SHIFT), vec![Action::ShipRelease]);
        assert_eq!(
            press(Key::S, CMD),
            vec![Action::SaveProfile],
            "Cmd+S must save, never ship"
        );
        assert!(
            press(Key::R, Modifiers::NONE).is_empty(),
            "bare R must not run a check"
        );
    }

    #[test]
    fn no_two_bindings_share_a_chord() {
        let all = bindings();
        for (i, a) in all.iter().enumerate() {
            for b in &all[i + 1..] {
                assert!(
                    a.shortcut != b.shortcut,
                    "{} and {} collide",
                    a.label,
                    b.label
                );
            }
        }
    }

    #[test]
    fn display_lookup_finds_the_first_binding() {
        assert_eq!(
            shortcut_for(Action::GoProfile).unwrap().logical_key,
            Key::Num3
        );
        assert!(shortcut_for(Action::Help).is_some());
    }
}
