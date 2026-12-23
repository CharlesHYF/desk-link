/*!
 * Mac 被控时屏幕上方的提示条，写明谁在控制并提供断开按钮
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    cell::{Cell, RefCell},
    collections::HashMap,
    rc::{Rc, Weak},
    sync::atomic::{AtomicU64, Ordering},
    time::{Duration, Instant},
};

use dispatch2::DispatchQueue;
use objc2::{
    AnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send,
    rc::Retained,
    runtime::{AnyObject, ProtocolObject},
    sel,
};
use objc2_app_kit::{
    NSAnimatablePropertyContainer, NSAnimationContext, NSBackingStoreType, NSBezierPath, NSColor, NSEvent, NSFont,
    NSFontAttributeName, NSFontWeightRegular, NSForegroundColorAttributeName, NSPanel, NSScreen, NSStatusWindowLevel,
    NSStringDrawing, NSTrackingArea, NSTrackingAreaOptions, NSView, NSWindowCollectionBehavior, NSWindowStyleMask,
};
use objc2_core_graphics::{CGEvent, CGEventField};
use objc2_foundation::{NSCopying, NSDictionary, NSPoint, NSRect, NSSize, NSString, NSTimer};

use crate::{
    i18n::{is_en, tr},
    theme,
};

#[cfg(feature = "preview")]
#[path = "ctlbar_preview.rs"]
pub(crate) mod preview;

const BAR_HEIGHT: f64 = 36.0;
const BAR_RADIUS: f64 = 12.0;
/// 提示条离菜单栏下边缘的距离
const BAR_GAP: f64 = 8.0;
const BUTTON_HEIGHT: f64 = 26.0;
const BUTTON_RADIUS: f64 = 8.0;
const BUTTON_PADDING: f64 = 12.0;
/// 收起后的红色短条，外围留出便于点中的范围
const PILL_SIZE: NSSize = NSSize::new(64.0, 5.0);
const PILL_AREA: NSSize = NSSize::new(80.0, 16.0);
const SCREEN_MARGIN: f64 = 16.0;
/// 按下后移动超过这个距离才算拖动
const DRAG_THRESHOLD: f64 = 6.0;
const FIRST_SHOW: Duration = Duration::from_secs(3);
const LINGER: Duration = Duration::from_secs(1);
const TICK_SECONDS: f64 = 0.5;
const SLIDE_SECONDS: f64 = 0.28;
const SLIDE_DISTANCE: f64 = 12.0;

static NEXT_BAR: AtomicU64 = AtomicU64::new(1);

thread_local! {
    static STRIPS: RefCell<HashMap<u64, Rc<Strip>>> = RefCell::new(HashMap::new());
}

/// 一次被控对应的提示条，丢弃时窗口关闭
#[cfg_attr(test, derive(Default))]
pub struct Bar {
    id: u64,
}

impl Drop for Bar {
    fn drop(&mut self) {
        let id = self.id;
        DispatchQueue::main().exec_async(move || {
            let strip = STRIPS.with(|strips| strips.borrow_mut().remove(&id));
            if let Some(strip) = strip {
                strip.close();
            }
        });
    }
}

/// 显示 `name` 正在控制的提示条，点断开时调用 `on_click`
pub fn show(name: &str, on_click: impl Fn() + Send + 'static) -> Bar {
    show_with_receiving(name, on_click, || false)
}

/// 同上，`receiving` 为真时另外写明正在接收文件。没有主线程事件循环的命令行被控不会显示
pub(crate) fn show_with_receiving(
    name: &str,
    on_click: impl Fn() + Send + 'static,
    receiving: impl Fn() -> bool + Send + 'static,
) -> Bar {
    let id = NEXT_BAR.fetch_add(1, Ordering::Relaxed);
    let (name, started) = (name.to_string(), Instant::now());
    DispatchQueue::main().exec_async(move || {
        let Some(mtm) = MainThreadMarker::new() else { return };
        let strip = Strip::open(mtm, name, started, Box::new(on_click), Box::new(receiving));
        STRIPS.with(|strips| strips.borrow_mut().insert(id, strip));
    });
    Bar { id }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Part {
    Bar,
    Pill,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Button {
    Hide,
    Disconnect,
}

/// 提示条上各部分的横向位置，坐标原点在左上角
#[derive(Clone, Copy, Debug, PartialEq)]
struct Places {
    width: f64,
    dot_x: f64,
    label_x: f64,
    clock_x: f64,
    hide: NSRect,
    disconnect: NSRect,
}

impl Places {
    fn new(label_width: f64, clock_width: f64, hide_width: f64, disconnect_width: f64) -> Places {
        let button_y = (BAR_HEIGHT - BUTTON_HEIGHT) / 2.0;
        let label_x = 28.0;
        let clock_x = label_x + label_width + 10.0;
        let hide_x = clock_x + clock_width + 14.0;
        let hide_size = NSSize::new(hide_width + 2.0 * BUTTON_PADDING, BUTTON_HEIGHT);
        let disconnect_x = hide_x + hide_size.width + 6.0;
        let disconnect_size = NSSize::new(disconnect_width + 2.0 * BUTTON_PADDING, BUTTON_HEIGHT);
        Places {
            width: disconnect_x + disconnect_size.width + button_y,
            dot_x: 16.0,
            label_x,
            clock_x,
            hide: NSRect::new(NSPoint::new(hide_x, button_y), hide_size),
            disconnect: NSRect::new(NSPoint::new(disconnect_x, button_y), disconnect_size),
        }
    }

    fn button_at(&self, at: NSPoint) -> Option<Button> {
        if contains(self.disconnect, at) {
            Some(Button::Disconnect)
        } else if contains(self.hide, at) {
            Some(Button::Hide)
        } else {
            None
        }
    }
}

fn contains(area: NSRect, at: NSPoint) -> bool {
    (area.origin.x..area.origin.x + area.size.width).contains(&at.x)
        && (area.origin.y..area.origin.y + area.size.height).contains(&at.y)
}

/// 窗口紧贴 `area` 上边缘时的位置，`ratio` 是窗口中心在横向的比例，超出屏幕时移回屏幕内
fn frame_at_top(area: NSRect, size: NSSize, ratio: f64, gap: f64) -> NSRect {
    let lowest = area.origin.x + SCREEN_MARGIN;
    let highest = (area.origin.x + area.size.width - SCREEN_MARGIN - size.width).max(lowest);
    let left = (area.origin.x + area.size.width * ratio - size.width / 2.0).clamp(lowest, highest);
    NSRect::new(NSPoint::new(left.round(), area.origin.y + area.size.height - gap - size.height), size)
}

/// 拖动短条 `moved` 点以后的横向比例
fn dragged_ratio(from: f64, moved: f64, screen_width: f64) -> f64 {
    let margin = (SCREEN_MARGIN + PILL_AREA.width / 2.0) / screen_width.max(1.0);
    if margin >= 0.5 { 0.5 } else { (from + moved / screen_width).clamp(margin, 1.0 - margin) }
}

fn format_clock(elapsed: Duration) -> String {
    let seconds = elapsed.as_secs();
    if seconds >= 3600 {
        format!("{}:{:02}:{:02}", seconds / 3600, seconds / 60 % 60, seconds % 60)
    } else {
        format!("{:02}:{:02}", seconds / 60, seconds % 60)
    }
}

fn format_label(name: &str, is_receiving: bool) -> String {
    let mut label =
        if is_en() { format!("{name} is controlling this Mac") } else { format!("「{name}」正在控制") };
    if is_receiving {
        label.push_str(tr(" · 正在接收文件", " · Receiving files"));
    }
    label
}

fn hide_text() -> &'static str {
    tr("隐藏", "Hide")
}

fn disconnect_text() -> &'static str {
    tr("断开", "Disconnect")
}

struct Colors {
    fill: u32,
    border: (u32, f64),
    text: u32,
    clock: u32,
    red: u32,
    hide: (u32, f64),
    hide_hot: (u32, f64),
    hide_text: u32,
    stop: (u32, f64),
    stop_text: u32,
}

const LIGHT: Colors = Colors {
    fill: 0xffffff,
    border: (0x000000, 0.10),
    text: 0x1d1d1f,
    clock: 0x6b6b70,
    red: 0xe0352b,
    hide: (0x000000, 0.06),
    hide_hot: (0x000000, 0.12),
    hide_text: 0x3c3c43,
    stop: (0xff3b30, 0.14),
    stop_text: 0xd92d20,
};

const DARK: Colors = Colors {
    fill: 0x22242c,
    border: (0xffffff, 0.12),
    text: 0xf5f5f7,
    clock: 0xa5a6ad,
    red: 0xff453a,
    hide: (0xffffff, 0.08),
    hide_hot: (0xffffff, 0.16),
    hide_text: 0xd1d1d6,
    stop: (0xff453a, 0.22),
    stop_text: 0xff756c,
};

fn colors() -> &'static Colors {
    if theme::light() { &LIGHT } else { &DARK }
}

fn color(rgb: u32, alpha: f64) -> Retained<NSColor> {
    let channel = |shift: u32| f64::from((rgb >> shift) & 0xff) / 255.0;
    NSColor::colorWithSRGBRed_green_blue_alpha(channel(16), channel(8), channel(0), alpha)
}

fn fill_rounded(area: NSRect, radius: f64, rgb: u32, alpha: f64) {
    color(rgb, alpha).setFill();
    NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(area, radius, radius).fill();
}

/// 一段排好字体和颜色的文字
struct Text {
    text: Retained<NSString>,
    attributes: Retained<NSDictionary<NSString, AnyObject>>,
    size: NSSize,
}

impl Text {
    fn new(text: &str, font: &NSFont, rgb: u32) -> Text {
        let text = NSString::from_str(text);
        // SAFETY: 两个常量都是 AppKit 导出的字符串
        let (font_key, color_key) = unsafe { (NSFontAttributeName, NSForegroundColorAttributeName) };
        let ink = color(rgb, 1.0);
        let keys: [&ProtocolObject<dyn NSCopying>; 2] =
            [ProtocolObject::from_ref(font_key), ProtocolObject::from_ref(color_key)];
        let values: [&AnyObject; 2] = [font, &ink];
        // SAFETY: 键是 NSString，值是 NSFont 和 NSColor，符合文字属性的要求
        let attributes: Retained<NSDictionary<NSString, AnyObject>> = unsafe {
            msg_send![
                objc2::class!(NSDictionary),
                dictionaryWithObjects: values.as_ptr(),
                forKeys: keys.as_ptr(),
                count: keys.len()
            ]
        };
        // SAFETY: attributes 的内容符合文字属性的要求
        let size = unsafe { text.sizeWithAttributes(Some(&attributes)) };
        Text { text, attributes, size }
    }

    fn draw(&self, left: f64, center_y: f64) {
        let at = NSPoint::new(left, center_y - self.size.height / 2.0);
        // SAFETY: 只在 drawRect 里调用，attributes 的内容符合文字属性的要求
        unsafe { self.text.drawAtPoint_withAttributes(at, Some(&self.attributes)) };
    }
}

#[derive(Clone, Copy)]
struct Drag {
    start_x: f64,
    start_ratio: f64,
    is_moving: bool,
}

/// 展开的提示条和收起后的短条，两个窗口轮流显示
struct Strip {
    bar: Retained<NSPanel>,
    pill: Retained<NSPanel>,
    timer: RefCell<Option<Retained<NSTimer>>>,
    name: String,
    started: Instant,
    on_click: Box<dyn Fn() + Send>,
    receiving: Box<dyn Fn() -> bool + Send>,
    is_receiving: Cell<bool>,
    is_open: Cell<bool>,
    is_hidden: Cell<bool>,
    is_near: Cell<bool>,
    /// 上一次展开或收起的时间
    turned_at: Cell<Instant>,
    /// 在此之前不收起
    open_until: Cell<Instant>,
    ratio: Cell<f64>,
    hovered: Cell<Option<Button>>,
    pressed: Cell<Option<Button>>,
    drag: Cell<Option<Drag>>,
}

struct ViewState {
    part: Part,
    strip: RefCell<Weak<Strip>>,
}

define_class!(
    // SAFETY: NSView 可以继承，本类没有实现 Drop
    #[unsafe(super(NSView))]
    #[thread_kind = MainThreadOnly]
    #[name = "DeskLinkControlBarView"]
    #[ivars = ViewState]
    struct BarView;

    impl BarView {
        #[unsafe(method(isFlipped))]
        fn is_flipped(&self) -> bool {
            true
        }

        #[unsafe(method(acceptsFirstMouse:))]
        fn accepts_first_mouse(&self, _event: Option<&NSEvent>) -> bool {
            true
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _dirty: NSRect) {
            if let Some(strip) = self.strip() {
                strip.draw(self.ivars().part);
            }
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, event: &NSEvent) {
            self.move_pointer(event);
        }

        #[unsafe(method(mouseMoved:))]
        fn mouse_moved(&self, event: &NSEvent) {
            self.move_pointer(event);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _event: &NSEvent) {
            if let Some(strip) = self.strip() {
                strip.leave();
            }
        }

        #[unsafe(method(mouseDown:))]
        fn mouse_down(&self, event: &NSEvent) {
            if let Some(strip) = self.strip().filter(|_| is_local(event)) {
                strip.press(self.ivars().part, self.point(event));
            }
        }

        #[unsafe(method(mouseDragged:))]
        fn mouse_dragged(&self, event: &NSEvent) {
            if let Some(strip) = self.strip().filter(|_| is_local(event)) {
                strip.drag_pill(self.ivars().part);
            }
        }

        #[unsafe(method(mouseUp:))]
        fn mouse_up(&self, event: &NSEvent) {
            if let Some(strip) = self.strip().filter(|_| is_local(event)) {
                strip.release(self.ivars().part, self.point(event));
            }
        }

        #[unsafe(method(tick:))]
        fn tick(&self, _timer: &NSTimer) {
            if let Some(strip) = self.strip() {
                strip.tick();
            }
        }
    }
);

impl BarView {
    fn new(mtm: MainThreadMarker, part: Part, size: NSSize) -> Retained<BarView> {
        let this = Self::alloc(mtm).set_ivars(ViewState { part, strip: RefCell::new(Weak::new()) });
        let frame = NSRect::new(NSPoint::ZERO, size);
        // SAFETY: initWithFrame: 是 NSView 的指定初始化方法
        let view: Retained<BarView> = unsafe { msg_send![super(this), initWithFrame: frame] };
        let options = NSTrackingAreaOptions::MouseEnteredAndExited
            | NSTrackingAreaOptions::MouseMoved
            | NSTrackingAreaOptions::ActiveAlways
            | NSTrackingAreaOptions::InVisibleRect;
        // SAFETY: owner 就是持有这个区域的视图，区域不会比它活得久
        let area = unsafe {
            NSTrackingArea::initWithRect_options_owner_userInfo(
                NSTrackingArea::alloc(),
                frame,
                options,
                Some(&view),
                None,
            )
        };
        view.addTrackingArea(&area);
        view
    }

    fn strip(&self) -> Option<Rc<Strip>> {
        self.ivars().strip.borrow().upgrade()
    }

    fn point(&self, event: &NSEvent) -> NSPoint {
        self.convertPoint_fromView(event.locationInWindow(), None)
    }

    fn move_pointer(&self, event: &NSEvent) {
        if let Some(strip) = self.strip() {
            strip.hover(self.ivars().part, self.point(event));
        }
    }
}

/// 点击来自这台 Mac 前的人，不是控制端注入的
fn is_local(event: &NSEvent) -> bool {
    event.CGEvent().is_none_or(|event| {
        CGEvent::integer_value_field(Some(&event), CGEventField::EventSourceUserData) != crate::privacy::INJECTED_MARK
    })
}

fn create_panel(mtm: MainThreadMarker, view: &BarView) -> Retained<NSPanel> {
    // SAFETY: 参数都是合法值，返回后立即关掉 releasedWhenClosed，由 Retained 管理释放
    let panel: Retained<NSPanel> = unsafe {
        msg_send![
            NSPanel::alloc(mtm),
            initWithContentRect: view.frame(),
            styleMask: NSWindowStyleMask::Borderless | NSWindowStyleMask::NonactivatingPanel,
            backing: NSBackingStoreType::Buffered,
            defer: false
        ]
    };
    // SAFETY: 只改变关闭时是否多释放一次，窗口由 Retained 持有
    unsafe { panel.setReleasedWhenClosed(false) };
    panel.setLevel(NSStatusWindowLevel);
    panel.setOpaque(false);
    panel.setBackgroundColor(Some(&NSColor::clearColor()));
    panel.setHidesOnDeactivate(false);
    panel.setAllowsToolTipsWhenApplicationIsInactive(true);
    panel.setCollectionBehavior(
        NSWindowCollectionBehavior::CanJoinAllSpaces
            | NSWindowCollectionBehavior::Stationary
            | NSWindowCollectionBehavior::IgnoresCycle
            | NSWindowCollectionBehavior::FullScreenAuxiliary,
    );
    panel.setContentView(Some(view));
    panel
}

fn animate(change: impl FnOnce()) {
    NSAnimationContext::beginGrouping();
    NSAnimationContext::currentContext().setDuration(if theme::is_motion_reduced() { 0.0 } else { SLIDE_SECONDS });
    change();
    NSAnimationContext::endGrouping();
}

/// 主屏幕上菜单栏以下的范围
fn screen_area(mtm: MainThreadMarker) -> Option<NSRect> {
    NSScreen::screens(mtm).firstObject().map(|screen| screen.visibleFrame())
}

impl Strip {
    fn build(
        mtm: MainThreadMarker,
        name: String,
        started: Instant,
        on_click: Box<dyn Fn() + Send>,
        receiving: Box<dyn Fn() -> bool + Send>,
    ) -> Rc<Strip> {
        let bar_view = BarView::new(mtm, Part::Bar, NSSize::new(320.0, BAR_HEIGHT));
        let pill_view = BarView::new(mtm, Part::Pill, PILL_AREA);
        let tip = tr("正在被控制，点开可以断开", "Being controlled. Click to disconnect");
        pill_view.setToolTip(Some(&NSString::from_str(tip)));
        let strip = Rc::new(Strip {
            bar: create_panel(mtm, &bar_view),
            pill: create_panel(mtm, &pill_view),
            timer: RefCell::new(None),
            name,
            started,
            on_click,
            receiving,
            is_receiving: Cell::new(false),
            is_open: Cell::new(true),
            is_hidden: Cell::new(false),
            is_near: Cell::new(false),
            turned_at: Cell::new(Instant::now()),
            open_until: Cell::new(Instant::now() + FIRST_SHOW),
            ratio: Cell::new(0.5),
            hovered: Cell::new(None),
            pressed: Cell::new(None),
            drag: Cell::new(None),
        });
        strip.pill.setHasShadow(false);
        for view in [&bar_view, &pill_view] {
            *view.ivars().strip.borrow_mut() = Rc::downgrade(&strip);
        }
        strip
    }

    fn open(
        mtm: MainThreadMarker,
        name: String,
        started: Instant,
        on_click: Box<dyn Fn() + Send>,
        receiving: Box<dyn Fn() -> bool + Send>,
    ) -> Rc<Strip> {
        let strip = Strip::build(mtm, name, started, on_click, receiving);
        strip.bar.setAlphaValue(0.0);
        strip.unfold();
        if let Some(view) = strip.bar.contentView() {
            // SAFETY: tick: 由 BarView 实现，close 里会停掉定时器
            let timer = unsafe {
                NSTimer::scheduledTimerWithTimeInterval_target_selector_userInfo_repeats(
                    TICK_SECONDS,
                    &view,
                    sel!(tick:),
                    None,
                    true,
                )
            };
            *strip.timer.borrow_mut() = Some(timer);
        }
        strip
    }

    fn close(&self) {
        if let Some(timer) = self.timer.borrow_mut().take() {
            timer.invalidate();
        }
        self.bar.orderOut(None);
        self.pill.orderOut(None);
    }

    fn places(&self) -> Places {
        let regular = NSFont::systemFontOfSize(13.0);
        let width = |text: &str, font: &NSFont| Text::new(text, font, 0).size.width.ceil();
        // 时间按最宽的数字预留，走动时提示条宽度不变
        let widest: String = format_clock(self.started.elapsed()).replace(|letter: char| letter.is_ascii_digit(), "0");
        Places::new(
            width(&format_label(&self.name, self.is_receiving.get()), &regular),
            width(&widest, &clock_font()),
            width(hide_text(), &regular),
            width(disconnect_text(), &regular),
        )
    }

    fn bar_frame(&self) -> Option<NSRect> {
        let area = screen_area(self.bar.mtm())?;
        Some(frame_at_top(area, NSSize::new(self.places().width, BAR_HEIGHT), self.ratio.get(), BAR_GAP))
    }

    fn pill_frame(&self) -> Option<NSRect> {
        Some(frame_at_top(screen_area(self.pill.mtm())?, PILL_AREA, self.ratio.get(), 0.0))
    }

    fn unfold(&self) {
        let Some(frame) = self.bar_frame() else { return };
        self.is_open.set(true);
        self.turned_at.set(Instant::now());
        self.open_until.set(self.open_until.get().max(Instant::now() + LINGER));
        if self.bar.alphaValue() == 0.0 {
            let mut above = frame;
            above.origin.y += SLIDE_DISTANCE;
            self.bar.setFrame_display(above, true);
        }
        self.bar.setIgnoresMouseEvents(false);
        self.bar.orderFrontRegardless();
        self.pill.setIgnoresMouseEvents(true);
        animate(|| {
            let bar = self.bar.animator();
            bar.setAlphaValue(1.0);
            bar.setFrame_display(frame, true);
            self.pill.animator().setAlphaValue(0.0);
        });
    }

    fn fold(&self) {
        let (Some(mut above), Some(pill_frame)) = (self.bar_frame(), self.pill_frame()) else { return };
        above.origin.y += SLIDE_DISTANCE;
        self.is_open.set(false);
        self.turned_at.set(Instant::now());
        self.hovered.set(None);
        self.pressed.set(None);
        self.bar.setIgnoresMouseEvents(true);
        self.pill.setIgnoresMouseEvents(false);
        self.pill.setFrame_display(pill_frame, true);
        self.pill.orderFrontRegardless();
        animate(|| {
            let bar = self.bar.animator();
            bar.setAlphaValue(0.0);
            bar.setFrame_display(above, true);
            self.pill.animator().setAlphaValue(1.0);
        });
    }

    fn tick(&self) {
        if self.is_hidden.get() {
            return;
        }
        self.is_receiving.set((self.receiving)());
        if self.is_near.get() || self.pressed.get().is_some() {
            self.open_until.set(self.open_until.get().max(Instant::now() + LINGER));
        }
        if self.is_open.get() && Instant::now() >= self.open_until.get() {
            self.fold();
            return;
        }
        // 屏幕分辨率变化或文字变长时跟着调整位置
        let (panel, frame) =
            if self.is_open.get() { (&self.bar, self.bar_frame()) } else { (&self.pill, self.pill_frame()) };
        let is_moving = self.drag.get().is_some() || self.turned_at.get().elapsed().as_secs_f64() < 2.0 * SLIDE_SECONDS;
        if let Some(frame) = frame.filter(|frame| !is_moving && *frame != panel.frame()) {
            panel.setFrame_display(frame, true);
        }
        self.redraw(if self.is_open.get() { Part::Bar } else { Part::Pill });
    }

    fn redraw(&self, part: Part) {
        let panel = if part == Part::Bar { &self.bar } else { &self.pill };
        if let Some(view) = panel.contentView() {
            view.setNeedsDisplay(true);
        }
    }

    fn hover(&self, part: Part, at: NSPoint) {
        self.is_near.set(part == Part::Bar);
        let hovered = if part == Part::Bar { self.places().button_at(at) } else { None };
        if self.hovered.replace(hovered) == hovered || part == Part::Pill {
            return;
        }
        if let Some(view) = self.bar.contentView() {
            let tip = tr("本次隐藏，要断开请打开 DeskLink", "Hide for this session. Open DeskLink to disconnect");
            let tip = (hovered == Some(Button::Hide)).then(|| NSString::from_str(tip));
            view.setToolTip(tip.as_deref());
        }
        self.redraw(Part::Bar);
    }

    fn leave(&self) {
        self.is_near.set(false);
        if self.hovered.take().is_some() {
            self.redraw(Part::Bar);
        }
    }

    fn press(&self, part: Part, at: NSPoint) {
        match part {
            Part::Bar => {
                self.pressed.set(self.places().button_at(at));
                self.redraw(Part::Bar);
            }
            Part::Pill => self.drag.set(Some(Drag {
                start_x: NSEvent::mouseLocation().x,
                start_ratio: self.ratio.get(),
                is_moving: false,
            })),
        }
    }

    fn drag_pill(&self, part: Part) {
        let (Part::Pill, Some(mut drag)) = (part, self.drag.get()) else { return };
        let Some(area) = screen_area(self.pill.mtm()) else { return };
        let moved = NSEvent::mouseLocation().x - drag.start_x;
        drag.is_moving |= moved.abs() >= DRAG_THRESHOLD;
        self.drag.set(Some(drag));
        if drag.is_moving {
            self.ratio.set(dragged_ratio(drag.start_ratio, moved, area.size.width));
            self.pill.setFrame_display(frame_at_top(area, PILL_AREA, self.ratio.get(), 0.0), true);
        }
    }

    fn release(&self, part: Part, at: NSPoint) {
        if part == Part::Pill {
            if self.drag.take().is_some_and(|drag| !drag.is_moving) {
                self.unfold();
            }
            return;
        }
        let pressed = self.pressed.take();
        self.redraw(Part::Bar);
        match pressed.filter(|button| self.places().button_at(at) == Some(*button)) {
            Some(Button::Hide) => {
                self.is_hidden.set(true);
                self.bar.orderOut(None);
                self.pill.orderOut(None);
            }
            Some(Button::Disconnect) => (self.on_click)(),
            None => {}
        }
    }

    fn draw(&self, part: Part) {
        let palette = colors();
        if part == Part::Pill {
            let at = NSPoint::new((PILL_AREA.width - PILL_SIZE.width) / 2.0, 4.0);
            fill_rounded(NSRect::new(at, PILL_SIZE), PILL_SIZE.height / 2.0, palette.red, 1.0);
            return;
        }
        let places = self.places();
        let middle = BAR_HEIGHT / 2.0;
        let whole = NSRect::new(NSPoint::ZERO, NSSize::new(places.width, BAR_HEIGHT));
        fill_rounded(whole, BAR_RADIUS, palette.border.0, palette.border.1);
        let inside = NSRect::new(NSPoint::new(0.5, 0.5), NSSize::new(whole.size.width - 1.0, whole.size.height - 1.0));
        fill_rounded(inside, BAR_RADIUS - 0.5, palette.fill, 1.0);
        let dot = NSRect::new(NSPoint::new(places.dot_x - 4.0, middle - 4.0), NSSize::new(8.0, 8.0));
        fill_rounded(dot, 4.0, palette.red, 1.0);
        let regular = NSFont::systemFontOfSize(13.0);
        let label = format_label(&self.name, self.is_receiving.get());
        Text::new(&label, &regular, palette.text).draw(places.label_x, middle);
        let clock = format_clock(self.started.elapsed());
        Text::new(&clock, &clock_font(), palette.clock).draw(places.clock_x, middle);
        let is_hot = |button| self.hovered.get() == Some(button);
        let hide = if is_hot(Button::Hide) { palette.hide_hot } else { palette.hide };
        let (stop, stop_text) =
            if is_hot(Button::Disconnect) { ((palette.red, 1.0), 0xffffff) } else { (palette.stop, palette.stop_text) };
        for (button, area, fill, text, ink) in [
            (Button::Hide, places.hide, hide, hide_text(), palette.hide_text),
            (Button::Disconnect, places.disconnect, stop, disconnect_text(), stop_text),
        ] {
            let strength = if self.pressed.get() == Some(button) { 0.8 } else { 1.0 };
            fill_rounded(area, BUTTON_RADIUS, fill.0, fill.1 * strength);
            Text::new(text, &regular, ink).draw(area.origin.x + BUTTON_PADDING, middle);
        }
    }
}

fn clock_font() -> Retained<NSFont> {
    // SAFETY: 常量由 AppKit 导出
    NSFont::monospacedDigitSystemFontOfSize_weight(12.0, unsafe { NSFontWeightRegular })
}

#[cfg(test)]
mod tests {
    use super::*;

    const AREA: NSRect = NSRect::new(NSPoint::new(100.0, 50.0), NSSize::new(1000.0, 700.0));

    #[test]
    fn clock_formats_minutes_and_hours() {
        assert_eq!(format_clock(Duration::from_secs(0)), "00:00");
        assert_eq!(format_clock(Duration::from_secs(754)), "12:34");
        assert_eq!(format_clock(Duration::from_secs(3661)), "1:01:01");
    }

    #[test]
    fn frame_sits_under_the_menu_bar_and_stays_on_screen() {
        let size = NSSize::new(300.0, 36.0);
        let middle = frame_at_top(AREA, size, 0.5, 8.0);
        assert_eq!((middle.origin.x, middle.origin.y), (450.0, 706.0));
        assert_eq!(frame_at_top(AREA, size, 0.0, 8.0).origin.x, 116.0);
        assert_eq!(frame_at_top(AREA, size, 1.0, 8.0).origin.x, 784.0);
        // 屏幕比提示条还窄时靠左对齐，不会崩溃
        assert_eq!(frame_at_top(AREA, NSSize::new(2000.0, 36.0), 0.5, 8.0).origin.x, 116.0);
    }

    #[test]
    fn dragging_keeps_the_pill_on_screen() {
        assert_eq!(dragged_ratio(0.5, 100.0, 1000.0), 0.6);
        assert_eq!(dragged_ratio(0.5, 9000.0, 1000.0), 1.0 - 0.056);
        assert_eq!(dragged_ratio(0.5, -9000.0, 1000.0), 0.056);
        assert_eq!(dragged_ratio(0.2, 5.0, 50.0), 0.5);
    }

    #[test]
    fn buttons_are_found_where_they_are_drawn() {
        let places = Places::new(120.0, 34.0, 26.0, 26.0);
        let center =
            |area: NSRect| NSPoint::new(area.origin.x + area.size.width / 2.0, area.origin.y + area.size.height / 2.0);
        assert_eq!(places.button_at(center(places.hide)), Some(Button::Hide));
        assert_eq!(places.button_at(center(places.disconnect)), Some(Button::Disconnect));
        assert_eq!(places.button_at(NSPoint::new(places.label_x, 18.0)), None);
        assert!(places.disconnect.origin.x + places.disconnect.size.width < places.width);
    }
}
