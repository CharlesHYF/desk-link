/*!
 * 会话窗口里的提示：显示在画面上方几秒，不接收鼠标和键盘
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    cell::RefCell,
    sync::{Mutex, PoisonError},
    time::{Duration, Instant},
};

use objc2::{MainThreadMarker, MainThreadOnly, define_class, msg_send, rc::Retained, runtime::NSObject};
use objc2_app_kit::{
    NSAutoresizingMaskOptions, NSColor, NSFont, NSLineBreakMode, NSResponder, NSTextAlignment, NSTextField, NSView,
};
use objc2_core_graphics::CGColor;
use objc2_foundation::{NSObjectProtocol, NSPoint, NSRect, NSSize, NSString};

const SHOWN: Duration = Duration::from_secs(4);
const RADIUS: f64 = 12.0;
const PADDING: f64 = 24.0;
const TITLE_SIZE: f64 = 16.0;
const DETAIL_SIZE: f64 = 13.0;
/// 画面顶部到提示的最小距离，全屏时避开菜单栏。
const MIN_TOP: f64 = 56.0;

struct Notice {
    title: String,
    detail: String,
}

struct Shown {
    card: Retained<Card>,
    until: Instant,
}

/// 等主线程显示的提示。
static WAITING: Mutex<Option<Notice>> = Mutex::new(None);

thread_local! {
    static CURRENT: RefCell<Option<Shown>> = const { RefCell::new(None) };
}

define_class!(
    // SAFETY: NSView 可以被继承，这个类没有实现 Drop。
    #[unsafe(super(NSView, NSResponder, NSObject))]
    #[thread_kind = MainThreadOnly]
    #[name = "RcSessionNotice"]
    struct Card;

    unsafe impl NSObjectProtocol for Card {}

    impl Card {
        /// 点击穿过提示，落在下面的画面上。
        #[unsafe(method(hitTest:))]
        fn hit_test(&self, _point: NSPoint) -> *mut NSView {
            std::ptr::null_mut()
        }

        #[unsafe(method(isFlipped))]
        fn is_flipped(&self) -> bool {
            true
        }
    }
);

/// 显示一条提示，替换正在显示的那条，任何线程都可以调用。
pub(crate) fn show(title: &str, detail: &str) {
    let notice = Notice { title: title.to_owned(), detail: detail.to_owned() };
    *WAITING.lock().unwrap_or_else(PoisonError::into_inner) = Some(notice);
}

/// 主线程每轮调用一次：显示新的提示，收起到时间的提示。
pub(super) fn update(picture: &NSView, mtm: MainThreadMarker) {
    let waiting = WAITING.lock().unwrap_or_else(PoisonError::into_inner).take();
    let is_over = CURRENT.with_borrow(|current| current.as_ref().is_some_and(|shown| Instant::now() >= shown.until));
    if waiting.is_none() && !is_over {
        return;
    }
    let old = CURRENT.with_borrow_mut(Option::take);
    if let Some(old) = old {
        old.card.removeFromSuperview();
    }
    if let Some(notice) = waiting {
        let card = build_card(&notice, picture.bounds().size, mtm);
        picture.addSubview(&card);
        CURRENT.set(Some(Shown { card, until: Instant::now() + SHOWN }));
    }
}

fn build_card(notice: &Notice, picture: NSSize, mtm: MainThreadMarker) -> Retained<Card> {
    let title = build_label(&notice.title, &NSFont::boldSystemFontOfSize(TITLE_SIZE), 1.0, mtm);
    let detail = build_label(&notice.detail, &NSFont::systemFontOfSize(DETAIL_SIZE), 0.84, mtm);
    let (title_size, detail_size) = (title.fittingSize(), detail.fittingSize());
    let limit = (picture.width - 16.0).max(120.0);
    let width = (title_size.width.max(detail_size.width).ceil() + PADDING * 2.0).min(limit);
    let has_detail = !notice.detail.is_empty();
    let height = if has_detail { 68.0 } else { 44.0 };
    let line = |label: &NSTextField, top: f64, size: NSSize| {
        label.setFrame(NSRect::new(NSPoint::new(PADDING / 2.0, top), NSSize::new(width - PADDING, size.height)));
    };
    line(&title, if has_detail { 12.0 } else { (height - title_size.height) / 2.0 }, title_size);
    line(&detail, 38.0, detail_size);

    let origin = NSPoint::new((picture.width - width) / 2.0, (picture.height / 5.0).max(MIN_TOP));
    let frame = NSRect::new(origin, NSSize::new(width, height));
    let card = Card::alloc(mtm).set_ivars(());
    // SAFETY: NSView 的指定初始化方法，参数类型和返回类型与声明一致。
    let card: Retained<Card> = unsafe { msg_send![super(card), initWithFrame: frame] };
    card.setAutoresizingMask(NSAutoresizingMaskOptions::ViewMinXMargin | NSAutoresizingMaskOptions::ViewMaxXMargin);
    card.setWantsLayer(true);
    if let Some(layer) = card.layer() {
        layer.setBackgroundColor(Some(&CGColor::new_generic_rgb(0.122, 0.133, 0.157, 0.94)));
        layer.setCornerRadius(RADIUS);
    }
    card.addSubview(&title);
    if has_detail {
        card.addSubview(&detail);
    }
    card
}

fn build_label(text: &str, font: &NSFont, white: f64, mtm: MainThreadMarker) -> Retained<NSTextField> {
    let label = NSTextField::labelWithString(&NSString::from_str(text), mtm);
    label.setFont(Some(font));
    label.setTextColor(Some(&NSColor::colorWithWhite_alpha(white, 1.0)));
    label.setAlignment(NSTextAlignment::Center);
    label.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
    label
}
