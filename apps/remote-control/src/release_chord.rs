/*!
 * 识别放开键鼠的组合键：Mac 上只按 Ctrl 和 Command，Windows 上只按 Ctrl 和 Alt，全部松开后生效
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use crate::keys::Mods;

#[derive(Default, Clone, Copy, PartialEq, Eq)]
pub enum ReleaseChord {
    #[default]
    Idle,
    /// 只按了其中一个。
    Partial,
    /// 两个都按过，全部松开后生效。
    Armed,
    /// 中途按了其他键，全部松开前不再生效。
    Spoiled,
}

impl ReleaseChord {
    /// 修饰键变化时调用，刚好完成一次操作时返回 true。
    pub fn change(&mut self, mods: Mods) -> bool {
        let (partner, other) = if cfg!(target_os = "macos") { (mods.win, mods.alt) } else { (mods.alt, mods.win) };
        if !(mods.ctrl || partner || other || mods.shift) {
            return std::mem::take(self) == Self::Armed;
        }

        if other || mods.shift {
            *self = Self::Spoiled;
        } else if mods.ctrl && partner && *self != Self::Spoiled {
            *self = Self::Armed;
        } else if *self == Self::Idle {
            *self = Self::Partial;
        }

        false
    }

    /// 按了普通键、鼠标键或滚轮。
    pub fn interrupt(&mut self) {
        if *self != Self::Idle {
            *self = Self::Spoiled;
        }
    }

    /// 窗口不再接收键盘，之后收不到松开的事件。
    pub fn clear(&mut self) {
        *self = Self::Idle;
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const IS_MAC: bool = cfg!(target_os = "macos");
    const NONE: Mods = Mods { ctrl: false, alt: false, shift: false, win: false };
    const CTRL: Mods = Mods { ctrl: true, ..NONE };
    const PARTNER: Mods = Mods { win: IS_MAC, alt: !IS_MAC, ..NONE };
    const BOTH: Mods = Mods { ctrl: true, ..PARTNER };

    #[test]
    fn chord_fires_once_after_both_are_released() {
        for first in [CTRL, PARTNER] {
            for last in [CTRL, PARTNER] {
                let mut chord = ReleaseChord::default();
                assert!(!chord.change(first));
                assert!(!chord.change(BOTH));
                assert!(!chord.change(last));
                assert!(chord.change(NONE));
                assert!(!chord.change(NONE));
            }
        }
    }

    #[test]
    fn chord_ignores_combinations_with_other_keys() {
        let mut chord = ReleaseChord::default();
        chord.interrupt();
        assert!(!chord.change(BOTH));
        chord.interrupt();
        assert!(!chord.change(PARTNER));
        assert!(!chord.change(BOTH));
        assert!(!chord.change(NONE));

        for extra in [Mods { alt: true, win: true, ..CTRL }, Mods { shift: true, ..BOTH }] {
            assert!(!chord.change(BOTH));
            assert!(!chord.change(extra));
            assert!(!chord.change(BOTH));
            assert!(!chord.change(NONE));
        }

        assert!(!chord.change(BOTH));
        chord.clear();
        assert!(!chord.change(NONE));
        assert!(!chord.change(PARTNER));
        assert!(!chord.change(NONE));
    }
}
