/*!
 * 远程协助页：本机的设备 ID、验证码和固定密码，以及连接别人电脑的表单
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use super::super::visit::{VisitRequest, Visited};
use super::*;
use crate::assist::{
    find_id::FindId,
    recent::Recent,
    secret,
    share::{self, Shared, Target},
};

const CARD_GAP: f32 = 16.0;
const CARD_PADDING: f32 = 20.0;
const FIELD_HEIGHT: f32 = 40.0;
const SHAKE_SECONDS: f32 = 0.4;
const RENEW_SECONDS: f32 = 0.6;

/// 从附近的设备或最近连接里选中的电脑。
#[derive(Clone, Debug, PartialEq, Eq)]
struct Chosen {
    device: EndpointId,
    name: String,
    has_password: bool,
}

/// 发起连接的位置，结果回到同一处显示。
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum VisitOwner {
    #[default]
    Page,
    AddDialog,
}

#[derive(Default)]
struct VisitForm {
    target: String,
    /// 分享文字里的完整地址，输入框里只显示设备 ID
    address: Option<String>,
    chosen: Option<Chosen>,
    secret: String,
    is_secret_shown: bool,
    should_remember: bool,
    should_focus_target: bool,
    should_focus_secret: bool,
    error: Option<(String, Instant)>,
}

impl VisitForm {
    /// 设备 ID 输入框内容变化后调用，带验证码的整段文字返回 true，可以直接连接。
    fn read_target(&mut self) -> bool {
        self.address = None;
        self.error = None;
        share::parse_text(&self.target).is_some_and(|shared| self.fill(shared))
    }

    fn fill(&mut self, shared: Shared) -> bool {
        self.chosen = None;
        self.error = None;
        match shared.target {
            Target::Address(address) => {
                self.target = FindId::of_device(&address.device).to_string();
                self.address = Some(address.encode());
                self.should_focus_secret = shared.code.is_none();
            }
            Target::Id(id) if shared.code.is_some() => self.target = id.to_string(),
            Target::Id(_) => {}
        }
        let Some(code) = shared.code else { return false };
        self.secret = code;
        true
    }

    fn choose(&mut self, chosen: Chosen) {
        self.should_focus_secret = !chosen.has_password;
        self.chosen = Some(chosen);
        self.address = None;
        self.error = None;
        self.target.clear();
        self.secret.clear();
    }

    fn create_request(&self) -> Option<VisitRequest> {
        let target = match (&self.chosen, &self.address) {
            (Some(chosen), _) => chosen.device.to_string(),
            (None, Some(address)) => address.clone(),
            (None, None) => FindId::parse(&self.target)?.to_string(),
        };
        let typed = self.secret.trim();
        Some(VisitRequest {
            target,
            typed: (!typed.is_empty()).then(|| typed.to_owned()),
            device: self.chosen.as_ref().map(|chosen| chosen.device),
            should_remember: self.should_remember,
        })
    }

    fn has_secret(&self) -> bool {
        !self.secret.trim().is_empty() || self.chosen.as_ref().is_some_and(|chosen| chosen.has_password)
    }

    fn can_connect(&self) -> bool {
        let has_target = self.chosen.is_some() || self.address.is_some() || !self.target.trim().is_empty();
        has_target && self.has_secret()
    }

    fn fail(&mut self, text: String) {
        self.error = Some((text, Instant::now()));
    }
}

/// 设置固定密码的对话框。
struct PasswordForm {
    text: String,
    should_focus: bool,
    error: Option<(String, Instant)>,
}

impl PasswordForm {
    fn suggest() -> PasswordForm {
        PasswordForm { text: secret::create_password().unwrap_or_default(), should_focus: true, error: None }
    }
}

#[derive(Default)]
pub(super) struct AssistPage {
    form: VisitForm,
    add_form: Option<VisitForm>,
    password_form: Option<PasswordForm>,
    owner: VisitOwner,
    renewed_at: Option<Instant>,
}

impl AssistPage {
    pub(super) fn open_add_dialog(&mut self) {
        self.add_form = Some(VisitForm { should_focus_target: true, ..VisitForm::default() });
    }

    pub(super) fn open_password_dialog(&mut self) {
        self.password_form = Some(PasswordForm::suggest());
    }

    pub(super) fn has_dialog(&self) -> bool {
        self.add_form.is_some() || self.password_form.is_some()
    }

    fn form_of(&mut self, owner: VisitOwner) -> Option<&mut VisitForm> {
        match owner {
            VisitOwner::Page => Some(&mut self.form),
            VisitOwner::AddDialog => self.add_form.as_mut(),
        }
    }
}

/// 验证码中间空一格，方便念。
fn split_code(code: &str) -> String {
    match code.split_at_checked(4) {
        Some((head, tail)) if !tail.is_empty() => format!("{head} {tail}"),
        _ => code.to_owned(),
    }
}

/// 出错后左右晃动的偏移，减弱动态效果时不动。
fn shake_offset(ctx: &egui::Context, error: Option<&(String, Instant)>) -> f32 {
    let Some(age) = error.map(|(_, since)| since.elapsed().as_secs_f32()).filter(|age| *age < SHAKE_SECONDS) else {
        return 0.0;
    };
    if theme::is_motion_reduced() {
        return 0.0;
    }
    ctx.request_repaint();
    let progress = age / SHAKE_SECONDS;
    6.0 * (1.0 - progress) * (progress * 3.0 * std::f32::consts::TAU).sin()
}

fn draw_label(ui: &mut egui::Ui, text: &str) {
    set_para(ui, text, font(12.0), pal().text3, 17.0, 0.0);
}

/// 卡片标题，右侧控件从右往左排。
fn draw_card_title(ui: &mut egui::Ui, title: &str, right: impl FnOnce(&mut egui::Ui)) {
    let c = pal();
    let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), 26.0), Sense::hover());
    let heading = ui.painter().layout_no_wrap(title.to_owned(), bold(15.0), c.text);
    ui.painter().galley(pos2(rect.left(), rect.center().y - heading.size().y / 2.0), heading, c.text);
    let mut actions = ui.new_child(UiBuilder::new().max_rect(rect).layout(Layout::right_to_left(Align::Center)));
    actions.spacing_mut().item_spacing.x = 8.0;
    right(&mut actions);
}

/// 一个大号的值，右侧放复制、刷新按钮。
fn draw_value(ui: &mut egui::Ui, label: &str, value: &str, is_active: bool, right: impl FnOnce(&mut egui::Ui)) {
    let c = pal();
    draw_label(ui, label);
    let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), 38.0), Sense::hover());
    let color = if is_active { c.text } else { c.text3 };
    let text = ui.painter().layout_no_wrap(value.to_owned(), bold(26.0), color);
    ui.painter().galley(pos2(rect.left(), rect.center().y - text.size().y / 2.0), text, color);
    let mut actions = ui.new_child(UiBuilder::new().max_rect(rect).layout(Layout::right_to_left(Align::Center)));
    actions.spacing_mut().item_spacing.x = 6.0;
    right(&mut actions);
}

/// 选中的电脑，点右侧按钮取消选中并返回 true。
fn draw_chosen(ui: &mut egui::Ui, chosen: &Chosen, is_enabled: bool) -> bool {
    let c = pal();
    let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), FIELD_HEIGHT), Sense::hover());
    let painter = ui.painter();
    painter.rect(rect, FIELD_RADIUS, c.accent_tint, Stroke::new(1.0, c.accent_ring), StrokeKind::Inside);
    glyph(painter, pos2(rect.left() + 21.0, rect.center().y), ic::DESKTOP, 16.0, c.accent_text);
    let name = one_line(ui, &chosen.name, font(14.0), c.accent_text, rect.width() - 38.0 - 42.0);
    painter.galley(pos2(rect.left() + 38.0, rect.center().y - name.size().y / 2.0), name, c.accent_text);
    let button = Rect::from_center_size(pos2(rect.right() - 20.0, rect.center().y), Vec2::splat(28.0));
    let mut child = ui.new_child(UiBuilder::new().max_rect(button));
    icon_button(&mut child, ic::CLOSE, 28.0, 12.0, tr("改填别的电脑", "Choose another computer"), false).clicked()
        && is_enabled
}

fn draw_error(ui: &mut egui::Ui, error: Option<&(String, Instant)>) {
    if let Some((text, _)) = error {
        ui.add_space(10.0);
        set_para(ui, text, font(12.5), pal().danger, 18.0, 0.0);
    }
}

fn mark_field_error(ui: &egui::Ui, rect: Rect, has_error: bool) {
    if has_error {
        ui.painter().rect_stroke(rect, FIELD_RADIUS, Stroke::new(1.0, pal().danger), StrokeKind::Inside);
    }
}

/// 画设备 ID、密码和记住密码三项，返回是否要开始连接。
fn draw_visit_fields(ui: &mut egui::Ui, form: &mut VisitForm, salt: &str, is_busy: bool) -> bool {
    let mut should_connect = false;
    let width = ui.available_width();
    let secret_id = Id::new((salt, "secret"));
    let mark = dev_mark(ui);

    draw_label(ui, tr("对方的设备 ID", "Their device ID"));
    ui.add_space(6.0);
    if let Some(chosen) = form.chosen.clone() {
        if draw_chosen(ui, &chosen, !is_busy) {
            form.chosen = None;
            form.error = None;
        }
    } else {
        let hint = RichText::new(tr("9 位数字，或粘贴整段分享文字", "9 digits, or paste the shared message"))
            .color(pal().text3);
        let edit = TextEdit::singleline(&mut form.target).id(Id::new((salt, "target"))).hint_text(hint);
        let field = set_field(ui, edit, vec2(width, FIELD_HEIGHT), 12, font(14.0), !is_busy);
        if std::mem::take(&mut form.should_focus_target) {
            field.request_focus();
        }
        if field.changed() {
            should_connect = form.read_target();
        }
        if field.lost_focus() && ui.input(|input| input.key_pressed(egui::Key::Enter)) {
            form.should_focus_secret = true;
        }
    }
    ui.add_space(14.0);

    draw_label(ui, tr("验证码或固定密码", "Code or password"));
    ui.add_space(6.0);
    let has_password = form.chosen.as_ref().is_some_and(|chosen| chosen.has_password);
    let hint = if has_password {
        tr("留空就用记住的密码", "Leave empty to use the remembered password")
    } else {
        tr("对方屏幕上显示的验证码", "The code on their screen")
    };
    let top = ui.cursor().min;
    let edit = TextEdit::singleline(&mut form.secret)
        .id(secret_id)
        .password(!form.is_secret_shown)
        .hint_text(RichText::new(hint).color(pal().text3));
    let field = set_field_padded(ui, edit, vec2(width, FIELD_HEIGHT), (12, 42), font(14.0), !is_busy);
    let rect = Rect::from_min_size(top, vec2(width, FIELD_HEIGHT));
    mark_field_error(ui, rect, form.error.is_some());
    if field.changed() {
        form.error = None;
    }
    if std::mem::take(&mut form.should_focus_secret) {
        field.request_focus();
    }
    if field.lost_focus() && ui.input(|input| input.key_pressed(egui::Key::Enter)) && form.can_connect() {
        should_connect = true;
    }
    let button = Rect::from_center_size(pos2(rect.right() - 21.0, rect.center().y), Vec2::splat(30.0));
    let mut child = ui.new_child(UiBuilder::new().max_rect(button));
    let (icon, name) =
        if form.is_secret_shown { (ic::EYE_OFF, tr("隐藏", "Hide")) } else { (ic::EYE, tr("显示", "Show")) };
    if icon_button(&mut child, icon, 30.0, 15.0, name, false).clicked() {
        form.is_secret_shown = !form.is_secret_shown;
    }
    let offset = shake_offset(ui.ctx(), form.error.as_ref());
    dev_transform_since(ui, mark, egui::emath::TSTransform::from_translation(vec2(offset, 0.0)), false);

    ui.add_space(10.0);
    check_box(ui, &mut form.should_remember, tr("记住固定密码", "Remember the password"));
    draw_error(ui, form.error.as_ref());
    should_connect && !is_busy
}

/// 附近的设备和最近连接里的一张小卡片。
struct Tile<'a> {
    id: Id,
    icon: char,
    name: &'a str,
    note: String,
    note_color: Color32,
    is_online: bool,
}

impl Tile<'_> {
    /// 返回卡片本身和右侧更多按钮的响应。
    fn show(&self, ui: &mut egui::Ui, rect: Rect) -> (egui::Response, egui::Response) {
        let c = pal();
        let card = ui.interact(rect, self.id, Sense::click());
        card.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, self.name));
        let is_hot = ui.rect_contains_pointer(rect);
        let hover = w_anim(ui.ctx(), self.id.with("hot"), is_hot as u8 as f32, 0.2, W_EASE);
        let is_down = card.is_pointer_button_down_on();
        let press =
            w_anim(ui.ctx(), self.id.with("down"), is_down as u8 as f32, if is_down { 0.09 } else { 0.46 }, W_SPRING);
        let mark = dev_mark(ui);
        let painter = ui.painter().clone();
        painter.add(w_shadows(rect, DEV_RADIUS, shadow_small(), 1.0));
        painter.add(w_shadows(rect, DEV_RADIUS, shadow_medium(), hover));
        let border = Stroke::new(1.0, c.stroke.lerp_to_gamma(c.stroke_hover, hover));
        painter.rect(rect, DEV_RADIUS, c.card, border, StrokeKind::Inside);
        let picture = Rect::from_min_size(pos2(rect.left() + 12.0, rect.center().y - 19.0), Vec2::splat(38.0));
        painter.rect_filled(picture, 10.0, c.accent_tint);
        dev_glyph(&painter, picture.center(), self.icon, 18.0, c.accent_text, 0.0);
        if self.is_online {
            dev_dot(ui, picture.right_bottom() - vec2(1.5, 1.5), c.green, c.card, false);
        }
        let text_left = rect.left() + ROW_TEXT;
        let text_width = rect.width() - ROW_TEXT - 48.0;
        let name = one_line(ui, self.name, font(13.5), c.text, text_width);
        painter.galley(pos2(text_left, rect.top() + 21.8 - name.size().y / 2.0), name, c.text);
        let note = one_line(ui, &self.note, font(11.5), self.note_color, text_width);
        painter.galley(pos2(text_left, rect.top() + 41.3 - note.size().y / 2.0), note, self.note_color);
        let button = Rect::from_center_size(pos2(rect.right() - 26.0, rect.center().y), Vec2::splat(28.0));
        let mut child = ui.new_child(UiBuilder::new().max_rect(button).id_salt(self.id));
        let label = if is_en() { format!("More for {}", self.name) } else { format!("更多 {}", self.name) };
        let more = icon_button(&mut child, ic::MORE, 28.0, 14.0, &label, false);
        dev_transform_since(ui, mark, dev_scale_about(rect.center(), 1.0 - 0.015 * press), false);
        (card.on_hover_cursor(egui::CursorIcon::PointingHand), more)
    }
}

fn form_icon(form: u8) -> char {
    match form {
        rc_proto::proto::FORM_LAPTOP => ic::LAPTOP,
        _ => ic::DESKTOP,
    }
}

/// 两列摆放小卡片，返回每张卡片的位置。
fn place_tiles(ui: &mut egui::Ui, count: usize) -> Vec<Rect> {
    let top = ui.cursor().min;
    let width = (ui.available_width() - CARD_GAP) / 2.0;
    let mut rects = Vec::with_capacity(count);
    for index in 0..count {
        let (column, row) = ((index % 2) as f32, (index / 2) as f32);
        let corner = top + vec2(column * (width + CARD_GAP), row * (ROW_HEIGHT + DEV_GAP));
        rects.push(Rect::from_min_size(corner, vec2(width, ROW_HEIGHT)));
    }
    let rows = count.div_ceil(2) as f32;
    let height = (rows * (ROW_HEIGHT + DEV_GAP) - DEV_GAP).max(0.0);
    ui.advance_cursor_after_rect(Rect::from_min_size(top, vec2(ui.available_width(), height)));
    rects
}

impl App {
    pub(super) fn assist_page(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        ui.scope(|ui| {
            ui.spacing_mut().item_spacing.y = 0.0;
            let subtitle = tr(
                "把设备 ID 和验证码告诉对方，或输入对方的去控制它",
                "Share your ID and code, or enter someone else's",
            );
            page_head(ui, tr("远程协助", "Remote Assistance"), subtitle, |_| {});
            ui.add_space(20.0);
            self.banners(ui, snap);

            let top = ui.cursor().min;
            let full_width = ui.available_width();
            let width = (full_width - CARD_GAP) / 2.0;
            let backgrounds = [ui.painter().add(egui::Shape::Noop), ui.painter().add(egui::Shape::Noop)];
            let own_height = self.draw_card(ui, top, width, |app, ui| app.own_card(ui, snap));
            let partner_top = top + vec2(width + CARD_GAP, 0.0);
            let partner_height =
                self.draw_card(ui, partner_top, width, |app, ui| app.partner_card(ui, snap, own_height));
            let size = vec2(width, own_height.max(partner_height) + 2.0 * CARD_PADDING);
            let c = pal();
            for (background, corner) in backgrounds.into_iter().zip([top, partner_top]) {
                let rect = Rect::from_min_size(corner, size);
                let card = egui::epaint::RectShape::new(
                    rect,
                    CARD_RADIUS,
                    c.card,
                    Stroke::new(1.0, c.stroke),
                    StrokeKind::Inside,
                );
                ui.painter().set(
                    background,
                    egui::Shape::Vec(vec![w_shadows(rect, CARD_RADIUS, shadow_small(), 1.0), card.into()]),
                );
            }
            ui.advance_cursor_after_rect(Rect::from_min_size(top, vec2(full_width, size.y)));
            if !snap.host_only {
                ui.add_space(24.0);
                self.recent_devices(ui, snap);
                self.nearby_devices(ui, snap);
            }
        });
    }

    /// 画卡片内容并返回内容高度，背景等两张卡片都量完再画。
    fn draw_card(
        &mut self,
        ui: &mut egui::Ui,
        top: Pos2,
        width: f32,
        add: impl FnOnce(&mut App, &mut egui::Ui),
    ) -> f32 {
        let inner =
            Rect::from_min_size(top + Vec2::splat(CARD_PADDING), vec2(width - 2.0 * CARD_PADDING, f32::INFINITY));
        let mut child = ui.new_child(UiBuilder::new().max_rect(inner).id_salt((top.x as i32, "assist-card")));
        child.spacing_mut().item_spacing.y = 0.0;
        add(self, &mut child);
        child.min_rect().height()
    }

    fn own_card(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let c = pal();
        let assist = &snap.assist;
        let mut is_allowed = snap.allow_control && assist.allowed;
        let label = tr("允许协助", "Allow assistance");
        draw_card_title(ui, tr("本设备", "This computer"), |ui| {
            if switch(ui, &mut is_allowed, snap.allow_control, label).changed() {
                self.b.act(&format!("set\tallow-assist\t{}", is_allowed as u8));
            }
            ui.label(RichText::new(label).size(12.5).color(c.text2));
        });
        ui.add_space(16.0);
        if !snap.allow_control {
            let text =
                tr("「允许被控」已关闭，任何电脑都不能控制本机。", "This computer does not let any other control it.");
            set_para(ui, text, font(13.0), c.text2, 19.5, 0.0);
            ui.add_space(14.0);
            if Btn::new(tr("打开允许被控", "Let others control it")).look(Look::Primary).height(36.0).show(ui).clicked()
            {
                self.b.act("set\tallow-control\t1");
            }
            return;
        }

        let is_reachable = assist.allowed || assist.allow_password && assist.has_password;
        let id_text = if assist.id.is_empty() { tr("未启用", "Off") } else { assist.id.as_str() };
        draw_value(ui, tr("设备 ID", "Device ID"), id_text, is_reachable && !assist.id.is_empty(), |ui| {
            if !assist.id.is_empty()
                && icon_button(ui, ic::COPY, 32.0, 15.0, tr("复制设备 ID", "Copy the ID"), false).clicked()
            {
                ui.ctx().copy_text(assist.id.clone());
                self.toast(Tone::Ok, tr("已复制设备 ID", "ID copied"));
            }
        });
        if assist.id.is_empty() {
            let text = tr(
                "打开设置里的「公网辅助连接」后才有设备 ID",
                "Turn on \"Public Relay Assist\" in Settings to get an ID",
            );
            set_para(ui, text, font(12.0), c.text3, 17.0, 0.0);
        }
        ui.add_space(14.0);

        let code_text = if assist.code.is_empty() { "—".to_owned() } else { split_code(&assist.code) };
        draw_value(ui, tr("验证码", "Code"), &code_text, !assist.code.is_empty(), |ui| {
            if assist.code.is_empty() {
                return;
            }
            if icon_button(ui, ic::COPY, 32.0, 15.0, tr("复制验证码", "Copy the code"), false).clicked() {
                ui.ctx().copy_text(assist.code.clone());
                self.toast(Tone::Ok, tr("已复制验证码", "Code copied"));
            }
            self.renew_button(ui);
        });
        ui.add_space(2.0);
        let (note, color) = if assist.pause_secs > 0 {
            let minutes = assist.pause_secs.div_ceil(60);
            let text = if is_en() {
                format!("Too many wrong tries: new connections resume in about {minutes} min")
            } else {
                format!("输错次数太多，已暂停新的连接，约 {minutes} 分钟后恢复")
            };
            (text, c.amber_text)
        } else if assist.allowed {
            (tr("每次协助结束后自动更换", "Changes after each session").to_owned(), c.text3)
        } else {
            (tr("打开「允许协助」后才能用验证码连接", "Turn on assistance to use a code").to_owned(), c.text3)
        };
        set_para(ui, &note, font(12.0), color, 17.0, 0.0);
        ui.add_space(16.0);

        let (line, _) = ui.allocate_exact_size(vec2(ui.available_width(), 1.0), Sense::hover());
        ui.painter().rect_filled(line, 0.0, c.sep);
        ui.add_space(14.0);
        self.password_row(ui, snap);
        ui.add_space(18.0);
        let share = Btn::new(tr("复制并分享", "Copy and share"))
            .icon(ic::SHARE)
            .height(FIELD_HEIGHT)
            .min_width(ui.available_width());
        if share.enabled(!assist.code.is_empty()).show(ui).clicked() {
            self.copy_share_text(ui.ctx(), snap);
        }
    }

    fn renew_button(&mut self, ui: &mut egui::Ui) {
        let age = self.assist.renewed_at.map(|since| since.elapsed().as_secs_f32()).filter(|age| *age < RENEW_SECONDS);
        let mut turn = 0.0;
        if let Some(age) = age.filter(|_| !theme::is_motion_reduced()) {
            ui.ctx().request_repaint();
            turn = dev_ease_in_out(age / RENEW_SECONDS) * std::f32::consts::TAU;
        }
        if turning_ghost_button(ui, ic::REFRESH, 32.0, turn, tr("换一个验证码", "Get a new code")).clicked() {
            self.assist.renewed_at = Some(Instant::now());
            self.b.act("renew-code");
        }
    }

    /// 固定密码的状态、开关和设置入口。
    pub(super) fn password_row(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let c = pal();
        let assist = &snap.assist;
        let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), 36.0), Sense::hover());
        let mut actions = ui.new_child(UiBuilder::new().max_rect(rect).layout(Layout::right_to_left(Align::Center)));
        actions.spacing_mut().item_spacing.x = 8.0;
        self.password_controls(&mut actions, snap);
        let width = actions.min_rect().left() - 10.0 - rect.left();
        let title = one_line(ui, tr("固定密码", "Password"), font(13.5), c.text, width);
        ui.painter().galley(pos2(rect.left(), rect.top() + 9.0 - title.size().y / 2.0), title, c.text);
        let state = match (assist.has_password, assist.allow_password) {
            (false, _) => tr("未设置", "Not set"),
            (true, true) => tr("已打开，一直有效", "On, always valid"),
            (true, false) => tr("已关闭", "Off"),
        };
        let note = one_line(ui, state, font(12.0), c.text3, width);
        ui.painter().galley(pos2(rect.left(), rect.top() + 28.0 - note.size().y / 2.0), note, c.text3);
    }

    /// 固定密码的开关和设置按钮，从右往左排。
    pub(super) fn password_controls(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let assist = &snap.assist;
        if assist.has_password {
            let mut is_on = assist.allow_password;
            if switch(ui, &mut is_on, snap.allow_control, tr("固定密码", "Password")).changed() {
                self.b.act(&format!("set\tallow-password\t{}", is_on as u8));
            }
        }
        let label = if assist.has_password { tr("修改", "Change") } else { tr("设置", "Set") };
        if Btn::new(label).height(28.0).show(ui).clicked() {
            self.assist.open_password_dialog();
        }
    }

    fn copy_share_text(&mut self, ctx: &egui::Context, snap: &Snap) {
        let computed = || snap.me.parse().ok().map(|device| FindId::of_device(&device));
        let Some(id) = FindId::parse(&snap.assist.id).or_else(computed) else { return };
        match self.b.request("share-address") {
            Ok(address) => {
                ctx.copy_text(share::build_text(id, &snap.assist.code, address.trim()));
                self.toast(
                    Tone::Ok,
                    tr("已复制，发给对方，对方整段粘贴就能连接", "Copied; the other side pastes it to connect"),
                );
            }
            Err(error) => self.toast(Tone::Err, format!("{error:#}")),
        }
    }

    fn partner_card(&mut self, ui: &mut egui::Ui, snap: &Snap, own_height: f32) {
        draw_card_title(ui, tr("远控伙伴设备", "Control another computer"), |_| {});
        ui.add_space(16.0);
        if snap.host_only {
            let text = tr(
                "这台电脑设置为只被控制，不能控制别的电脑。",
                "This computer is only controlled; it cannot control others.",
            );
            set_para(ui, text, font(13.0), pal().text2, 19.5, 0.0);
            return;
        }
        let is_busy = self.b.is_visiting() && self.assist.owner == VisitOwner::Page;
        let mut should_connect = draw_visit_fields(ui, &mut self.assist.form, "assist-page", is_busy);
        let used = ui.min_rect().height();
        ui.add_space((own_height - used - FIELD_HEIGHT).max(18.0));
        let width = ui.available_width();
        if is_busy {
            ui.horizontal(|ui| {
                ui.spacing_mut().item_spacing.x = 8.0;
                let connecting = Btn::new(tr("正在连接…", "Connecting…")).look(Look::Primary).busy();
                connecting.height(FIELD_HEIGHT).min_width(width - 84.0).enabled(false).show(ui);
                if Btn::new(tr("取消", "Cancel")).height(FIELD_HEIGHT).min_width(76.0).show(ui).clicked() {
                    self.b.cancel_visit();
                }
            });
        } else {
            let connect = Btn::new(tr("连接", "Connect")).look(Look::Primary).height(FIELD_HEIGHT).min_width(width);
            should_connect |= connect.enabled(self.assist.form.can_connect()).show(ui).clicked();
        }
        if should_connect {
            self.start_visit(VisitOwner::Page);
        }
    }

    fn start_visit(&mut self, owner: VisitOwner) {
        let Some(form) = self.assist.form_of(owner) else { return };
        form.error = None;
        let Some(request) = form.create_request() else {
            form.fail(
                tr("设备 ID 是 9 位数字，请核对后再试", "A device ID has 9 digits; check it and try again").to_owned(),
            );
            return;
        };
        self.assist.owner = owner;
        self.b.start_visit(request);
    }

    /// 每帧取一次连接结果：成功就打开会话或发出添加请求，失败就显示原因。
    pub(super) fn take_visit_result(&mut self) {
        let Some(result) = self.b.take_visit() else { return };
        let owner = self.assist.owner;
        match result {
            Ok(visited) if owner == VisitOwner::AddDialog => self.ask_to_add(&visited),
            Ok(visited) => {
                self.assist.form = VisitForm::default();
                self.b.control(visited.device, &visited.name);
            }
            Err(failure) => {
                let Some(form) = self.assist.form_of(owner) else { return };
                if failure.is_wrong_secret
                    && form.secret.is_empty()
                    && let Some(chosen) = &mut form.chosen
                {
                    chosen.has_password = false;
                    form.should_focus_secret = true;
                }
                form.fail(failure.text);
            }
        }
    }

    fn ask_to_add(&mut self, visited: &Visited) {
        self.assist.add_form = None;
        self.set_page(Page::Devices);
        self.scroll_to_dev = Some(visited.device);
        self.highlight_dev = Some((visited.device, Instant::now()));
        self.request_to_add(visited.device, &visited.name);
    }

    /// 请对方同意互相添加为我的设备。
    fn request_to_add(&mut self, device: EndpointId, name: &str) {
        match self.b.request(&format!("remember\t{device}")) {
            Ok(_) => {
                let text = if is_en() {
                    format!("Asked \"{name}\"; press Agree on that computer")
                } else {
                    format!("已向「{name}」发出请求，在那台电脑上点「同意」就好")
                };
                self.toast(Tone::Ok, text);
            }
            Err(error) => self.toast(Tone::Err, format!("{error:#}")),
        }
    }

    /// 没有输入框获得焦点时粘贴分享文字，切到远程协助页填好，带验证码就直接连接。
    pub(super) fn take_pasted_share(&mut self, text: &str) {
        let Some(shared) = share::parse_text(text) else { return };
        if self.b.is_visiting() {
            return;
        }
        self.set_page(Page::Assist);
        if let Target::Id(id) = &shared.target {
            self.assist.form.target = id.to_string();
            self.assist.form.address = None;
            self.assist.form.should_focus_secret = shared.code.is_none();
        }
        if self.assist.form.fill(shared) {
            self.start_visit(VisitOwner::Page);
        }
    }

    fn nearby_devices(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let recents = self.b.recents();
        let mut nearby = Vec::new();
        for device in &snap.devs {
            let is_recent = recents.iter().any(|recent| recent.device == device.id);
            if !device.listed && device.on_lan && !device.phone && device.ask == Ask::None && !is_recent {
                nearby.push(device);
            }
        }
        section_head(
            ui,
            tr("附近的设备", "Nearby"),
            Some(tr("点一下，再输入对方的验证码", "Pick one, then enter its code")),
        );
        if nearby.is_empty() {
            let text = if snap.lan {
                tr(
                    "同一网络里打开了 DeskLink 的电脑会出现在这里。",
                    "Computers on this network with DeskLink open show up here.",
                )
            } else {
                tr("局域网发现已在设置里关闭。", "LAN discovery is off in Settings.")
            };
            set_para(ui, text, font(13.0), pal().text3, 19.5, 6.0);
            return;
        }
        for (device, rect) in nearby.iter().zip(place_tiles(ui, nearby.len())) {
            let is_online = matches!(device.status, Status::Online { .. });
            let tile = Tile {
                id: Id::new(("assist-nearby", device.id)),
                icon: form_icon(device.form),
                name: &device.name,
                note: tr("同一网络", "Same network").to_owned(),
                note_color: pal().text3,
                is_online,
            };
            let (card, more) = tile.show(ui, rect);
            if card.clicked() && !self.b.is_visiting() {
                self.assist.form.choose(Chosen { device: device.id, name: device.name.clone(), has_password: false });
            }
            egui::Popup::menu(&more).align(RectAlign::BOTTOM_END).gap(4.0).show(|ui| {
                ui.set_width(MENU_WIDTH);
                ui.spacing_mut().item_spacing.y = ITEM_GAP;
                if menu_item(ui, Some(ic::PLUS), tr("添加为我的设备", "Add to My Devices"), None, false, false)
                    .clicked()
                {
                    ui.close();
                    self.request_to_add(device.id, &device.name);
                }
            });
        }
    }

    fn recent_devices(&mut self, ui: &mut egui::Ui, snap: &Snap) {
        let mut recents = self.b.recents();
        recents.retain(|recent| !snap.devs.iter().any(|device| device.id == recent.device && device.listed));
        if recents.is_empty() {
            return;
        }
        section_head(ui, tr("最近连接", "Recent"), None);
        let sessions = self.b.sessions();
        let now = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).map_or(0, |since| since.as_secs());
        for (recent, rect) in recents.iter().zip(place_tiles(ui, recents.len())) {
            let device = snap.devs.iter().find(|device| device.id == recent.device);
            let is_connected = sessions.contains_key(&recent.device);
            let mut note = if is_connected {
                tr("控制中", "Controlling").to_owned()
            } else {
                ago(now.saturating_sub(recent.seen_at))
            };
            if recent.is_remembered && !is_connected {
                note += tr(" · 已记住密码", " · Password remembered");
            }
            let tile = Tile {
                id: Id::new(("assist-recent", recent.device)),
                icon: form_icon(recent.form),
                name: &recent.name,
                note,
                note_color: if is_connected { pal().green } else { pal().text3 },
                is_online: device.is_some_and(|device| matches!(device.status, Status::Online { .. })),
            };
            let (card, more) = tile.show(ui, rect);
            if card.clicked() && !is_connected && !self.b.is_visiting() {
                self.connect_recent(recent);
            }
            egui::Popup::menu(&more).align(RectAlign::BOTTOM_END).gap(4.0).show(|ui| {
                ui.set_width(MENU_WIDTH);
                ui.spacing_mut().item_spacing.y = ITEM_GAP;
                if device.is_some_and(|device| device.ask == Ask::None)
                    && menu_item(ui, Some(ic::PLUS), tr("添加为我的设备", "Add to My Devices"), None, false, false)
                        .clicked()
                {
                    ui.close();
                    self.request_to_add(recent.device, &recent.name);
                }
                if menu_item(ui, Some(ic::DEL), tr("删除记录", "Remove from the list"), None, false, true).clicked()
                {
                    ui.close();
                    self.b.forget_recent(&recent.device);
                }
            });
        }
        ui.add_space(22.0);
    }

    /// 有记住的密码就直接连接，否则等用户输入。
    fn connect_recent(&mut self, recent: &Recent) {
        let has_password = recent.is_remembered;
        self.assist.form.choose(Chosen { device: recent.device, name: recent.name.clone(), has_password });
        if has_password {
            self.start_visit(VisitOwner::Page);
        }
    }

    /// 关闭最上面的对话框，没有打开时返回 false。
    pub(super) fn close_assist_dialog(&mut self) -> bool {
        if self.assist.password_form.take().is_some() {
            return true;
        }
        if self.assist.add_form.take().is_none() {
            return false;
        }
        if self.assist.owner == VisitOwner::AddDialog {
            self.b.cancel_visit();
        }
        true
    }

    pub(super) fn add_device_dialog(&mut self, ctx: &egui::Context) {
        let Some(mut form) = self.assist.add_form.take() else { return };
        let is_busy = self.b.is_visiting() && self.assist.owner == VisitOwner::AddDialog;
        let (mut should_connect, mut should_close) = (false, false);
        chrome_dialog(ctx, "add-device", 420.0, |ui| {
            let text = tr(
                "输入另一台电脑上显示的设备 ID 和验证码，再到那台电脑上同意一次，之后两边都能直接控制对方。",
                "Enter the ID and code shown on the other computer, then press Agree there. After that each controls the other directly.",
            );
            dialog_head(ui, tr("添加设备", "Add a device"), text);
            should_connect = draw_visit_fields(ui, &mut form, "assist-add", is_busy);
            ui.add_space(22.0);
            dialog_buttons(ui, |ui| {
                let label = if is_busy { tr("正在连接…", "Connecting…") } else { tr("下一步", "Next") };
                let mut next = Btn::new(label).look(Look::Primary).height(36.0).min_width(96.0);
                if is_busy {
                    next = next.busy();
                }
                should_connect |= next.enabled(!is_busy && form.can_connect()).show(ui).clicked();
                should_close = Btn::new(tr("取消", "Cancel")).height(36.0).min_width(80.0).show(ui).clicked();
            });
        });
        self.assist.add_form = Some(form);
        if should_close {
            self.close_assist_dialog();
        } else if should_connect {
            self.start_visit(VisitOwner::AddDialog);
        }
    }

    pub(super) fn password_dialog(&mut self, ctx: &egui::Context, snap: &Snap) {
        let Some(mut form) = self.assist.password_form.take() else { return };
        let (mut should_save, mut should_close) = (false, false);
        chrome_dialog(ctx, "assist-password", 420.0, |ui| {
            let text = if snap.assist.has_password {
                tr(
                    "保存后旧密码立即失效，用旧密码连着的电脑会断开。",
                    "The old password stops working at once, and computers connected with it are disconnected.",
                )
            } else {
                tr(
                    "知道设备 ID 和密码的人可以随时控制本机，请妥善保管。",
                    "Anyone with the ID and this password can control this computer at any time.",
                )
            };
            dialog_head(ui, tr("固定密码", "Password"), text);
            let mark = dev_mark(ui);
            let width = ui.available_width();
            let top = ui.cursor().min;
            let edit = TextEdit::singleline(&mut form.text).id(Id::new("assist-password-text"));
            let field = set_field_padded(ui, edit, vec2(width, FIELD_HEIGHT), (12, 78), font(15.0), true);
            let rect = Rect::from_min_size(top, vec2(width, FIELD_HEIGHT));
            mark_field_error(ui, rect, form.error.is_some());
            if std::mem::take(&mut form.should_focus) {
                field.request_focus();
            }
            if field.changed() {
                form.error = None;
            }
            should_save = field.lost_focus() && ui.input(|input| input.key_pressed(egui::Key::Enter));
            let buttons =
                Rect::from_min_max(pos2(rect.right() - 72.0, rect.top()), pos2(rect.right() - 6.0, rect.bottom()));
            let mut child =
                ui.new_child(UiBuilder::new().max_rect(buttons).layout(Layout::right_to_left(Align::Center)));
            child.spacing_mut().item_spacing.x = 4.0;
            if icon_button(&mut child, ic::COPY, 30.0, 15.0, tr("复制", "Copy"), false).clicked() {
                child.ctx().copy_text(form.text.clone());
            }
            if icon_button(&mut child, ic::REFRESH, 30.0, 15.0, tr("换一个随机密码", "Another random one"), false)
                .clicked()
            {
                form = PasswordForm::suggest();
            }
            let offset = shake_offset(ui.ctx(), form.error.as_ref());
            dev_transform_since(ui, mark, egui::emath::TSTransform::from_translation(vec2(offset, 0.0)), false);
            ui.add_space(8.0);
            let rule = tr("至少 8 位，要同时有字母和数字", "At least 8 characters, with letters and digits");
            let (text, color) =
                form.error.as_ref().map_or((rule, pal().text3), |(text, _)| (text.as_str(), pal().danger));
            set_para(ui, text, font(12.0), color, 17.0, 0.0);
            ui.add_space(20.0);
            dialog_buttons(ui, |ui| {
                should_save |=
                    Btn::new(tr("保存", "Save")).look(Look::Primary).height(36.0).min_width(88.0).show(ui).clicked();
                should_close = Btn::new(tr("取消", "Cancel")).height(36.0).min_width(80.0).show(ui).clicked();
            });
        });
        if should_close {
            return;
        }
        if should_save {
            let saved = match secret::check_password(&form.text) {
                Ok(password) => {
                    self.b.request(&format!("save-password\t{password}")).map_err(|error| format!("{error:#}"))
                }
                Err(problem) => Err(problem.text().to_owned()),
            };
            match saved {
                Ok(_) => {
                    self.toast(Tone::Ok, tr("固定密码已保存并打开", "Password saved and turned on"));
                    return;
                }
                Err(text) => form.error = Some((text, Instant::now())),
            }
        }
        self.assist.password_form = Some(form);
    }
}

#[cfg(test)]
mod tests {
    use rc_ident::conn_code::{ConnCode, Find};

    use super::*;

    fn create_device() -> EndpointId {
        iroh::SecretKey::from_bytes(&[7; 32]).public()
    }

    #[test]
    fn shared_message_fills_the_form_and_connects() {
        let address =
            ConnCode { device: create_device(), token: [3; 8], find: Find::Relay(Vec::new()), addrs: Vec::new() }
                .encode();
        let id = FindId::of_device(&create_device());
        let mut form = VisitForm { target: share::build_text(id, "K7MP3XQ9", &address), ..VisitForm::default() };
        assert!(form.read_target());
        assert_eq!((form.target.as_str(), form.secret.as_str()), (id.to_string().as_str(), "K7MP3XQ9"));
        let request = form.create_request().unwrap();
        assert_eq!((request.target, request.typed), (address, Some("K7MP3XQ9".to_owned())));
    }

    #[test]
    fn editing_the_id_drops_the_address_of_the_shared_message() {
        let mut form = VisitForm { address: Some("rc1".into()), ..VisitForm::default() };
        form.target = "493327013".into();
        assert!(!form.read_target());
        assert_eq!(form.target, "493327013");
        assert!(!form.can_connect(), "a code is still missing");
        form.secret = "K7MP3XQ9".into();
        assert!(form.can_connect());
        assert_eq!(form.create_request().unwrap().target, "493 327 013");
        form.target = "12".into();
        assert!(form.create_request().is_none());
    }

    #[test]
    fn chosen_computer_uses_the_remembered_password_when_nothing_is_typed() {
        let mut form = VisitForm { target: "12".into(), secret: "old".into(), ..VisitForm::default() };
        form.choose(Chosen { device: create_device(), name: "Home PC".into(), has_password: true });
        let request = form.create_request().unwrap();
        assert_eq!((request.typed, request.device), (None, Some(create_device())));
        assert!(form.can_connect());
        form.choose(Chosen { device: create_device(), name: "Home PC".into(), has_password: false });
        assert!(!form.can_connect());
    }

    #[test]
    fn code_is_shown_in_two_halves() {
        assert_eq!(split_code("K7MP3XQ9"), "K7MP 3XQ9");
        assert_eq!(split_code(""), "");
    }
}
