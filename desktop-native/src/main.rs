// Hide the console window on Windows release builds.
#![cfg_attr(
    all(not(debug_assertions), target_os = "windows"),
    windows_subsystem = "windows"
)]

use docket_desktop::app::App;

const HELP: &str = "docket-desktop: the Docket release room as a native window

usage: docket-desktop [--version] [--help]

Environment:
  DOCKET_THEME          dark, light, contrast, midnight, terminal, amber or pixel
  DOCKET_DESKTOP_HOME   keep profiles and the ledger in this directory
  DOCKET_SIZE=WxH       pin the window size

The window opens on the recorded demo release. Press ? inside it for every key.";

/// The window and taskbar icon, decoded from the embedded PNG. A missing or corrupt icon is
/// not worth refusing to start for: the window just opens with the system default.
fn window_icon() -> Option<eframe::egui::IconData> {
    let image = image::load_from_memory(include_bytes!("../assets/icon.png"))
        .ok()?
        .into_rgba8();
    let (width, height) = image.dimensions();
    Some(eframe::egui::IconData {
        rgba: image.into_raw(),
        width,
        height,
    })
}

fn main() -> eframe::Result {
    // Answer these before any window code runs: an installer or a package smoke test calls
    // `docket-desktop --version` on a machine that may have no display at all.
    match std::env::args().nth(1).as_deref() {
        Some("--version" | "-V") => {
            println!("docket-desktop {}", env!("CARGO_PKG_VERSION"));
            return Ok(());
        }
        Some("--help" | "-h") => {
            println!("{HELP}");
            return Ok(());
        }
        Some(other) => {
            eprintln!("docket-desktop: unknown argument {other:?}\n\n{HELP}");
            std::process::exit(2);
        }
        None => {}
    }
    let mut viewport = eframe::egui::ViewportBuilder::default()
        .with_title("Docket")
        .with_app_id("in.langersword.Docket")
        .with_inner_size([1280.0, 820.0])
        .with_min_inner_size([760.0, 520.0]);
    if let Some(icon) = window_icon() {
        viewport = viewport.with_icon(std::sync::Arc::new(icon));
    }
    // DOCKET_SIZE=1400x900 pins the window (used for repeatable screenshots).
    if let Some((w, h)) = std::env::var("DOCKET_SIZE")
        .ok()
        .as_deref()
        .and_then(|s| s.split_once('x'))
        .and_then(|(w, h)| Some((w.parse::<f32>().ok()?, h.parse::<f32>().ok()?)))
    {
        viewport = viewport
            .with_inner_size([w, h])
            .with_min_inner_size([w, h])
            .with_max_inner_size([w, h])
            .with_resizable(false);
    }
    let options = eframe::NativeOptions {
        viewport,
        ..Default::default()
    };
    eframe::run_native("Docket", options, Box::new(|cc| Ok(Box::new(App::new(cc)))))
}
