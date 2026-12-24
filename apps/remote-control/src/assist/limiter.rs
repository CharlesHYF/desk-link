/*!
 * 连续输错验证码或固定密码后的暂停时间
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::time::{Duration, Instant};

const TRIES_BEFORE_PAUSE: u32 = 5;
const FIRST_PAUSE: Duration = Duration::from_secs(10 * 60);
const LONGEST_PAUSE: Duration = Duration::from_secs(24 * 3600);
/// 这么久没有再输错，就重新从 5 次算起。
const FORGET_AFTER: Duration = Duration::from_secs(24 * 3600);

/// 验证码和固定密码共用一份次数，不按来源区分，因为对方可以随意更换设备密钥。
#[derive(Default)]
pub struct Limiter {
    failures: u32,
    paused_until: Option<Instant>,
    last_failure: Option<Instant>,
}

impl Limiter {
    /// 获取还要暂停多久，没有暂停时返回 None。
    pub fn remaining_pause(&self, now: Instant) -> Option<Duration> {
        self.paused_until.and_then(|until| until.checked_duration_since(now)).filter(|left| !left.is_zero())
    }

    /// 获取暂停前还能输错几次。
    pub fn tries_left(&self) -> u32 {
        TRIES_BEFORE_PAUSE.saturating_sub(self.failures).max(1)
    }

    /// 记录一次输错，返回因此开始的暂停时间。
    pub fn record_failure(&mut self, now: Instant) -> Option<Duration> {
        let quiet_since = self.paused_until.max(self.last_failure);
        if quiet_since.is_some_and(|since| now.saturating_duration_since(since) >= FORGET_AFTER) {
            *self = Limiter::default();
        }
        self.failures += 1;
        self.last_failure = Some(now);
        let doublings = self.failures.checked_sub(TRIES_BEFORE_PAUSE)?;
        let factor = 1u32.checked_shl(doublings).unwrap_or(u32::MAX);
        let pause = FIRST_PAUSE.saturating_mul(factor).min(LONGEST_PAUSE);
        self.paused_until = Some(now + pause);
        Some(pause)
    }

    /// 核对通过后清零。
    pub fn record_success(&mut self) {
        *self = Limiter::default();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn fifth_failure_pauses_and_each_later_one_doubles() {
        let mut limiter = Limiter::default();
        let mut now = Instant::now();
        for left in [5, 4, 3, 2] {
            assert_eq!(limiter.tries_left(), left);
            assert_eq!(limiter.record_failure(now), None);
            assert_eq!(limiter.remaining_pause(now), None);
        }
        assert_eq!(limiter.record_failure(now), Some(FIRST_PAUSE));
        assert_eq!(limiter.remaining_pause(now), Some(FIRST_PAUSE));
        for minutes in [20u64, 40, 80, 160, 320, 640, 1280, 1440, 1440] {
            now += limiter.remaining_pause(now).unwrap();
            assert_eq!(limiter.remaining_pause(now), None);
            assert_eq!(limiter.record_failure(now), Some(Duration::from_secs(minutes * 60)));
        }
    }

    #[test]
    fn success_starts_over() {
        let mut limiter = Limiter::default();
        let now = Instant::now();
        for _ in 0..4 {
            limiter.record_failure(now);
        }
        limiter.record_success();
        assert_eq!(limiter.tries_left(), TRIES_BEFORE_PAUSE);
        assert_eq!(limiter.record_failure(now), None);
    }

    #[test]
    fn a_quiet_day_starts_over() {
        let mut limiter = Limiter::default();
        let now = Instant::now();
        for _ in 0..5 {
            limiter.record_failure(now);
        }
        assert_eq!(limiter.record_failure(now + FIRST_PAUSE + FORGET_AFTER), None);
        assert_eq!(limiter.tries_left(), 4);
    }
}
