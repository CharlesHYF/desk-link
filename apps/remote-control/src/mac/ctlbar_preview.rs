/*!
 * 把被控提示条画成图片，并在真实窗口上核对收起、展开、隐藏和断开，只在 preview 构建里使用
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{path::Path, sync::mpsc};

use anyhow::{Context, Result, ensure};
use objc2_app_kit::{
    NSApplication, NSApplicationActivationPolicy, NSBitmapImageFileType, NSEventMask, NSEventModifierFlags, NSEventType,
};
use objc2_core_graphics::{CGEventSource, CGEventSourceStateID, CGEventType, CGMouseButton};
use objc2_foundation::{NSDate, NSDefaultRunLoopMode};

use super::*;

/// 图片写到环境变量 `RC_PREVIEW_OUT` 指定的目录，没有设置时只做核对
pub(crate) fn run(name: &str) -> Result<()> {
    let mtm = MainThreadMarker::new().context("the preview must run on the main thread")?;
    let app = NSApplication::sharedApplication(mtm);
    app.setActivationPolicy(NSApplicationActivationPolicy::Accessory);
    app.finishLaunching();
    if let Some(out) = std::env::var_os("RC_PREVIEW_OUT") {
        draw_images(mtm, name, Path::new(&out))?;
    }
    check_behavior(mtm, &app, name)
}

fn draw_images(mtm: MainThreadMarker, name: &str, out: &Path) -> Result<()> {
    std::fs::create_dir_all(out)?;
    let started = Instant::now() - Duration::from_secs(754);
    let strip = Strip::build(mtm, name.to_string(), started, Box::new(|| {}), Box::new(|| false));
    strip.bar.setFrame_display(NSRect::new(NSPoint::ZERO, NSSize::new(strip.places().width, BAR_HEIGHT)), false);
    for (file, hovered) in
        [("bar.png", None), ("bar-hide.png", Some(Button::Hide)), ("bar-stop.png", Some(Button::Disconnect))]
    {
        strip.hovered.set(hovered);
        save_image(&strip.bar, &out.join(file))?;
    }
    save_image(&strip.pill, &out.join("pill.png"))
}

fn save_image(panel: &NSPanel, path: &Path) -> Result<()> {
    let view = panel.contentView().context("the panel has no view")?;
    let bitmap = view.bitmapImageRepForCachingDisplayInRect(view.bounds()).context("no bitmap for the view")?;
    view.cacheDisplayInRect_toBitmapImageRep(view.bounds(), &bitmap);
    // SAFETY: 空的属性表对 PNG 有效
    let data = unsafe { bitmap.representationUsingType_properties(NSBitmapImageFileType::PNG, &NSDictionary::new()) };
    std::fs::write(path, data.context("cannot encode the picture")?.to_vec())?;
    Ok(())
}

fn run_loop(app: &NSApplication, seconds: f64) {
    let until = NSDate::dateWithTimeIntervalSinceNow(seconds);
    while until.timeIntervalSinceNow() > 0.0 {
        // SAFETY: 常量由 Foundation 导出
        let mode = unsafe { NSDefaultRunLoopMode };
        if let Some(event) =
            app.nextEventMatchingMask_untilDate_inMode_dequeue(NSEventMask::Any, Some(&until), mode, true)
        {
            app.sendEvent(&event);
        }
    }
}

fn click(panel: &NSPanel, at: NSPoint) -> Result<()> {
    let at = NSPoint::new(at.x, panel.frame().size.height - at.y);
    for kind in [NSEventType::LeftMouseDown, NSEventType::LeftMouseUp] {
        let event = NSEvent::mouseEventWithType_location_modifierFlags_timestamp_windowNumber_context_eventNumber_clickCount_pressure(
            kind, at, NSEventModifierFlags::empty(), 0.0, panel.windowNumber(), None, 0, 1, 1.0,
        );
        let event = event.context("no mouse event")?;
        panel.sendEvent(&event);
    }
    Ok(())
}

fn center(area: NSRect) -> NSPoint {
    NSPoint::new(area.origin.x + area.size.width / 2.0, area.origin.y + area.size.height / 2.0)
}

fn check_behavior(mtm: MainThreadMarker, app: &NSApplication, name: &str) -> Result<()> {
    let (sender, receiver) = mpsc::channel();
    let on_click = move || {
        let _ = sender.send(());
    };
    let strip = Strip::open(mtm, name.to_string(), Instant::now(), Box::new(on_click), Box::new(|| false));
    let is_shown = |panel: &NSPanel| panel.isVisible() && panel.alphaValue() > 0.99;
    run_loop(app, 1.0);
    ensure!(is_shown(&strip.bar), "the bar is not shown at the start");
    println!("window {} at {:?}", strip.bar.windowNumber(), strip.bar.frame());
    run_loop(app, 3.5);
    ensure!(!strip.is_open.get() && is_shown(&strip.pill), "the bar does not fold");
    ensure!(!is_shown(&strip.bar), "the bar is still there after folding");
    println!("folds up on its own: ok");
    click(&strip.pill, center(NSRect::new(NSPoint::ZERO, PILL_AREA)))?;
    run_loop(app, 0.6);
    ensure!(is_shown(&strip.bar) && !is_shown(&strip.pill), "a click on the pill does not open the bar");
    println!("a click on the pill opens it: ok");

    let source = CGEventSource::new(CGEventSourceStateID::Private).context("no event source")?;
    CGEventSource::set_user_data(Some(&source), crate::privacy::INJECTED_MARK);
    let stop = center(strip.places().disconnect);
    let injected = CGEvent::new_mouse_event(Some(&source), CGEventType::LeftMouseDown, stop, CGMouseButton::Left)
        .context("no injected event")?;
    let injected = NSEvent::eventWithCGEvent(&injected).context("no injected event")?;
    ensure!(!is_local(&injected), "an injected click counts as local");
    ensure!(app.currentEvent().is_none_or(|event| is_local(&event)), "a local event counts as injected");
    println!("the controller's clicks are ignored: ok");

    click(&strip.bar, stop)?;
    ensure!(receiver.try_recv().is_ok(), "a click on the button does not disconnect");
    println!("the button disconnects: ok");
    click(&strip.bar, center(strip.places().hide))?;
    run_loop(app, 1.2);
    ensure!(!strip.bar.isVisible() && !strip.pill.isVisible(), "the bar is still there after hiding");
    println!("hides for the session: ok");
    strip.close();
    Ok(())
}
