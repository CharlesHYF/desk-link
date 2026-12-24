/*!
 * 防窥遮罩的画面效果，两个平台的遮罩和设置页的预览都用这里画出的像素
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::sync::atomic::{AtomicU8, Ordering};

use crate::i18n::tr;

/// 画面按这个高度计算，再按整数倍放大到屏幕，占用的处理器不随分辨率增加。
const BASE_HEIGHT: u32 = 540;
/// 极光左右方向变化平缓，相邻两列用同样的颜色，只算一次。
const AURORA_COLUMN: usize = 2;
/// 光带下沿以下淡出的高度，占画面高度的比例。
const CURTAIN_EDGE: f32 = 0.04;
/// 光带的颜色分成多少级，每帧算一次，画每个像素时直接取。
const SHADE_STEPS: usize = 256;
/// 每秒画多少次。
pub const FRAMES_PER_SECOND: u32 = 24;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
#[repr(u8)]
pub enum CoverLook {
    #[default]
    Plain,
    CodeRain,
    Starfield,
    Aurora,
}

/// 设置里选中的效果，启动遮罩时读取。
static SELECTED: AtomicU8 = AtomicU8::new(CoverLook::Plain as u8);

impl CoverLook {
    pub const ALL: [Self; 4] = [Self::Plain, Self::CodeRain, Self::Starfield, Self::Aurora];

    /// 写在设置文件和遮罩进程参数里的名称。
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Plain => "plain",
            Self::CodeRain => "code-rain",
            Self::Starfield => "starfield",
            Self::Aurora => "aurora",
        }
    }

    /// 认不出的名称按默认效果处理。
    pub fn parse(name: &str) -> Self {
        Self::ALL.into_iter().find(|look| look.as_str() == name.trim()).unwrap_or_default()
    }

    pub fn title(self) -> &'static str {
        match self {
            Self::Plain => tr("默认", "Default"),
            Self::CodeRain => tr("代码雨", "Code Rain"),
            Self::Starfield => tr("星空", "Starfield"),
            Self::Aurora => tr("极光", "Aurora"),
        }
    }

    pub fn is_animated(self) -> bool {
        self != Self::Plain
    }

    pub fn select(self) {
        SELECTED.store(self as u8, Ordering::Relaxed);
    }

    pub fn selected() -> Self {
        Self::ALL[usize::from(SELECTED.load(Ordering::Relaxed)) % Self::ALL.len()]
    }
}

/// 一块屏幕的画面。像素是 0x00RRGGBB，从左上角开始逐行排列。
pub struct CoverArt {
    look: CoverLook,
    width: usize,
    height: usize,
    pixels: Vec<u32>,
}

impl CoverArt {
    /// `screen_width`、`screen_height` 是屏幕的实际像素数。
    pub fn for_screen(look: CoverLook, screen_width: u32, screen_height: u32) -> Self {
        let scale = Self::scale_for(screen_height);
        Self::new(look, screen_width.div_ceil(scale) as usize, screen_height.div_ceil(scale) as usize)
    }

    /// 一个画面像素占几个屏幕像素。
    pub fn scale_for(screen_height: u32) -> u32 {
        (screen_height / BASE_HEIGHT).max(1)
    }

    pub fn new(look: CoverLook, width: usize, height: usize) -> Self {
        let (width, height) = (width.max(1), height.max(1));
        Self { look, width, height, pixels: vec![0; width * height] }
    }

    pub fn width(&self) -> usize {
        self.width
    }

    pub fn height(&self) -> usize {
        self.height
    }

    /// 画出开始后第 `seconds` 秒的画面，同样的时间得到同样的画面。
    pub fn draw(&mut self, seconds: f32) -> &[u32] {
        self.pixels.fill(0);
        match self.look {
            CoverLook::Plain => {}
            CoverLook::CodeRain => self.draw_code_rain(seconds),
            CoverLook::Starfield => self.draw_starfield(seconds),
            CoverLook::Aurora => self.draw_aurora(seconds),
        }
        &self.pixels
    }

    pub fn pixels(&self) -> &[u32] {
        &self.pixels
    }

    /// 叠加一点颜色，超出最大值时截断，画面以外的忽略。
    fn add(&mut self, x: i32, y: i32, color: [f32; 3]) {
        if x < 0 || y < 0 || x as usize >= self.width || y as usize >= self.height {
            return;
        }
        let pixel = &mut self.pixels[y as usize * self.width + x as usize];
        *pixel = add_color(*pixel, color.map(|channel| channel as u32));
    }

    fn draw_code_rain(&mut self, seconds: f32) {
        const CELL_WIDTH: usize = 8;
        const CELL_HEIGHT: usize = 10;
        let rows = self.height.div_ceil(CELL_HEIGHT) as f32;
        for column in 0..self.width.div_ceil(CELL_WIDTH) {
            // 每一列有两串字符，速度、长度和起点都不同
            for stream in 0..2 {
                let seed = column as u32 * 2 + stream;
                let speed = 5.0 + 13.0 * noise(seed, 1);
                let tail = 8.0 + 20.0 * noise(seed, 2);
                let cycle = rows + tail + 30.0 * noise(seed, 3);
                let travelled = seconds * speed + cycle * noise(seed, 4);
                let head = (travelled % cycle).floor();
                let first = (head - tail).max(0.0) as i32;
                for row in first..=(head.min(rows - 1.0) as i32) {
                    let age = (head - row as f32) / tail;
                    let changes = (seconds * (1.0 + 5.0 * noise(seed ^ row as u32, 5))) as u32;
                    let glyph = hash(seed.wrapping_mul(977) ^ row as u32, changes) as usize % GLYPHS.len();
                    let color = if age <= 0.0 { [205.0, 255.0, 220.0] } else { green(1.0 - age) };
                    self.draw_glyph(column * CELL_WIDTH + 1, row as usize * CELL_HEIGHT + 1, &GLYPHS[glyph], color);
                }
            }
        }
    }

    /// 字形左右翻转，看上去不是普通文字。
    fn draw_glyph(&mut self, left: usize, top: usize, glyph: &[u8; 5], color: [f32; 3]) {
        for (x, bits) in glyph.iter().rev().enumerate() {
            for y in (0..7).filter(|y| bits >> y & 1 == 1) {
                self.add((left + x) as i32, (top + y) as i32, color);
            }
        }
    }

    fn draw_starfield(&mut self, seconds: f32) {
        const STAR_COUNT: u32 = 900;
        const TRAIL_STEPS: i32 = 24;
        /// 比这个距离近的星星画成两个像素宽。
        const NEAR: f32 = 0.45;
        let (center_x, center_y) = (self.width as f32 / 2.0, self.height as f32 / 2.0);
        for star in 0..STAR_COUNT {
            let speed = 0.05 + 0.09 * noise(star, 1);
            let distance = 1.0 - (seconds * speed + noise(star, 2)).fract();
            let x = (noise(star, 3) - 0.5) * 2.0;
            let y = (noise(star, 4) - 0.5) * 2.0;
            let tint = noise(star, 5);
            let color = [190.0 + 65.0 * tint, 215.0, 255.0 - 50.0 * tint];
            // 越近越亮，拖尾越长
            let brightness = (1.0 - distance).powf(1.3);
            for step in 0..TRAIL_STEPS {
                let depth = distance + step as f32 * 0.004 * (1.0 - distance);
                let point_x = center_x + x / depth * center_x * 0.35;
                let point_y = center_y + y / depth * center_x * 0.35;
                let fade = brightness * (1.0 - step as f32 / TRAIL_STEPS as f32);
                let light = color.map(|channel| channel * fade);
                self.add(point_x as i32, point_y as i32, light);
                if distance < NEAR {
                    self.add(point_x as i32 + 1, point_y as i32, light);
                }
            }
        }
    }

    fn draw_aurora(&mut self, seconds: f32) {
        const STAR_COUNT: u32 = 160;
        let (width, height) = (self.width as f32, self.height as f32);
        for star in 0..STAR_COUNT {
            let twinkle = 0.55 + 0.45 * (seconds * (0.4 + noise(star, 1)) + 6.0 * noise(star, 2)).sin();
            let position = ((noise(star, 3) * width) as i32, (noise(star, 4) * height) as i32);
            self.add(position.0, position.1, [150.0 * twinkle, 165.0 * twinkle, 190.0 * twinkle]);
        }
        let shades = curtain_shades();
        for x in (0..self.width).step_by(AURORA_COLUMN) {
            let along = x as f32 / width;
            for curtain in 0..3 {
                self.draw_curtain(x, along, curtain as f32, seconds, &shades);
            }
        }
    }

    /// 一条光带从第 `x` 列开始的两列：下沿清楚，往上慢慢变淡并从绿变紫。
    fn draw_curtain(&mut self, x: usize, along: f32, curtain: f32, seconds: f32, shades: &Shades) {
        let time = seconds * (0.16 + 0.05 * curtain) + curtain * 9.0;
        let sway = (along * 4.3 + time).sin() * 0.09 + (along * 9.7 - time * 1.7).sin() * 0.035;
        let base = 0.48 + 0.13 * curtain + sway;
        let folds = 0.6 + 0.4 * (along * 46.0 + (along * 11.0 + time * 2.0).sin() * 3.0 + time * 3.0).sin();
        let strength = folds * (0.45 + 0.55 * (along * 2.6 - time * 1.3 + curtain).sin()).max(0.0);
        if strength == 0.0 {
            return;
        }

        let reach = 0.26 + 0.16 * (along * 7.0 + time * 1.1).sin().abs();
        let height = self.height as f32;
        let to_row = |place: f32| (place * height).ceil().clamp(0.0, height) as usize;
        let (top, middle, bottom) = (to_row(base - reach), to_row(base), to_row(base + CURTAIN_EDGE));
        let columns = x..(x + AURORA_COLUMN).min(self.width);
        let strength = (strength * 256.0) as u32;
        // 每往下一行，在颜色表里前进固定的距离，用带 16 位小数的整数表示，避免逐行换算小数
        let to_shade = |ratio: f32| (ratio * SHADE_STEPS as f32 * 65536.0) as usize;
        for (rows, size) in [(top..middle, reach), (middle..bottom, CURTAIN_EDGE)] {
            let mut place = to_shade(1.0 + (rows.start as f32 / height - base) / size);
            let step = to_shade(1.0 / (size * height));
            for row in self.pixels.chunks_exact_mut(self.width).take(rows.end).skip(rows.start) {
                let shade = shades[(place >> 16).min(shades.len() - 1)];
                place += step;
                let color = shade.map(|channel| (channel * strength) >> 8);
                for pixel in &mut row[columns.clone()] {
                    *pixel = add_color(*pixel, color);
                }
            }
        }
    }
}

/// 光带从上端到下沿的颜色，前一半在下沿以上，后一半是下沿以下的淡出。
type Shades = [[u32; 3]; SHADE_STEPS * 2];

fn curtain_shades() -> Shades {
    std::array::from_fn(|step| {
        let place = step as f32 / SHADE_STEPS as f32;
        let light = (1.0 - (1.0 - place).abs()).powi(2);
        let violet = (1.0 - place).max(0.0);
        let color = [30.0 + 120.0 * violet, 210.0 - 150.0 * violet, 120.0 + 70.0 * violet];
        color.map(|channel| (channel * light) as u32)
    })
}

fn green(brightness: f32) -> [f32; 3] {
    let level = brightness.clamp(0.0, 1.0).powf(1.4);
    [20.0 * level, 225.0 * level, 80.0 * level]
}

fn add_color(pixel: u32, [red, green, blue]: [u32; 3]) -> u32 {
    let mix = |shift: u32, extra: u32| ((pixel >> shift & 0xff) + extra).min(255) << shift;
    mix(16, red) | mix(8, green) | mix(0, blue)
}

/// 由编号得到固定的随机数，不用保存每颗星、每串字符的状态。
fn hash(value: u32, salt: u32) -> u32 {
    let mut mixed = value.wrapping_mul(0x9e37_79b1) ^ salt.wrapping_mul(0x85eb_ca77);
    mixed = (mixed ^ mixed >> 15).wrapping_mul(0x2c1b_3c6d);
    mixed = (mixed ^ mixed >> 12).wrapping_mul(0x297a_2d39);
    mixed ^ mixed >> 15
}

fn noise(value: u32, salt: u32) -> f32 {
    hash(value, salt) as f32 / u32::MAX as f32
}

/// 5x7 点阵：符号、数字和大写字母，每个字节是一列，最低位在最上面。
const GLYPHS: [[u8; 5]; 48] = [
    [0x14, 0x7f, 0x14, 0x7f, 0x14],
    [0x24, 0x2a, 0x7f, 0x2a, 0x12],
    [0x23, 0x13, 0x08, 0x64, 0x62],
    [0x36, 0x49, 0x55, 0x22, 0x50],
    [0x08, 0x2a, 0x1c, 0x2a, 0x08],
    [0x08, 0x08, 0x3e, 0x08, 0x08],
    [0x20, 0x10, 0x08, 0x04, 0x02],
    [0x3e, 0x51, 0x49, 0x45, 0x3e],
    [0x00, 0x42, 0x7f, 0x40, 0x00],
    [0x42, 0x61, 0x51, 0x49, 0x46],
    [0x21, 0x41, 0x45, 0x4b, 0x31],
    [0x18, 0x14, 0x12, 0x7f, 0x10],
    [0x27, 0x45, 0x45, 0x45, 0x39],
    [0x3c, 0x4a, 0x49, 0x49, 0x30],
    [0x01, 0x71, 0x09, 0x05, 0x03],
    [0x36, 0x49, 0x49, 0x49, 0x36],
    [0x06, 0x49, 0x49, 0x29, 0x1e],
    [0x08, 0x14, 0x22, 0x41, 0x00],
    [0x14, 0x14, 0x14, 0x14, 0x14],
    [0x00, 0x41, 0x22, 0x14, 0x08],
    [0x02, 0x01, 0x51, 0x09, 0x06],
    [0x32, 0x49, 0x79, 0x41, 0x3e],
    [0x7e, 0x11, 0x11, 0x11, 0x7e],
    [0x7f, 0x49, 0x49, 0x49, 0x36],
    [0x3e, 0x41, 0x41, 0x41, 0x22],
    [0x7f, 0x41, 0x41, 0x22, 0x1c],
    [0x7f, 0x49, 0x49, 0x49, 0x41],
    [0x7f, 0x09, 0x09, 0x09, 0x01],
    [0x3e, 0x41, 0x49, 0x49, 0x7a],
    [0x7f, 0x08, 0x08, 0x08, 0x7f],
    [0x00, 0x41, 0x7f, 0x41, 0x00],
    [0x20, 0x40, 0x41, 0x3f, 0x01],
    [0x7f, 0x08, 0x14, 0x22, 0x41],
    [0x7f, 0x40, 0x40, 0x40, 0x40],
    [0x7f, 0x02, 0x0c, 0x02, 0x7f],
    [0x7f, 0x04, 0x08, 0x10, 0x7f],
    [0x3e, 0x41, 0x41, 0x41, 0x3e],
    [0x7f, 0x09, 0x09, 0x09, 0x06],
    [0x3e, 0x41, 0x51, 0x21, 0x5e],
    [0x7f, 0x09, 0x19, 0x29, 0x46],
    [0x46, 0x49, 0x49, 0x49, 0x31],
    [0x01, 0x01, 0x7f, 0x01, 0x01],
    [0x3f, 0x40, 0x40, 0x40, 0x3f],
    [0x1f, 0x20, 0x40, 0x20, 0x1f],
    [0x3f, 0x40, 0x38, 0x40, 0x3f],
    [0x63, 0x14, 0x08, 0x14, 0x63],
    [0x07, 0x08, 0x70, 0x08, 0x07],
    [0x61, 0x51, 0x49, 0x45, 0x43],
];

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn names_round_trip_and_unknown_ones_fall_back() {
        for look in CoverLook::ALL {
            assert_eq!(CoverLook::parse(look.as_str()), look);
        }
        assert_eq!(CoverLook::parse("from-a-newer-version"), CoverLook::Plain);
    }

    #[test]
    fn animated_looks_move_and_the_plain_one_stays_black() {
        for look in CoverLook::ALL {
            let mut art = CoverArt::for_screen(look, 1920, 1080);
            assert_eq!((art.width(), art.height()), (960, 540));
            let first = art.draw(3.0).to_vec();
            let is_lit = first.iter().any(|pixel| *pixel != 0);
            let is_moving = art.draw(3.5) != first;
            assert_eq!((is_lit, is_moving), (look.is_animated(), look.is_animated()), "{look:?}");
            assert_eq!(art.draw(3.0), first, "{look:?}");
        }
    }

    #[test]
    fn every_screen_shape_is_covered() {
        for (width, height) in [(1, 1), (1366, 768), (1080, 1920), (3840, 2160), (5120, 1440)] {
            for look in CoverLook::ALL {
                let mut art = CoverArt::for_screen(look, width, height);
                let scale = CoverArt::scale_for(height) as usize;
                assert!(art.width() * scale >= width as usize && art.height() * scale >= height as usize);
                assert_eq!(art.draw(1.0).len(), art.width() * art.height());
            }
        }
    }
}
