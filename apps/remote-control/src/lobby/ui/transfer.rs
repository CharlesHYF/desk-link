/*!
 * 文件传输窗口的界面：左右两栏文件夹和下面的传输列表
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{collections::HashSet, path::PathBuf, sync::mpsc::Receiver};

use rc_proto::files::{Entry, EntryKind, Place, PlaceKind};

use super::{
    super::transfer::{Contents, Record, Side, Transfers, date_text, reveal, tell_shown},
    *,
};
use crate::files::{browse, size_text};

const EDGE: f32 = 16.0;
const GAP: f32 = 12.0;
const ROW_HEIGHT: f32 = 32.0;
const JOBS_HEIGHT: f32 = 196.0;
const JOB_ROW_HEIGHT: f32 = 44.0;
const PANE_HEAD_HEIGHT: f32 = 92.0;
const PANE_FOOT_HEIGHT: f32 = 52.0;
const COLUMNS_HEIGHT: f32 = 28.0;
const SIZE_WIDTH: f32 = 84.0;
const DATE_WIDTH: f32 = 132.0;
/// 底部提示显示多久。
const NOTICE_LIFE: Duration = Duration::from_secs(5);
/// 关闭窗口时最多等多久，让对方收到中断的消息。
const LEAVE_WAIT: Duration = Duration::from_secs(2);

#[derive(Clone, Copy, PartialEq, Eq)]
enum Column {
    Name,
    Size,
    Date,
}

#[derive(Clone, Copy, PartialEq, Eq)]
struct Order {
    column: Column,
    is_descending: bool,
}

struct Opening {
    path: String,
    answer: Receiver<Result<Contents, String>>,
    since: Instant,
}

/// 用户在一栏里做的事，由窗口执行。
enum Request {
    Open(String),
    Tell(&'static str),
    Transfer,
    StartDrag,
}

/// 一栏：打开着的文件夹和选中的项。
struct Pane {
    side: Side,
    /// 打开着的文件夹，空表示 "此电脑"
    path: String,
    path_text: String,
    items: Vec<Entry>,
    skipped: u32,
    places: Vec<Place>,
    selected: HashSet<String>,
    anchor: Option<String>,
    order: Order,
    opening: Option<Opening>,
    problem: Option<String>,
}

impl Pane {
    fn new(side: Side) -> Pane {
        Pane {
            side,
            path: String::new(),
            path_text: String::new(),
            items: Vec::new(),
            skipped: 0,
            places: Vec::new(),
            selected: HashSet::new(),
            anchor: None,
            order: Order { column: Column::Name, is_descending: false },
            opening: None,
            problem: None,
        }
    }

    fn open(&mut self, transfers: &Transfers, path: &str) {
        let answer = transfers.open(self.side, path);
        self.opening = Some(Opening { path: path.to_owned(), answer, since: Instant::now() });
    }

    /// 收到文件夹内容后换上，第一次打开时接着进入主目录。
    fn take_answer(&mut self, transfers: &Transfers) {
        let Some(opening) = &self.opening else { return };
        let Ok(result) = opening.answer.try_recv() else { return };
        let path = opening.path.clone();
        self.opening = None;
        if path != self.path {
            self.selected.clear();
            self.anchor = None;
        }
        self.path_text.clone_from(&path);
        self.path = path;
        self.problem = None;
        match result {
            Ok(Contents::Places(places)) => {
                let is_first = self.places.is_empty();
                self.places = places;
                self.items.clear();
                self.skipped = 0;
                let home = self.places.iter().find(|place| place.kind == PlaceKind::Home);
                if let Some(home) = home.filter(|_| is_first).map(|place| place.path.clone()) {
                    self.open(transfers, &home);
                }
            }
            Ok(Contents::Folder(listing)) => {
                self.items = listing.items;
                self.skipped = listing.skipped;
                self.sort();
                let names: HashSet<&str> = self.items.iter().map(|item| item.name.as_str()).collect();
                self.selected.retain(|name| names.contains(name.as_str()));
            }
            Err(message) => {
                self.items.clear();
                self.selected.clear();
                self.skipped = 0;
                self.problem = Some(message);
            }
        }
    }

    /// 文件夹始终在前面。
    fn sort(&mut self) {
        let Order { column, is_descending } = self.order;
        self.items.sort_by_cached_key(|item| name_key(&item.name));
        match column {
            Column::Name => {}
            Column::Size => self.items.sort_by_key(|item| item.len),
            Column::Date => self.items.sort_by_key(|item| item.modified_ms),
        }
        if is_descending {
            self.items.reverse();
        }
        self.items.sort_by_key(|item| item.kind != EntryKind::Directory);
    }

    fn set_order(&mut self, column: Column) {
        let is_descending = self.order.column == column && !self.order.is_descending;
        self.order = Order { column, is_descending };
        self.sort();
    }

    /// 单击只选一项，Ctrl 或 Command 增减一项，Shift 选中间的所有项。
    fn select(&mut self, index: usize, modifiers: egui::Modifiers) {
        let Some(name) = self.items.get(index).map(|item| item.name.clone()) else { return };
        let anchor = self.anchor.as_ref().and_then(|name| self.items.iter().position(|item| item.name == *name));
        if let Some(anchor) = anchor.filter(|_| modifiers.shift) {
            if !modifiers.command {
                self.selected.clear();
            }
            let range = anchor.min(index)..=anchor.max(index);
            self.selected.extend(self.items[range].iter().map(|item| item.name.clone()));
            return;
        }
        if !modifiers.command {
            self.selected.clear();
            self.selected.insert(name.clone());
        } else if !self.selected.remove(&name) {
            self.selected.insert(name.clone());
        }
        self.anchor = Some(name);
    }

    fn chosen(&self) -> Vec<Entry> {
        self.items.iter().filter(|item| self.selected.contains(&item.name)).cloned().collect()
    }

    /// 能不能往这里传：打开着一个能读取的文件夹，并且没有正在换到别的文件夹。
    fn can_receive(&self) -> bool {
        let is_leaving = self.opening.as_ref().is_some_and(|opening| opening.path != self.path);
        !self.path.is_empty() && self.problem.is_none() && !is_leaving
    }

    fn show(&mut self, ui: &mut egui::Ui, area: Rect, title: &str, can_transfer: bool) -> Option<Request> {
        let c = pal();
        ui.painter().add(w_shadows(area, CARD_RADIUS, shadow_small(), 1.0));
        ui.painter().rect_filled(area, CARD_RADIUS, c.card);
        rim(ui.painter(), area, CARD_RADIUS);
        let head = Rect::from_min_size(area.min, vec2(area.width(), PANE_HEAD_HEIGHT));
        let foot = Rect::from_min_max(pos2(area.left(), area.bottom() - PANE_FOOT_HEIGHT), area.max);
        let columns = Rect::from_min_size(head.left_bottom(), vec2(area.width(), COLUMNS_HEIGHT));
        let list = Rect::from_min_max(columns.left_bottom(), foot.right_top());
        ui.push_id(self.side, |ui| {
            let mut request = self.show_head(ui, head, title);
            self.show_columns(ui, columns);
            request = self.show_list(ui, list).or(request);
            self.show_foot(ui, foot, can_transfer).or(request)
        })
        .inner
    }

    fn show_head(&mut self, ui: &mut egui::Ui, area: Rect, title: &str) -> Option<Request> {
        let c = pal();
        let mut request = None;
        let icon = if self.side == Side::Here { ic::LAPTOP } else { ic::DESKTOP };
        let middle = area.top() + 24.0;
        glyph(ui.painter(), pos2(area.left() + 25.0, middle), icon, 17.0, c.text2);
        let name = one_line(ui, title, bold(14.0), c.text, area.width() - 60.0);
        let at = pos2(area.left() + 43.0, middle - name.size().y / 2.0);
        ui.painter().galley(at, name, c.text);

        let row = Rect::from_min_size(area.min + vec2(12.0, 46.0), vec2(area.width() - 24.0, 34.0));
        let mut row = ui.new_child(UiBuilder::new().max_rect(row).layout(Layout::left_to_right(Align::Center)));
        row.spacing_mut().item_spacing.x = 4.0;
        let above = browse::parent(&self.path).unwrap_or_default();
        row.add_enabled_ui(!self.path.is_empty(), |ui| {
            if icon_button(ui, ic::ARROW_UP, 32.0, 14.0, tr("返回上级", "Up"), false).clicked() {
                request = Some(Request::Open(above));
            }
        });
        let width = row.available_width() - 36.0;
        let spot = Rect::from_min_size(pos2(row.cursor().left(), area.top() + 47.0), vec2(width, 32.0));
        let edit = TextEdit::singleline(&mut self.path_text).id_salt("path").hint_text(this_computer());
        let field = set_field_padded(&mut row, edit, spot.size(), (34, 36), font(12.5), true);
        let icon = match self.places.iter().find(|place| place.path == self.path) {
            Some(place) => place_look(place).0,
            None if self.path.is_empty() => ic::DESKTOP,
            None => ic::FOLDER,
        };
        glyph(row.painter(), pos2(spot.left() + 18.0, spot.center().y), icon, 15.0, c.accent_text);
        request = self.show_places_menu(&mut row, spot).or(request);
        if field.lost_focus() {
            let is_entered = row.input(|i| i.key_pressed(egui::Key::Enter));
            let path = self.path_text.trim().to_owned();
            if is_entered && !path.is_empty() && !browse::is_full(&path) {
                request = Some(Request::Tell(tr("请输入完整的路径", "Enter a full path")));
            } else if is_entered && path != self.path {
                request = Some(Request::Open(path));
            } else {
                self.path_text.clone_from(&self.path);
            }
        }
        let is_waiting = self.opening.as_ref().is_some_and(|opening| opening.since.elapsed().as_secs_f32() > 0.25);
        if is_waiting {
            let (spot, _) = row.allocate_exact_size(Vec2::splat(32.0), Sense::hover());
            spin(&row, spot.center(), 6.5, 2.0, c.accent_text);
        } else if icon_button(&mut row, ic::REFRESH, 32.0, 14.0, tr("刷新", "Refresh"), false).clicked() {
            request = Some(Request::Open(self.path.clone()));
        }
        request
    }

    /// 路径右端的下拉按钮，菜单和路径输入框 `field` 一样宽。
    fn show_places_menu(&self, ui: &mut egui::Ui, field: Rect) -> Option<Request> {
        let spot = Rect::from_min_max(pos2(field.right() - 32.0, field.top()), field.max).shrink(3.0);
        let mut spot = ui.new_child(UiBuilder::new().max_rect(spot).layout(Layout::left_to_right(Align::Center)));
        let button = icon_button(&mut spot, ic::UNFOLD, 26.0, 13.0, tr("选择位置", "Choose a place"), false);
        let mut chosen = None;
        egui::Popup::menu(&button).anchor(field).align(RectAlign::BOTTOM_START).gap(4.0).show(|ui| {
            ui.set_width(field.width() - ui.spacing().menu_margin.sum().x);
            ui.spacing_mut().item_spacing.y = ITEM_GAP;
            if menu_item(ui, Some(ic::DESKTOP), this_computer(), None, self.path.is_empty(), false).clicked() {
                chosen = Some(String::new());
            }
            for place in &self.places {
                let (icon, title) = place_look(place);
                if menu_item(ui, Some(icon), &title, None, place.path == self.path, false).clicked() {
                    chosen = Some(place.path.clone());
                }
            }
            if chosen.is_some() {
                ui.close();
            }
        });
        chosen.map(Request::Open)
    }

    fn show_columns(&mut self, ui: &mut egui::Ui, area: Rect) {
        let c = pal();
        for edge in [area.top(), area.bottom() - 1.0] {
            let line = Rect::from_min_size(pos2(area.left() + 1.0, edge), vec2(area.width() - 2.0, 1.0));
            ui.painter().rect_filled(line, 0.0, c.sep);
        }
        let (name, size, date) = split_columns(area);
        for (column, cell, title, align) in [
            (Column::Name, name, tr("名称", "Name"), Align2::LEFT_CENTER),
            (Column::Size, size, tr("大小", "Size"), Align2::RIGHT_CENTER),
            (Column::Date, date, tr("修改时间", "Modified"), Align2::RIGHT_CENTER),
        ] {
            let id = ui.id().with(("column", title));
            let response = ui.interact(cell, id, Sense::click()).on_hover_cursor(egui::CursorIcon::PointingHand);
            response.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, title));
            let is_sorted = self.order.column == column;
            let color = if response.hovered() || is_sorted { c.text } else { c.text3 };
            let at = align.pos_in_rect(&cell);
            let text = ui.painter().text(at, align, title, font(12.0), color);
            if is_sorted {
                let icon = if self.order.is_descending { ic::CHEVRON_DOWN } else { ic::CHEVRON_UP };
                let is_left = align == Align2::LEFT_CENTER;
                let beside = if is_left { text.right() + 9.0 } else { text.left() - 9.0 };
                glyph(ui.painter(), pos2(beside, text.center().y), icon, 10.0, c.text2);
            }
            if response.clicked() {
                self.set_order(column);
            }
        }
    }

    fn show_list(&mut self, ui: &mut egui::Ui, area: Rect) -> Option<Request> {
        if let Some(message) = self.problem.clone() {
            return show_problem(ui, area, &message).then(|| Request::Open(self.path.clone()));
        }
        if self.path.is_empty() && !self.places.is_empty() {
            return self.show_places(ui, area);
        }
        if self.items.is_empty() {
            let is_first = self.places.is_empty();
            let text = if is_first { tr("正在连接", "Connecting") } else { tr("空文件夹", "Empty folder") };
            if is_first || self.opening.is_none() {
                ui.painter().text(area.center(), Align2::CENTER_CENTER, text, font(13.0), pal().text3);
            }
            return None;
        }
        let mut request = None;
        let mut clicked = None;
        let mut child = ui.new_child(UiBuilder::new().max_rect(area).layout(Layout::top_down(Align::Min)));
        child.spacing_mut().item_spacing.y = 0.0;
        let scroll = egui::ScrollArea::vertical()
            .id_salt(("list", &self.path))
            .auto_shrink([false, false])
            .scroll_bar_visibility(egui::scroll_area::ScrollBarVisibility::AlwaysHidden)
            .scroll_source(egui::scroll_area::ScrollSource {
                scroll_bar: false,
                drag: egui::scroll_area::DragScroll::Never,
                mouse_wheel: true,
            });
        let out = scroll.show_rows(&mut child, ROW_HEIGHT, self.items.len(), |ui, range| {
            for index in range {
                let Some(item) = self.items.get(index) else { continue };
                let is_selected = self.selected.contains(&item.name);
                let row = show_row(ui, item, is_selected);
                if row.double_clicked() && item.kind == EntryKind::Directory {
                    request = Some(Request::Open(browse::join(&self.path, &item.name)));
                } else if row.clicked() {
                    clicked = Some((index, ui.input(|i| i.modifiers)));
                } else if row.drag_started() {
                    if !is_selected {
                        clicked = Some((index, egui::Modifiers::NONE));
                    }
                    request = Some(Request::StartDrag);
                }
            }
        });
        chrome_scrollbar(&mut child, &out, false);
        if let Some((index, modifiers)) = clicked {
            self.select(index, modifiers);
        }
        request
    }

    /// "此电脑" 的内容，单击进入。
    fn show_places(&self, ui: &mut egui::Ui, area: Rect) -> Option<Request> {
        let c = pal();
        let mut request = None;
        let mut child = ui.new_child(UiBuilder::new().max_rect(area).layout(Layout::top_down(Align::Min)));
        child.spacing_mut().item_spacing.y = 0.0;
        egui::ScrollArea::vertical().id_salt("places").auto_shrink([false, false]).show(&mut child, |ui| {
            for place in &self.places {
                let (icon, title) = place_look(place);
                let (row, response) = ui.allocate_exact_size(vec2(ui.available_width(), ROW_HEIGHT), Sense::click());
                response.widget_info(|| WidgetInfo::labeled(WidgetType::Button, true, &title));
                if response.hovered() {
                    ui.painter().rect_filled(row.shrink2(vec2(6.0, ITEM_GAP / 2.0)), CONTROL_RADIUS, c.fill);
                }
                let half = row.width() / 2.0;
                glyph(ui.painter(), pos2(row.left() + 24.0, row.center().y), icon, 15.0, c.accent_text);
                let title = one_line(ui, &title, font(13.0), c.text, half - 40.0);
                ui.painter().galley(pos2(row.left() + 40.0, row.center().y - title.size().y / 2.0), title, c.text);
                let path = one_line(ui, &place.path, font(12.0), c.text3, half - 18.0);
                let at = pos2(row.right() - 18.0 - path.size().x, row.center().y - path.size().y / 2.0);
                ui.painter().galley(at, path, c.text3);
                if response.on_hover_cursor(egui::CursorIcon::PointingHand).clicked() {
                    request = Some(Request::Open(place.path.clone()));
                }
            }
        });
        request
    }

    fn show_foot(&self, ui: &mut egui::Ui, area: Rect, can_transfer: bool) -> Option<Request> {
        let c = pal();
        let line = Rect::from_min_size(area.min + vec2(1.0, 0.0), vec2(area.width() - 2.0, 1.0));
        ui.painter().rect_filled(line, 0.0, c.sep);
        let mut row = ui.new_child(
            UiBuilder::new().max_rect(area.shrink2(vec2(12.0, 9.0))).layout(Layout::right_to_left(Align::Center)),
        );
        let is_here = self.side == Side::Here;
        let title = if is_here { tr("发送", "Send") } else { tr("下载", "Download") };
        let mut button = Btn::new(title).look(Look::Primary).height(32.0).min_width(92.0);
        button = if is_here { button.trail_icon(ic::ARROW_RIGHT) } else { button.icon(ic::ARROW_LEFT) };
        let is_ready = can_transfer && !self.selected.is_empty() && !self.path.is_empty();
        let is_pressed = button.enabled(is_ready).show(&mut row).clicked();
        let room = row.available_width() - 12.0;
        let text = one_line(ui, &self.summary(), font(12.5), c.text2, room);
        let at = pos2(area.left() + 16.0, area.center().y - text.size().y / 2.0);
        ui.painter().galley(at, text, c.text2);
        is_pressed.then_some(Request::Transfer)
    }

    fn summary(&self) -> String {
        if self.path.is_empty() || self.problem.is_some() {
            return String::new();
        }
        if !self.selected.is_empty() {
            let chosen = self.items.iter().filter(|item| self.selected.contains(&item.name));
            let size: u64 = chosen.map(|item| item.len).sum();
            let count = self.selected.len();
            let text = if is_en() { format!("{count} selected") } else { format!("已选 {count} 项") };
            return if size > 0 { format!("{text}{}{}", tr("，", ", "), size_text(size)) } else { text };
        }
        let (count, skipped) = (self.items.len(), self.skipped);
        match (is_en(), skipped) {
            (true, 0) => format!("{count} items"),
            (false, 0) => format!("{count} 项"),
            (true, _) => format!("{count} items, {skipped} not shown (links or unsupported names)"),
            (false, _) => format!("{count} 项，略过 {skipped} 项链接或不支持的文件"),
        }
    }
}

/// 按名称排序的依据：不分大小写，数字按大小比较，"2" 排在 "10" 前面。
fn name_key(name: &str) -> String {
    let mut key = String::with_capacity(name.len() + 16);
    let mut digits = String::new();
    for letter in name.to_lowercase().chars().chain([' ']) {
        if letter.is_ascii_digit() {
            digits.push(letter);
            continue;
        }
        if !digits.is_empty() {
            key.push_str(&format!("{digits:0>20}"));
            digits.clear();
        }
        key.push(letter);
    }
    key
}

/// 名称、大小、修改时间三列的位置。
fn split_columns(area: Rect) -> (Rect, Rect, Rect) {
    let right = area.right() - 18.0;
    let date = Rect::from_min_max(pos2(right - DATE_WIDTH, area.top()), pos2(right, area.bottom()));
    let size = Rect::from_min_max(pos2(date.left() - SIZE_WIDTH, area.top()), date.left_bottom());
    let name = Rect::from_min_max(pos2(area.left() + 16.0, area.top()), size.left_bottom());
    (name, size, date)
}

fn this_computer() -> &'static str {
    tr("此电脑", "This Computer")
}

/// 一个位置的图标和名称，名称和那台电脑的系统里一致。
fn place_look(place: &Place) -> (char, String) {
    let is_windows = !place.path.starts_with('/');
    let (icon, title) = match place.kind {
        PlaceKind::Disk => return (ic::DISK, disk_title(place)),
        PlaceKind::Home => (ic::HOME, tr("主目录", "Home")),
        PlaceKind::Desktop => (ic::DESKTOP, tr("桌面", "Desktop")),
        PlaceKind::Documents if is_windows => (ic::FILE, tr("文档", "Documents")),
        PlaceKind::Documents => (ic::FILE, tr("文稿", "Documents")),
        PlaceKind::Downloads => (ic::DOWNLOAD, tr("下载", "Downloads")),
        PlaceKind::Pictures => (ic::PICTURE, tr("图片", "Pictures")),
        PlaceKind::Videos if is_windows => (ic::VIDEO, tr("视频", "Videos")),
        PlaceKind::Videos => (ic::VIDEO, tr("影片", "Movies")),
        PlaceKind::Music => (ic::MUSIC, tr("音乐", "Music")),
    };
    (icon, title.to_owned())
}

/// Windows 的磁盘后面带盘符，例如 "Windows (C:)"。
fn disk_title(place: &Place) -> String {
    let label = if place.label.is_empty() { tr("磁盘", "Disk") } else { &place.label };
    match place.path.strip_suffix('\\') {
        Some(letter) => format!("{label} ({letter})"),
        None => label.to_owned(),
    }
}

fn show_row(ui: &mut egui::Ui, item: &Entry, is_selected: bool) -> egui::Response {
    let c = pal();
    let is_folder = item.kind == EntryKind::Directory;
    let (area, _) = ui.allocate_exact_size(vec2(ui.available_width(), ROW_HEIGHT), Sense::hover());
    let response = ui.interact(area, ui.id().with(("row", &item.name)), Sense::click_and_drag());
    let icon = if is_folder { ic::FOLDER } else { ic::FILE };
    response.widget_info(|| WidgetInfo::selected(WidgetType::SelectableLabel, true, is_selected, &item.name));
    let back = area.shrink2(vec2(6.0, ITEM_GAP / 2.0));
    if is_selected {
        ui.painter().rect_filled(back, CONTROL_RADIUS, c.accent_tint);
    } else if response.hovered() {
        ui.painter().rect_filled(back, CONTROL_RADIUS, c.fill);
    }
    let (name, size, date) = split_columns(area);
    let tone = if is_folder { c.accent_text } else { c.text3 };
    glyph(ui.painter(), pos2(name.left() + 8.0, area.center().y), icon, 15.0, tone);
    let text = one_line(ui, &item.name, font(13.0), c.text, name.width() - 32.0);
    let at = pos2(name.left() + 24.0, area.center().y - text.size().y / 2.0);
    ui.painter().galley(at, text, c.text);
    if !is_folder {
        ui.painter().text(size.right_center(), Align2::RIGHT_CENTER, size_text(item.len), font(12.0), c.text2);
    }
    if item.modified_ms > 0 {
        let when = date_text(item.modified_ms);
        ui.painter().text(date.right_center(), Align2::RIGHT_CENTER, when, font(12.0), c.text3);
    }
    response
}

/// 打不开文件夹的原因，返回是否点了重试。
fn show_problem(ui: &mut egui::Ui, area: Rect, message: &str) -> bool {
    let c = pal();
    let middle = area.center() - vec2(0.0, 26.0);
    glyph(ui.painter(), middle - vec2(0.0, 34.0), ic::WARN, 24.0, c.amber);
    let text = set_text(ui, message, font(13.0), c.text2, 19.5, (area.width() - 80.0).min(340.0));
    let at = pos2(area.center().x - text.size().x / 2.0, middle.y);
    let below = middle.y + text.size().y + 14.0;
    ui.painter().galley(at, text, c.text2);
    let spot = Rect::from_center_size(pos2(area.center().x, below + 16.0), vec2(90.0, 32.0));
    let mut spot = ui.new_child(UiBuilder::new().max_rect(spot).layout(Layout::top_down(Align::Center)));
    Btn::new(tr("重试", "Retry")).min_width(90.0).show(&mut spot).clicked()
}

fn duration_text(seconds: u64) -> String {
    let (hours, minutes) = (seconds / 3600, seconds / 60 % 60);
    match (is_en(), seconds) {
        (true, 3600..) => format!("{hours} h {minutes} min left"),
        (true, 60..) => format!("{minutes} min {} s left", seconds % 60),
        (true, _) => format!("{} s left", seconds.max(1)),
        (false, 3600..) => format!("剩余 {hours} 小时 {minutes} 分"),
        (false, 60..) => format!("剩余 {minutes} 分 {} 秒", seconds % 60),
        (false, _) => format!("剩余 {} 秒", seconds.max(1)),
    }
}

/// 一次传输现在怎么样，和这段文字的颜色。
fn describe(record: &Record) -> (String, Color32) {
    let c = pal();
    match record.state {
        TransferState::Pending | TransferState::Queued => (tr("等待中", "Waiting").to_owned(), c.text3),
        TransferState::Running => {
            let mut parts = vec![format!("{} / {}", size_text(record.done), size_text(record.total))];
            if record.speed >= 1.0 {
                parts.push(format!("{}/s", size_text(record.speed as u64)));
            }
            parts.extend(record.seconds_left().map(duration_text));
            (parts.join("   "), c.text2)
        }
        TransferState::Interrupted => {
            (tr("连接断开，正在重连", "Connection lost, reconnecting").to_owned(), c.amber_text)
        }
        TransferState::Complete => {
            (format!("{}   {}", tr("已完成", "Done"), size_text(record.total)), c.green)
        }
        TransferState::Cancelled => (tr("已取消", "Cancelled").to_owned(), c.text3),
        TransferState::Failed => {
            let reason = record.problem.clone();
            (reason.unwrap_or_else(|| tr("没有传完", "Not finished").to_owned()), c.danger)
        }
    }
}

/// 用户在传输列表里点了什么。
enum JobRequest {
    Cancel(u128),
    Reveal(Box<Record>),
}

fn show_job(ui: &mut egui::Ui, record: &Record) -> Option<JobRequest> {
    let c = pal();
    let (area, _) = ui.allocate_exact_size(vec2(ui.available_width(), JOB_ROW_HEIGHT), Sense::hover());
    let is_sending = record.target == Side::There;
    let icon = if is_sending { ic::ARROW_RIGHT } else { ic::ARROW_LEFT };
    let middle = area.center().y;
    let badge = pos2(area.left() + 28.0, middle);
    ui.painter().circle_filled(badge, 12.0, c.fill);
    glyph(ui.painter(), badge, icon, 12.0, c.text2);

    let name_left = area.left() + 50.0;
    let name_width = 330.0;
    let count = record.count;
    let title = match (count, is_en()) {
        (0 | 1, _) => record.label.clone(),
        (_, true) => format!("{} and {} more", record.first, count - 1),
        (_, false) => format!("{} 等 {count} 项", record.first),
    };
    let text = one_line(ui, &title, font(13.0), c.text, name_width);
    let name_at = pos2(name_left, middle - text.size().y / 2.0);
    ui.painter().galley(name_at, text, c.text);

    let bar_left = name_left + name_width + 20.0;
    let bar = Rect::from_min_size(pos2(bar_left, middle - 3.0), vec2(200.0, 6.0));
    ui.painter().rect_filled(bar, 3.0, c.fill_hover);
    let fraction = record.fraction();
    if fraction > 0.0 {
        let color = match record.state {
            TransferState::Complete => c.green,
            TransferState::Failed | TransferState::Cancelled => c.text3,
            _ => c.accent,
        };
        let filled = Rect::from_min_size(bar.min, vec2((bar.width() * fraction).max(6.0), bar.height()));
        ui.painter().rect_filled(filled, 3.0, color);
    }
    let percent = format!("{:.0}%", (fraction * 100.0).floor());
    let percent_at = pos2(bar.right() + 46.0, middle);
    ui.painter().text(percent_at, Align2::RIGHT_CENTER, percent, font(12.0), c.text2);

    let (state, color) = describe(record);
    let state_left = bar.right() + 62.0;
    let text = one_line(ui, &state, font(12.0), color, area.right() - 60.0 - state_left);
    let state_at = pos2(state_left, middle - text.size().y / 2.0);
    ui.painter().galley(state_at, text, color);

    let spot = Rect::from_center_size(pos2(area.right() - 30.0, middle), Vec2::splat(28.0));
    let mut spot = ui.new_child(UiBuilder::new().max_rect(spot).id_salt(record.id));
    if !record.is_over() {
        let button = icon_button(&mut spot, ic::CLOSE, 28.0, 12.0, tr("取消", "Cancel"), true);
        return button.clicked().then_some(JobRequest::Cancel(record.id));
    }
    if is_sending || !matches!(record.state, TransferState::Complete) {
        return None;
    }
    let button = icon_button(&mut spot, ic::OPEN_EXTERNAL, 28.0, 13.0, tr("打开所在位置", "Show in folder"), false);
    button.clicked().then(|| JobRequest::Reveal(Box::new(record.clone())))
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Leaving {
    No,
    Asking,
    Since(Instant),
}

/// 文件传输窗口。
pub(in crate::lobby) struct TransferWindow {
    transfers: Transfers,
    /// 对方电脑的名称
    name: String,
    here: Pane,
    there: Pane,
    /// 正从哪一栏拖出选中的项
    dragging: Option<Side>,
    notice: Option<(&'static str, Instant)>,
    /// 传完后已经刷新过文件夹的记录
    refreshed: HashSet<u128>,
    leaving: Leaving,
    is_shown: bool,
}

impl TransferWindow {
    pub(in crate::lobby) fn new(transfers: Transfers, name: String) -> TransferWindow {
        let (mut here, mut there) = (Pane::new(Side::Here), Pane::new(Side::There));
        here.open(&transfers, "");
        there.open(&transfers, "");
        TransferWindow {
            transfers,
            name,
            here,
            there,
            dragging: None,
            notice: None,
            refreshed: HashSet::new(),
            leaving: Leaving::No,
            is_shown: false,
        }
    }

    fn pane(&mut self, side: Side) -> &mut Pane {
        match side {
            Side::Here => &mut self.here,
            Side::There => &mut self.there,
        }
    }

    fn follow(&mut self, side: Side, request: Option<Request>) {
        match request {
            Some(Request::Open(path)) => {
                let (pane, transfers) = match side {
                    Side::Here => (&mut self.here, &self.transfers),
                    Side::There => (&mut self.there, &self.transfers),
                };
                pane.open(transfers, &path);
            }
            Some(Request::Tell(text)) => self.tell(text),
            Some(Request::Transfer) => self.transfer_from(side),
            Some(Request::StartDrag) => self.dragging = Some(side),
            None => {}
        }
    }

    /// 把一栏里选中的项传到另一栏打开着的文件夹。
    fn transfer_from(&mut self, side: Side) {
        let items = self.pane(side).chosen();
        let (source, target) = match side {
            Side::Here => (&self.here, &self.there),
            Side::There => (&self.there, &self.here),
        };
        if items.is_empty() || source.path.is_empty() {
            return;
        }
        if !target.can_receive() {
            return self.tell_no_folder();
        }
        match side {
            Side::Here => {
                let full = |item: &Entry| PathBuf::from(browse::join(&source.path, &item.name));
                self.transfers.send(items.iter().map(full).collect(), &target.path);
            }
            Side::There => self.transfers.fetch(&source.path, items, &target.path),
        }
        self.pane(side).selected.clear();
    }

    fn tell_no_folder(&mut self) {
        self.tell(tr("先在另一边打开要存放的文件夹", "Open the folder to save into on the other side first"));
    }

    fn tell(&mut self, text: &'static str) {
        self.notice = Some((text, Instant::now()));
    }

    /// 从访达或资源管理器拖进窗口的文件发送到对方打开着的文件夹。
    fn take_dropped_files(&mut self, ctx: &egui::Context) {
        let dropped = ctx.input_mut(|i| std::mem::take(&mut i.raw.dropped_files));
        let paths: Vec<PathBuf> = dropped.into_iter().filter_map(|file| file.path).collect();
        if paths.is_empty() || self.leaving != Leaving::No {
            return;
        }
        if self.there.can_receive() {
            self.transfers.send(paths, &self.there.path);
        } else {
            self.tell_no_folder();
        }
    }

    /// 传完后刷新目标文件夹，用户就能看到新文件。
    fn refresh_after(&mut self, records: &[Record]) {
        for record in records.iter().filter(|record| record.is_over()) {
            if !self.refreshed.insert(record.id) {
                continue;
            }
            let pane = match record.target {
                Side::Here => &mut self.here,
                Side::There => &mut self.there,
            };
            if pane.path == record.folder && pane.opening.is_none() {
                pane.open(&self.transfers, &record.folder);
            }
        }
    }

    fn show_panes(&mut self, ui: &mut egui::Ui, area: Rect) {
        let width = ((area.width() - GAP) / 2.0).floor();
        let left = Rect::from_min_size(area.min, vec2(width, area.height()));
        let right = Rect::from_min_max(pos2(area.right() - width, area.top()), area.max);
        let (to_here, to_there) = (self.here.can_receive(), self.there.can_receive());
        let request = self.here.show(ui, left, tr("本机", "This computer"), to_there);
        self.follow(Side::Here, request);
        let request = self.there.show(ui, right, &self.name, to_here);
        self.follow(Side::There, request);

        let pointer = ui.input(|i| i.pointer.latest_pos());
        let is_file_over = ui.input(|i| !i.raw.hovered_files.is_empty());
        let target = match self.dragging {
            Some(Side::Here) => Some((right, to_there)),
            Some(Side::There) => Some((left, to_here)),
            None => is_file_over.then_some((right, to_there)),
        };
        let Some((target, can_receive)) = target else { return };
        let is_inside = is_file_over || pointer.is_some_and(|at| target.contains(at));
        if can_receive && is_inside {
            let line = Stroke::new(2.0, pal().accent);
            ui.painter().rect_filled(target, CARD_RADIUS, pal().accent_tint.gamma_multiply(0.5));
            ui.painter().rect_stroke(target, CARD_RADIUS, line, StrokeKind::Inside);
        }
        let Some(side) = self.dragging else { return };
        if let Some(at) = pointer {
            self.show_dragged(ui, side, at);
        }
        ui.ctx().set_cursor_icon(egui::CursorIcon::Grabbing);
        if ui.input(|i| i.key_pressed(egui::Key::Escape)) {
            self.dragging = None;
        } else if !ui.input(|i| i.pointer.primary_down()) {
            self.dragging = None;
            if is_inside {
                self.transfer_from(side);
            }
        }
    }

    /// 跟着指针显示正在拖动的内容。
    fn show_dragged(&self, ui: &egui::Ui, side: Side, at: Pos2) {
        let pane = if side == Side::Here { &self.here } else { &self.there };
        let chosen = pane.chosen();
        let text = match chosen.as_slice() {
            [only] => only.name.clone(),
            many if is_en() => format!("{} items", many.len()),
            many => format!("{} 项", many.len()),
        };
        let c = pal();
        let layer = egui::LayerId::new(egui::Order::Tooltip, Id::new("dragged"));
        let painter = ui.ctx().layer_painter(layer);
        let text = one_line(ui, &text, font(13.0), c.text, 260.0);
        let area = Rect::from_min_size(at + vec2(14.0, 10.0), text.size() + vec2(24.0, 14.0));
        painter.add(w_shadows(area, FIELD_RADIUS, shadow_medium(), 1.0));
        painter.rect(area, FIELD_RADIUS, c.pop, Stroke::new(1.0, c.stroke), StrokeKind::Inside);
        painter.galley(area.min + vec2(12.0, 7.0), text, c.text);
    }

    fn show_jobs(&mut self, ui: &mut egui::Ui, area: Rect, records: &[Record]) {
        let c = pal();
        ui.painter().add(w_shadows(area, CARD_RADIUS, shadow_small(), 1.0));
        ui.painter().rect_filled(area, CARD_RADIUS, c.card);
        rim(ui.painter(), area, CARD_RADIUS);
        let head = Rect::from_min_size(area.min, vec2(area.width(), 44.0));
        let title = tr("传输列表", "Transfers");
        let title_at = pos2(head.left() + 16.0, head.center().y);
        let title = ui.painter().text(title_at, Align2::LEFT_CENTER, title, bold(13.5), c.text);
        if self.notice.as_ref().is_some_and(|(_, since)| since.elapsed() > NOTICE_LIFE) {
            self.notice = None;
        }
        if let Some((text, _)) = self.notice {
            let at = pos2(title.right() + 16.0, head.center().y);
            ui.painter().text(at, Align2::LEFT_CENTER, text, font(12.5), c.amber_text);
        }
        if records.iter().any(Record::is_over) {
            let row = head.shrink2(vec2(10.0, 8.0));
            let mut row = ui.new_child(UiBuilder::new().max_rect(row).layout(Layout::right_to_left(Align::Center)));
            if Btn::new(tr("清空已完成", "Clear Finished")).look(Look::Ghost).height(28.0).show(&mut row).clicked() {
                self.transfers.clear_finished();
            }
        }
        let list = Rect::from_min_max(head.left_bottom(), area.max - vec2(0.0, 8.0));
        if records.is_empty() {
            let hint = tr(
                "选中文件后点 \"发送\" 或 \"下载\"，也可以直接拖到另一边",
                "Select files and choose Send or Download, or drag them to the other side",
            );
            let at = list.center() - vec2(0.0, 8.0);
            ui.painter().text(at, Align2::CENTER_CENTER, hint, font(13.0), c.text3);
            return;
        }
        let mut child = ui.new_child(UiBuilder::new().max_rect(list).layout(Layout::top_down(Align::Min)));
        child.spacing_mut().item_spacing.y = 0.0;
        let mut request = None;
        let scroll = egui::ScrollArea::vertical()
            .id_salt("jobs")
            .auto_shrink([false, false])
            .stick_to_bottom(true)
            .scroll_bar_visibility(egui::scroll_area::ScrollBarVisibility::AlwaysHidden);
        let out = scroll.show(&mut child, |ui| {
            for record in records {
                request = show_job(ui, record).or(request.take());
            }
        });
        chrome_scrollbar(&mut child, &out, false);
        match request {
            Some(JobRequest::Cancel(id)) => self.transfers.cancel(id),
            Some(JobRequest::Reveal(record)) => reveal(&record),
            None => {}
        }
    }

    /// 还在传输时先询问，确认后通知对方中断，再退出。
    fn show_leaving(&mut self, ctx: &egui::Context) {
        match self.leaving {
            Leaving::No => {}
            Leaving::Since(since) => {
                if self.transfers.unfinished() == 0 || since.elapsed() > LEAVE_WAIT {
                    std::process::exit(0);
                }
                ctx.request_repaint_after(Duration::from_millis(50));
            }
            Leaving::Asking => {
                let count = self.transfers.unfinished();
                let text = if is_en() {
                    format!("{count} transfers are not finished. Closing the window stops them.")
                } else {
                    format!("还有 {count} 个传输没有完成，关闭窗口会中断它们。")
                };
                let (mut is_sure, mut should_stay) = (false, false);
                chrome_dialog(ctx, "leave", 400.0, |ui| {
                    dialog_head(ui, tr("中断传输并关闭？", "Stop and close?"), &text);
                    dialog_buttons(ui, |ui| {
                        let stop = Btn::new(tr("中断并关闭", "Stop & Close")).look(Look::Danger);
                        is_sure = stop.height(36.0).min_width(110.0).show(ui).clicked();
                        let stay = Btn::new(tr("继续传输", "Keep Going"));
                        should_stay = stay.height(36.0).min_width(96.0).show(ui).clicked();
                    });
                });
                should_stay |= ctx.input(|i| i.key_pressed(egui::Key::Escape)) || count == 0;
                if is_sure {
                    self.leave();
                } else if should_stay {
                    self.leaving = Leaving::No;
                }
            }
        }
    }

    fn leave(&mut self) {
        for record in self.transfers.records().iter().filter(|record| !record.is_over()) {
            self.transfers.cancel(record.id);
        }
        self.leaving = Leaving::Since(Instant::now());
    }
}

impl host::LobbyApp for TransferWindow {
    fn clear_color(&self) -> [f32; 4] {
        pal().solid.to_normalized_gamma_f32()
    }

    fn bg_ambient(&self) -> host::BgAmbient {
        plain_background()
    }

    fn on_close(&mut self, ctx: &egui::Context) {
        if self.transfers.unfinished() > 0 {
            self.leaving = Leaving::Asking;
            ctx.request_repaint();
        } else {
            std::process::exit(0);
        }
    }

    fn on_exit(&mut self) {}

    fn on_focus_lost(&mut self) {
        self.dragging = None;
    }

    fn ui(&mut self, ui: &mut egui::Ui) {
        let ctx = ui.ctx().clone();
        self.transfers.repaint_with(&ctx);
        if !std::mem::replace(&mut self.is_shown, true) {
            tell_shown();
        }
        self.here.take_answer(&self.transfers);
        self.there.take_answer(&self.transfers);
        let records = self.transfers.records();
        self.refresh_after(&records);
        self.take_dropped_files(&ctx);

        let window = ui.max_rect();
        let caption = Rect::from_min_size(window.min, vec2(window.width(), host::CAPTION_H));
        let mut bar = ui.new_child(UiBuilder::new().max_rect(caption));
        chrome_titlebar(&mut bar);
        let title = one_line(ui, &window_title(&self.name), font(13.0), pal().text2, window.width() - 240.0);
        let title_at = caption.center() - title.size() / 2.0;
        ui.painter().galley(title_at, title, pal().text2);

        let inner = Rect::from_min_max(caption.left_bottom() + vec2(EDGE, 4.0), window.max - Vec2::splat(EDGE));
        let jobs = Rect::from_min_max(pos2(inner.left(), inner.bottom() - JOBS_HEIGHT), inner.max);
        let panes = Rect::from_min_max(inner.min, pos2(inner.right(), jobs.top() - GAP));
        self.show_jobs(ui, jobs, &records);
        self.show_panes(ui, panes);
        self.show_leaving(&ctx);
        ctx.request_repaint_after(Duration::from_secs(1));
    }
}

fn window_title(name: &str) -> String {
    let title = tr("文件传输", "File Transfer");
    if name.is_empty() { title.to_owned() } else { format!("{title} · {name}") }
}

pub(in crate::lobby) fn run(transfers: Transfers, name: String) -> anyhow::Result<()> {
    let config = host::Config { title: window_title(&name), inner_size: WINDOW_SIZE, hidden: false };
    host::run(config, move |ctx, _window| {
        setup(ctx);
        TransferWindow::new(transfers, name)
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn pane() -> Pane {
        let entry = |name: &str, kind, len, modified_ms| Entry { name: name.to_owned(), kind, len, modified_ms };
        let mut pane = Pane::new(Side::Here);
        pane.path = "/tmp".into();
        pane.items = vec![
            entry("b.txt", EntryKind::File, 1, 30),
            entry("Z", EntryKind::Directory, 0, 10),
            entry("A.txt", EntryKind::File, 9, 20),
            entry("c.txt", EntryKind::File, 5, 40),
        ];
        pane.sort();
        pane
    }

    fn names(pane: &Pane) -> Vec<&str> {
        pane.items.iter().map(|item| item.name.as_str()).collect()
    }

    #[test]
    fn folders_stay_in_front_whatever_the_order() {
        let mut pane = pane();
        assert_eq!(names(&pane), ["Z", "A.txt", "b.txt", "c.txt"]);
        pane.set_order(Column::Name);
        assert_eq!(names(&pane), ["Z", "c.txt", "b.txt", "A.txt"]);
        pane.set_order(Column::Size);
        assert_eq!(names(&pane), ["Z", "b.txt", "c.txt", "A.txt"]);
        pane.set_order(Column::Date);
        assert_eq!(names(&pane), ["Z", "A.txt", "b.txt", "c.txt"]);
    }

    #[test]
    fn numbers_in_names_sort_by_value() {
        let mut names = ["照片-10.jpg", "照片-2.jpg", "B", "a", "照片-1 (1).jpg", "照片-1.jpg"];
        names.sort_by_cached_key(|name| name_key(name));
        assert_eq!(names, ["a", "B", "照片-1 (1).jpg", "照片-1.jpg", "照片-2.jpg", "照片-10.jpg"]);
    }

    #[test]
    fn clicks_select_one_toggle_one_or_a_range() {
        let mut pane = pane();
        let chosen = |pane: &Pane| pane.chosen().into_iter().map(|item| item.name).collect::<Vec<_>>();
        pane.select(1, egui::Modifiers::NONE);
        pane.select(3, egui::Modifiers::SHIFT);
        assert_eq!(chosen(&pane), ["A.txt", "b.txt", "c.txt"]);
        pane.select(2, egui::Modifiers::COMMAND);
        assert_eq!(chosen(&pane), ["A.txt", "c.txt"]);
        pane.select(0, egui::Modifiers::NONE);
        assert_eq!(chosen(&pane), ["Z"]);
        pane.select(9, egui::Modifiers::NONE);
        assert_eq!(chosen(&pane), ["Z"]);
    }

    #[test]
    fn disks_show_their_name_and_letter() {
        let disk = |path: &str, label: &str| Place { kind: PlaceKind::Disk, path: path.into(), label: label.into() };
        assert_eq!(disk_title(&disk("C:\\", "Windows-SSD")), "Windows-SSD (C:)");
        assert_eq!(disk_title(&disk("D:\\", "")), format!("{} (D:)", tr("磁盘", "Disk")));
        assert_eq!(disk_title(&disk("/", "Macintosh HD")), "Macintosh HD");
    }

    #[test]
    fn nothing_goes_into_a_folder_that_is_not_open() {
        let mut pane = pane();
        assert!(pane.can_receive());
        pane.problem = Some("denied".into());
        assert!(!pane.can_receive());
        pane.problem = None;
        pane.path.clear();
        assert!(!pane.can_receive());
    }
}
