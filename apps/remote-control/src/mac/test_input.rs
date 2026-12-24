/*!
 * 执行测试脚本里只在 Mac 会话窗口生效的操作，包括本机按键和让主线程停住
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    collections::VecDeque,
    sync::{Mutex, MutexGuard},
    time::Duration,
};

use objc2_app_kit::{NSApplication, NSEvent, NSEventModifierFlags, NSEventType, NSWindow};
use objc2_foundation::{NSPoint, NSString};

struct TestKey {
    key_code: u16,
    is_down: bool,
}

/// 等待主线程执行的操作。
struct Pending {
    keys: VecDeque<TestKey>,
    /// 已经按住的修饰键标志。
    held_flags: usize,
    stall: Option<Duration>,
}

static PENDING: Mutex<Pending> = Mutex::new(Pending { keys: VecDeque::new(), held_flags: 0, stall: None });

/// 解析 `37+` 或 `37-` 形式的按键，依次为十六进制键码和按下或松开。
pub fn queue_key(text: &str) -> bool {
    let is_down = text.ends_with('+');
    if !is_down && !text.ends_with('-') {
        return false;
    }
    let Ok(key_code) = u16::from_str_radix(&text[..text.len() - 1], 16) else { return false };
    lock_pending().keys.push_back(TestKey { key_code, is_down });
    true
}

/// 让主线程停住一段时间，模拟程序卡住。
pub fn queue_stall(duration: Duration) {
    lock_pending().stall = Some(duration);
}

/// 在主线程调用，执行等待的操作。
pub fn run_queued(app: &NSApplication, window: &NSWindow) {
    let stall = lock_pending().stall.take();
    if let Some(duration) = stall {
        std::thread::sleep(duration);
    }
    let mut pending = lock_pending();
    while let Some(key) = pending.keys.pop_front() {
        let modifier = find_modifier_flags(key.key_code);
        if let Some(flags) = modifier {
            if key.is_down {
                pending.held_flags |= flags;
            } else {
                pending.held_flags &= !flags;
            }
        }
        let kind = match (modifier.is_some(), key.is_down) {
            (true, _) => NSEventType::FlagsChanged,
            (false, true) => NSEventType::KeyDown,
            (false, false) => NSEventType::KeyUp,
        };
        let characters = NSString::new();
        let event = NSEvent::keyEventWithType_location_modifierFlags_timestamp_windowNumber_context_characters_charactersIgnoringModifiers_isARepeat_keyCode(
            kind,
            NSPoint::new(0.0, 0.0),
            NSEventModifierFlags(pending.held_flags),
            0.0,
            window.windowNumber(),
            None,
            &characters,
            &characters,
            false,
            key.key_code,
        );
        if let Some(event) = event {
            app.postEvent_atStart(&event, false);
        }
    }
}

fn lock_pending() -> MutexGuard<'static, Pending> {
    PENDING.lock().unwrap_or_else(|error| error.into_inner())
}

fn find_modifier_flags(key_code: u16) -> Option<usize> {
    let shared = match key_code {
        0x3B | 0x3E => NSEventModifierFlags::Control,
        0x38 | 0x3C => NSEventModifierFlags::Shift,
        0x36 | 0x37 => NSEventModifierFlags::Command,
        0x3A | 0x3D => NSEventModifierFlags::Option,
        _ => return None,
    };
    Some(shared.0 | super::modifier_bit(key_code)? as usize)
}
