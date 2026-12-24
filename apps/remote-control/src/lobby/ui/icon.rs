/*!
 * 首页使用的线条图标，按 SVG 路径绘制，两个系统显示一致
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{cell::RefCell, collections::HashMap, f32::consts::TAU, sync::Arc};

use egui::{
    Color32, Painter, Pos2, Shape, Vec2,
    epaint::{PathShape, PathStroke},
    pos2, vec2,
};

/// 一段折线，坐标以画布边长为 1。
struct Stroke {
    points: Vec<Pos2>,
    is_closed: bool,
}

struct Outline {
    /// 线宽与画布边长的比值
    width: f32,
    strokes: Vec<Stroke>,
}

/// 图标代码用私有区字符，沿用调用处的 `char` 类型。
pub(in crate::lobby) mod ic {
    macro_rules! icons {
        ($($name:ident = $code:literal, $grid:literal, $width:literal, $path:literal;)*) => {
            $(pub const $name: char = $code;)*

            /// 图标的画布边长、线宽和路径。
            pub(super) fn source(icon: char) -> Option<(f32, f32, &'static str)> {
                match icon {
                    $($name => Some(($grid, $width, $path)),)*
                    _ => None,
                }
            }

            #[cfg(test)]
            pub(super) const ALL: &[char] = &[$($name),*];
        };
    }

    icons! {
        DESKTOP = '\u{E001}', 24.0, 1.7, "R3.5 4.5 17 11.5 2M12 16v4M8.5 20h7";
        LAPTOP = '\u{E002}', 24.0, 1.7, "R5 5.5 14 10 1.8M3 18.5h18";
        PHONE = '\u{E003}', 24.0, 1.7, "R7 3 10 18 2.4M11 18h2";
        TABLET = '\u{E004}', 24.0, 1.7, "R4.5 3.5 15 17 2.2M11 17.5h2";
        DEVICES = '\u{E005}', 24.0, 1.7, "M12 16.5H5A1.5 1.5 0 013.5 15V6.5A1.5 1.5 0 015 5h12a1.5 1.5 0 011.5 1.5V8M7.5 20H12M10 16.5V20R15 11 6 9.5 1.4";
        ASSIST = '\u{E006}', 24.0, 1.7, "R3.5 4.5 17 11.5 2M8.5 20h7M12 16v4M9.5 10.2h5M12.4 8l2.2 2.2-2.2 2.2";
        GEAR = '\u{E007}', 24.0, 1.7, "O12 12 3M12 3.5v2M12 18.5v2M3.5 12h2M18.5 12h2M6 6l1.4 1.4M16.6 16.6L18 18M6 18l1.4-1.4M16.6 7.4L18 6";
        COPY = '\u{E008}', 16.0, 1.4, "R5.5 5.5 8 8 1.5M10.5 5.5V3.8A1.3 1.3 0 009.2 2.5H3.8A1.3 1.3 0 002.5 3.8v5.4a1.3 1.3 0 001.3 1.3h1.7";
        LINK = '\u{E009}', 16.0, 1.4, "M7 9a3 3 0 004.2.2l2-2a3 3 0 00-4.2-4.2l-.8.8M9 7a3 3 0 00-4.2-.2l-2 2A3 3 0 007 13l.8-.8";
        MORE = '\u{E00A}', 16.0, 2.0, "M3.5 8h.01M8 8h.01M12.5 8h.01";
        DEL = '\u{E00B}', 16.0, 1.4, "M2.5 4.5h11M6.5 4.5V2.8h3v1.7M4 4.5l.7 8.7h6.6l.7-8.7";
        RENAME = '\u{E00C}', 16.0, 1.4, "M10.9 2.8l2.3 2.3-7.6 7.6-3 .7.7-3zM9.3 4.4l2.3 2.3";
        TERM = '\u{E00D}', 24.0, 1.7, "R3.5 4.5 17 15 2.2M7.5 9.5l3 2.5-3 2.5M12.5 15h4";
        CHECK = '\u{E00E}', 16.0, 1.8, "M3.5 8.5l3 3 6-7";
        CLOSE = '\u{E00F}', 16.0, 1.6, "M4 4l8 8M12 4l-8 8";
        WARN = '\u{E010}', 24.0, 1.7, "M12 4.2l8.6 14.9a.6.6 0 01-.5.9H3.9a.6.6 0 01-.5-.9zM12 10v4.2M12 17v.01";
        INFO = '\u{E011}', 24.0, 1.7, "O12 12 8.5M12 11v5M12 8v.01";
        OK = '\u{E012}', 24.0, 1.7, "O12 12 8.5M8.2 12.3l2.6 2.6 5-5.4";
        ERR = '\u{E013}', 24.0, 1.7, "O12 12 8.5M9.2 9.2l5.6 5.6M14.8 9.2l-5.6 5.6";
        SHIELD = '\u{E014}', 24.0, 1.7, "M12 3.5l7 2.6v5.4c0 4.3-2.8 7.5-7 9-4.2-1.5-7-4.7-7-9V6.1zM8.9 12l2.2 2.2 4-4.3";
        PLUS = '\u{E015}', 16.0, 1.6, "M8 3.5v9M3.5 8h9";
        GLOBE = '\u{E016}', 16.0, 1.25, "O8 8 6M2 8h12M8 2c1.7 1.8 2.5 3.8 2.5 6S9.7 12.2 8 14C6.3 12.2 5.5 10.2 5.5 8S6.3 3.8 8 2z";
        WIFI = '\u{E017}', 24.0, 1.7, "M3.5 9.5a12.4 12.4 0 0117 0M6.6 13a7.9 7.9 0 0110.8 0M9.6 16.3a3.6 3.6 0 014.8 0M12 19.5v.01";
        SERVER = '\u{E018}', 24.0, 1.7, "R3.5 4.5 17 6.5 1.8R3.5 13 17 6.5 1.8M7.5 7.8v.01M7.5 16.2v.01M11 7.8h5.5M11 16.2h5.5";
        LOCK = '\u{E019}', 24.0, 1.7, "R5 10.5 14 9.5 2M8 10.5V8a4 4 0 018 0v2.5M12 14.5v2";
        KEY = '\u{E01A}', 24.0, 1.7, "O8.2 15.8 4.2M11.2 12.8L19.5 4.5M15.5 8.5l2.8 2.8M18 6l2 2";
        POWER = '\u{E01B}', 24.0, 1.7, "M12 3.8v8M7 6.8a7.6 7.6 0 1010 0";
        BOT = '\u{E01C}', 24.0, 1.7, "R4.5 8 15 11 2.6M12 8V4.6M12 4.4v.01M9.3 12.6v1.6M14.7 12.6v1.6M2.6 12.5v2.6M21.4 12.5v2.6";
        SERVICE = '\u{E01D}', 24.0, 1.7, "M12 4l8.5 4.5L12 13 3.5 8.5zM3.5 12.5L12 17l8.5-4.5M3.5 16.5L12 21l8.5-4.5";
        BOLT = '\u{E01E}', 24.0, 1.7, "M13 3.5L5.5 13.4h5.2L10 20.5l8-10.3h-5.4z";
        PULSE = '\u{E01F}', 24.0, 1.7, "M3 12.5h4.2l2.3-6.6 4.6 12.2 2.5-5.6H21";
        REFRESH = '\u{E020}', 16.0, 1.5, "M13.2 8A5.2 5.2 0 1111.6 4.3M13.2 2.3v2.9h-2.9";
        THEME = '\u{E021}', 24.0, 1.7, "M19.6 14.4A8 8 0 019.6 4.4a8 8 0 1010 10z";
        UPDATE = '\u{E030}', 24.0, 1.7, "O12 12 8.5M12 16V8.2M8.6 11.4L12 8l3.4 3.4";
        RESTART = '\u{E031}', 24.0, 1.7, "M19.5 12a7.5 7.5 0 11-2.6-5.7M19.5 3.6v4.2h-4.2";
        KEYBOARD = '\u{E022}', 24.0, 1.7, "R3 6.5 18 11.5 2.2M7 10.3v.01M10.3 10.3v.01M13.7 10.3v.01M17 10.3v.01M8 14.2h8";
        CHEVRON_DOWN = '\u{E023}', 16.0, 1.6, "M4 6l4 4 4-4";
        CHEVRON_UP = '\u{E024}', 16.0, 1.6, "M4 10l4-4 4 4";
        OPEN_EXTERNAL = '\u{E025}', 16.0, 1.4, "M9.5 2.8h3.7v3.7M13 3L7.6 8.4M11.5 9v3a1.3 1.3 0 01-1.3 1.3H4A1.3 1.3 0 012.7 12V5.8A1.3 1.3 0 014 4.5h3";
        FILE = '\u{E026}', 24.0, 1.7, "M13.5 3.5H7A1.5 1.5 0 005.5 5v14A1.5 1.5 0 007 20.5h10a1.5 1.5 0 001.5-1.5V8.5zM13.5 3.5v5h5";
        FOLDER = '\u{E027}', 24.0, 1.7, "M3.5 7.5A1.5 1.5 0 015 6h4.2l2 2H19a1.5 1.5 0 011.5 1.5v8A1.5 1.5 0 0119 19H5a1.5 1.5 0 01-1.5-1.5z";
        TEXT = '\u{E028}', 24.0, 1.7, "M5 6.5h14M5 12h14M5 17.5h8.5";
        SHARE = '\u{E029}', 16.0, 1.5, "M8 10V2.5M5 5.5l3-3 3 3M3.5 8v4.5a1 1 0 001 1h7a1 1 0 001-1V8";
        EYE = '\u{E02A}', 16.0, 1.4, "M1.5 8S3.9 3.5 8 3.5 14.5 8 14.5 8 12.1 12.5 8 12.5 1.5 8 1.5 8zO8 8 2";
        EYE_OFF = '\u{E02B}', 16.0, 1.4, "M2 2l12 12M6.6 3.7A6.6 6.6 0 018 3.5C12.1 3.5 14.5 8 14.5 8a11 11 0 01-2 2.6M4.3 5.1A11 11 0 001.5 8S3.9 12.5 8 12.5a6.4 6.4 0 002.9-.7M6.6 6.6a2 2 0 002.8 2.8";
        CLOCK = '\u{E02C}', 24.0, 1.7, "O12 12 8.5M12 7.2V12l3.2 2";
        USER = '\u{E02D}', 24.0, 1.7, "O12 8.5 4M4.5 20c.8-3.5 3.8-6 7.5-6s6.7 2.5 7.5 6";
        ARROW_RIGHT = '\u{E02E}', 16.0, 1.6, "M3 8h9.5M8.5 4l4 4-4 4";
        ARROW_LEFT = '\u{E032}', 16.0, 1.6, "M13 8H3.5M7.5 4l-4 4 4 4";
        ARROW_UP = '\u{E033}', 16.0, 1.6, "M8 13V3.5M4 7.5l4-4 4 4";
        TRANSFER = '\u{E034}', 24.0, 1.7, "M20 8.5H5M8.5 5L5 8.5 8.5 12M4 15.5h15M15.5 12l3.5 3.5-3.5 3.5";
        HOME = '\u{E035}', 24.0, 1.7, "M4 11.5L12 4.5l8 7M6 10v9.5h12V10M10 19.5v-5h4v5";
        DISK = '\u{E036}', 24.0, 1.7, "R3.5 13 17 6.5 1.8M4 13.6L6.4 6A1.6 1.6 0 017.9 4.8h8.2A1.6 1.6 0 0117.6 6L20 13.6M16.8 16.2v.01";
        PICTURE = '\u{E037}', 24.0, 1.7, "R3.5 4.5 17 15 2M4.2 17l4.6-4.8 4 4.2 2.6-2.6 4.4 4.2M15.6 8.8v.01";
        VIDEO = '\u{E038}', 24.0, 1.7, "R3.5 5 17 14 2M10 9.2v5.6l4.8-2.8z";
        MUSIC = '\u{E039}', 24.0, 1.7, "M9 17.3V6l10-2v11.3O6.7 17.3 2.3O16.7 15.3 2.3";
        DOWNLOAD = '\u{E03A}', 24.0, 1.7, "M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19.5h14";
        UNFOLD = '\u{E03B}', 16.0, 1.6, "M5 6.2l3-3 3 3M5 9.8l3 3 3-3";
        ROUTE = '\u{E03C}', 24.0, 1.7, "M3 17h3a6 6 0 0112 0h3M18.5 14.5L21 17l-2.5 2.5O12 17 1.6";
        STOP = '\u{E02F}', 24.0, 1.7, "O12 12 8.5M6 6l12 12";
    }
}

thread_local! {
    static OUTLINES: RefCell<HashMap<char, Arc<Outline>>> = RefCell::default();
}

/// 以 `at` 为中心画图标，`size` 是画布边长，`angle` 是顺时针弧度。
pub(super) fn paint_icon(painter: &Painter, at: Pos2, icon: char, size: f32, color: Color32, angle: f32) {
    let Some(outline) = load_outline(icon) else { return };
    let width = outline.width * size;
    let turn = egui::emath::Rot2::from_angle(angle);
    let mut shapes = Vec::new();
    for stroke in &outline.strokes {
        let mut points = Vec::with_capacity(stroke.points.len());
        for point in &stroke.points {
            points.push(at + turn * (*point - pos2(0.5, 0.5)) * size);
        }
        let (Some(first), Some(last)) = (points.first().copied(), points.last().copied()) else { continue };
        let is_dot = (last - first).length() < 0.05 * size && !stroke.is_closed;
        if is_dot {
            shapes.push(Shape::circle_filled(first, 0.62 * width, color));
            continue;
        }
        if !stroke.is_closed {
            shapes.push(Shape::circle_filled(first, 0.5 * width, color));
            shapes.push(Shape::circle_filled(last, 0.5 * width, color));
        }
        shapes.push(Shape::Path(PathShape {
            points,
            closed: stroke.is_closed,
            fill: Color32::TRANSPARENT,
            stroke: PathStroke::new(width, color),
        }));
    }
    painter.extend(shapes);
}

fn load_outline(icon: char) -> Option<Arc<Outline>> {
    OUTLINES.with_borrow_mut(|outlines| {
        if let Some(outline) = outlines.get(&icon) {
            return Some(outline.clone());
        }
        let (grid, width, path) = ic::source(icon)?;
        let outline = Arc::new(Outline { width: width / grid, strokes: parse_path(path, grid) });
        outlines.insert(icon, outline.clone());
        Some(outline)
    })
}

/// 解析路径，除 SVG 命令外还认识 `O 圆心x 圆心y 半径` 和 `R 左 上 宽 高 圆角`。
fn parse_path(path: &str, grid: f32) -> Vec<Stroke> {
    let mut reader = Reader { bytes: path.as_bytes(), next: 0 };
    let mut pen = Pen::default();
    let mut command = b' ';
    while let Some(byte) = reader.peek() {
        if byte.is_ascii_alphabetic() {
            command = byte;
            reader.next += 1;
        }
        let base = if command.is_ascii_lowercase() { pen.at.to_vec2() } else { Vec2::ZERO };
        match command.to_ascii_uppercase() {
            b'M' => {
                pen.lift();
                pen.start(reader.point() + base);
                // 后面跟着的坐标按画线处理。
                command = if command == b'm' { b'l' } else { b'L' };
            }
            b'L' => pen.line_to(reader.point() + base),
            b'H' => pen.line_to(pos2(reader.number() + base.x, pen.at.y)),
            b'V' => pen.line_to(pos2(pen.at.x, reader.number() + base.y)),
            b'C' => {
                let controls = [reader.point() + base, reader.point() + base];
                pen.curve_to(controls, reader.point() + base);
            }
            b'S' => {
                let mirrored = pen.at + (pen.at - pen.control);
                let second = reader.point() + base;
                pen.curve_to([mirrored, second], reader.point() + base);
            }
            b'A' => {
                let radius = reader.number();
                reader.number();
                reader.number();
                let is_large = reader.flag();
                let is_clockwise = reader.flag();
                pen.arc_to(radius, is_large, is_clockwise, reader.point() + base);
            }
            b'Z' => pen.close(),
            b'O' => {
                let center = reader.point();
                pen.circle(center, reader.number());
            }
            b'R' => {
                let corner = reader.point();
                let size = reader.point().to_vec2();
                pen.rectangle(corner, size, reader.number());
            }
            _ => break,
        }
    }
    pen.lift();
    for stroke in &mut pen.strokes {
        for point in &mut stroke.points {
            *point = (point.to_vec2() / grid).to_pos2();
        }
    }
    pen.strokes
}

struct Reader<'path> {
    bytes: &'path [u8],
    next: usize,
}

impl Reader<'_> {
    /// 跳过分隔符，返回下一个字节。
    fn peek(&mut self) -> Option<u8> {
        while self.bytes.get(self.next).is_some_and(|byte| matches!(byte, b' ' | b',')) {
            self.next += 1;
        }
        self.bytes.get(self.next).copied()
    }

    fn number(&mut self) -> f32 {
        self.peek();
        let start = self.next;
        let mut has_point = false;
        while let Some(byte) = self.bytes.get(self.next) {
            let is_sign = matches!(byte, b'-' | b'+') && self.next == start;
            let is_point = *byte == b'.' && !has_point;
            if !(is_sign || is_point || byte.is_ascii_digit()) {
                break;
            }
            has_point |= is_point;
            self.next += 1;
        }
        std::str::from_utf8(&self.bytes[start..self.next]).ok().and_then(|text| text.parse().ok()).unwrap_or(0.0)
    }

    /// 弧线的标志只占一个字符，后面可以不带分隔符。
    fn flag(&mut self) -> bool {
        let value = self.peek();
        self.next += 1;
        value == Some(b'1')
    }

    fn point(&mut self) -> Pos2 {
        let x = self.number();
        pos2(x, self.number())
    }
}

#[derive(Default)]
struct Pen {
    at: Pos2,
    control: Pos2,
    points: Vec<Pos2>,
    strokes: Vec<Stroke>,
}

impl Pen {
    fn start(&mut self, point: Pos2) {
        self.points = vec![point];
        self.at = point;
        self.control = point;
    }

    fn line_to(&mut self, point: Pos2) {
        self.points.push(point);
        self.at = point;
        self.control = point;
    }

    fn curve_to(&mut self, controls: [Pos2; 2], end: Pos2) {
        const STEPS: usize = 10;
        let from = self.at.to_vec2();
        let [first, second] = [controls[0].to_vec2(), controls[1].to_vec2()];
        for step in 1..=STEPS {
            let along = step as f32 / STEPS as f32;
            let left = 1.0 - along;
            let point = from * left.powi(3)
                + first * (3.0 * left * left * along)
                + second * (3.0 * left * along * along)
                + end.to_vec2() * along.powi(3);
            self.points.push(point.to_pos2());
        }
        self.at = end;
        self.control = controls[1];
    }

    /// 圆弧，半径不够时按 SVG 的规定放大到刚好够。
    fn arc_to(&mut self, radius: f32, is_large: bool, is_clockwise: bool, end: Pos2) {
        let half = (end - self.at) / 2.0;
        let reach = half.length();
        if reach < 1e-4 {
            return;
        }
        let radius = radius.max(reach);
        let height = (radius * radius - reach * reach).max(0.0).sqrt();
        let side = if is_large == is_clockwise { -1.0 } else { 1.0 };
        let center = self.at + half + vec2(-half.y, half.x) / reach * height * side;
        let from = (self.at - center).angle();
        let mut sweep = (end - center).angle() - from;
        if is_clockwise && sweep < 0.0 {
            sweep += TAU;
        } else if !is_clockwise && sweep > 0.0 {
            sweep -= TAU;
        }
        let steps = (sweep.abs() / 0.26).ceil().max(2.0) as usize;
        for step in 1..steps {
            self.points.push(center + Vec2::angled(from + sweep * step as f32 / steps as f32) * radius);
        }
        self.line_to(end);
    }

    fn circle(&mut self, center: Pos2, radius: f32) {
        const STEPS: usize = 32;
        self.lift();
        for step in 0..STEPS {
            self.points.push(center + Vec2::angled(TAU * step as f32 / STEPS as f32) * radius);
        }
        self.finish(true);
    }

    fn rectangle(&mut self, corner: Pos2, size: Vec2, radius: f32) {
        self.lift();
        let far = corner + size;
        self.start(pos2(corner.x + radius, corner.y));
        self.line_to(pos2(far.x - radius, corner.y));
        self.arc_to(radius, false, true, pos2(far.x, corner.y + radius));
        self.line_to(pos2(far.x, far.y - radius));
        self.arc_to(radius, false, true, pos2(far.x - radius, far.y));
        self.line_to(pos2(corner.x + radius, far.y));
        self.arc_to(radius, false, true, pos2(corner.x, far.y - radius));
        self.line_to(pos2(corner.x, corner.y + radius));
        self.arc_to(radius, false, true, pos2(corner.x + radius, corner.y));
        self.points.pop();
        self.finish(true);
    }

    fn close(&mut self) {
        let start = self.points.first().copied().unwrap_or(self.at);
        if self.points.len() > 1 && self.points.last().is_some_and(|last| (*last - start).length() < 1e-3) {
            self.points.pop();
        }
        self.finish(true);
        self.at = start;
    }

    fn lift(&mut self) {
        self.finish(false);
    }

    fn finish(&mut self, is_closed: bool) {
        let points = std::mem::take(&mut self.points);
        if points.len() > 1 {
            self.strokes.push(Stroke { points, is_closed });
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn every_icon_draws_inside_its_canvas() {
        for icon in ic::ALL {
            let outline = load_outline(*icon).expect("the icon is listed");
            assert!(!outline.strokes.is_empty());
            for stroke in &outline.strokes {
                for point in &stroke.points {
                    let is_inside = (0.0..=1.0).contains(&point.x) && (0.0..=1.0).contains(&point.y);
                    assert!(is_inside, "U+{:04X} goes to {point:?}", *icon as u32);
                }
            }
        }
    }

    #[test]
    fn arc_flags_may_touch_the_next_number() {
        let strokes = parse_path("M0 5a5 5 0 0110 0", 10.0);
        let top = strokes[0].points.iter().map(|point| point.y).fold(f32::MAX, f32::min);
        assert!((0.0..0.01).contains(&top), "a clockwise half circle passes over the top: {top}");
    }

    #[test]
    fn a_small_arc_rounds_a_corner_inwards() {
        let strokes = parse_path("M8 0A2 2 0 0110 2", 10.0);
        for point in &strokes[0].points {
            assert!((*point - pos2(0.8, 0.2)).length() < 0.201, "{point:?} is on the circle around (8, 2)");
        }
    }

    #[test]
    fn a_large_arc_takes_the_long_way() {
        let strokes = parse_path("M5 0A5 5 0 110 5", 10.0);
        let right = strokes[0].points.iter().map(|point| point.x).fold(0.0, f32::max);
        assert!(right > 0.99, "three quarters of the circle: {right}");
    }
}
