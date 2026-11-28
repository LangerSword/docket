# Hermes TUI study

Target: `/home/lakshaya/.hermes/hermes-agent/ui-tui/dist`
SHA-256: `a16f2481edc58076e51098162c65692f0abbbc7cca4ca944ef66784bb21bce17`
REA evidence: `ev_7bec2b5b67e448f06957ceee135a7e6bc32cbaeee89c53e16e9a78bdc835dd10`

## What REA observed

REA parsed the shipped JavaScript tree as static evidence:

- 591 modules, 531,803 AST nodes, 799 findings.
- JavaScript was never executed.
- A 4 GB retry returned a partial semantic graph; an 8 GB retry was killed with
  SIGKILL during the semantic phase. Full bundle coverage is not available from
  this analyzer run. Theme and layout values below were checked against the
  corresponding source files and are not presented as runtime observations.

## Theme seeds

Hermes has a dark navy identity and a separate light-terminal identity.

| Role | Dark | Light |
| --- | --- | --- |
| canvas | `#101014` | `#ffffff` |
| surface | `#1a1a2e` | `#ffffff` |
| text / prompt | `#FFF8DC` | `#3D2F13` |
| primary | `#FFD700` | `#867000` |
| accent | `#FFBF00` | `#956E00` |
| border | `#CD7F32` | `#A56628` |
| error | `#ef5350` | `#C14240` |
| ok | `#4caf50` | `#367E39` |
| warn | `#ffa726` | `#956115` |
| active row | `#333355` | derived |
| selection | `#3a3a55` | derived |

The source derives muted, label, status and completion tones from these seeds
and runs them through a contrast guard against the real background. It does not
paint a light paper card inside a dark terminal; the surface is a darker navy
than the canvas.

## Layout and interaction

- A one-line status rule is the persistent state surface. It pins status, model
  and context, then drops lower-priority tail segments as width shrinks. It does
  not hide the status to make room for a wall of keys.
- The composer is the primary input. It stays at the bottom. The user types
  commands; the product does not require memorising a dense key table.
- `?` opens a quick-help overlay with commands and the few hotkeys, not a
  permanent key legend.
- The session switcher is a list with selected-row styling and context hints.
  It uses the same row primitive as completion so selection has one meaning.
- Help, approval, connection and model pickers render as prompt-zone overlays.
  They replace the composer instead of stacking modal boxes over the transcript.
- Large banners are a welcome surface, not the persistent working layout.
- The layout reserves a reading width and collapses non-essential rails before
  squeezing the main text.

## Docket translation

- Copied the dark and light seed palettes into `themeList`.
- Default is `hermes`; `theme hermes`, `theme hermes-light`, `theme paper` and
  `theme high` are commands.
- The working surface is dark navy, with gold selection and bronze rules.
- The decision view is a single reading column at ordinary widths. The record
  rail appears only above 150 columns.
- The composer is the primary interaction. Commands are typed at the bottom:
  `demo`, `open <profile>`, `new`, `check`, `case <id>`, `next`, `prev`,
  `search <text>`, `audit`, `theme`, `ship`, `verify`, `write`, `back`, `help`,
  `quit`.
- Only `enter`, `esc`, `tab` (inside the connection form) and `ctrl+c` remain as
  structural keys.

## Limits

Static analysis does not prove what Hermes renders at runtime. The bundle was
never executed by REA. Contrast ratios for the Docket copy are measured directly
from the copied hex values; the UI still needs a human visual pass in a real
terminal.