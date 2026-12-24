use super::*;
use crate::unreachable::Cause;

/// How long 刷新 turns.
const REFRESH_SECONDS: f32 = 1.2;

pub(super) fn ago(s: u64) -> String {
    if is_en() {
        match s {
            0..60 => "just now".into(),
            60..3600 => format!("{} min ago", s / 60),
            3600..172_800 => format!("{} hr ago", s / 3600),
            _ => format!("{} days ago", s / 86_400),
        }
    } else {
        match s {
            0..60 => "刚才".into(),
            60..3600 => format!("{} 分钟前", s / 60),
            3600..172_800 => format!("{} 小时前", s / 3600),
            _ => format!("{} 天前", s / 86_400),
        }
    }
}

/// The line under a device's name: its colour, and whether something is
/// going on (a spinner before it).
pub(super) fn sub_line(d: &Dev, session: Option<SessionInfo>) -> (String, Color32, bool) {
    if d.ask == Ask::In {
        return (
            tr(
                "想添加为我的设备，同意后双方可以直接互相控制",
                "Wants to be one of your devices; then each can control the other",
            )
            .into(),
            pal().amber_text,
            false,
        );
    }
    match session {
        Some(SessionInfo { state: SessionState::Connecting, .. }) => return (tr("正在连接…", "Connecting…").into(), pal().text3, true),
        Some(SessionInfo { state: SessionState::Waiting, since, .. }) => {
            let left = 30u64.saturating_sub(since.elapsed().as_secs());
            let s = if is_en() {
                if left > 0 {
                    format!("Waiting for approval · {left}s")
                } else {
                    "Waiting for approval".into()
                }
            } else if left > 0 {
                format!("等待对方确认 · {left} 秒")
            } else {
                "等待对方确认".into()
            };
            return (s, pal().text3, true);
        }
        Some(SessionInfo { state: SessionState::Connected, route, .. }) => {
            let label = match route {
                Some(r) if r.path != PathKind::None => {
                    let kind = match r.path {
                        PathKind::Direct => tr("会话直连", "Session Direct"),
                        PathKind::Relay => tr("会话中转", "Session Relay"),
                        PathKind::Public => tr("公共节点", "Public Relay"),
                        PathKind::None => "",
                    };
                    let rtt = match r.rtt_tenths_ms {
                        Some(t) if t < 10 => " <1 ms".to_string(),
                        Some(t) => format!(" {:.0} ms", t as f64 / 10.0),
                        None => String::new(),
                    };
                    format!("{} · {kind}{rtt}", tr("控制中", "Controlling"))
                }
                _ => tr("控制中", "Controlling").into(),
            };
            return (label, pal().green, false);
        }
        Some(SessionInfo { state: SessionState::Paused, .. }) => {
            return (tr("控制中 · 画面暂停", "Controlling · Video paused").into(), pal().amber_text, false);
        }
        None => {}
    }
    if d.ask == Ask::Out {
        return (tr("等待对方确认", "Waiting for acceptance").into(), pal().text3, true);
    }
    let via = match d.met.as_str() {
        _ if d.listed => "",
        "code" => tr(" · 远程协助", " · Assistance"),
        "lan" => tr(" · 局域网", " · LAN"),
        _ => "",
    };
    let (s, color, busy) = match d.status {
        Status::Online { rtt_ms, path } => {
            let way = match path {
                PathKind::Direct => tr(" · 直连", " · Direct"),
                PathKind::Relay => tr(" · 经自建中转", " · Private Relay"),
                PathKind::Public => tr(" · 正在尝试直连", " · Finding Direct"),
                PathKind::None => "",
            };
            let ver = if d.version.is_empty() {
                String::new()
            } else {
                format!(" · v{}", d.version)
            };
            // This is the lobby's device connection, not the viewer's media link.
            // A missing selected path or zero sample means no RTT is available yet.
            let online = tr("在线", "Online");
            let link = tr("设备连接", "Device link");
            let label = if matches!(path, PathKind::None) {
                format!("{online} · {}{ver}", tr("设备连接路径待确认", "Device link: path pending"))
            } else if !rtt_ms.is_finite() || rtt_ms <= 0.0 {
                format!("{online} · {}{way}{ver}", tr("设备连接延迟待测", "Device link: latency pending"))
            } else if rtt_ms < 1.0 {
                format!("{online} · {link} <1 ms{way}{ver}")
            } else {
                format!("{online} · {link} {rtt_ms:.0} ms{way}{ver}")
            };
            (label, pal().text3, false)
        }
        Status::Checking => (tr("正在连接…", "Connecting…").into(), pal().text3, true),
        // A fault of this computer's own network says nothing about the device.
        Status::Offline => match d.cause {
            Some(cause @ (Cause::NoNetwork | Cause::NoRelay)) => (cause.title().into(), pal().amber_text, false),
            _ => (tr("离线", "Offline").into(), pal().text3, false),
        },
        Status::Unreachable => {
            (d.cause.map_or(tr("无法连接", "Unable to connect"), Cause::title).into(), pal().amber_text, false)
        }
        Status::Refused(r) => (meet::refusal_text(r).into(), pal().amber_text, false),
    };
    (format!("{s}{via}"), color, busy)
}

// ---- The devices page's drawing helpers ----

/// CSS `cubic-bezier(x1, y1, x2, y2)` at `t`.
pub(super) fn dev_bezier(x1: f32, y1: f32, x2: f32, y2: f32, t: f32) -> f32 {
    if t <= 0.0 {
        return 0.0;
    }
    if t >= 1.0 {
        return 1.0;
    }
    let at = |a: f32, b: f32, u: f32| 3.0 * (1.0 - u) * (1.0 - u) * u * a + 3.0 * (1.0 - u) * u * u * b + u * u * u;
    // x(u) only grows (x1 and x2 lie in 0..1): halving finds u.
    let (mut lo, mut hi) = (0.0f32, 1.0f32);
    for _ in 0..22 {
        let mid = 0.5 * (lo + hi);
        if at(x1, x2, mid) < t {
            lo = mid;
        } else {
            hi = mid;
        }
    }
    at(y1, y2, 0.5 * (lo + hi))
}

/// `--ch-ease`.
pub(super) fn dev_ease(t: f32) -> f32 {
    dev_bezier(0.32, 0.72, 0.0, 1.0, t)
}

/// `--ch-ease-out`.
pub(super) fn dev_ease_out(t: f32) -> f32 {
    dev_bezier(0.16, 1.0, 0.3, 1.0, t)
}

/// `--ch-spring`: a little past the end, then back.
pub(super) fn dev_spring(t: f32) -> f32 {
    dev_bezier(0.34, 1.25, 0.64, 1.0, t)
}

/// CSS `ease`, what a transition without a timing function uses.
pub(super) fn dev_css_ease(t: f32) -> f32 {
    dev_bezier(0.25, 0.1, 0.25, 1.0, t)
}

/// CSS `ease-in-out`.
pub(super) fn dev_ease_in_out(t: f32) -> f32 {
    dev_bezier(0.42, 0.0, 0.58, 1.0, t)
}

#[derive(Clone, Copy)]
pub(super) struct DevTween {
    pub(super) from: f32,
    pub(super) to: f32,
    pub(super) t0: f64,
    pub(super) dur: f32,
}

/// A CSS transition of one value: when `target` changes it runs from where
/// it is to `target` in `dur` seconds along `ease`; turning back before the
/// end takes only as long as it had gone (CSS's reversing rule).
pub(super) fn dev_tween(ctx: &egui::Context, id: Id, target: f32, dur: f32, ease: fn(f32) -> f32) -> f32 {
    let now = ctx.input(|i| i.time);
    let dur = if theme::is_motion_reduced() { 0.0 } else { dur };
    let at = |tw: &DevTween| {
        if tw.dur <= 0.0 {
            return tw.to;
        }
        let p = ((now - tw.t0) as f32 / tw.dur).clamp(0.0, 1.0);
        tw.from + (tw.to - tw.from) * ease(p)
    };
    let mut tw = match ctx.data(|d| d.get_temp::<DevTween>(id)) {
        Some(tw) => tw,
        None => {
            let tw = DevTween { from: target, to: target, t0: now, dur: 0.0 };
            ctx.data_mut(|d| d.insert_temp(id, tw));
            tw
        }
    };
    if tw.to != target {
        let cur = at(&tw);
        let span = (tw.to - tw.from).abs();
        let mut dur = dur;
        if span > 1e-6 && (target - tw.from).abs() < 1e-6 {
            dur *= ((cur - target).abs() / span).clamp(0.0, 1.0);
        }
        tw = DevTween { from: cur, to: target, t0: now, dur };
        ctx.data_mut(|d| d.insert_temp(id, tw));
    }
    if now - tw.t0 < tw.dur as f64 {
        ctx.request_repaint();
    }
    at(&tw)
}

/// How far (0 to 1, linear) an animation that plays when something appears
/// has got: `dur` seconds from the first frame `on` held; 0 while it does not.
pub(super) fn dev_enter(ctx: &egui::Context, id: Id, on: bool, dur: f32) -> f32 {
    if !on {
        ctx.data_mut(|d| d.remove::<f64>(id));
        return 0.0;
    }
    if theme::is_motion_reduced() {
        return 1.0;
    }
    let now = ctx.input(|i| i.time);
    let t0 = ctx.data_mut(|d| *d.get_temp_mut_or(id, now));
    let p = ((now - t0) as f32 / dur).clamp(0.0, 1.0);
    if p < 1.0 {
        ctx.request_repaint();
    }
    p
}

/// Where the shapes painted from now on start, for [`dev_transform_since`].
pub(super) fn dev_mark(ui: &egui::Ui) -> egui::layers::ShapeIdx {
    let layer = ui.layer_id();
    ui.ctx().graphics_mut(|g| g.entry(layer).next_idx())
}

/// Moves and scales what was painted since `start` (CSS `transform`), its
/// clip with it when `clip` (an `overflow: hidden` box that moves too).
pub(super) fn dev_transform_since(ui: &egui::Ui, start: egui::layers::ShapeIdx, t: egui::emath::TSTransform, clip: bool) {
    if t == egui::emath::TSTransform::IDENTITY {
        return;
    }
    let layer = ui.layer_id();
    ui.ctx().graphics_mut(|g| {
        let list = g.entry(layer);
        let end = list.next_idx();
        if clip {
            list.transform_range(start, end, t);
        } else {
            let outer = ui.clip_rect();
            for i in start.0..end.0 {
                list.mutate_shape(egui::layers::ShapeIdx(i), |s| {
                    s.shape.transform(t);
                    if s.clip_rect != outer {
                        s.clip_rect = (t * s.clip_rect).intersect(outer);
                    }
                });
            }
        }
    });
}

/// Scales by `s` about `c`.
pub(super) fn dev_scale_about(c: Pos2, s: f32) -> egui::emath::TSTransform {
    egui::emath::TSTransform::new(c.to_vec2() * (1.0 - s), s)
}

/// The icon `c` centred on `at`, turned by `angle` (radians, clockwise).
pub(super) fn dev_glyph(p: &egui::Painter, at: Pos2, c: char, size: f32, color: Color32, angle: f32) {
    paint_icon(p, at, c, 1.15 * size, color, angle);
}

/// `text` in one line at `size`, bold or regular.
pub(super) fn dev_text(ui: &egui::Ui, text: &str, size: f32, strong: bool, color: Color32) -> Arc<Galley> {
    ui.painter().layout_no_wrap(text.to_string(), if strong { bold(size) } else { font(size) }, color)
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub(super) enum DevLook {
    /// A bordered surface.
    Normal,
    /// No fill until the pointer is on it.
    Ghost,
    /// The main action, filled with the accent.
    Primary,
}

/// A button in the sizes of this page (28 high on cards), which `Btn` does not come in.
pub(super) struct DevBtn<'a> {
    pub(super) text: &'a str,
    pub(super) icon: Option<char>,
    pub(super) look: DevLook,
    pub(super) h: f32,
    pub(super) size: f32,
    pub(super) pad: f32,
    pub(super) enabled: bool,
    pub(super) name: Option<String>,
}

impl<'a> DevBtn<'a> {
    pub(super) fn new(text: &'a str, look: DevLook, h: f32, size: f32, pad: f32) -> Self {
        DevBtn { text, icon: None, look, h, size, pad, enabled: true, name: None }
    }

    pub(super) fn icon(mut self, c: char) -> Self {
        self.icon = Some(c);
        self
    }

    pub(super) fn name(mut self, name: String) -> Self {
        self.name = Some(name);
        self
    }

    pub(super) fn width(&self, ui: &egui::Ui) -> f32 {
        let tw = dev_text(ui, self.text, self.size, false, Color32::PLACEHOLDER).size().x;
        tw + if self.icon.is_some() { 14.0 + 6.0 } else { 0.0 } + 2.0 * self.pad
    }

    /// Draws it with its right edge at `right`, centred on `cy`.
    pub(super) fn show_at(&self, ui: &mut egui::Ui, id: Id, right: f32, cy: f32) -> egui::Response {
        let w = self.width(ui);
        let rect = Rect::from_min_size(pos2(right - w, cy - self.h / 2.0), vec2(w, self.h));
        self.show_in(ui, id, rect)
    }

    pub(super) fn show_in(&self, ui: &mut egui::Ui, id: Id, rect: Rect) -> egui::Response {
        let on = self.enabled;
        let r = ui.interact(rect, id, if on { Sense::click() } else { Sense::hover() });
        let name = self.name.clone().unwrap_or_else(|| self.text.to_string());
        r.widget_info(|| WidgetInfo::labeled(WidgetType::Button, on, &name));
        let ctx = ui.ctx().clone();
        let hot = on && r.hovered();
        let down = on && r.is_pointer_button_down_on();
        let ht = dev_tween(&ctx, id.with("hot"), hot as u8 as f32, 0.2, dev_ease);
        // `:active` shrinks it in 90 ms; it springs back in 460 ms.
        let scale = dev_tween(&ctx, id.with("down"), if down { 0.96 } else { 1.0 }, if down { 0.09 } else { 0.46 }, dev_spring);
        let start = dev_mark(ui);
        let p = ui.painter().clone();
        let c = pal();
        let fade = if on { 1.0 } else { 0.42 };
        let rad = button_radius(rect.height());
        let fg = match self.look {
            DevLook::Normal => {
                p.add(w_shadows(rect, rad, shadow_small(), fade));
                p.rect_filled(rect, rad, c.card.lerp_to_gamma(c.fill, ht).gamma_multiply(fade));
                let border = Stroke::new(1.0, c.stroke.lerp_to_gamma(c.stroke_hover, ht).gamma_multiply(fade));
                p.rect_stroke(rect, rad, border, StrokeKind::Inside);
                c.text
            }
            DevLook::Ghost => {
                if ht > 0.0 {
                    p.rect_filled(rect, rad, c.fill_hover.gamma_multiply(ht * fade));
                }
                c.text2.lerp_to_gamma(c.text, ht)
            }
            DevLook::Primary => {
                p.add(w_shadows(rect, rad, shadow_small(), fade));
                p.rect_filled(rect, rad, c.btn_primary.lerp_to_gamma(c.btn_primary_hover, ht).gamma_multiply(fade));
                c.on_accent
            }
        };
        let fg = fg.gamma_multiply(fade);
        let g = dev_text(ui, self.text, self.size, false, fg);
        let icon_w = if self.icon.is_some() { 20.0 } else { 0.0 };
        let mut x = rect.center().x - (icon_w + g.size().x) / 2.0;
        if let Some(ch) = self.icon {
            let at = pos2(x + 7.0, rect.center().y);
            dev_glyph(&p, at, ch, 14.0, fg, 0.0);
            x += icon_w;
        }
        p.galley(pos2(x, rect.center().y - g.size().y / 2.0), g, fg);
        dev_transform_since(ui, start, dev_scale_about(rect.center(), scale), false);
        if on { r.on_hover_cursor(egui::CursorIcon::PointingHand) } else { r }
    }
}

/// A device's status dot, 8 across, in a ring of the card's colour `under`;
/// `pulse` widens a ring of its own colour round one being controlled.
pub(super) fn dev_dot(ui: &egui::Ui, at: Pos2, color: Color32, under: Color32, pulse: bool) {
    let p = ui.painter();
    p.circle_filled(at, 6.0, under);
    if pulse && !theme::is_motion_reduced() {
        let phase = ((ui.input(|i| i.time) / 1.8).fract()) as f32;
        let k = if phase < 0.5 { dev_ease_in_out(phase * 2.0) } else { 1.0 - dev_ease_in_out(phase * 2.0 - 1.0) };
        p.circle_filled(at, 4.0 + 1.5 + 4.0 * k, color.gamma_multiply(0.45 * (1.0 - k)));
        ui.ctx().request_repaint();
    }
    p.circle_filled(at, 4.0, color);
}

/// `.spin` before a card's second line: 13 across, a 2px track with a
/// quarter of it in the accent, 0.7 s a turn.
pub(super) fn dev_spin(ui: &egui::Ui, at: Pos2) {
    let p = ui.painter();
    p.circle_stroke(at, 5.5, Stroke::new(2.0, pal().accent_tint_hover));
    let start = (ui.input(|i| i.time) / 0.7).fract() as f32 * std::f32::consts::TAU - 0.75 * std::f32::consts::PI;
    let points = (0..=10)
        .map(|k| {
            let a = start + k as f32 / 10.0 * std::f32::consts::FRAC_PI_2;
            at + 5.5 * vec2(a.cos(), a.sin())
        })
        .collect();
    p.add(egui::Shape::line(points, Stroke::new(2.0, pal().accent_text)));
    ui.ctx().request_repaint();
}

/// A banner of the devices page: in place at once while it holds, sliding
/// down into it; gone at once after.
pub(super) fn dev_reveal(ui: &mut egui::Ui, id: Id, open: bool, gap: f32, add: impl FnOnce(&mut egui::Ui)) {
    let e = dev_enter(ui.ctx(), id, open, 0.4);
    if !open {
        return;
    }
    let k = dev_spring(e);
    let w = ui.available_width();
    let mut child = ui.new_child(UiBuilder::new().max_rect(Rect::from_min_size(ui.cursor().min, vec2(w, f32::INFINITY))));
    child.multiply_opacity(k.clamp(0.0, 1.0));
    let mark = dev_mark(&child);
    add(&mut child);
    dev_transform_since(&child, mark, egui::emath::TSTransform::from_translation(vec2(0.0, -8.0 * (1.0 - k))), false);
    let h = child.min_rect().height();
    ui.allocate_space(vec2(w, h + gap));
}

/// `.banner.quiet`: someone asks to control this computer; the consent
/// window does the asking, 查看 brings it up. True when 查看 was clicked.
pub(super) fn dev_quiet_banner(ui: &mut egui::Ui, name: &str) -> bool {
    let c = pal();
    let rect = Rect::from_min_size(ui.cursor().min, vec2(ui.available_width(), 44.0));
    let p = ui.painter().clone();
    p.add(w_shadows(rect, FIELD_RADIUS, shadow_small(), 1.0));
    p.rect_filled(rect, FIELD_RADIUS, c.card);
    rim(&p, rect, FIELD_RADIUS);
    p.circle_filled(pos2(rect.left() + 14.0 + 3.5, rect.center().y), 3.5, c.amber);
    let r = DevBtn::new(tr("查看", "Show"), DevLook::Ghost, 30.0, 12.5, 12.0).show_at(
        ui,
        Id::new("dev-quiet-show"),
        rect.right() - 6.0,
        rect.center().y,
    );
    let tx = rect.left() + 14.0 + 7.0 + 12.0;
    let mut job = LayoutJob::default();
    let strong = TextFormat { font_id: font(13.0), color: c.text, ..Default::default() };
    let plain = TextFormat { font_id: font(13.0), color: c.text2, ..Default::default() };
    job.append(name, 0.0, strong);
    job.append(tr(" 正在请求控制本机", " wants to control this PC"), 0.0, plain);
    job.wrap.max_width = (r.rect.left() - 12.0 - tx).max(20.0);
    job.wrap.max_rows = 1;
    let g = ui.painter().layout_job(job);
    p.galley(pos2(tx, rect.center().y - g.size().y / 2.0), g, c.text2);
    ui.advance_cursor_after_rect(rect);
    r.clicked()
}

/// `relay.example.com` of `https://relay.example.com:7843/`; an address stays whole.
pub(super) fn short_host(urls: &str) -> String {
    let first = host_of(urls.split(',').next().unwrap_or(""));
    let h = first.rsplit_once(':').filter(|(_, port)| port.chars().all(|c| c.is_ascii_digit())).map_or(first.as_str(), |(h, _)| h);
    let h = h.trim_matches(['[', ']']);
    if h.chars().any(|c| c.is_ascii_alphabetic()) && !h.contains(':') {
        h.split('.').next().unwrap_or(h).to_string()
    } else {
        h.to_string()
    }
}


/// `relay.example.com:7843` of `https://relay.example.com:7843/`.
/// The hosts of a relay's addresses (comma-separated URLs), for showing.
pub(super) fn host_of(urls: &str) -> String {
    let host = |url: &str| {
        let s = url.split_once("://").map_or(url, |(_, r)| r);
        s.split(['/', '?']).next().unwrap_or(s).to_string()
    };
    urls.split(',').filter(|u| !u.trim().is_empty()).map(|u| host(u.trim())).collect::<Vec<_>>().join(" · ")
}

pub(super) fn self_form_icon(form: u8) -> char {
    self_form_icon_with(form, crate::discovery::local_device_form)
}

pub(super) fn self_form_icon_with(form: u8, fallback: impl FnOnce() -> u8) -> char {
    let effective = if form == rc_proto::proto::FORM_UNKNOWN {
        fallback()
    } else {
        form
    };
    match effective {
        rc_proto::proto::FORM_LAPTOP => ic::LAPTOP,
        _ => ic::DESKTOP,
    }
}

pub(super) fn mobile_uncontrollable_msg(form: u8) -> &'static str {
    if form == rc_proto::proto::FORM_TABLET {
        tr("平板只能控制电脑，不能被控制", "Tablets can control PCs but can't be controlled")
    } else {
        tr("手机只能控制电脑，不能被控制", "Phones can control PCs but can't be controlled")
    }
}


/// An icon button at the right end of a card, ending at `x`: it slides in when `shown`.
/// `x` moves to its left.
#[allow(clippy::too_many_arguments)]
fn card_icon(
    ui: &mut egui::Ui, id: Id, x: &mut f32, cy: f32, icon: char, label: &str, shown: bool, open: bool,
) -> egui::Response {
    let c = pal();
    let ctx = ui.ctx().clone();
    let to = shown as u8 as f32;
    let width = dev_tween(&ctx, id.with("w"), to, 0.25, dev_ease);
    let opacity = dev_tween(&ctx, id.with("o"), to, 0.15, dev_css_ease);
    let rect = Rect::from_min_max(pos2(*x - 28.0 * width, cy - 14.0), pos2(*x, cy + 14.0));
    *x -= 32.0 * width;
    let r = ui.interact(rect, id, if shown && width > 0.5 { Sense::click() } else { Sense::hover() });
    r.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, label));
    if opacity > 0.0 {
        let hot = shown && (r.hovered() || open);
        let fill = dev_tween(&ctx, id.with("hot"), hot as u8 as f32, 0.15, dev_css_ease);
        let down = shown && r.is_pointer_button_down_on();
        let scale = dev_tween(&ctx, id.with("down"), if down { 0.96 } else { 1.0 }, if down { 0.09 } else { 0.46 }, dev_spring);
        let mark = dev_mark(ui);
        let p = ui.painter();
        let p = if width < 0.995 { p.with_clip_rect(p.clip_rect().intersect(rect)) } else { p.clone() };
        p.rect_filled(rect, CONTROL_RADIUS, c.fill_hover.gamma_multiply(fill * opacity));
        let fg = if hot { c.text } else { c.text2 };
        dev_glyph(&p, rect.center(), icon, 14.0, fg.gamma_multiply(opacity), 0.0);
        dev_transform_since(ui, mark, dev_scale_about(rect.center(), scale), false);
    }
    r
}

impl App {
    pub(super) fn devices(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        ui.scope(|ui| {
            ui.spacing_mut().item_spacing.y = 0.0;
            self.devices_head(ui, snap);
            ui.add_space(20.0);
            self.banners(ui, snap);
            if snap.files_active {
                banner(ui, Tint::Red, Lead::Icon(ic::DESKTOP), tr("正在传输文件", "File transfer in progress"), |ui| {
                    if Btn::new(tr("停止传输", "Stop transfers")).look(Look::Danger).show(ui).clicked() {
                        self.b.act("disconnect-files");
                    }
                });
                ui.add_space(20.0);
            }

            let sessions = self.b.sessions();
            let at_own_relay = snap.relays.iter().any(|r| matches!(r.state.as_str(), "home" | "on"));
            type Kind = (&'static str, &'static str, fn(&Dev) -> bool);
            let kinds: [Kind; 3] = [
                (tr("等待确认", "Waiting for an answer"), "", |d| !d.listed && d.ask != Ask::None),
                (tr("可以直接控制", "Ready to control"), tr("双方不用输入验证码", "No code needed either way"), |d| d.listed && d.auto),
                (tr("需要对方确认", "Asks every time"), tr("这些设备控制本机前会先问你", "You are asked before these control this computer"), |d| d.listed && !d.auto),
            ];
            let mut any = false;
            for (title, note, is) in kinds {
                let ds: Vec<&Dev> = snap.devs.iter().filter(|d| is(d)).collect();
                if ds.is_empty() {
                    continue;
                }
                if any {
                    ui.add_space(22.0);
                }
                any = true;
                section_head(ui, title, Some(note).filter(|note| !note.is_empty()));
                self.dev_grid(ui, &ds, &sessions, at_own_relay);
            }
            let empty = !any && !snap.me.is_empty();
            dev_enter(ui.ctx(), Id::new("dev-empty"), empty, 0.5);
            if empty {
                self.dev_empty(ui, snap);
            }
        });
    }

    /// The page's title, 刷新 and 添加设备.
    fn devices_head(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let subtitle = if snap.host_only {
            tr("这台电脑只被控制，不能控制别的电脑", "This computer can only be controlled")
        } else {
            tr("点一下就能控制，不用输入验证码", "One click to control, no code needed")
        };
        page_head(ui, tr("我的设备", "My Devices"), subtitle, |ui| {
            if !snap.host_only
                && Btn::new(tr("添加设备", "Add Device")).icon(ic::PLUS).look(Look::Primary).height(36.0).show(ui).clicked()
            {
                self.assist.open_add_dialog();
            }
            ui.add_space(6.0);
            let started = self.refreshed_at.map(|at| at.elapsed().as_secs_f32());
            let is_turning = started.is_some_and(|age| age < REFRESH_SECONDS);
            let turn = started.filter(|_| is_turning && !theme::is_motion_reduced()).map_or(0.0, |age| 2.0 * dev_ease_in_out(age / REFRESH_SECONDS));
            if is_turning {
                ui.ctx().request_repaint();
            }
            let label = tr("刷新设备状态", "Refresh device status");
            if turning_icon_button(ui, ic::REFRESH, 36.0, turn * std::f32::consts::TAU, label).clicked() && !is_turning {
                self.refreshed_at = Some(Instant::now());
                if snap.tailscale.as_ref().is_some_and(|tailscale| tailscale.on) {
                    self.b.act("tailscale-scan");
                }
                for device in snap.devs.iter().filter(|device| device.listed) {
                    self.b.act(&format!("retry\t{}", device.id));
                }
            }
        });
    }

    /// A section's cards (`.group.devs`): as many columns of at least 268 as
    /// fit, 8 apart; why a device cannot connect opens across the whole
    /// width under its row.
    pub(super) fn dev_grid(
        &mut self,
        ui: &mut egui::Ui,
        ds: &[&Dev],
        sessions: &std::collections::BTreeMap<EndpointId, (String, SessionInfo)>,
        at_own_relay: bool,
    ) {
        let w = ui.available_width();
        let cols = (((w + DEV_GAP) / (DEV_CARD_MIN + DEV_GAP)).floor() as usize).max(1);
        let cw = (w - DEV_GAP * (cols - 1) as f32) / cols as f32;
        let top = ui.cursor().min;
        let (mut y, mut col) = (top.y, 0usize);
        for d in ds {
            let rect = Rect::from_min_size(pos2(top.x + col as f32 * (cw + DEV_GAP), y), vec2(cw, ROW_HEIGHT));
            self.row(ui, d, sessions.get(&d.id).map(|(_, info)| *info), rect);
            col += 1;
            if col == cols {
                col = 0;
                y += ROW_HEIGHT + DEV_GAP;
            }
            let why_id = Id::new(("dev-why", d.id));
            if matches!(d.status, Status::Offline | Status::Unreachable) && self.why == Some(d.id) {
                if col != 0 {
                    col = 0;
                    y += ROW_HEIGHT + DEV_GAP;
                }
                // `margin-top: -2px`: 6 under the row above.
                let h = self.dev_why(ui, d, pos2(top.x, y - 2.0), w, at_own_relay);
                y += h - 2.0 + DEV_GAP;
            } else {
                dev_enter(ui.ctx(), why_id, false, 0.35);
            }
        }
        let bottom = if col == 0 { y - DEV_GAP } else { y + ROW_HEIGHT };
        ui.advance_cursor_after_rect(Rect::from_min_max(top, pos2(top.x + w, bottom.max(top.y))));
    }

    /// `.why`: why a device cannot connect, and what to do about it.
    pub(super) fn dev_why(&mut self, ui: &mut egui::Ui, d: &Dev, top: Pos2, w: f32, at_own_relay: bool) -> f32 {
        let ctx = ui.ctx().clone();
        let id = Id::new(("dev-why", d.id));
        // `slide-down .35s --ease-out`.
        let e = dev_ease_out(dev_enter(&ctx, id, true, 0.35));
        let c = pal();
        let at_own_relay = at_own_relay && d.status == Status::Unreachable;
        let why = if !at_own_relay && let Some(cause) = d.cause {
            cause.advice()
        } else if at_own_relay {
            tr(
                "暂未建立直连，也未通过自建中转连上对方。可检测网络、重试，或在设置中检查自建中转状态。",
                "Could not connect directly or via your private relay. Run Network Check, retry, or check your private relay in Settings.",
            )
        } else {
            tr(
                "无法直连对方，且公共节点不提供桌面音视频中转。可先检测网络或换网重试，或在设置中配置自建中转。",
                "Cannot connect directly, and public nodes don't relay desktop video or audio. Run Network Check, retry on another network, or add a private relay in Settings.",
            )
        };
        let g = ui.painter().layout(why.to_string(), font(13.0), c.text2, w - 32.0);
        let gh = g.size().y;
        let h = 12.0 + gh + 10.0 + 32.0 + 14.0;
        let rect = Rect::from_min_size(top, vec2(w, h));
        let mut child = ui.new_child(UiBuilder::new().max_rect(rect));
        child.multiply_opacity(e);
        let mark = dev_mark(&child);
        let p = child.painter().clone();
        p.rect_filled(rect, DEV_RADIUS, c.amber_tint);
        p.galley(pos2(rect.left() + 16.0, rect.top() + 12.0), g, c.text2);
        let by = rect.top() + 12.0 + gh + 10.0 + 16.0;
        let mut bx = rect.left() + 16.0;
        let mut next = |child: &mut egui::Ui, b: DevBtn, key: &str| {
            let bw = b.width(child);
            let r = b.show_at(child, id.with(key), bx + bw, by);
            bx += bw + 8.0;
            r.clicked()
        };
        let retry = next(&mut child, DevBtn::new(tr("重试", "Retry"), DevLook::Normal, 32.0, 13.0, 14.0), "retry");
        let check = next(
            &mut child,
            DevBtn::new(tr("检测网络", "Check Network"), DevLook::Primary, 32.0, 13.0, 14.0).icon(ic::BOLT),
            "check",
        );
        let to_settings = d.status == Status::Unreachable
            && next(&mut child, DevBtn::new(tr("去设置", "Go to Settings"), DevLook::Normal, 32.0, 13.0, 14.0), "settings");
        dev_transform_since(&child, mark, egui::emath::TSTransform::from_translation(vec2(0.0, -8.0 * (1.0 - e))), false);
        if retry {
            self.b.act(&format!("retry\t{}", d.id));
        }
        if check {
            self.why = None;
            let snap = self.b.snap();
            self.jump_settings(SettingsTarget::NetCheck);
            self.start_net_check(&ctx, &snap, None, None);
        } else if to_settings {
            self.why = None;
            self.jump_settings(SettingsTarget::Relays);
        }
        h
    }

    /// No devices yet: what to do about it.
    pub(super) fn dev_empty(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let tailscale = snap.tailscale.as_ref();
        let is_signed_in = tailscale.is_some_and(|tailscale| tailscale.state == "Running");
        let is_signing_in = !is_signed_in && tailscale.is_some_and(|tailscale| tailscale.on);
        let can_sign_in = !snap.host_only && tailscale.is_some_and(|tailscale| !tailscale.on);
        let e = dev_ease_out(dev_enter(ui.ctx(), Id::new("dev-empty"), true, 0.5));
        let c = pal();
        let w = ui.available_width();
        let top = ui.cursor().min;
        let hint = if is_signed_in {
            tr(
                "在另一台电脑上打开 DeskLink 并登录同一个 Tailscale 账号，它会自动出现在这里",
                "Open DeskLink on another computer with the same Tailscale account; it appears here by itself",
            )
        } else if is_signing_in {
            tr("登录后，同一账号的电脑会自动出现在这里", "Computers with the same account appear here after sign-in")
        } else if can_sign_in {
            tr(
                "几台电脑登录同一个 Tailscale 账号后会自动出现在这里，点一下就能互相控制",
                "Computers signed in to one Tailscale account appear here by themselves, one click to control",
            )
        } else if snap.host_only {
            tr("这台电脑只被控制，不控制别的电脑", "This computer is only controlled")
        } else {
            tr(
                "添加自己的另一台电脑后，双方点一下就能互相控制",
                "Add another computer of yours; then each controls the other with one click",
            )
        };
        let title = if is_signed_in {
            tr("正在查找你的电脑…", "Looking for your computers…")
        } else if is_signing_in {
            tr("正在登录 Tailscale…", "Signing in to Tailscale…")
        } else {
            tr("还没有设备", "No devices yet")
        };
        let title = dev_text(ui, title, 16.0, true, c.text);
        let desc = ui.painter().layout(hint.to_string(), font(13.0), c.text2, w - 40.0);
        let (th, dh) = (title.size().y, desc.size().y);
        let h = 76.0 + 64.0 + 16.0 + th + 6.0 + dh + 24.0 + if can_sign_in { 36.0 + 20.0 } else { 0.0 };
        let area = Rect::from_min_size(top, vec2(w, h));
        let mut child = ui.new_child(UiBuilder::new().max_rect(area));
        child.multiply_opacity(e);
        let mark = dev_mark(&child);
        let p = child.painter().clone();
        let cx = area.center().x;
        let icon = Rect::from_center_size(pos2(cx, top.y + 76.0 + 32.0), Vec2::splat(64.0));
        p.rect_filled(icon, CARD_RADIUS, c.accent_tint);
        dev_glyph(&p, icon.center(), ic::DEVICES, 28.0, c.accent_text, 0.0);
        let y = icon.bottom() + 16.0;
        if is_signed_in || is_signing_in {
            const SPIN_SPACE: f32 = 22.0;
            let left = cx - (title.size().x + SPIN_SPACE) / 2.0;
            dev_spin(&child, pos2(left + 6.0, y + th / 2.0));
            p.galley(pos2(left + SPIN_SPACE, y), title, c.text);
        } else {
            p.galley(pos2(cx - title.size().x / 2.0, y), title, c.text);
        }
        p.galley(pos2(cx - desc.size().x / 2.0, y + th + 6.0), desc, c.text2);
        if can_sign_in {
            let button = DevBtn::new(tr("登录 Tailscale", "Sign In to Tailscale"), DevLook::Primary, 36.0, 14.0, 18.0);
            let right = cx + button.width(&child) / 2.0;
            if button.show_at(&mut child, Id::new("dev-empty-sign-in"), right, y + th + 6.0 + dh + 20.0 + 18.0).clicked() {
                self.is_signing_in = true;
                self.b.act("tailscale-login");
            }
        }
        dev_transform_since(&child, mark, egui::emath::TSTransform::from_translation(vec2(0.0, 16.0 * (1.0 - e))), false);
        ui.advance_cursor_after_rect(area);
    }

    /// One device's card (`.group.devs > .row`): its picture with a dot for
    /// its status, its name and what is going on, and on the right what can
    /// be done: buttons when there is something to answer, else 「控制」 and
    /// 「…」 showing while the pointer is on it. A click does what the card
    /// is for (control, or why it cannot connect); a right click opens the
    /// same menu as 「…」.
    pub(super) fn row(&mut self, ui: &mut egui::Ui, d: &Dev, session: Option<SessionInfo>, rect: Rect) {
        #[derive(Clone, Copy, PartialEq, Eq)]
        enum Tap {
            Control,
            Why,
            Phone,
            Offline,
            Nothing,
        }
        #[derive(Clone, Copy)]
        enum Act {
            Agree,
            Decline,
            Cancel,
            CancelRemember,
        }
        let ctx = ui.ctx().clone();
        let id = Id::new(("dev-card", d.id));
        let state = session.map(|s| s.state);
        if state == Some(SessionState::Waiting) {
            ctx.request_repaint_after(Duration::from_millis(500));
        }
        let online = matches!(d.status, Status::Online { .. });
        let unreachable = d.status == Status::Unreachable;
        let asked = d.ask == Ask::In;
        let renaming = self.renaming.as_ref().is_some_and(|(rid, _)| *rid == d.id);
        // A session that was up and connects again is reconnecting (`view.rs`
        // says `connecting` again after a drop or a route switch): the card
        // stays green.
        let up = matches!(state, Some(SessionState::Connected | SessionState::Paused));
        let was_up: bool = ctx.data(|m| m.get_temp(id.with("up"))).unwrap_or(false);
        let reconnecting = was_up && state == Some(SessionState::Connecting);
        let ctl = up || reconnecting;
        ctx.data_mut(|m| m.insert_temp(id.with("up"), ctl));
        let tap = if renaming || session.is_some() || asked || d.ask == Ask::Out {
            Tap::Nothing
        } else if unreachable {
            Tap::Why
        } else if d.phone {
            Tap::Phone
        } else if d.status == Status::Offline && d.cause.is_some() {
            Tap::Why
        } else if d.status == Status::Offline {
            Tap::Offline
        } else if online && !self.host_only {
            Tap::Control
        } else {
            Tap::Nothing
        };

        let card = ui.interact(rect, id, Sense::click());
        card.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, &d.name));
        if self.scroll_to_dev == Some(d.id) {
            self.scroll_to_dev = None;
            ui.scroll_to_rect(rect, Some(Align::Center));
        }
        let more_id = id.with("more");
        let menu_open = egui::Popup::is_id_open(&ctx, more_id.with("popup")) || egui::Popup::is_id_open(&ctx, id.with("popup"));
        // `:hover` (also over the card's buttons); `:focus-within` keeps 「…」.
        let hot = ui.rect_contains_pointer(rect);
        let own = d.listed && d.auto;
        if !renaming && self.b.file_transfer().is_some() {
            let sources = card_files::take_drop(ui, rect);
            if !sources.is_empty() {
                if let Some(error) = card_files::drop_error(&sources, online, d.phone, own) {
                    self.toast(Tone::Warn, error);
                } else {
                    self.file_request(FileCommand::Send { peer: d.id, sources });
                }
            }
        }
        let shown = hot || menu_open || renaming;
        let c = pal();
        let flash = self.dev_highlight(&ctx, d.id);
        let bg_t = dev_tween(&ctx, id.with("bg"), hot as u8 as f32, 0.2, dev_ease);
        let down = tap == Tap::Control && card.is_pointer_button_down_on();
        let press = dev_tween(&ctx, id.with("press"), if down { 0.985 } else { 1.0 }, if down { 0.09 } else { 0.46 }, dev_spring);

        let start = dev_mark(ui);
        let p = ui.painter().clone();
        p.add(w_shadows(rect, DEV_RADIUS, shadow_small(), 1.0));
        p.add(w_shadows(rect, DEV_RADIUS, shadow_medium(), bg_t));
        p.rect_filled(rect, DEV_RADIUS, c.card);
        if ctl {
            p.rect_filled(rect, DEV_RADIUS, c.green_tint);
        } else if asked {
            p.rect_filled(rect, DEV_RADIUS, c.amber_tint);
        }

        // The picture: a tile in the accent's tint, faded when the device is
        // not there, green while controlled, warm while it asks.
        let av = Rect::from_min_size(pos2(rect.left() + 12.0, rect.center().y - 19.0), Vec2::splat(38.0));
        let faded = !ctl && !online && (d.phone || !unreachable);
        let (fill, fg) = if ctl {
            (c.green, Color32::WHITE)
        } else if asked {
            (c.amber, Color32::WHITE)
        } else if faded {
            (c.fill, c.text3)
        } else {
            (c.accent_tint, c.accent_text)
        };
        p.rect_filled(av, 10.0, fill);
        let form_glyph = match d.form {
            rc_proto::proto::FORM_TABLET => ic::TABLET,
            rc_proto::proto::FORM_PHONE => ic::PHONE,
            rc_proto::proto::FORM_LAPTOP => ic::LAPTOP,
            _ if d.phone => ic::PHONE,
            _ => ic::DESKTOP,
        };
        dev_glyph(&p, av.center(), form_glyph, 18.0, fg, 0.0);
        let dot = if ctl || online {
            c.green
        } else if unreachable {
            c.amber
        } else {
            c.gone
        };
        dev_dot(ui, av.right_bottom() - vec2(1.5, 1.5), dot, c.card, ctl);

        // From the right: 「…」, then 「控制」 (or 查看原因) when there are no
        // buttons, else the buttons. Hide 「…」 during pending decisions or
        // waits so their buttons stay anchored.
        let cancel_remember = !asked && !d.listed && d.ask == Ask::Out && session.is_none();
        let cancel_ctl = !asked && matches!(state, Some(SessionState::Connecting | SessionState::Waiting)) && !reconnecting;
        let hide_more = asked || cancel_remember || cancel_ctl;
        let cy = rect.center().y;
        let mut x = rect.right() - 8.0;
        let more_label = if is_en() { format!("More for {}", d.name) } else { format!("更多 {}", d.name) };
        let more = card_icon(ui, more_id, &mut x, cy, ic::MORE, &more_label, shown && !hide_more, menu_open && !hide_more);
        if d.can_browse() && online {
            let label = if is_en() { format!("File transfer with {}", d.name) } else { format!("文件传输 {}", d.name) };
            let button = card_icon(ui, id.with("files"), &mut x, cy, ic::TRANSFER, &label, shown && !hide_more, false);
            if button.on_hover_text(tr("文件传输", "File transfer")).clicked() {
                self.b.open_transfer(d.id, &d.name);
            }
        }

        x += 4.0;
        let mut btns: Vec<(&str, DevLook, Option<char>, Act, String)> = Vec::new();
        let named = |zh: &str, en: &str| if is_en() { format!("{en} {}", d.name) } else { format!("{zh} {}", d.name) };
        if asked {
            btns.push((tr("拒绝", "Decline"), DevLook::Ghost, None, Act::Decline, named("拒绝", "Decline")));
            btns.push((tr("同意", "Agree"), DevLook::Primary, None, Act::Agree, named("同意", "Agree")));
        } else {
            if cancel_remember {
                btns.push((tr("取消", "Cancel"), DevLook::Ghost, None, Act::CancelRemember, named("取消添加", "Cancel adding")));
            }
            if cancel_ctl {
                btns.push((tr("取消", "Cancel"), DevLook::Ghost, None, Act::Cancel, named("取消控制", "Cancel controlling")));
            }
        }
        let hint = match tap {
            _ if !btns.is_empty() => None,
            Tap::Control => Some((tr("控制", "Control"), false)),
            Tap::Why => Some((tr("查看原因", "Details"), true)),
            _ => None,
        };
        if let Some((text, why_look)) = hint {
            // `.hint7`: not a button, the card takes the click.
            let hw = dev_tween(&ctx, id.with("hint-w"), hot as u8 as f32, 0.25, dev_ease);
            let ho = dev_tween(&ctx, id.with("hint-o"), hot as u8 as f32, 0.18, dev_css_ease);
            let hs = dev_tween(&ctx, id.with("hint-s"), hot as u8 as f32, 0.45, dev_spring);
            let g = dev_text(ui, text, 12.0, false, Color32::PLACEHOLDER);
            let w = (96.0 * hw).min(g.size().x + 24.0 * hw);
            x -= 4.0;
            let hr = Rect::from_min_max(pos2(x - w, cy - 13.0), pos2(x, cy + 13.0));
            x -= w - 4.0 + 4.0 * hw;
            if ho > 0.01 && w > 1.0 {
                let mark = dev_mark(ui);
                let hp = if hw < 0.995 { p.with_clip_rect(p.clip_rect().intersect(hr)) } else { p.clone() };
                let (fill, fg) = if why_look { (c.fill_hover, c.text) } else { (c.btn_primary, c.on_accent) };
                hp.rect_filled(hr, CONTROL_RADIUS, fill.gamma_multiply(ho));
                hp.galley(pos2(hr.left() + 12.0 * hw, cy - g.size().y / 2.0), g, fg.gamma_multiply(ho));
                let t = egui::emath::TSTransform::from_translation(vec2(6.0 * (1.0 - hs), 0.0));
                dev_transform_since(ui, mark, t, hw < 0.995);
            }
        }
        let mut act = None;
        for (i, (text, look, icon, a, name)) in btns.iter().enumerate().rev() {
            x -= 4.0;
            let mut b = DevBtn::new(text, *look, 28.0, 12.0, 11.0).name(name.clone());
            if let Some(ch) = icon {
                b = b.icon(*ch);
            }
            let r = b.show_at(ui, id.with(("btn", i)), x, cy);
            x = r.rect.left();
            if r.clicked() {
                act = Some(*a);
            }
        }

        // The name and the line under it.
        let tx = rect.left() + ROW_TEXT;
        let tw = (x.min(rect.right() - 8.0) - 11.0 - tx).max(10.0);
        let (mut sub, mut sub_color, mut spin) = sub_line(d, session);
        if asked {
            sub = tr("想添加为我的设备", "Wants to be added").into();
        } else if reconnecting {
            (sub, sub_color, spin) = (tr("正在重连…", "Reconnecting…").into(), c.amber_text, true);
        }
        if !asked && !renaming && let Some(jobs) = self.file_jobs.get(&d.id)
            && let Some(label) = card_files::badge(jobs, own)
        {
            let hit = Rect::from_min_size(pos2(tx, rect.top() + 32.0), vec2(tw, 19.0));
            let badge = ui.interact(hit, id.with("file-badge"), Sense::click())
                .on_hover_cursor(egui::CursorIcon::PointingHand);
            badge.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, &label));
            (sub, sub_color, spin) = (label, c.accent_text, false);
            if let Some(job) = card_files::cancel_menu(&badge, jobs, own) {
                self.file_request(FileCommand::Cancel { peer: d.id, job });
            }
        }
        let spin_w = if spin { 13.0 + 6.0 } else { 0.0 };
        let sub_g = one_line(ui, &sub, font(11.5), sub_color, tw - spin_w);
        let sub_cy = rect.top() + if renaming { 45.5 } else { 41.3 };
        if renaming {
            let field = Rect::from_min_size(pos2(tx, rect.top() + 8.2), vec2(200f32.min(tw), 28.0));
            p.rect_stroke(field, CONTROL_RADIUS, Stroke::new(3.0, c.accent_ring), StrokeKind::Outside);
            p.rect(field, CONTROL_RADIUS, c.field, Stroke::new(1.0, c.accent), StrokeKind::Inside);
            let mut child = ui.new_child(UiBuilder::new().max_rect(field.shrink2(vec2(10.0, 0.0))).layout(Layout::left_to_right(Align::Center)));
            let (_, text) = self.renaming.as_mut().unwrap();
            let e = child.add(
                TextEdit::singleline(text)
                    .id(id.with("rename"))
                    .frame(Frame::NONE)
                    .font(font(13.5))
                    .text_color(c.text)
                    .margin(Margin::ZERO)
                    .desired_width(field.width() - 20.0),
            );
            if !e.has_focus() && !e.lost_focus() {
                e.request_focus();
            }
            if child.input(|i| i.key_pressed(egui::Key::Escape)) {
                self.renaming = None;
            } else if e.lost_focus() {
                let (rid, text) = self.renaming.take().unwrap();
                let cleaned = text.replace(['\t', '\r', '\n'], " ");
                let trimmed = cleaned.trim();
                if !trimmed.is_empty() && trimmed != d.name {
                    self.b.act(&format!("rename\t{rid}\t{trimmed}"));
                }
            }
        } else {
            let name_g = one_line(ui, &d.name, font(13.5), c.text, tw);
            p.galley(pos2(tx, rect.top() + 21.8 - name_g.size().y / 2.0), name_g, c.text);
        }
        if spin {
            dev_spin(ui, pos2(tx + 6.5, sub_cy));
        }
        p.galley(pos2(tx + spin_w, sub_cy - sub_g.size().y / 2.0), sub_g, sub_color);

        let border = if ctl {
            c.green
        } else if asked {
            c.amber
        } else {
            c.stroke.lerp_to_gamma(c.stroke_hover, bg_t).lerp_to_gamma(c.accent, flash)
        };
        p.rect_stroke(rect, DEV_RADIUS, Stroke::new(1.0, border), StrokeKind::Inside);
        if flash > 0.0 {
            p.rect_stroke(rect, DEV_RADIUS, Stroke::new(3.0, c.accent_ring.gamma_multiply(flash)), StrokeKind::Outside);
        }
        dev_transform_since(ui, start, dev_scale_about(rect.center(), press), false);
        if card.hovered() && matches!(tap, Tap::Control | Tap::Why) {
            ctx.set_cursor_icon(egui::CursorIcon::PointingHand);
        }

        if card.clicked() {
            match tap {
                Tap::Control => self.b.control(d.id, &d.name),
                Tap::Why => self.why = if self.why == Some(d.id) { None } else { Some(d.id) },
                Tap::Phone => self.toast(Tone::Info, mobile_uncontrollable_msg(d.form)),
                Tap::Offline => {
                    let msg = if is_en() {
                        format!("\"{}\" is offline. Click it again once it's online.", d.name)
                    } else {
                        format!("「{}」离线，上线后再点击连接", d.name)
                    };
                    self.toast(Tone::Info, msg);
                }
                Tap::Nothing => {}
            }
        }
        let added = |d: &Dev| {
            if is_en() {
                format!("Added \"{}\"; each can now control the other", d.name)
            } else {
                format!("已添加「{}」，双方现在可以直接互相控制", d.name)
            }
        };
        match act {
            Some(Act::Agree) => match self.b.request(&format!("agree\t{}", d.id)) {
                Ok(_) => {
                    self.scroll_to_dev = Some(d.id);
                    self.highlight_dev = Some((d.id, Instant::now()));
                    self.toast(Tone::Ok, added(d));
                }
                Err(e) => self.toast(Tone::Err, format!("{e:#}")),
            },
            Some(Act::Decline) => self.b.act(&format!("refuse\t{}", d.id)),
            Some(Act::Cancel) => self.b.cancel_control(d.id),
            Some(Act::CancelRemember) => self.b.act(&format!("cancel-remember\t{}", d.id)),
            None => {}
        }
        if hide_more {
            egui::Popup::close_id(&ctx, more_id.with("popup"));
        } else {
            egui::Popup::menu(&more).align(RectAlign::BOTTOM_END).gap(4.0).show(|ui| {
                ui.set_width(MENU_WIDTH);
                ui.spacing_mut().item_spacing.y = ITEM_GAP;
                self.row_menu(ui, d);
            });
        }
        egui::Popup::context_menu(&card).show(|ui| {
            ui.set_width(MENU_WIDTH);
            ui.spacing_mut().item_spacing.y = ITEM_GAP;
            self.row_menu(ui, d);
        });
    }

    /// What 「…」 and a right click on a card offer.
    pub(super) fn row_menu(&mut self, ui: &mut egui::Ui, d: &Dev) {
        let online = matches!(d.status, Status::Online { .. });
        let can_term = !self.host_only && !d.phone;
        if self.b.file_transfer().is_some() {
            let can_send = d.send_online().is_some();
            let can_file = self.file_picker.is_none() && can_send;
            let can_folder = self.file_picker.is_none() && online && !d.phone;
            let offline_hint = (!can_send).then(|| tr("仅我的设备支持离线待取", "Offline pending delivery is only for My Devices"));
            let folder_hint = if !can_send {
                offline_hint
            } else if d.phone || !online {
                Some(card_files::folder_message())
            } else {
                None
            };
            if let Some(choice) = menu_tiles(
                ui,
                "send",
                [
                    (ic::FILE, tr("文件", "Files"), can_file, offline_hint),
                    (ic::FOLDER, tr("文件夹", "Folder"), can_folder, folder_hint),
                    (ic::TEXT, tr("文字", "Text"), can_send, offline_hint),
                ],
            ) {
                ui.close();
                match choice {
                    0 => self.file_picker = Some((Some(d.id), card_files::start_picker(ui, false))),
                    1 => self.file_picker = Some((Some(d.id), card_files::start_picker(ui, true))),
                    2 => self.text_send = Some(TextSendModal::new(d.id, d.name.clone(), online)),
                    _ => {}
                }
            }
            menu_sep(ui);
        }
        let transfer = tr("文件传输", "File Transfer");
        if d.can_browse() && menu_item_enabled(ui, Some(ic::TRANSFER), transfer, None, false, false, online).clicked() {
            ui.close();
            self.b.open_transfer(d.id, &d.name);
        }
        if can_term && menu_item_enabled(ui, Some(ic::TERM), tr("终端", "Terminal"), None, false, false, online).clicked() {
            ui.close();
            if super::backend::PREVIEW {
                self.b.preview_only();
            } else if let Err(e) = crate::term::open_window(d.id, &d.name) {
                let msg = if is_en() { format!("Could not open terminal: {e:#}") } else { format!("无法打开终端：{e:#}") };
                self.toast(Tone::Err, msg);
            }
        }
        if can_term && d.listed {
            let upd_sub = if d.version.is_empty() {
                None
            } else if crate::update::is_newer(crate::update::APP_VERSION, &d.version) {
                Some(tr("有新版", "Outdated"))
            } else {
                None
            };
            if d.can_remote_update() {
                let job = self.remote_update.upgrade();
                let updating = job.as_ref().is_some_and(|j| j.targets.contains(&d.id));
                let title = if updating { tr("升级中…", "Updating…") } else { tr("远程升级", "Remote Update") };
                let sub = if updating { None } else { upd_sub };
                if menu_item_enabled(ui, Some(ic::UPDATE), title, sub, false, false, online && job.is_none()).clicked() {
                    ui.close();
                    self.trigger_remote_update(ui.ctx(), d.id, d.name.clone());
                }
            }
            if self.fleet_mode
                && menu_item_enabled(ui, Some(ic::GEAR), tr("远程配置", "Remote Config"), None, false, false, online).clicked()
            {
                ui.close();
                self.open_remote_config(ui.ctx(), d.id, d.name.clone(), d.platform);
            }
            self.power_tiles(ui, d, online);
        }
        if d.listed {
            if menu_item(ui, Some(ic::RENAME), tr("重命名", "Rename"), None, false, false).clicked() {
                self.renaming = Some((d.id, d.name.clone()));
                ui.close();
            }
            menu_sep(ui);
            let toggle_hint = tr(
                "打开后，它控制本机和传文件都不用确认；关闭后每次都会先问你",
                "On: it controls this computer and sends files without asking. Off: you are asked every time",
            );
            if menu_toggle(ui, ic::SHIELD, tr("连入免确认", "Auto-accept"), d.auto, true, toggle_hint).clicked() {
                let auto = !d.auto;
                self.b.act(&format!("auto\t{}\t{}", d.id, auto as u8));
                self.scroll_to_dev = Some(d.id);
                self.highlight_dev = Some((d.id, Instant::now()));
                let msg = if auto {
                    if is_en() {
                        if d.phone {
                            format!("\"{}\" can now connect to this PC without confirmation", d.name)
                        } else {
                            format!(
                                "\"{}\" can now connect without confirmation (set it on the other device too for two-way auto-accept)",
                                d.name
                            )
                        }
                    } else if d.phone {
                        format!("「{}」以后连入本机免确认", d.name)
                    } else {
                        format!("「{}」以后连入本机免确认（如需双向免确认，请在对方设备同样设置）", d.name)
                    }
                } else if is_en() {
                    format!("\"{}\" will now ask before connecting to this PC", d.name)
                } else {
                    format!("「{}」以后连入本机需确认", d.name)
                };
                self.toast(Tone::Ok, msg);
            }
        }
        if d.listed || can_term {
            menu_sep(ui);
        }
        if menu_item(ui, Some(ic::DEL), tr("删除", "Remove"), None, false, true).clicked() {
            ui.close();
            let there = matches!(d.status, Status::Online { .. } | Status::Unreachable);
            self.confirm = Some(Confirm { id: d.id, name: d.name.clone(), what: ConfirmWhat::Remove { there } });
        }
    }

    pub(super) fn text_send_dialog(&mut self, ctx: &egui::Context) {
        let Some(mut m) = self.text_send.take() else { return };
        let online = self.b.text_target_online(m.id);
        m.offline = online != Some(true);
        let mut cancel = ctx.input(|i| i.key_pressed(egui::Key::Escape));
        let mut send = ctx.input_mut(|i| i.consume_key(egui::Modifiers::COMMAND, egui::Key::Enter));
        cancel |= chrome_dialog(ctx, "text-send", 400.0, |ui| {
            ui.horizontal(|ui| {
                let title = if is_en() { format!("Send to \"{}\"", m.name) } else { format!("发给「{}」", m.name) };
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    let (r, resp) = ui.allocate_exact_size(Vec2::splat(26.0), Sense::click());
                    let hot = ui.rect_contains_pointer(r);
                    if hot {
                        ui.painter().rect_filled(r, 8.0, pal().fill_hover);
                    }
                    glyph(ui.painter(), r.center(), ic::CLOSE, 13.0, if hot { pal().text } else { pal().text2 });
                    if resp.on_hover_cursor(egui::CursorIcon::PointingHand).clicked() {
                        cancel = true;
                    }
                    ui.with_layout(Layout::left_to_right(Align::Center), |ui| {
                        ui.add(egui::Label::new(RichText::new(title).font(bold(16.0)).color(pal().text)).truncate());
                    });
                });
            });
            ui.add_space(12.0);
            Frame::new()
                .fill(pal().fill)
                .stroke(Stroke::new(1.0, pal().stroke))
                .corner_radius(12.0)
                .inner_margin(Margin::symmetric(12, 10))
                .show(ui, |ui| {
                    egui::ScrollArea::vertical().max_height(132.0).show(ui, |ui| {
                        let e = ui.add(
                            TextEdit::multiline(&mut m.body)
                                .id(Id::new("text_send_input"))
                                .frame(Frame::NONE)
                                .font(font(13.5))
                                .text_color(pal().text)
                                .desired_width(f32::INFINITY)
                                .desired_rows(4)
                                .hint_text(RichText::new(tr("输入或粘贴文字、链接…", "Type or paste text or a link…")).color(pal().text3)),
                        );
                        if m.focus {
                            e.request_focus();
                            m.focus = false;
                        }
                    });
                });
            ui.add_space(16.0);
            ui.horizontal(|ui| {
                let shortcut = if cfg!(target_os = "macos") {
                    tr("⌘+Enter 发送", "⌘+Enter to send")
                } else {
                    tr("Ctrl+Enter 发送", "Ctrl+Enter to send")
                };
                let error = m.error();
                let enabled = online.is_some() && error.is_none() && !m.body.trim().is_empty();
                send &= enabled;
                let color = if error.is_some() { pal().danger } else { pal().text3 };
                ui.label(RichText::new(error.unwrap_or(shortcut)).size(12.0).color(color));
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    ui.spacing_mut().item_spacing.x = 8.0;
                    let send_label = if online.is_none() {
                        tr("不可发送", "Unavailable")
                    } else if m.offline { tr("存入待取", "Queue") } else { tr("发送", "Send") };
                    if Btn::new(send_label).look(Look::Primary).enabled(enabled).height(34.0).min_width(82.0).show(ui).clicked() {
                        send = true;
                    }
                    if Btn::new(tr("取消", "Cancel")).height(34.0).min_width(72.0).show(ui).clicked() {
                        cancel = true;
                    }
                });
            });
        });
        if !cancel && !send {
            self.text_send = Some(m);
            return;
        }
        card_files::clear_text_input(ctx);
        if !cancel {
            self.file_request(FileCommand::SendText { peer: m.id, text: m.body });
        }
    }
}
