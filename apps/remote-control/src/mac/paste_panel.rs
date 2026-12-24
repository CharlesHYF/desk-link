/*!
 * 屏幕右上角的小面板：粘贴的文件在后台下载时显示进度和结果
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{cell::RefCell, time::Duration};

use dispatch2::{DispatchQueue, DispatchTime};
use objc2::{
    DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send,
    rc::Retained,
    runtime::{AnyObject, NSObject},
    sel,
};
use objc2_app_kit::{
    NSBackingStoreType, NSButton, NSColor, NSControlSize, NSFont, NSFontWeightSemibold, NSLineBreakMode, NSPanel,
    NSProgressIndicator, NSProgressIndicatorStyle, NSScreen, NSStatusWindowLevel, NSTextField,
    NSVisualEffectBlendingMode, NSVisualEffectMaterial, NSVisualEffectState, NSVisualEffectView,
    NSWindowCollectionBehavior, NSWindowStyleMask,
};
use objc2_foundation::{NSObjectProtocol, NSPoint, NSRect, NSSize, NSString};

use crate::i18n::tr;

const WIDTH: f64 = 340.0;
const HEIGHT: f64 = 84.0;
const RESULT_HEIGHT: f64 = 60.0;
const RADIUS: f64 = 12.0;
const PADDING: f64 = 16.0;
const SCREEN_MARGIN: f64 = 12.0;
const BUTTON_SIZE: NSSize = NSSize::new(56.0, 24.0);
const RESULT_SHOWN: Duration = Duration::from_secs(8);

/// 正在下载时显示的内容。
pub(super) struct Progress {
    pub(super) title: String,
    pub(super) detail: String,
    /// 已经完成的比例，0 到 1
    pub(super) share: f64,
    pub(super) cancel: Box<dyn Fn() + Send>,
}

/// 面板和它的控件，只在主线程使用。
struct Panel {
    window: Retained<NSPanel>,
    title: Retained<NSTextField>,
    detail: Retained<NSTextField>,
    bar: Retained<NSProgressIndicator>,
    target: Retained<CancelTarget>,
}

thread_local! {
    static PANEL: RefCell<Option<Panel>> = const { RefCell::new(None) };
}

define_class!(
    // SAFETY: NSObject 可以被继承，这个类没有实现 Drop。
    #[unsafe(super(NSObject))]
    #[thread_kind = MainThreadOnly]
    #[name = "RcPasteCancel"]
    #[ivars = RefCell<Box<dyn Fn()>>]
    struct CancelTarget;

    // SAFETY: NSObjectProtocol 没有额外要求，NSObject 的子类都满足。
    unsafe impl NSObjectProtocol for CancelTarget {}

    impl CancelTarget {
        #[unsafe(method(cancelPaste:))]
        fn cancel_paste(&self, _sender: Option<&AnyObject>) {
            (self.ivars().borrow())();
            close();
        }
    }
);

/// 显示或更新下载进度，任何线程都可以调用。
pub(super) fn show_progress(progress: Progress) {
    DispatchQueue::main().exec_async(move || {
        let Some(mtm) = MainThreadMarker::new() else { return };
        let is_open = PANEL.with_borrow(Option::is_some);
        if !is_open {
            PANEL.set(Some(open_panel(HEIGHT, mtm)));
        }
        PANEL.with_borrow(|slot| {
            let Some(panel) = slot else { return };
            panel.title.setStringValue(&NSString::from_str(&progress.title));
            panel.detail.setStringValue(&NSString::from_str(&progress.detail));
            panel.bar.setDoubleValue(progress.share);
            *panel.target.ivars().borrow_mut() = progress.cancel;
        });
    });
}

/// 把进度换成结果，几秒后自动关闭。
pub(super) fn show_result(title: String, detail: String) {
    DispatchQueue::main().exec_async(move || {
        let Some(mtm) = MainThreadMarker::new() else { return };
        close();
        let panel = open_panel(RESULT_HEIGHT, mtm);
        panel.title.setStringValue(&NSString::from_str(&title));
        panel.detail.setStringValue(&NSString::from_str(&detail));
        let shown = Retained::as_ptr(&panel.window) as usize;
        PANEL.set(Some(panel));
        let closing = move || {
            // 期间可能已经换成了另一次下载的面板
            let is_same = PANEL.with_borrow(|slot| {
                slot.as_ref().is_some_and(|panel| Retained::as_ptr(&panel.window) as usize == shown)
            });
            if is_same {
                close();
            }
        };
        if let Ok(when) = DispatchTime::try_from(RESULT_SHOWN) {
            let _ = DispatchQueue::main().after(when, closing);
        }
    });
}

fn close() {
    let panel = PANEL.with_borrow_mut(Option::take);
    if let Some(panel) = panel {
        panel.window.orderOut(None);
        panel.window.close();
    }
}

fn open_panel(height: f64, mtm: MainThreadMarker) -> Panel {
    let has_progress = height > RESULT_HEIGHT;
    let size = NSSize::new(WIDTH, height);
    let back = NSVisualEffectView::initWithFrame(NSVisualEffectView::alloc(mtm), NSRect::new(NSPoint::ZERO, size));
    back.setMaterial(NSVisualEffectMaterial::Popover);
    back.setBlendingMode(NSVisualEffectBlendingMode::BehindWindow);
    back.setState(NSVisualEffectState::Active);
    back.setWantsLayer(true);
    if let Some(layer) = back.layer() {
        layer.setCornerRadius(RADIUS);
        layer.setMasksToBounds(true);
    }

    let text_width = WIDTH - PADDING * 2.0 - if has_progress { BUTTON_SIZE.width + 8.0 } else { 0.0 };
    // SAFETY: 系统提供的常量
    let weight = unsafe { NSFontWeightSemibold };
    let title = build_label(&NSFont::systemFontOfSize_weight(13.0, weight), &NSColor::labelColor(), mtm);
    title.setFrame(NSRect::new(NSPoint::new(PADDING, height - 32.0), NSSize::new(text_width, 18.0)));
    let detail = build_label(&NSFont::systemFontOfSize(12.0), &NSColor::secondaryLabelColor(), mtm);
    detail.setFrame(NSRect::new(NSPoint::new(PADDING, height - 50.0), NSSize::new(WIDTH - PADDING * 2.0, 16.0)));
    back.addSubview(&title);
    back.addSubview(&detail);

    let bar = NSProgressIndicator::new(mtm);
    let target = CancelTarget::alloc(mtm).set_ivars(RefCell::new(Box::new(|| {})));
    // SAFETY: NSObject 的指定初始化方法
    let target: Retained<CancelTarget> = unsafe { msg_send![super(target), init] };
    if has_progress {
        bar.setStyle(NSProgressIndicatorStyle::Bar);
        bar.setIndeterminate(false);
        bar.setMinValue(0.0);
        bar.setMaxValue(1.0);
        bar.setFrame(NSRect::new(NSPoint::new(PADDING, 10.0), NSSize::new(WIDTH - PADDING * 2.0, 14.0)));
        back.addSubview(&bar);
        // SAFETY: target 由面板持有，按钮存在期间一直有效，方法签名与声明一致
        let button = unsafe {
            NSButton::buttonWithTitle_target_action(
                &NSString::from_str(tr("取消", "Cancel")),
                Some(&target),
                Some(sel!(cancelPaste:)),
                mtm,
            )
        };
        button.setControlSize(NSControlSize::Small);
        button.setFont(Some(&NSFont::systemFontOfSize(11.0)));
        let origin = NSPoint::new(WIDTH - PADDING - BUTTON_SIZE.width + 4.0, height - 35.0);
        button.setFrame(NSRect::new(origin, BUTTON_SIZE));
        back.addSubview(&button);
    }

    let window = open_window(&back, size, mtm);
    Panel { window, title, detail, bar, target }
}

fn open_window(back: &NSVisualEffectView, size: NSSize, mtm: MainThreadMarker) -> Retained<NSPanel> {
    let area =
        NSScreen::mainScreen(mtm).map(|screen| screen.visibleFrame()).unwrap_or(NSRect::new(NSPoint::ZERO, size));
    let corner = NSPoint::new(
        area.origin.x + area.size.width - size.width - SCREEN_MARGIN,
        area.origin.y + area.size.height - size.height - SCREEN_MARGIN,
    );
    // SAFETY: 参数都是合法值，返回后立即关掉 releasedWhenClosed，由 Retained 管理释放
    let window: Retained<NSPanel> = unsafe {
        msg_send![
            NSPanel::alloc(mtm),
            initWithContentRect: NSRect::new(corner, size),
            styleMask: NSWindowStyleMask::Borderless | NSWindowStyleMask::NonactivatingPanel,
            backing: NSBackingStoreType::Buffered,
            defer: false
        ]
    };
    // SAFETY: 只改变关闭时是否多释放一次，窗口由 Retained 持有
    unsafe { window.setReleasedWhenClosed(false) };
    window.setLevel(NSStatusWindowLevel);
    window.setOpaque(false);
    window.setBackgroundColor(Some(&NSColor::clearColor()));
    window.setHasShadow(true);
    window.setHidesOnDeactivate(false);
    window.setCollectionBehavior(
        NSWindowCollectionBehavior::CanJoinAllSpaces
            | NSWindowCollectionBehavior::Stationary
            | NSWindowCollectionBehavior::IgnoresCycle
            | NSWindowCollectionBehavior::FullScreenAuxiliary,
    );
    window.setContentView(Some(back));
    window.orderFrontRegardless();
    window
}

fn build_label(font: &NSFont, color: &NSColor, mtm: MainThreadMarker) -> Retained<NSTextField> {
    let label = NSTextField::labelWithString(&NSString::new(), mtm);
    label.setFont(Some(font));
    label.setTextColor(Some(color));
    label.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
    label
}
