/*!
 * 会话窗口接收键盘时暂停本机的系统快捷键，窗口失去焦点或主线程卡住时恢复
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    ffi::{CStr, c_void},
    sync::{Condvar, Mutex, MutexGuard, OnceLock},
    time::{Duration, Instant},
};

use crate::log;

/// 主线程超过这个时间没有更新就恢复系统快捷键。
const STALL_LIMIT: Duration = Duration::from_millis(800);

const CHECK_INTERVAL: Duration = Duration::from_millis(200);

const MODE_ENABLED: i32 = 0;
const MODE_DISABLED: i32 = 1;

type ConnectionFn = unsafe extern "C" fn() -> i32;
type SetModeFn = unsafe extern "C" fn(i32, i32) -> i32;

/// 窗口服务器的系统快捷键开关，苹果没有公开这个接口。
struct HotKeySwitch {
    connection: i32,
    set_mode: SetModeFn,
}

struct Status {
    is_paused: bool,
    /// 系统拒绝过暂停，本次运行不再尝试。
    is_refused: bool,
    updated_at: Option<Instant>,
}

static SWITCH: OnceLock<Option<HotKeySwitch>> = OnceLock::new();
static WATCHER: OnceLock<()> = OnceLock::new();
static STATUS: Mutex<Status> = Mutex::new(Status { is_paused: false, is_refused: false, updated_at: None });
static PAUSED: Condvar = Condvar::new();

/// 主线程每次处理事件后调用，`should_pause` 表示会话窗口正在接收键盘。
pub fn update(should_pause: bool) {
    let mut status = lock_status();
    status.updated_at = Some(Instant::now());
    if status.is_paused != should_pause && !status.is_refused {
        apply(&mut status, should_pause);
    }
}

/// 立即恢复系统快捷键。
pub fn resume() {
    let mut status = lock_status();
    if status.is_paused {
        apply(&mut status, false);
    }
}

fn lock_status() -> MutexGuard<'static, Status> {
    STATUS.lock().unwrap_or_else(|error| error.into_inner())
}

fn apply(status: &mut Status, should_pause: bool) {
    let Some(switch) = SWITCH.get_or_init(find_switch) else { return };
    let mode = if should_pause { MODE_DISABLED } else { MODE_ENABLED };
    // SAFETY: 函数地址来自系统框架，参数是本进程的窗口服务器连接和固定的模式值。
    let error = unsafe { (switch.set_mode)(switch.connection, mode) };
    if error != 0 {
        log!("system shortcuts: mode {mode} failed ({error})");
        status.is_refused = should_pause;
        return;
    }
    status.is_paused = should_pause;
    if should_pause {
        WATCHER.get_or_init(start_watcher);
        PAUSED.notify_one();
    }
}

fn find_switch() -> Option<HotKeySwitch> {
    let connection = find_symbol(c"CGSMainConnectionID")?;
    let set_mode = find_symbol(c"CGSSetGlobalHotKeyOperatingMode")?;
    // SAFETY: 这两个符号的参数和返回值与声明的类型一致。
    unsafe {
        let get_connection = std::mem::transmute::<*mut c_void, ConnectionFn>(connection);
        Some(HotKeySwitch {
            connection: get_connection(),
            set_mode: std::mem::transmute::<*mut c_void, SetModeFn>(set_mode),
        })
    }
}

fn find_symbol(name: &CStr) -> Option<*mut c_void> {
    // SAFETY: 名称以零结尾，只查询已经加载的框架。
    let address = unsafe { libc::dlsym(libc::RTLD_DEFAULT, name.as_ptr()) };
    if address.is_null() {
        log!("system shortcuts: {} not found, they stay on this Mac", name.to_string_lossy());
        return None;
    }
    Some(address)
}

fn start_watcher() {
    let spawned = std::thread::Builder::new().name("system-keys".into()).spawn(watch_main_thread);
    if let Err(error) = spawned {
        log!("system shortcuts: watcher failed to start: {error}");
    }
}

fn watch_main_thread() {
    loop {
        let mut status = lock_status();
        while !status.is_paused {
            status = PAUSED.wait(status).unwrap_or_else(|error| error.into_inner());
        }
        if is_stalled(status.updated_at, Instant::now()) {
            apply(&mut status, false);
            log!("system shortcuts: restored while the window is busy");
        }
        drop(status);
        std::thread::sleep(CHECK_INTERVAL);
    }
}

fn is_stalled(updated_at: Option<Instant>, now: Instant) -> bool {
    updated_at.is_none_or(|at| now.saturating_duration_since(at) > STALL_LIMIT)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn stall_is_detected_within_the_limit() {
        let start = Instant::now();
        assert!(is_stalled(None, start));
        assert!(!is_stalled(Some(start), start + STALL_LIMIT));
        assert!(is_stalled(Some(start), start + STALL_LIMIT + Duration::from_millis(1)));
        assert!(!is_stalled(Some(start + CHECK_INTERVAL), start));
        assert!(STALL_LIMIT + CHECK_INTERVAL < Duration::from_millis(1500));
    }
}
