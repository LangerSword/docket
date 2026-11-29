# UX notes from shipped apps

## 1. Zed (Rust, GPUI): binary string tables only

Target: `~/.local/zed.app/libexec/zed-editor` (ELF64 x86-64, 232,859,912 bytes).
Method: raw byte search of the unmodified binary. Nothing was launched or decompiled.
`rea inspect_binary_layout` returned `provider_unavailable` (needs a caller-supplied pwntools Python),
so there is no REA Evidence ID.

Observed:
- Theme tokens are semantic, not literal colours: `surface.background`, `elevated_surface.background`,
  `element.{background,hover,active,selection_background}`, `ghost_element.{...}`,
  `border.{variant,focused,selected,transparent,disabled}`.
- Typography is split by role (`ui_font_*`, `buffer_font_*`, `buffer_line_height`).
- A `which_key` module shows pending key sequences in a popover.

Not observed (needs a runtime capture, not done): animation timing, scroll feel, frame pacing.

## 2. Hermes Desktop (Electron, TypeScript): source on disk

Target: `~/.hermes/hermes-agent/apps/desktop` (source, commit 3b42157858). REA's own guidance is to read
a complete source tree with normal tools, so this was a source read, not a reverse-engineering run.
Primary source: `DESIGN.md` (the app's own visual and interaction contract) and `AGENTS.md`.

Rules adopted, with the numbers they give:
- **Flat, not boxed.** No card-in-card, group with whitespace and one hairline. (Dark, Light, Midnight.)
- **Hover paints instantly, only the return eases.** Controls use ~100 ms transitions. (`animation_time = 0.1`;
  list rows paint hover and selection in the current frame.)
- **Tooltips wait 200 ms.** (`tooltip_delay = 0.2`.)
- **One cancel gesture does one thing:** close the topmost surface, never everything. (Esc closes one overlay.)
- **A confirm owns its pending, done and close beat, with the error inline;** a flow that cannot be cancelled
  says so. (The ship dialog stays open, shows failures inside, and Esc is ignored while shipping.)
- **Never navigate or move focus because something happened in the background.** (Loading the demo switches
  screens when you ask, not when the result arrives.)
- **One action, one home:** keyboard, palette and buttons invoke the same action. (`App::run`.)
- **Never hardcode shortcut hints;** read them from the binding table. (Help, palette and tooltips do.)
- **Segmented control for small exclusive choices.** (Theme swatches replace the dropdown.)
- **Keep keyboard focus visible; at least 24 px targets.** (Focus rings, 28 px controls.)

Where this app deliberately differs: Hermes' ConfirmDialog opens focused on Confirm. Shipping changes live
flags, so the ship dialog asks for an explicit tick first and Enter does not confirm.

## Applied beyond both

Seven themes with a drawing style each (flat, boxed ASCII, pixel), automatic display scaling,
and state always carried by text as well as colour.
