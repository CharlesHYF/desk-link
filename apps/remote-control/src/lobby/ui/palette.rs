use super::*;

pub(super) const fn hex(c: u32) -> Color32 {
    Color32::from_rgb((c >> 16) as u8, (c >> 8) as u8, c as u8)
}

/// `c` (0xRRGGBB) at opacity `a`, premultiplied.
pub(super) const fn rgba(c: u32, a: f32) -> Color32 {
    Color32::from_rgba_premultiplied(
        (((c >> 16) & 0xff) as f32 * a + 0.5) as u8,
        (((c >> 8) & 0xff) as f32 * a + 0.5) as u8,
        ((c & 0xff) as f32 * a + 0.5) as u8,
        (255.0 * a + 0.5) as u8,
    )
}

/// A neutral overlay at `a`/255, so a button or field looks right on every
/// surface: white over the dark theme, black (fainter) over the light one.
pub(super) fn veil(a: u8) -> Color32 {
    if theme::light() {
        Color32::from_black_alpha((a as f32 * 0.55).round() as u8)
    } else {
        Color32::from_rgba_premultiplied(a, a, a, a)
    }
}

// ---- The two themes ----

/// One theme's colours, after ch-template's `tokens.css`.
#[derive(Clone, Copy)]
pub(super) struct Pal {
    /// The window under the cards.
    pub(super) solid: Color32,
    pub(super) text: Color32,
    pub(super) text2: Color32,
    pub(super) text3: Color32,
    pub(super) card: Color32,
    pub(super) fill: Color32,
    pub(super) fill_hover: Color32,
    pub(super) field: Color32,
    pub(super) stroke: Color32,
    pub(super) stroke_hover: Color32,
    pub(super) sep: Color32,
    /// Menus, toasts and dialogs inside the window.
    pub(super) pop: Color32,
    /// The window dimmed under a dialog.
    pub(super) scrim: Color32,
    pub(super) btn_primary: Color32,
    pub(super) btn_primary_hover: Color32,
    pub(super) on_accent: Color32,
    pub(super) switch_on: Color32,
    pub(super) switch_off: Color32,
    pub(super) green: Color32,
    pub(super) green_tint: Color32,
    pub(super) amber: Color32,
    pub(super) amber_text: Color32,
    pub(super) amber_tint: Color32,
    pub(super) red: Color32,
    pub(super) red_tint: Color32,
    pub(super) danger: Color32,
    /// The dot of a device or relay that is not there.
    pub(super) gone: Color32,
    pub(super) accent: Color32,
    pub(super) accent_text: Color32,
    pub(super) accent_tint: Color32,
    pub(super) accent_tint_hover: Color32,
    /// Around the field that has the focus.
    pub(super) accent_ring: Color32,
}

pub(super) static DARK: Pal = Pal {
    solid: hex(0x0f0f11),
    text: hex(0xf2f2f0),
    text2: hex(0xa7a7ac),
    text3: hex(0x75757c),
    card: hex(0x18181b),
    fill: hex(0x222226),
    fill_hover: hex(0x2d2d33),
    field: hex(0x18181b),
    stroke: hex(0x2a2a30),
    stroke_hover: hex(0x3c3c44),
    sep: hex(0x242429),
    pop: hex(0x1d1d21),
    scrim: rgba(0x000000, 0.60),
    btn_primary: hex(0x0168ef),
    btn_primary_hover: hex(0x2a80f2),
    on_accent: hex(0xffffff),
    switch_on: hex(0x0168ef),
    switch_off: hex(0x3c3c44),
    green: hex(0x22b763),
    green_tint: rgba(0x12a150, 0.20),
    amber: hex(0xd98a00),
    amber_text: hex(0xf0ad3a),
    amber_tint: rgba(0xd98a00, 0.18),
    red: hex(0xe5484d),
    red_tint: rgba(0xe5484d, 0.18),
    danger: hex(0xf07276),
    gone: hex(0x4a4a52),
    accent: hex(0x0168ef),
    accent_text: hex(0x5a9ef8),
    accent_tint: rgba(0x0168ef, 0.20),
    accent_tint_hover: rgba(0x0168ef, 0.30),
    accent_ring: rgba(0x0168ef, 0.40),
};

pub(super) static LIGHT: Pal = Pal {
    solid: hex(0xf6f6f3),
    text: hex(0x18181a),
    text2: hex(0x5f5e5a),
    text3: hex(0x8f8d87),
    card: hex(0xffffff),
    fill: hex(0xf1f0ec),
    fill_hover: hex(0xe6e5e0),
    field: hex(0xffffff),
    stroke: hex(0xe4e3dd),
    stroke_hover: hex(0xcfcdc6),
    sep: hex(0xeeede8),
    pop: hex(0xffffff),
    scrim: rgba(0x101012, 0.42),
    btn_primary: hex(0x0168ef),
    btn_primary_hover: hex(0x0159ce),
    on_accent: hex(0xffffff),
    switch_on: hex(0x0168ef),
    switch_off: hex(0xd8d6cf),
    green: hex(0x12a150),
    green_tint: rgba(0x12a150, 0.12),
    amber: hex(0xd98a00),
    amber_text: hex(0xa66a00),
    amber_tint: rgba(0xd98a00, 0.12),
    red: hex(0xe5484d),
    red_tint: rgba(0xe5484d, 0.10),
    danger: hex(0xd6393f),
    gone: hex(0xcfcdc6),
    accent: hex(0x0168ef),
    accent_text: hex(0x0168ef),
    accent_tint: rgba(0x0168ef, 0.12),
    accent_tint_hover: rgba(0x0168ef, 0.20),
    accent_ring: rgba(0x0168ef, 0.28),
};

pub(super) fn pal() -> Pal {
    if theme::light() { LIGHT } else { DARK }
}

/// The shadows under cards, under menus and under dialogs, each of two layers.
pub(super) fn shadow_small() -> [WShadow; 2] {
    let (near, close) = if theme::light() { (0.06, 0.03) } else { (0.40, 0.0) };
    [WShadow::outer(0.0, 1.0, 2.0, 0.0, shade(near)), WShadow::outer(0.0, 1.0, 1.0, 0.0, shade(close))]
}

pub(super) fn shadow_medium() -> [WShadow; 2] {
    let (far, near) = if theme::light() { (0.10, 0.04) } else { (0.50, 0.30) };
    [WShadow::outer(0.0, 6.0, 16.0, -4.0, shade(far)), WShadow::outer(0.0, 2.0, 4.0, 0.0, shade(near))]
}

pub(super) fn shadow_large() -> [WShadow; 2] {
    let (far, near) = if theme::light() { (0.24, 0.10) } else { (0.70, 0.50) };
    [WShadow::outer(0.0, 24.0, 48.0, -12.0, shade(far)), WShadow::outer(0.0, 8.0, 16.0, -8.0, shade(near))]
}

fn shade(alpha: f32) -> Color32 {
    rgba(if theme::light() { 0x14140f } else { 0x000000 }, alpha)
}

/// A card's 1px border.
pub(super) fn rim(p: &egui::Painter, rect: Rect, radius: f32) {
    p.rect_stroke(rect, radius, Stroke::new(1.0, pal().stroke), StrokeKind::Inside);
}

/// Corners: small controls, fields and menus, cards (`--ch-radius-sm`, `--ch-radius`, `-lg`).
pub(super) const CONTROL_RADIUS: u8 = 8;
pub(super) const FIELD_RADIUS: f32 = 12.0;
pub(super) const CARD_RADIUS: f32 = 17.0;
/// How long a toast stays, and one with 撤回.
pub(super) const TOAST_LIFE: f32 = 4.8;
pub(super) const TOAST_UNDO_LIFE: f32 = 6.5;
/// The toast's way in (`island`), and how long it shrinks away before it
/// is taken out.
pub(super) const TOAST_IN: f32 = 0.6;
pub(super) const TOAST_OUT: f32 = 0.19;
/// The toasts at most on screen; a newer one pushes out the oldest.
pub(super) const TOASTS_MAX: usize = 3;
/// Width of a popup menu's lines (`.menu`: 216 wide, padded 6).
pub(super) const MENU_WIDTH: f32 = 204.0;
/// A device card, and where its text starts (past the picture: 12 + 36 + 11).
pub(super) const ROW_HEIGHT: f32 = 62.0;
pub(super) const ROW_TEXT: f32 = 59.0;
/// The device cards' grid: columns at least this wide, this far apart.
pub(super) const DEV_CARD_MIN: f32 = 268.0;
pub(super) const DEV_GAP: f32 = 8.0;
/// Corners of a device card.
pub(super) const DEV_RADIUS: f32 = 14.0;

/// The font families besides egui's own.
pub(super) const BOLD: &str = "bold";
pub(super) const CHROME_LATIN: &str = "latin";

/// egui draws its own text; `default_fonts` is disabled to keep the binary
/// lean, so we load system fonts directly (Microsoft YaHei, Consolas).
#[cfg(windows)]
fn system_fonts() -> egui::FontDefinitions {
    let mut fonts = egui::FontDefinitions::default();
    let read = |paths: &[&str]| paths.iter().find_map(|p| std::fs::read(p).ok());
    if let Some(bytes) = read(&[
        r"C:\Windows\Fonts\msyh.ttc",
        r"C:\Windows\Fonts\msyh.ttf",
        r"C:\Windows\Fonts\simsun.ttc",
        r"C:\Windows\Fonts\segoeui.ttf",
    ]) {
        fonts.font_data.insert("cjk".into(), Arc::new(FontData::from_owned(bytes)));
        fonts.families.entry(FontFamily::Proportional).or_default().insert(0, "cjk".into());
    }
    if let Some(bytes) = read(&[r"C:\Windows\Fonts\consola.ttf", r"C:\Windows\Fonts\lucon.ttf"]) {
        fonts.font_data.insert("mono".into(), Arc::new(FontData::from_owned(bytes)));
        fonts.families.entry(FontFamily::Monospace).or_default().insert(0, "mono".into());
    }
    if fonts.font_data.contains_key("cjk") {
        fonts.families.entry(FontFamily::Monospace).or_default().push("cjk".into());
    }
    let regular = fonts.families.get(&FontFamily::Proportional).cloned().unwrap_or_default();
    let mut bold = Vec::new();
    if let Some(bytes) = read(&[r"C:\Windows\Fonts\msyhbd.ttc", r"C:\Windows\Fonts\msyhbd.ttf"]) {
        fonts.font_data.insert("cjk-bold".into(), Arc::new(FontData::from_owned(bytes)));
        bold.push("cjk-bold".to_string());
    }
    bold.extend(regular.iter().cloned());
    fonts.families.insert(FontFamily::Name(BOLD.into()), bold);
    // Segoe UI for the title bar's Latin title, as the demo has it.
    let mut latin = Vec::new();
    if let Some(bytes) = read(&[r"C:\Windows\Fonts\segoeui.ttf"]) {
        fonts.font_data.insert("segoe".into(), Arc::new(FontData::from_owned(bytes)));
        latin.push("segoe".to_string());
    }
    latin.extend(regular);
    fonts.families.insert(FontFamily::Name(CHROME_LATIN.into()), latin);
    fonts
}

/// San Francisco, and Hiragino Sans GB for Chinese (PingFang is no file one
/// can read).
#[cfg(target_os = "macos")]
fn system_fonts() -> egui::FontDefinitions {
    use egui::epaint::text::{FontTweak, VariationCoords};
    let mut fonts = egui::FontDefinitions::default();
    let mut add = |name: &str, path: &str, index: u32, tweak: FontTweak| {
        if let Ok(bytes) = std::fs::read(path) {
            let data = FontData { font: bytes.into(), index, tweak };
            fonts.font_data.insert(name.into(), Arc::new(data));
        }
    };
    let latin = "/System/Library/Fonts/SFNS.ttf";
    let chinese = "/System/Library/Fonts/Hiragino Sans GB.ttc";
    let semibold = FontTweak { coords: VariationCoords::new([(b"wght", 600.0)]), ..Default::default() };
    // Its line height has half an em of gap below: put both on one baseline.
    let lowered = FontTweak { y_offset_factor: 0.248, ..Default::default() };
    add("latin", latin, 0, FontTweak::default());
    add("latin-bold", latin, 0, semibold);
    add("cjk", chinese, 0, lowered.clone());
    add("cjk-bold", chinese, 2, lowered);
    add("mono", "/System/Library/Fonts/Menlo.ttc", 0, FontTweak::default());
    let families = [
        (FontFamily::Proportional, ["latin", "cjk"]),
        (FontFamily::Name(CHROME_LATIN.into()), ["latin", "cjk"]),
        (FontFamily::Name(BOLD.into()), ["latin-bold", "cjk-bold"]),
        (FontFamily::Monospace, ["mono", "cjk"]),
    ];
    for (family, names) in families {
        let present = names.into_iter().filter(|name| fonts.font_data.contains_key(*name)).map(String::from).collect();
        fonts.families.insert(family, present);
    }
    fonts
}

pub(in crate::lobby) fn setup(ctx: &egui::Context) {
    ctx.set_fonts(system_fonts());
    apply_theme(ctx);
    // winit emits 1.0 LineDelta per wheel notch regardless of Windows' scroll-lines
    // setting, and egui's 40pt default is ~2.5x slower than native Windows scrolling.
    #[allow(unused_mut)]
    let mut lines: u32 = 3;
    // SAFETY: `lines` is a valid out-pointer for a `u32` as required by `SPI_GETWHEELSCROLLLINES`.
    #[cfg(windows)]
    let ok = unsafe {
        SystemParametersInfoW(
            SPI_GETWHEELSCROLLLINES,
            0,
            Some((&raw mut lines).cast()),
            SYSTEM_PARAMETERS_INFO_UPDATE_FLAGS(0),
        )
    };
    #[cfg(windows)]
    if ok.is_err() {
        lines = 3;
    }
    let speed = if lines == u32::MAX { 400.0 } else { (lines as f32) * 36.0 };
    ctx.options_mut(|o| o.input_options.line_scroll_speed = speed);
}

/// The egui style in the app theme Windows uses now; again when it changes.
pub(super) fn apply_theme(ctx: &egui::Context) {
    let light = theme::light();
    let which = if light { egui::Theme::Light } else { egui::Theme::Dark };
    ctx.set_theme(which);
    let c = pal();
    let mut v = if light { egui::Visuals::light() } else { egui::Visuals::dark() };
    v.panel_fill = Color32::TRANSPARENT;
    v.window_fill = c.pop;
    v.window_stroke = Stroke::new(1.0, c.stroke);
    v.window_corner_radius = CornerRadius::same(FIELD_RADIUS as u8);
    v.menu_corner_radius = CornerRadius::same(FIELD_RADIUS as u8);
    let shadow = Shadow { offset: [0, 4], blur: 14, spread: 0, color: shade(if light { 0.10 } else { 0.45 }) };
    v.window_shadow = shadow;
    v.popup_shadow = shadow;
    v.extreme_bg_color = c.field;
    v.text_edit_bg_color = Some(c.field);
    v.faint_bg_color = veil(6);
    v.selection.bg_fill = c.accent_tint_hover;
    // Also the outline of the text field that has the focus.
    v.selection.stroke = Stroke::new(1.0, c.accent);
    v.override_text_color = Some(c.text);
    let w = &mut v.widgets;
    w.noninteractive.bg_fill = v.panel_fill;
    w.noninteractive.weak_bg_fill = v.panel_fill;
    w.noninteractive.bg_stroke = Stroke::new(1.0, veil(18));
    w.noninteractive.corner_radius = CornerRadius::same(CONTROL_RADIUS);
    for (state, fill, stroke) in
        [(&mut w.inactive, 16, 16), (&mut w.hovered, 26, 30), (&mut w.active, 10, 18), (&mut w.open, 26, 30)]
    {
        state.weak_bg_fill = veil(fill);
        state.bg_fill = veil(fill + 10);
        state.bg_stroke = Stroke::new(1.0, veil(stroke));
        state.fg_stroke = Stroke::new(1.5, c.text);
        state.corner_radius = CornerRadius::same(CONTROL_RADIUS);
        state.expansion = 0.0;
    }
    ctx.style_mut_of(which, |s| {
        s.visuals = v;
        s.spacing.item_spacing = Vec2::new(10.0, 8.0);
        s.spacing.button_padding = Vec2::new(12.0, 6.0);
        s.spacing.menu_margin = Margin::same(6);
        s.interaction.tooltip_delay = 0.35;
        // Win11-style floating scrollbar: thin at rest, widens smoothly on hover/drag.
        s.spacing.scroll = egui::style::ScrollStyle {
            floating: true,
            bar_width: 8.0,
            floating_width: 3.0,
            floating_allocated_width: 0.0,
            bar_inner_margin: 2.0,
            bar_outer_margin: 3.0,
            handle_min_length: 28.0,
            ..egui::style::ScrollStyle::floating()
        };
        s.text_styles.insert(egui::TextStyle::Body, FontId::proportional(14.0));
        s.text_styles.insert(egui::TextStyle::Button, FontId::proportional(14.0));
    });
}

pub(super) fn bold(size: f32) -> FontId {
    FontId::new(size, FontFamily::Name(BOLD.into()))
}

pub(super) fn font(size: f32) -> FontId {
    FontId::proportional(size)
}

/// Draws the icon `c`, centred on `at`.
pub(super) fn glyph(p: &egui::Painter, at: Pos2, c: char, size: f32, color: Color32) {
    // An icon's lines fill its canvas less than a font's glyph fills its size.
    paint_icon(p, at, c, 1.15 * size, color, 0.0);
}

/// `text` on one line of at most `width`, cut with "…".
pub(super) fn one_line(ui: &egui::Ui, text: &str, font: FontId, color: Color32, width: f32) -> Arc<Galley> {
    let mut job = LayoutJob::simple_singleline(text.to_string(), font, color);
    job.wrap.max_width = width.max(1.0);
    job.wrap.max_rows = 1;
    job.wrap.break_anywhere = true;
    ui.painter().layout_job(job)
}

/// A turning ring, for something going on (`.spin`): a faint ring with a
/// quarter of it in `color`, once round in 0.7 s.
pub(super) fn spin(ui: &egui::Ui, at: Pos2, r: f32, width: f32, color: Color32) {
    w_spin(ui.painter(), at, r, width, color);
}

/// [`spin`] on a painter of its own (one that is faded, say).
pub(super) fn w_spin(p: &egui::Painter, at: Pos2, r: f32, width: f32, color: Color32) {
    p.circle_stroke(at, r, Stroke::new(width, pal().accent_tint_hover));
    let start = p.ctx().input(|i| i.time) as f32 * std::f32::consts::TAU / 0.7;
    let points = (0..=12)
        .map(|k| {
            let a = start + k as f32 / 12.0 * std::f32::consts::FRAC_PI_2;
            at + r * vec2(a.cos(), a.sin())
        })
        .collect();
    p.add(egui::Shape::line(points, Stroke::new(width, color)));
    p.ctx().request_repaint_after(Duration::from_millis(16));
}
