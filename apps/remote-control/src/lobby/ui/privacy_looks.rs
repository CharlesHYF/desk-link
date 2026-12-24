/*!
 * 预览和选择防窥遮罩的效果
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use super::*;
use crate::privacy_look::{CoverArt, CoverLook, FRAMES_PER_SECOND};

const DIALOG_WIDTH: f32 = 680.0;
const CARD_GAP: f32 = 12.0;
const CARD_LABEL_HEIGHT: f32 = 28.0;
/// 预览按 1080p 屏幕计算。
const SCREEN_SIZE: (u32, u32) = (1920, 1080);
/// 默认效果的底色，Mac 的遮罩不是纯黑。
const PLAIN_COLOR: Color32 = if cfg!(target_os = "macos") { Color32::from_rgb(15, 18, 23) } else { Color32::BLACK };

/// 打开着的预览窗口。
pub(super) struct LookPicker {
    chosen: CoverLook,
    opened: Instant,
    screen: LookPreview,
    cards: Vec<LookPreview>,
}

impl LookPicker {
    pub(super) fn new(current: CoverLook) -> Self {
        let cards = CoverLook::ALL.map(|look| LookPreview::new(look, CoverArt::new(look, 320, 180)));
        Self { chosen: current, opened: Instant::now(), screen: full_screen(current), cards: cards.into() }
    }

    fn choose(&mut self, look: CoverLook) {
        self.chosen = look;
        self.screen = full_screen(look);
    }
}

fn full_screen(look: CoverLook) -> LookPreview {
    LookPreview::new(look, CoverArt::for_screen(look, SCREEN_SIZE.0, SCREEN_SIZE.1))
}

/// 一个效果的动态画面。
struct LookPreview {
    look: CoverLook,
    art: CoverArt,
    texture: Option<egui::TextureHandle>,
}

impl LookPreview {
    fn new(look: CoverLook, art: CoverArt) -> Self {
        Self { look, art, texture: None }
    }

    fn paint(&mut self, painter: &egui::Painter, area: Rect, radius: f32, seconds: f32) {
        if !self.look.is_animated() {
            painter.rect_filled(area, radius, PLAIN_COLOR);
            return;
        }
        let size = [self.art.width(), self.art.height()];
        let to_color = |pixel: &u32| Color32::from_rgb((pixel >> 16) as u8, (pixel >> 8) as u8, *pixel as u8);
        let colors = self.art.draw(seconds).iter().map(to_color).collect();
        let picture = egui::ColorImage::new(size, colors);
        let options = egui::TextureOptions::LINEAR;
        let texture = match &mut self.texture {
            Some(texture) => {
                texture.set(picture, options);
                texture
            }
            empty => {
                let name = format!("privacy-look-{}-{}", self.look.as_str(), size[0]);
                empty.insert(painter.ctx().load_texture(name, picture, options))
            }
        };
        let whole = Rect::from_min_max(Pos2::ZERO, pos2(1.0, 1.0));
        let shape = egui::epaint::RectShape::filled(area, radius, Color32::WHITE).with_texture(texture.id(), whole);
        painter.add(shape);
    }
}

/// Mac 的遮罩上还有两行说明，缩略图太小，不画文字。
fn paint_mac_text(painter: &egui::Painter, area: Rect) {
    let scale = area.width() / 1440.0;
    let title = tr("「书房电脑」正在控制这台 Mac", "\"Study PC\" is controlling this Mac");
    let text = tr(
        "防窥已开启，本机键盘和鼠标暂时不可用",
        "The privacy screen is on. The keyboard and mouse here are paused.",
    );
    let at = area.center();
    let white = |alpha: f32| Color32::WHITE.gamma_multiply(alpha);
    painter.text(at - vec2(0.0, 27.0 * scale), Align2::CENTER_CENTER, title, bold(34.0 * scale), white(0.92));
    painter.text(at + vec2(0.0, 21.0 * scale), Align2::CENTER_CENTER, text, font(17.0 * scale), white(0.6));
}

/// 一张可以点击的效果卡片，返回是否被点。
fn look_card(ui: &mut egui::Ui, preview: &mut LookPreview, width: f32, is_chosen: bool, seconds: f32) -> bool {
    const RADIUS: f32 = 10.0;
    let c = pal();
    let picture_height = width * 9.0 / 16.0;
    let (area, response) = ui.allocate_exact_size(vec2(width, picture_height + CARD_LABEL_HEIGHT), Sense::click());
    let title = preview.look.title();
    response.widget_info(|| WidgetInfo::selected(WidgetType::RadioButton, true, is_chosen, title));
    let picture = Rect::from_min_size(area.min, vec2(width, picture_height));
    preview.paint(ui.painter(), picture, RADIUS, seconds);
    let is_active = response.hovered() || response.has_focus();
    let border = if is_chosen {
        Stroke::new(2.0, c.accent)
    } else {
        Stroke::new(1.0, if is_active { c.stroke_hover } else { c.stroke })
    };
    ui.painter().rect_stroke(picture, RADIUS, border, StrokeKind::Outside);
    let color = if is_chosen { c.accent_text } else { c.text2 };
    let label = pos2(picture.center().x, area.bottom() - CARD_LABEL_HEIGHT / 2.0 + 2.0);
    ui.painter().text(label, Align2::CENTER_CENTER, title, font(13.0), color);
    response.on_hover_cursor(egui::CursorIcon::PointingHand).clicked()
}

impl App {
    /// 设置页 "防窥" 下面的一行：现在用的效果和更换按钮。
    pub(super) fn privacy_look_row(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let desc = tr("屏幕被遮住时显示的画面", "What the covered screens show");
        Item::new(Lead::Icon(ic::EYE), tr("防窥效果", "Privacy Screen Look"))
            .desc(desc)
            .enabled(snap.allow_control)
            .show(ui, |ui| {
                let button = Btn::new(tr("预览和更换", "Preview & Change")).enabled(snap.allow_control);
                if button.show(ui).clicked() {
                    self.look_picker = Some(LookPicker::new(snap.privacy_look));
                }
                ui.label(RichText::new(snap.privacy_look.title()).font(font(13.0)).color(pal().text2));
            });
    }

    pub(super) fn privacy_look_dialog(&mut self, ctx: &egui::Context) {
        let Some(mut picker) = self.look_picker.take() else { return };
        let (mut should_save, mut should_close) = (false, false);
        chrome_dialog(ctx, "privacy-look", DIALOG_WIDTH, |ui| {
            let text = tr("点一下切换预览，下次被控制时生效。", "Click one to preview it. Used from the next session.");
            dialog_head(ui, tr("防窥效果", "Privacy Screen Look"), text);
            let seconds = picker.opened.elapsed().as_secs_f32();
            let width = ui.available_width();
            let (area, _) = ui.allocate_exact_size(vec2(width, width * 9.0 / 16.0), Sense::hover());
            picker.screen.paint(ui.painter(), area, 12.0, seconds);
            if cfg!(target_os = "macos") {
                paint_mac_text(ui.painter(), area);
            }
            ui.add_space(16.0);
            let card_width = (width - 3.0 * CARD_GAP) / 4.0;
            let mut picked = None;
            ui.horizontal(|ui| {
                ui.spacing_mut().item_spacing.x = CARD_GAP;
                for card in &mut picker.cards {
                    let is_chosen = card.look == picker.chosen;
                    if look_card(ui, card, card_width, is_chosen, seconds) && !is_chosen {
                        picked = Some(card.look);
                    }
                }
            });
            if let Some(look) = picked {
                picker.choose(look);
            }
            ui.add_space(18.0);
            dialog_buttons(ui, |ui| {
                let use_it = Btn::new(tr("使用", "Use")).look(Look::Primary).height(36.0).min_width(96.0);
                should_save = use_it.show(ui).clicked();
                should_close = Btn::new(tr("取消", "Cancel")).height(36.0).min_width(80.0).show(ui).clicked();
            });
        });
        ctx.request_repaint_after(Duration::from_secs_f32(1.0 / FRAMES_PER_SECOND as f32));
        if should_save {
            self.b.act(&format!("set\tprivacy-look\t{}", picker.chosen.as_str()));
        } else if !should_close {
            self.look_picker = Some(picker);
        }
    }
}
