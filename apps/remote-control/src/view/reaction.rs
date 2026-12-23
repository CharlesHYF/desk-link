/*!
 * 测量从点击到画面上该位置颜色变化的时间
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    sync::{Mutex, MutexGuard},
    time::{Duration, Instant},
};

use super::Shared;
use crate::{log, macviewer::display_meter, proto::Msg};

/// 三个颜色分量的差值之和超过这个数才算画面变化，避免把编码噪声算进去。
const MIN_COLOR_CHANGE: i32 = 60;

/// 移动鼠标后等待悬停效果稳定的时间。
const HOVER_SETTLE: Duration = Duration::from_millis(400);

const BASELINE_TIMEOUT: Duration = Duration::from_secs(1);
const CHANGE_TIMEOUT: Duration = Duration::from_secs(3);
const REFRESH_TIMEOUT: Duration = Duration::from_millis(100);
const POLL_INTERVAL: Duration = Duration::from_millis(1);

type Color = [i32; 3];

/// 正在进行的一次测量。
#[derive(Default)]
pub struct Reaction {
    x: u16,
    y: u16,
    baseline: Option<Color>,
    is_clicked: bool,
    /// 第一帧变化后的画面，依次为提交时间和帧编号。
    changed: Option<(Instant, u64)>,
}

/// 没有进行测量时为空。
pub type ReactionSlot = Mutex<Option<Reaction>>;

/// 记录点击之前的颜色。
pub fn record_baseline(slot: &ReactionSlot, sample: impl FnOnce(u16, u16) -> Option<Color>) {
    let mut guard = lock_slot(slot);
    if let Some(reaction) = guard.as_mut().filter(|reaction| reaction.baseline.is_none()) {
        reaction.baseline = sample(reaction.x, reaction.y);
    }
}

/// 提交一帧后检查颜色是否变化，`number` 是这一帧的编号。
pub fn check_change(slot: &ReactionSlot, number: u64, sample: impl FnOnce(u16, u16) -> Option<Color>) {
    let mut guard = lock_slot(slot);
    let Some(reaction) = guard.as_mut() else { return };
    let Some(baseline) = reaction.baseline else { return };
    if !reaction.is_clicked || reaction.changed.is_some() {
        return;
    }
    let Some(color) = sample(reaction.x, reaction.y) else { return };
    if is_changed(baseline, color) {
        reaction.changed = Some((Instant::now(), number));
    }
}

/// 点击画面上的一个位置，把测得的毫秒数写入日志。
pub async fn measure(sh: &Shared, x: u16, y: u16) {
    display_meter::start();
    let _ = sh.ctrl.send(Msg::MouseMove { x, y });
    tokio::time::sleep(HOVER_SETTLE).await;
    *lock_slot(&sh.reaction) = Some(Reaction { x, y, ..Reaction::default() });
    let baseline = wait_for(BASELINE_TIMEOUT, || lock_slot(&sh.reaction).as_ref()?.baseline).await;
    if baseline.is_none() {
        lock_slot(&sh.reaction).take();
        log!("react: no picture to compare with");
        return;
    }
    if let Some(reaction) = lock_slot(&sh.reaction).as_mut() {
        reaction.is_clicked = true;
    }
    let clicked_at = Instant::now();
    let _ = sh.ctrl.send(Msg::MouseButton { button: 0, down: true });
    let changed = wait_for(CHANGE_TIMEOUT, || lock_slot(&sh.reaction).as_ref()?.changed).await;
    let _ = sh.ctrl.send(Msg::MouseButton { button: 0, down: false });
    lock_slot(&sh.reaction).take();
    let Some((submitted_at, number)) = changed else {
        log!("react: the picture did not change");
        return;
    };
    let shown_at = wait_for(REFRESH_TIMEOUT, || display_meter::find_shown_time(number)).await;
    let elapsed_ms = |at: Instant| at.saturating_duration_since(clicked_at).as_secs_f64() * 1000.0;
    let shown_ms = shown_at.map_or(f64::NAN, elapsed_ms);
    log!("react: submitted {:.1} ms, shown {shown_ms:.1} ms", elapsed_ms(submitted_at));
}

async fn wait_for<T>(timeout: Duration, mut read: impl FnMut() -> Option<T>) -> Option<T> {
    let deadline = Instant::now() + timeout;
    loop {
        let value = read();
        if value.is_some() || Instant::now() >= deadline {
            return value;
        }
        tokio::time::sleep(POLL_INTERVAL).await;
    }
}

fn is_changed(before: Color, after: Color) -> bool {
    let mut difference = 0;
    for index in 0..before.len() {
        difference += (before[index] - after[index]).abs();
    }
    difference > MIN_COLOR_CHANGE
}

fn lock_slot(slot: &ReactionSlot) -> MutexGuard<'_, Option<Reaction>> {
    slot.lock().unwrap_or_else(|error| error.into_inner())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_a_visible_change_after_the_click_counts() {
        let slot = ReactionSlot::default();
        check_change(&slot, 1, |_, _| Some([255; 3]));
        assert!(lock_slot(&slot).is_none());

        *lock_slot(&slot) = Some(Reaction { x: 7, y: 9, ..Reaction::default() });
        record_baseline(&slot, |x, y| Some([i32::from(x), i32::from(y), 0]));
        record_baseline(&slot, |_, _| Some([200; 3]));
        check_change(&slot, 2, |_, _| Some([255; 3]));
        assert!(lock_slot(&slot).as_ref().unwrap().changed.is_none());

        lock_slot(&slot).as_mut().unwrap().is_clicked = true;
        check_change(&slot, 3, |_, _| Some([27, 29, 20]));
        assert!(lock_slot(&slot).as_ref().unwrap().changed.is_none());
        check_change(&slot, 4, |_, _| Some([27, 29, 21]));
        check_change(&slot, 5, |_, _| Some([255; 3]));
        assert_eq!(lock_slot(&slot).as_ref().unwrap().changed.unwrap().1, 4);
    }
}
