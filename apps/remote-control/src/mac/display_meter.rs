/*!
 * 在每次屏幕刷新时检查画面是否更换，统计真正显示的帧数和显示间隔
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    ffi::c_void,
    sync::{
        Mutex, MutexGuard, OnceLock,
        atomic::{AtomicU64, Ordering},
    },
    time::Instant,
};

use crate::log;

type DisplayLinkRef = *mut c_void;
type RefreshFn =
    unsafe extern "C" fn(DisplayLinkRef, *const c_void, *const c_void, u64, *mut u64, *mut c_void) -> i32;

#[link(name = "CoreVideo", kind = "framework")]
unsafe extern "C" {
    fn CVDisplayLinkCreateWithActiveCGDisplays(link: *mut DisplayLinkRef) -> i32;
    fn CVDisplayLinkSetOutputCallback(link: DisplayLinkRef, callback: RefreshFn, context: *mut c_void) -> i32;
    fn CVDisplayLinkStart(link: DisplayLinkRef) -> i32;
}

/// 上次读取之后的显示情况。
#[derive(Default, Debug, PartialEq)]
pub struct DisplayedFrames {
    pub count: u64,
    /// 相邻两次更换画面的间隔，单位毫秒。
    pub gaps_ms: Vec<f64>,
}

#[derive(Default)]
struct Meter {
    shown_number: u64,
    changed_at: Option<Instant>,
    frames: DisplayedFrames,
}

/// 已经提交给窗口的帧数。
static SUBMITTED: AtomicU64 = AtomicU64::new(0);
static METER: OnceLock<Mutex<Meter>> = OnceLock::new();

/// 开始统计，重复调用没有影响。
pub fn start() {
    let mut is_new = false;
    METER.get_or_init(|| {
        is_new = true;
        Mutex::default()
    });
    if is_new {
        let error = start_display_link();
        if error != 0 {
            log!("display meter: no display link ({error})");
        }
    }
}

/// 记录提交了一帧。
pub fn count_submitted() {
    SUBMITTED.fetch_add(1, Ordering::AcqRel);
}

/// 已经提交的帧数，也是最近一帧的编号。
pub fn submitted_count() -> u64 {
    SUBMITTED.load(Ordering::Acquire)
}

/// 取出上次读取之后的统计，没有开始统计时返回 `None`。
pub fn take() -> Option<DisplayedFrames> {
    let mut meter = lock_meter()?;
    Some(std::mem::take(&mut meter.frames))
}

/// 编号为 `number` 的帧或更新的帧开始显示的时间。
pub fn find_shown_time(number: u64) -> Option<Instant> {
    let meter = lock_meter()?;
    if meter.shown_number < number {
        return None;
    }
    meter.changed_at
}

fn lock_meter() -> Option<MutexGuard<'static, Meter>> {
    let meter = METER.get()?;
    Some(meter.lock().unwrap_or_else(|error| error.into_inner()))
}

fn start_display_link() -> i32 {
    let mut link: DisplayLinkRef = std::ptr::null_mut();
    // SAFETY: 创建成功后 link 有效，进程退出前不释放，回调不使用上下文指针。
    unsafe {
        let error = CVDisplayLinkCreateWithActiveCGDisplays(&mut link);
        if error != 0 || link.is_null() {
            return if error != 0 { error } else { -1 };
        }
        let error = CVDisplayLinkSetOutputCallback(link, on_refresh, std::ptr::null_mut());
        if error != 0 {
            return error;
        }
        CVDisplayLinkStart(link)
    }
}

unsafe extern "C" fn on_refresh(
    _link: DisplayLinkRef,
    _now: *const c_void,
    _output: *const c_void,
    _flags_in: u64,
    _flags_out: *mut u64,
    _context: *mut c_void,
) -> i32 {
    if let Some(mut meter) = lock_meter() {
        meter.refresh(submitted_count(), Instant::now());
    }
    0
}

impl Meter {
    fn refresh(&mut self, submitted: u64, now: Instant) {
        if submitted == self.shown_number {
            return;
        }
        self.shown_number = submitted;
        self.frames.count += 1;
        if let Some(changed_at) = self.changed_at.replace(now) {
            let gap = now.saturating_duration_since(changed_at);
            self.frames.gaps_ms.push(gap.as_secs_f64() * 1000.0);
        }
    }
}

#[cfg(test)]
mod tests {
    use std::time::Duration;

    use super::*;

    #[test]
    fn frames_submitted_in_one_refresh_count_once() {
        let start = Instant::now();
        let refresh = Duration::from_millis(16);
        let mut meter = Meter::default();
        // 每次刷新时累计提交的帧数。
        for (index, submitted) in [0, 1, 3, 3, 4].into_iter().enumerate() {
            meter.refresh(submitted, start + refresh * index as u32);
        }
        assert_eq!(meter.shown_number, 4);
        assert_eq!(meter.frames, DisplayedFrames { count: 3, gaps_ms: vec![16.0, 32.0] });
    }
}
