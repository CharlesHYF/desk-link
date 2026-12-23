use super::*;

/// What every popup menu does once a frame, from its first line: the wide
/// part of its shadow (the popup shadow is the near part only: a wide blur
/// breaks on a small tooltip), and the way it opens (from 96 % and 6 points
/// up, out of its top right corner; out of the bottom when it opened upwards).
pub(super) fn chrome_menu_motion(ui: &egui::Ui) {
    let ctx = ui.ctx();
    let layer = ui.layer_id();
    let key = Id::new(("chrome-menu", layer.id));
    let pass = ctx.cumulative_pass_nr();
    if ctx.data(|d| d.get_temp::<u64>(key)) == Some(pass) {
        return;
    }
    ctx.data_mut(|d| d.insert_temp(key, pass));
    let Some(st) = egui::AreaState::load(ctx, layer.id) else { return };
    let frame = if st.size.is_some() { st.rect() } else { ui.max_rect().expand(6.0) };
    let t = st.last_became_visible_at.map_or(1.0, |t0| ((ctx.input(|i| i.time) - t0) / 0.28) as f32);
    let t = if theme::is_motion_reduced() { 1.0 } else { t };
    let p = chrome_ease_out(t.clamp(0.0, 1.0));
    // Under every foreground layer, so under the menu.
    let below = egui::LayerId::new(Order::Middle, Id::new(("chrome-menu-shade", layer.id)));
    ctx.layer_painter(below).add(w_shadows(frame, FIELD_RADIUS, shadow_medium(), p));
    if t >= 1.0 {
        ctx.set_transform_layer(layer, egui::emath::TSTransform::IDENTITY);
        ctx.set_transform_layer(below, egui::emath::TSTransform::IDENTITY);
        return;
    }
    ctx.request_repaint();
    let up = ctx.input(|i| i.pointer.press_origin()).is_some_and(|o| frame.bottom() <= o.y + 1.0);
    let origin = if up { frame.right_bottom() } else { frame.right_top() };
    let s = 0.96 + 0.04 * p;
    let dy = if up { 6.0 } else { -6.0 } * (1.0 - p);
    let lift = egui::emath::TSTransform::new(origin.to_vec2() * (1.0 - s) + vec2(0.0, dy), s);
    ctx.set_transform_layer(layer, lift);
    ctx.set_transform_layer(below, lift);
}

/// A dialog (`.ch-modal`) `width` wide in the middle of the dimmed window; it
/// rises into place. True when the dimmed part was clicked.
pub(super) fn chrome_dialog(ctx: &egui::Context, id: &str, width: f32, add: impl FnOnce(&mut egui::Ui)) -> bool {
    let screen = ctx.content_rect();
    let now = ctx.input(|i| i.time);
    let shown_for = |id: Id| {
        let since = egui::AreaState::load(ctx, id).and_then(|s| s.last_became_visible_at).map_or(0.0, |t| (now - t) as f32);
        if theme::is_motion_reduced() { 1.0 } else { (since / 0.46).min(1.0) }
    };
    let c = pal();
    let veil = Id::new((id, "veil"));
    let fade = chrome_ease_demo((shown_for(veil) * 1.6).min(1.0));
    let mut outside = false;
    egui::Area::new(veil).order(Order::Foreground).fixed_pos(screen.min).fade_in(false).show(ctx, |ui| {
        let (rect, response) = ui.allocate_exact_size(screen.size(), Sense::click());
        ui.painter().rect_filled(rect, 0.0, c.scrim.gamma_multiply(fade));
        outside = response.clicked();
    });
    let panel = Id::new((id, "panel"));
    let progress = shown_for(panel);
    let p = chrome_spring(progress);
    if progress < 1.0 {
        ctx.request_repaint();
    }
    let width = width.min(screen.width() * 0.92);
    let shown = egui::Area::new(panel).order(Order::Tooltip).anchor(Align2::CENTER_CENTER, Vec2::ZERO).fade_in(false).show(ctx, |ui| {
        ui.set_opacity(p.clamp(0.0, 1.0));
        let under = ui.painter().add(egui::Shape::Noop);
        let frame = Frame::new().inner_margin(24).show(ui, |ui| {
            ui.set_width(width - 48.0);
            add(ui);
        });
        let rect = frame.response.rect;
        let fill = egui::epaint::RectShape::new(rect, CARD_RADIUS, c.pop, Stroke::new(1.0, c.stroke), StrokeKind::Inside);
        ui.painter().set(under, egui::Shape::Vec(vec![w_shadows(rect, CARD_RADIUS, shadow_large(), 1.0), fill.into()]));
    });
    let s = 0.96 + 0.04 * p;
    let lift = if progress >= 1.0 {
        egui::emath::TSTransform::IDENTITY
    } else {
        egui::emath::TSTransform::new(shown.response.rect.center().to_vec2() * (1.0 - s) + vec2(0.0, 12.0 * (1.0 - p)), s)
    };
    ctx.set_transform_layer(shown.response.layer_id, lift);
    outside
}

// ---- The window's shell: title bar, motion curves, small painting helpers ----

/// CSS `cubic-bezier(x1, y1, x2, y2)` at progress `t` (0..1); the result
/// may pass 1 for the springy curves.
pub(super) fn chrome_bezier(x1: f32, y1: f32, x2: f32, y2: f32, t: f32) -> f32 {
    if t <= 0.0 {
        return 0.0;
    }
    if t >= 1.0 {
        return 1.0;
    }
    let bez = |a: f32, b: f32, s: f32| 3.0 * a * s * (1.0 - s) * (1.0 - s) + 3.0 * b * s * s * (1.0 - s) + s * s * s;
    // Solve x(s) = t by Newton, then bisection where the slope is flat.
    let mut s = t;
    for _ in 0..8 {
        let x = bez(x1, x2, s) - t;
        let dx = 3.0 * x1 * (1.0 - s) * (1.0 - s) + 6.0 * (x2 - x1) * s * (1.0 - s) + 3.0 * (1.0 - x2) * s * s;
        if x.abs() < 1e-5 {
            return bez(y1, y2, s);
        }
        if dx.abs() < 1e-6 {
            break;
        }
        s = (s - x / dx).clamp(0.0, 1.0);
    }
    let (mut lo, mut hi) = (0.0f32, 1.0f32);
    s = t;
    for _ in 0..24 {
        let x = bez(x1, x2, s);
        if (x - t).abs() < 1e-5 {
            break;
        }
        if x < t {
            lo = s;
        } else {
            hi = s;
        }
        s = 0.5 * (lo + hi);
    }
    bez(y1, y2, s)
}

/// CSS `ease`.
pub(super) fn chrome_ease(t: f32) -> f32 {
    chrome_bezier(0.25, 0.1, 0.25, 1.0, t)
}
/// ch-template's `--ch-ease`, `--ch-spring` and `--ch-ease-out`.
pub(super) fn chrome_ease_demo(t: f32) -> f32 {
    chrome_bezier(0.32, 0.72, 0.0, 1.0, t)
}
pub(super) fn chrome_spring(t: f32) -> f32 {
    chrome_bezier(0.34, 1.25, 0.64, 1.0, t)
}
pub(super) fn chrome_ease_out(t: f32) -> f32 {
    chrome_bezier(0.16, 1.0, 0.3, 1.0, t)
}
/// A CSS transition: the value heads for `target` over `dur` seconds along
/// `ease`, from wherever it is when the target changes.
#[derive(Clone, Copy)]
pub(super) struct ChromeTween {
    pub(super) from: f32,
    pub(super) to: f32,
    pub(super) t0: f64,
    pub(super) dur: f32,
    pub(super) ease: fn(f32) -> f32,
}

impl ChromeTween {
    pub(super) fn at(&self, now: f64) -> f32 {
        let p = ((now - self.t0) as f32 / self.dur.max(1e-3)).clamp(0.0, 1.0);
        self.from + (self.to - self.from) * (self.ease)(p)
    }
}

pub(super) fn chrome_tween(ctx: &egui::Context, id: Id, target: f32, dur: f32, ease: fn(f32) -> f32) -> f32 {
    let now = ctx.input(|i| i.time);
    if theme::is_motion_reduced() {
        ctx.data_mut(|d| d.insert_temp(id, ChromeTween { from: target, to: target, t0: now - 1.0, dur: 1.0, ease }));
        return target;
    }
    let old = ctx.data_mut(|d| d.get_temp::<ChromeTween>(id));
    let tw = match old {
        Some(tw) if tw.to == target => tw,
        Some(tw) => ChromeTween { from: tw.at(now), to: target, t0: now, dur, ease },
        None => ChromeTween { from: target, to: target, t0: now - dur as f64, dur, ease },
    };
    if old.is_none_or(|o| o.to != target) {
        ctx.data_mut(|d| d.insert_temp(id, tw));
    }
    if now < tw.t0 + tw.dur as f64 {
        ctx.request_repaint();
    }
    tw.at(now)
}

/// `:active { transform: scale(.97) }`: quick in, springing back out.
pub(super) fn chrome_press(ctx: &egui::Context, id: Id, down: bool) -> f32 {
    chrome_tween(ctx, id.with("chrome-press"), if down { 0.97 } else { 1.0 }, if down { 0.1 } else { 0.4 }, chrome_spring)
}

/// Scales what is painted by `s` about `c`.
pub(super) fn chrome_scale_about(c: Pos2, s: f32) -> egui::emath::TSTransform {
    egui::emath::TSTransform::new(c.to_vec2() * (1.0 - s), s)
}

/// A status dot (`.pdot`), 7 points, with `box-shadow: 0 0 6px` in its
/// colour: a soft ring fading out over 6 points.
pub(super) fn chrome_dot(p: &egui::Painter, at: Pos2, color: Color32, glow: bool) {
    if glow {
        let rings = [(3.5, 0.42), (5.0, 0.22), (6.5, 0.09), (8.0, 0.03), (9.5, 0.0)];
        let n = 32;
        let mut mesh = egui::Mesh::default();
        for (k, (r, a)) in rings.iter().enumerate() {
            for i in 0..n {
                let ang = i as f32 / n as f32 * std::f32::consts::TAU;
                mesh.colored_vertex(at + vec2(ang.cos(), ang.sin()) * *r, color.gamma_multiply(*a));
            }
            if k > 0 {
                let (b0, b1) = ((k as u32 - 1) * n, k as u32 * n);
                for i in 0..n {
                    let j = (i + 1) % n;
                    mesh.add_triangle(b0 + i, b0 + j, b1 + i);
                    mesh.add_triangle(b0 + j, b1 + j, b1 + i);
                }
            }
        }
        p.add(mesh);
    }
    p.circle_filled(at, 3.5, color);
}

/// Under the side pane's page shown: when the page changes it glides to the
/// new line (`.ch-sidebar__indicator`).
pub(super) fn chrome_nav_ind(ui: &egui::Ui, slot: egui::layers::ShapeIdx, on: Rect) {
    let y = chrome_tween(ui.ctx(), Id::new("chrome-nav-ind"), on.top(), 0.46, chrome_spring);
    let rect = Rect::from_min_size(pos2(on.left(), y), on.size());
    ui.painter().set(slot, egui::Shape::rect_filled(rect, CONTROL_RADIUS, pal().accent_tint));
}

/// The page's scroll bar (`.sbar-track`): a thin thumb at the right edge,
/// shown while the page scrolls and gone 1.5 s after, wider and lit under
/// the pointer. Drag the thumb, or press the track to glide there. `kick`:
/// show it now (a new page).
pub(super) fn chrome_scrollbar(ui: &mut egui::Ui, out: &egui::scroll_area::ScrollAreaOutput<()>, kick: bool) {
    #[derive(Clone, Copy)]
    struct Bar {
        kicked: Option<f64>,
        offset: f32,
        drag: Option<(f32, f32)>,
        glide: Option<(f32, f32, f64)>,
    }
    let ctx = ui.ctx().clone();
    let id = out.id.with("chrome-bar");
    let now = ctx.input(|i| i.time);
    let offset = out.state.offset.y;
    let mut bar = ctx.data_mut(|d| d.get_temp::<Bar>(id)).unwrap_or(Bar { kicked: None, offset, drag: None, glide: None });
    let view = out.inner_rect;
    let max = (out.content_size.y - view.height()).max(0.0);
    let visible = out.content_size.y > view.height() + 1.0;
    let wheel = ui.rect_contains_pointer(view) && ctx.input(|i| i.smooth_scroll_delta.y != 0.0);
    if kick || wheel || (offset - bar.offset).abs() > 0.5 {
        bar.kicked = Some(now);
    }
    bar.offset = offset;
    let track = Rect::from_min_max(pos2(view.right() - 15.0, view.top() + 8.0), pos2(view.right() - 3.0, view.bottom() - 8.0));
    let h = (view.height() / out.content_size.y.max(1.0) * track.height()).max(28.0);
    let y = if max > 0.0 { offset / max * (track.height() - h) } else { 0.0 };
    let mut lit = false;
    if visible {
        let r = ui.interact(track, id, Sense::click_and_drag());
        let r = if bar.drag.is_some() { r.on_hover_cursor(egui::CursorIcon::Grabbing) } else { r };
        lit = r.hovered() || bar.drag.is_some();
        let thumb = Rect::from_min_max(pos2(track.left(), track.top() + y), pos2(track.right(), track.top() + y + h));
        if let Some(at) = ctx.input(|i| i.pointer.press_origin()).filter(|_| r.hovered() && ctx.input(|i| i.pointer.primary_pressed())) {
            if thumb.contains(at) {
                bar.drag = Some((at.y, offset));
                bar.glide = None;
            } else {
                let to = ((at.y - track.top()) / track.height()).clamp(0.0, 1.0) * max;
                bar.glide = Some((offset, to, now));
            }
            bar.kicked = Some(now);
        }
    }
    if !ctx.input(|i| i.pointer.primary_down()) {
        bar.drag = None;
    }
    let mut set = None;
    if let (Some((y0, o0)), Some(at)) = (bar.drag, ctx.input(|i| i.pointer.interact_pos())) {
        set = Some(o0 + (at.y - y0) * max / (track.height() - h).max(1.0));
    }
    if let Some((from, to, t0)) = bar.glide {
        let k = ((now - t0) / 0.4) as f32;
        if k >= 1.0 {
            set = Some(to);
            bar.glide = None;
        } else {
            set = Some(from + (to - from) * chrome_ease(k));
        }
    }
    if let Some(y) = set
        && let Some(mut st) = egui::scroll_area::State::load(&ctx, out.id)
    {
        st.offset.y = y.clamp(0.0, max);
        st.store(&ctx, out.id);
        ctx.request_repaint();
    }
    let idle = bar.kicked.is_some_and(|k| now - k > 1.5) && bar.drag.is_none();
    if let Some(k) = bar.kicked.filter(|_| !idle) {
        ctx.request_repaint_after(Duration::from_secs_f64((1.5 - (now - k)).max(0.0) + 0.01));
    }
    ctx.data_mut(|d| d.insert_temp(id, bar));
    let op = chrome_tween(&ctx, id.with("op"), (visible && (!idle || lit)) as u8 as f32, 0.3, chrome_ease);
    let bg = chrome_tween(&ctx, id.with("bg"), lit as u8 as f32, 0.2, chrome_ease);
    let w = chrome_tween(&ctx, id.with("w"), if lit { 6.0 } else { 4.0 }, 0.2, chrome_spring);
    let tone = chrome_tween(&ctx, id.with("tone"), lit as u8 as f32, 0.2, chrome_ease);
    if op > 0.0 && visible {
        let p = ui.painter();
        if bg > 0.0 {
            p.rect_filled(track, 6.0, pal().fill.gamma_multiply(bg * op));
        }
        let thumb = Rect::from_min_max(pos2(track.right() - 3.0 - w, track.top() + y), pos2(track.right() - 3.0, track.top() + y + h));
        p.rect_filled(thumb, w / 2.0, pal().text3.lerp_to_gamma(pal().text2, tone).gamma_multiply(op));
    }
}

/// A toast's icon and its colour.
pub(super) fn chrome_toast_tone(t: Tone) -> (char, Color32) {
    let c = pal();
    match t {
        Tone::Ok => (ic::OK, c.green),
        Tone::Info => (ic::INFO, c.accent_text),
        Tone::Warn => (ic::WARN, c.amber),
        Tone::Err => (ic::ERR, c.red),
    }
}

/// A toast's close button, 24 square, bare at rest and softly lit on hover.
pub(super) fn chrome_toast_close(ui: &mut egui::Ui) -> egui::Response {
    let (rect, r) = ui.allocate_exact_size(Vec2::splat(24.0), Sense::click());
    r.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, tr("关闭", "Close")));
    let ctx = ui.ctx().clone();
    let hot = chrome_tween(&ctx, r.id.with("bg"), r.hovered() as u8 as f32, 0.2, chrome_ease_demo);
    let press = chrome_press_btn(&ctx, r.id, r.is_pointer_button_down_on());
    let c = pal();
    ui.with_visual_transform(chrome_scale_about(rect.center(), press), |ui| {
        let p = ui.painter();
        if hot > 0.0 {
            p.rect_filled(rect, CONTROL_RADIUS, c.fill.gamma_multiply(hot));
        }
        paint_icon(p, rect.center(), ic::CLOSE, 14.0, c.text3.lerp_to_gamma(c.text, hot), 0.0);
    });
    r.on_hover_cursor(egui::CursorIcon::PointingHand)
}

/// `button:active { transform: scale(.96) }`.
pub(super) fn chrome_press_btn(ctx: &egui::Context, id: Id, down: bool) -> f32 {
    chrome_tween(ctx, id.with("chrome-press"), if down { 0.96 } else { 1.0 }, if down { 0.09 } else { 0.46 }, chrome_spring)
}

/// A card at the foot of the side pane (`.relays`): its title with 管理
/// sliding in while the pointer is on it, then a line per item (a dot, its
/// name, how it is).
pub(super) fn chrome_side_card(ui: &mut egui::Ui, title: &str, lines: &[(Color32, bool, String, String)], name: &str) -> egui::Response {
    let h = 10.0 + 17.4 + 4.0 + 22.0 * lines.len() as f32 + 8.0;
    let (card, r) = ui.allocate_exact_size(vec2(ui.available_width(), h), Sense::click());
    r.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, name));
    let ctx = ui.ctx().clone();
    let hot = r.hovered();
    let bg = chrome_tween(&ctx, r.id.with("bg"), hot as u8 as f32, 0.2, chrome_ease);
    let go_a = chrome_tween(&ctx, r.id.with("go-a"), hot as u8 as f32, 0.2, chrome_ease);
    let go_x = chrome_tween(&ctx, r.id.with("go-x"), if hot { 0.0 } else { -4.0 }, 0.3, chrome_spring);
    let press = chrome_press(&ctx, r.id, r.is_pointer_button_down_on());
    ui.with_visual_transform(chrome_scale_about(card.center(), press), |ui| {
        let p = ui.painter();
        let border = Stroke::new(1.0, pal().stroke.lerp_to_gamma(pal().stroke_hover, bg));
        p.rect(card, FIELD_RADIUS, pal().card, border, StrokeKind::Inside);
        let (x0, x1) = (card.left() + 10.0, card.right() - 10.0);
        let hy = card.top() + 10.0 + 8.7;
        p.text(pos2(x0, hy), Align2::LEFT_CENTER, title, font(12.0), pal().text2);
        if go_a > 0.0 {
            p.text(pos2(x1 + go_x, hy), Align2::RIGHT_CENTER, tr("管理", "Manage"), font(11.0), pal().accent_text.gamma_multiply(go_a));
        }
        for (i, (dot, glow, left, right)) in lines.iter().enumerate() {
            let cy = card.top() + 10.0 + 17.4 + 4.0 + 22.0 * i as f32 + 11.0;
            chrome_dot(p, pos2(x0 + 3.5, cy), *dot, *glow);
            let rg = p.layout_no_wrap(right.clone(), font(12.0), pal().text2);
            let rw = rg.size().x;
            p.galley(pos2(x1 - rw, cy - rg.size().y / 2.0), rg, pal().text2);
            let lg = one_line(ui, left, font(12.0), pal().text, x1 - rw - 8.0 - (x0 + 15.0));
            p.galley(pos2(x0 + 15.0, cy - lg.size().y / 2.0), lg, pal().text);
        }
    });
    r.on_hover_cursor(egui::CursorIcon::PointingHand)
}

/// DeskLink's own icon, `size` points square, centred on `at`.
pub(super) fn chrome_app_icon(ui: &egui::Ui, at: Pos2, size: f32) {
    let key = Id::new("chrome-app-icon");
    let ctx = ui.ctx();
    let texture = ctx.data(|d| d.get_temp::<egui::TextureHandle>(key)).unwrap_or_else(|| {
        let handle = ctx.load_texture("app-icon", read_app_icon(), egui::TextureOptions::LINEAR);
        ctx.data_mut(|d| d.insert_temp(key, handle.clone()));
        handle
    });
    let whole = Rect::from_min_max(pos2(0.0, 0.0), pos2(1.0, 1.0));
    ui.painter().image(texture.id(), Rect::from_center_size(at, Vec2::splat(size)), whole, Color32::WHITE);
}

/// The icon's pixels; an empty picture if the file in the program cannot be read.
fn read_app_icon() -> egui::ColorImage {
    let blank = || egui::ColorImage::filled([1, 1], Color32::TRANSPARENT);
    let bytes: &[u8] = include_bytes!("../../../assets/icon-128.png");
    let Ok(mut reader) = png::Decoder::new(std::io::Cursor::new(bytes)).read_info() else { return blank() };
    let mut pixels = vec![0; reader.output_buffer_size()];
    let Ok(info) = reader.next_frame(&mut pixels) else { return blank() };
    if info.color_type != png::ColorType::Rgba || info.bit_depth != png::BitDepth::Eight {
        return blank();
    }
    egui::ColorImage::from_rgba_unmultiplied([info.width as usize, info.height as usize], &pixels[..info.buffer_size()])
}

/// The title bar: it drags the window, and on Windows has the minimize and
/// close buttons. The window has one size, so there is nothing to maximize.
pub(super) fn chrome_titlebar(ui: &mut egui::Ui) {
    let bar = ui.max_rect();
    // macOS: the window's own traffic lights are on the left; the bar moves the window.
    #[cfg(target_os = "macos")]
    {
        let r = ui.interact(bar, Id::new("chrome-drag"), Sense::click_and_drag());
        if r.drag_started_by(egui::PointerButton::Primary) {
            ui.ctx().send_viewport_cmd(egui::ViewportCommand::StartDrag);
        }
    }
    #[cfg(not(target_os = "macos"))]
    {
        let p = ui.painter();
        let hot = host::caption_hot();
        for (i, b) in [host::CaptionBtn::Close, host::CaptionBtn::Min].into_iter().enumerate() {
            let rect = Rect::from_min_max(
                pos2(bar.right() - host::CAPTION_BTN_W * (i + 1) as f32, bar.top()),
                pos2(bar.right() - host::CAPTION_BTN_W * i as f32, bar.bottom()),
            );
            let t = ui.ctx().animate_bool_with_time_and_easing(Id::new(("chrome-cap", i)), hot == Some(b), 0.12, chrome_ease);
            let close = b == host::CaptionBtn::Close;
            let (fill, on) = if close { (hex(0xc42b1c), Color32::WHITE) } else { (pal().fill_hover, pal().text) };
            if t > 0.0 {
                p.rect_filled(rect, 0.0, fill.gamma_multiply(t));
            }
            // Windows 11 caption glyphs (~10pt wide, 1.1pt stroke) matching the viewer toolbar.
            let c = rect.center();
            let s = 4.8;
            let stroke = Stroke::new(1.1, pal().text2.lerp_to_gamma(on, t));
            if close {
                p.line_segment([c + vec2(-s, -s), c + vec2(s, s)], stroke);
                p.line_segment([c + vec2(s, -s), c + vec2(-s, s)], stroke);
            } else {
                p.line_segment([c - vec2(s, 0.0), c + vec2(s, 0.0)], stroke);
            }
        }
    }
}


impl App {
    pub(super) fn left(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        ui.spacing_mut().item_spacing.y = 0.0;
        let (brand, _) = ui.allocate_exact_size(vec2(ui.available_width(), 40.0), Sense::hover());
        chrome_app_icon(ui, pos2(brand.left() + 22.0, brand.center().y), 32.0);
        ui.painter().text(pos2(brand.left() + 46.0, brand.center().y), Align2::LEFT_CENTER, "DeskLink", bold(17.0), pal().text);
        ui.add_space(18.0);

        // The slider goes under the lines, where the page shown is.
        let ind = ui.painter().add(egui::Shape::Noop);
        let asks = snap.devs.iter().filter(|d| d.ask == Ask::In).count();
        let mut on = None;
        for (page, icon, label) in [
            (Page::Assist, ic::ASSIST, tr("远程协助", "Remote Assistance")),
            (Page::Devices, ic::DEVICES, tr("我的设备", "My Devices")),
            (Page::Settings, ic::GEAR, tr("设置", "Settings")),
        ] {
            if snap.host_only && page == Page::Devices && self.page != page && asks == 0 {
                continue;
            }
            let count = (page == Page::Devices && asks > 0).then_some(asks);
            let line = nav(ui, icon, label, self.page == page, count);
            ui.add_space(4.0);
            if self.page == page {
                on = Some(line.rect);
            }
            if line.clicked() {
                self.set_page(page);
            }
        }
        if let Some(rect) = on {
            chrome_nav_ind(ui, ind, rect);
        }

        // At the foot: this computer, over it the relays, then the virtual displays on.
        let relays: Vec<_> = snap.relays.iter().filter(|r| !self.hidden_relay(&r.url)).collect();
        ui.with_layout(Layout::bottom_up(Align::Min), |ui| {
            self.this_computer(ui, snap);
            ui.add_space(8.0);
            if !relays.is_empty() {
                let lines: Vec<_> = relays
                    .iter()
                    .map(|relay| {
                        let (color, glow, state) = match relay.state.as_str() {
                            "home" => (pal().green, true, tr("首选 · 已连接", "Primary · Connected")),
                            "on" => (pal().green, true, tr("已连接", "Connected")),
                            "pdown" => (pal().amber, true, tr("首选不可用", "Primary down")),
                            "down" => (pal().amber, true, tr("未连接", "Not connected")),
                            "fail" => (pal().amber, true, tr("名单同步失败", "List sync failed")),
                            _ => (pal().gone, false, "…"),
                        };
                        (color, glow, short_host(&relay.url), state.to_string())
                    })
                    .collect();
                let r = chrome_side_card(ui, tr("自建中转", "Private Relays"), &lines, tr("管理自建中转", "Manage private relays"));
                if r.on_hover_text(tr("前往设置管理自建中转", "Manage private relays in Settings")).clicked() {
                    self.jump_settings(SettingsTarget::Relays);
                }
                if !snap.vdisplays.is_empty() {
                    ui.add_space(4.0);
                }
            }
            if !snap.vdisplays.is_empty() {
                let lines: Vec<_> = snap
                    .vdisplays
                    .iter()
                    .map(|vd| {
                        let name = if is_en() { format!("Virtual {}", vd.slot) } else { format!("虚拟屏 {}", vd.slot) };
                        (pal().accent_text, true, name, format!("{}×{}", vd.width, vd.height))
                    })
                    .collect();
                let r = chrome_side_card(ui, tr("虚拟屏", "Virtual Displays"), &lines, tr("管理虚拟屏", "Manage virtual displays"));
                if r.on_hover_text(tr("本机当前开启了虚拟屏，点击管理", "Virtual displays are active on this PC — click to manage"))
                    .clicked()
                {
                    self.jump_settings(SettingsTarget::Vdisplay);
                }
            }
        });
    }

    /// This computer at the foot of the side pane: its name and whether it
    /// can be controlled. A click goes to its name in Settings.
    fn this_computer(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let ctx = ui.ctx().clone();
        let (rect, r) = ui.allocate_exact_size(vec2(ui.available_width(), 52.0), Sense::click());
        r.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, tr("修改本机设备名称", "Change this device's name")));
        let hot = chrome_tween(&ctx, r.id.with("bg"), r.hovered() as u8 as f32, 0.18, chrome_ease_demo);
        let c = pal();
        let (dot, state) = if snap.me.is_empty() {
            (c.gone, tr("正在启动", "Starting"))
        } else if !snap.allow_control {
            (c.gone, tr("不允许被控", "Control is off"))
        } else if self.b.trouble().is_some() {
            (c.amber, tr("未连接网络", "Not connected"))
        } else {
            (c.green, tr("可以被控制", "Ready to be controlled"))
        };
        let p = ui.painter();
        p.rect_filled(rect, FIELD_RADIUS, c.fill.gamma_multiply(0.6 + 0.4 * hot));
        let tile = Rect::from_min_size(pos2(rect.left() + 9.0, rect.center().y - 17.0), Vec2::splat(34.0));
        p.rect_filled(tile, CONTROL_RADIUS, c.accent_tint);
        glyph(p, tile.center(), self_form_icon(snap.form), 16.0, c.accent_text);
        let x = tile.right() + 10.0;
        let name = if snap.name.is_empty() { "…" } else { &snap.name };
        let name = one_line(ui, name, bold(13.5), c.text, rect.right() - x - 8.0);
        p.galley(pos2(x, rect.center().y - 9.0 - name.size().y / 2.0), name, c.text);
        chrome_dot(p, pos2(x + 3.5, rect.center().y + 10.0), dot, false);
        p.text(pos2(x + 13.0, rect.center().y + 10.0), Align2::LEFT_CENTER, state, font(11.5), c.text2);
        if r.on_hover_cursor(egui::CursorIcon::PointingHand).clicked() {
            self.jump_settings(SettingsTarget::SelfName);
        }
    }

    /// What is going on now, above the device list; each banner folds away
    /// when it no longer holds.
    pub(super) fn banners(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        // `.banner { margin-bottom: 20px }`.
        const GAP: f32 = 20.0;
        #[cfg(target_os = "macos")]
        self.mac_permission_card(ui, GAP);

        let trouble = self.b.trouble();
        if let Some(t) = &trouble {
            self.cards.trouble = t.clone();
        }
        let text = self.cards.trouble.clone();
        dev_reveal(ui, Id::new("card-trouble"), trouble.is_some(), GAP, |ui| banner(ui, Tint::Blue, Lead::Spin, &text, |_| {}));

        let busy = self.b.busy();
        if let Some(t) = &busy {
            self.cards.busy = t.clone();
        }
        let text = self.cards.busy.clone();
        dev_reveal(ui, Id::new("card-busy"), busy.is_some(), GAP, |ui| banner(ui, Tint::Blue, Lead::Spin, &text, |_| {}));

        if let Some(n) = &snap.hosting {
            self.cards.hosting = match (is_en(), snap.is_hosting_lost) {
                (true, false) => format!("\"{n}\" is controlling this PC"),
                (true, true) => format!("\"{n}\" lost its connection and can come back within a minute"),
                (false, false) => format!("「{n}」正在控制本机"),
                (false, true) => format!("「{n}」的连接断了，一分钟内可以重新连上"),
            };
        }
        let text = self.cards.hosting.clone();
        let b = self.b.clone();
        dev_reveal(ui, Id::new("card-hosting"), snap.hosting.is_some(), GAP, |ui| {
            banner(ui, Tint::Red, Lead::Icon(self_form_icon(snap.form)), &text, |ui| {
                if Btn::new(tr("断开", "Disconnect")).look(Look::Danger).show(ui).clicked() {
                    b.act("disconnect");
                }
            })
        });

        if let Some(n) = &snap.asking {
            self.cards.asking = n.clone();
        }
        let who = self.cards.asking.clone();
        let mut show = false;
        // `.banner.quiet { margin-bottom: 14px }`.
        dev_reveal(ui, Id::new("card-asking"), snap.asking.is_some(), 14.0, |ui| show = dev_quiet_banner(ui, &who));
        if show {
            crate::consent::peek();
        }

        let retired = self.b.retired();
        let other = !retired && self.b.service_other() && !self.update_later;
        let suggest = !retired && !other && snap.suggest.is_some() && snap.hosting.is_none();
        let idle = self.b.busy().is_none();
        dev_reveal(ui, Id::new("card-suggest"), suggest, GAP, |ui| {
            banner(
                ui,
                Tint::Blue,
                Lead::Icon(ic::SERVICE),
                tr("安装后台服务，支持操作管理员窗口、UAC 和锁屏界面", "Install the background service to control admin windows, UAC, and the lock screen"),
                |ui| {
                    if Btn::new(tr("安装", "Install")).icon(ic::SHIELD).look(Look::Primary).enabled(idle).show(ui).clicked() {
                        b.service(true);
                    }
                    if Btn::new(tr("以后", "Later")).look(Look::Ghost).enabled(idle).show(ui).clicked() {
                        b.act("unsuggest");
                    }
                },
            )
        });
        let missing = self.b.service_missing();
        let mut later = false;
        dev_reveal(ui, Id::new("card-update"), other, GAP, |ui| {
            if retired { return; }
            let msg = if missing {
                tr(
                    "后台服务原程序路径无效（可能已被重命名或移动），建议切换至此版本",
                    "The background service cannot find its original executable (renamed or moved) — switch to this one",
                )
            } else {
                tr(
                    "后台服务当前指向其他路径的程序，建议切换至此版本",
                    "The background service points to a different executable — switch to this one",
                )
            };
            banner(
                ui,
                Tint::Blue,
                Lead::Icon(ic::SERVICE),
                msg,
                |ui| {
                    if Btn::new(tr("切换至此版本", "Use This Version"))
                        .icon(ic::SHIELD)
                        .look(Look::Primary)
                        .enabled(idle)
                        .show(ui)
                        .clicked()
                    {
                        b.service(true);
                    }
                    later = Btn::new(tr("以后", "Later")).look(Look::Ghost).show(ui).clicked();
                },
            )
        });
        self.update_later |= later;

    }

    /// The toasts (`.ch-toast`): cards stacked under the title bar, in the
    /// middle of the window, the newest at the bottom. One drops in from
    /// above and goes back up.
    pub(super) fn toasts(&mut self, ctx: &egui::Context, area: Rect) {
        if self.toasts.is_empty() {
            return;
        }
        let now = Instant::now();
        let screen = ctx.content_rect();
        // Repaint at full rate only while moving; a still toast wakes when its time is up.
        let mut animating = false;
        let mut next_due: Option<Duration> = None;
        let mut y = screen.top() + host::CAPTION_H + 8.0;
        let mut undone = Vec::new();
        for t in &mut self.toasts {
            // Frames come at least once a second while shown; a longer gap was minimized.
            let dt = now.saturating_duration_since(t.last_tick).as_secs_f32().min(1.0);
            t.last_tick = now;
            let age = t.born.elapsed().as_secs_f32();
            animating |= age < TOAST_IN || t.closing.is_some();
            // In: the movement takes the whole time; the opacity is full by 45 % of it.
            let still = theme::is_motion_reduced();
            let p = if still { 1.0 } else { chrome_spring((age / TOAST_IN).min(1.0)) };
            let (mut sx, mut sy, mut ty) = (0.94 + 0.06 * p, 0.94 + 0.06 * p, -18.0 * (1.0 - p));
            let mut alpha = if still { 1.0 } else { chrome_ease_out((age / (0.45 * TOAST_IN)).min(1.0)) };
            if let Some(c) = t.closing {
                // Out: `opacity .25s`, `transform .3s var(--ease)`, cut off
                // when the toast is taken away.
                let s = c.elapsed().as_secs_f32();
                let k = chrome_ease_demo((s / 0.3).min(1.0));
                (sx, sy, ty) = (sx * (1.0 - 0.04 * k), sy * (1.0 - 0.04 * k), ty - 10.0 * k);
                alpha *= 1.0 - chrome_ease((s / 0.25).min(1.0));
            }
            let origin = pos2(area.center().x, y);
            let content_k = 0.5 * (sx + sy);
            let lift = egui::emath::TSTransform::new(origin.to_vec2() * (1.0 - content_k) + vec2(0.0, sy * ty), content_k);
            let (mut close, mut undo) = (false, false);
            let r = egui::Area::new(Id::new(("toast", t.id)))
                .order(Order::Foreground)
                .pivot(Align2::CENTER_TOP)
                .fixed_pos(origin)
                .constrain(false)
                .fade_in(false)
                .show(ctx, |ui| {
                    ui.set_opacity(alpha);
                    let bg = ui.painter().add(egui::Shape::Noop);
                    let (text_col, undo_col) = (pal().text, pal().accent_text);
                    let inner = ui.with_visual_transform(lift, |ui| {
                        let v = if t.undo.is_some() { 3 } else { 4 };
                        Frame::new().inner_margin(Margin { left: 12, right: 6, top: v, bottom: v }).show(ui, |ui| {
                            ui.spacing_mut().interact_size.y = 26.0;
                            ui.horizontal(|ui| {
                                ui.spacing_mut().item_spacing.x = 8.0;
                                let (c, color) = chrome_toast_tone(t.tone);
                                let (r, _) = ui.allocate_exact_size(Vec2::splat(16.0), Sense::hover());
                                glyph(ui.painter(), r.center(), c, 16.0, color);
                                // `max-width: 480px` for the whole capsule.
                                let room = 480.0 - 18.0 - 16.0 - 8.0 - 8.0 - 24.0 - if t.undo.is_some() { 64.0 } else { 0.0 };
                                let g = ui.painter().layout(t.text.clone(), font(13.0), text_col, room);
                                let (r, _) = ui.allocate_exact_size(vec2(g.size().x, g.size().y.max(26.0)), Sense::hover());
                                ui.painter().galley(pos2(r.left(), r.center().y - g.size().y / 2.0), g, text_col);
                                if t.undo.is_some() {
                                    undo = Btn::new(tr("撤回", "Undo")).look(Look::Link).height(26.0).color(undo_col).show(ui).clicked();
                                }
                                close = chrome_toast_close(ui).clicked();
                            });
                        })
                    });
                    let rect = inner.inner.response.rect;
                    let rect = Rect::from_min_size(rect.min, vec2(rect.width(), rect.height().max(34.0)));
                    let q = |p: Pos2| pos2(origin.x + sx * (p.x - origin.x), origin.y + sy * (p.y - origin.y + ty));
                    let island = Rect::from_min_max(q(rect.min), q(rect.max));
                    let fill = egui::epaint::RectShape::new(
                        island,
                        FIELD_RADIUS,
                        pal().pop,
                        Stroke::new(1.0, pal().stroke),
                        StrokeKind::Inside,
                    );
                    let shadow = w_shadows(island, FIELD_RADIUS, shadow_medium(), 1.0);
                    ui.painter().set(bg, egui::Shape::Vec(vec![shadow, fill.into()]));
                });
            let hovered = r.response.contains_pointer();
            if t.closing.is_none() {
                // Frames come with pointer moves: the pointer on it at the last
                // frame stayed until this one.
                if !t.hovered {
                    t.shown += dt;
                }
                t.hovered = hovered;
                if undo {
                    t.acted = true;
                    if let Some(id) = t.undo.take() {
                        undone.push(id);
                    }
                }
                if close || undo || t.shown >= t.life {
                    t.closing = Some(now);
                    animating = true;
                } else if !hovered {
                    let rem = Duration::from_secs_f32(t.life - t.shown);
                    next_due = Some(next_due.map_or(rem, |m| m.min(rem)));
                }
            }
            y += r.response.rect.height().max(40.0) + 8.0;
        }
        for id in undone {
            self.b.cancel_undoable(id);
        }
        // Gone: a deletion without 撤回 is carried out now.
        let mut gone = Vec::new();
        self.toasts.retain_mut(|t| {
            let done = t.closing.is_some_and(|c| c.elapsed().as_secs_f32() >= TOAST_OUT);
            if done
                && !t.acted
                && let Some(id) = t.undo.take()
            {
                gone.push(id);
            }
            !done
        });
        for id in gone {
            self.b.commit_undoable(id);
        }
        if animating {
            ctx.request_repaint();
        } else if let Some(d) = next_due {
            ctx.request_repaint_after(d);
        }
    }
}
