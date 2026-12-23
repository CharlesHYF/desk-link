/*!
 * 控制 Windows 时把 Command 键转换成 Ctrl、Alt 或 Win 键，并识别放开键鼠的组合键
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use crate::keys::Mods;

/// 发给被控端的一次按键，依次为扫描码和是否按下。
pub type KeyStroke = (u16, bool);

const CTRL_SCAN: u16 = 0x1D;
const ALT_SCAN: u16 = 0x38;
const WIN_SCAN: u16 = 0xE05B;
const TAB_SCAN: u16 = 0x0F;

/// 和 Command 一起按时转成 Ctrl 的字母键，依次为 C、X、V、A、Z、F、S、W。
const CTRL_LETTER_SCANS: [u16; 8] = [0x2E, 0x2D, 0x2F, 0x1E, 0x2C, 0x21, 0x1F, 0x11];

/// 切换窗口的列表打开时仍按 Alt 组合发送的键，依次为 Esc、上、下、左、右。
const SWITCHER_SCANS: [u16; 5] = [0x01, 0xE048, 0xE050, 0xE04B, 0xE04D];

/// Command 键的转换状态。
#[derive(Default)]
pub struct CommandKeys {
    is_down: bool,
    /// 按下后还没有和其他键组合，松开时发送一次 Win 键。
    is_alone: bool,
    /// 已经代替 Command 在被控端按住的修饰键。
    held_scan: Option<u16>,
}

impl CommandKeys {
    /// 按下 Command，此时不发送按键，`has_other` 表示已经按着其他修饰键。
    pub fn press(&mut self, has_other: bool) {
        self.is_alone = !self.is_down && !has_other;
        self.is_down = true;
    }

    /// 按了其他键或鼠标键，松开 Command 时不再发送 Win 键。
    pub fn interrupt(&mut self) {
        self.is_alone = false;
    }

    /// 返回按下 `scan` 之前需要先发送的按键。
    pub fn prepare_key(&mut self, scan: u16, mods: Mods) -> Vec<KeyStroke> {
        self.is_alone = false;
        if !mods.win {
            return Vec::new();
        }
        self.hold(self.modifier_for(scan, mods))
    }

    /// 返回按下鼠标键之前需要先发送的按键，Command 加点击按 Ctrl 加点击处理。
    pub fn prepare_click(&mut self, mods: Mods) -> Vec<KeyStroke> {
        self.is_alone = false;
        if !mods.win || mods.ctrl {
            return Vec::new();
        }
        self.hold(CTRL_SCAN)
    }

    /// 松开最后一个 Command，返回需要发送的按键。
    pub fn release(&mut self) -> Vec<KeyStroke> {
        let is_tap = self.is_down && self.is_alone;
        let held_scan = self.held_scan;
        self.clear();
        if let Some(scan) = held_scan {
            vec![(scan, false)]
        } else if is_tap {
            vec![(WIN_SCAN, true), (WIN_SCAN, false)]
        } else {
            Vec::new()
        }
    }

    /// 被控端已经松开全部按键。
    pub fn clear(&mut self) {
        *self = Self::default();
    }

    fn modifier_for(&self, scan: u16, mods: Mods) -> u16 {
        // 已经按着实体 Ctrl 或 Option 时不再代按同一个键，否则会提前松开它。
        if mods.ctrl {
            return WIN_SCAN;
        }
        if CTRL_LETTER_SCANS.contains(&scan) {
            return CTRL_SCAN;
        }
        let is_switching = self.held_scan == Some(ALT_SCAN) && SWITCHER_SCANS.contains(&scan);
        if !mods.alt && (scan == TAB_SCAN || is_switching) {
            return ALT_SCAN;
        }
        WIN_SCAN
    }

    fn hold(&mut self, scan: u16) -> Vec<KeyStroke> {
        if self.held_scan == Some(scan) {
            return Vec::new();
        }
        let mut strokes = Vec::new();
        if let Some(old_scan) = self.held_scan.replace(scan) {
            strokes.push((old_scan, false));
        }
        strokes.push((scan, true));
        strokes
    }
}

/// 识别只按 Ctrl 和 Command 再松开的操作。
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
        if !(mods.ctrl || mods.win || mods.alt || mods.shift) {
            return std::mem::take(self) == Self::Armed;
        }
        if mods.alt || mods.shift {
            *self = Self::Spoiled;
        } else if mods.ctrl && mods.win && *self != Self::Spoiled {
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

    const NONE: Mods = Mods { ctrl: false, alt: false, shift: false, win: false };
    const COMMAND: Mods = Mods { win: true, ..NONE };
    const CTRL_COMMAND: Mods = Mods { ctrl: true, win: true, ..NONE };
    const E_SCAN: u16 = 0x12;
    const C_SCAN: u16 = 0x2E;

    #[test]
    fn command_alone_sends_win_on_release() {
        let mut keys = CommandKeys::default();
        keys.press(false);
        assert_eq!(keys.release(), vec![(WIN_SCAN, true), (WIN_SCAN, false)]);
        assert_eq!(keys.release(), vec![]);
    }

    #[test]
    fn letters_use_ctrl_and_other_keys_use_win() {
        for scan in CTRL_LETTER_SCANS {
            let mut keys = CommandKeys::default();
            keys.press(false);
            assert_eq!(keys.prepare_key(scan, COMMAND), vec![(CTRL_SCAN, true)]);
            assert_eq!(keys.prepare_key(scan, COMMAND), vec![]);
            assert_eq!(keys.release(), vec![(CTRL_SCAN, false)]);
        }
        let mut keys = CommandKeys::default();
        keys.press(false);
        assert_eq!(keys.prepare_key(E_SCAN, COMMAND), vec![(WIN_SCAN, true)]);
        assert_eq!(keys.release(), vec![(WIN_SCAN, false)]);
    }

    #[test]
    fn switching_target_releases_the_previous_modifier_first() {
        let mut keys = CommandKeys::default();
        keys.press(false);
        assert_eq!(keys.prepare_key(C_SCAN, COMMAND), vec![(CTRL_SCAN, true)]);
        assert_eq!(keys.prepare_key(E_SCAN, COMMAND), vec![(CTRL_SCAN, false), (WIN_SCAN, true)]);
        assert_eq!(keys.release(), vec![(WIN_SCAN, false)]);
    }

    #[test]
    fn window_switcher_keeps_alt_for_arrows() {
        let mut keys = CommandKeys::default();
        keys.press(false);
        assert_eq!(keys.prepare_key(TAB_SCAN, COMMAND), vec![(ALT_SCAN, true)]);
        let shifted = Mods { shift: true, ..COMMAND };
        assert_eq!(keys.prepare_key(TAB_SCAN, shifted), vec![]);
        for scan in SWITCHER_SCANS {
            assert_eq!(keys.prepare_key(scan, COMMAND), vec![]);
        }
        assert_eq!(keys.release(), vec![(ALT_SCAN, false)]);
        keys.press(false);
        assert_eq!(keys.prepare_key(0xE04B, COMMAND), vec![(WIN_SCAN, true)]);
    }

    #[test]
    fn physical_modifiers_are_not_released_early() {
        let mut keys = CommandKeys::default();
        keys.press(true);
        assert_eq!(keys.prepare_key(C_SCAN, CTRL_COMMAND), vec![(WIN_SCAN, true)]);
        assert_eq!(keys.release(), vec![(WIN_SCAN, false)]);
        keys.press(true);
        let option_command = Mods { alt: true, ..COMMAND };
        assert_eq!(keys.prepare_key(TAB_SCAN, option_command), vec![(WIN_SCAN, true)]);
        assert_eq!(keys.prepare_click(CTRL_COMMAND), vec![]);
    }

    #[test]
    fn other_input_cancels_the_win_tap() {
        let mut keys = CommandKeys::default();
        keys.press(true);
        assert_eq!(keys.release(), vec![]);
        keys.press(false);
        keys.interrupt();
        assert_eq!(keys.release(), vec![]);
        keys.press(false);
        keys.press(false);
        assert_eq!(keys.release(), vec![]);
        assert_eq!(keys.prepare_key(C_SCAN, NONE), vec![]);
        keys.press(false);
        assert_eq!(keys.prepare_click(COMMAND), vec![(CTRL_SCAN, true)]);
        assert_eq!(keys.release(), vec![(CTRL_SCAN, false)]);
        keys.press(false);
        keys.clear();
        assert_eq!(keys.release(), vec![]);
    }

    #[test]
    fn chord_fires_once_after_both_are_released() {
        let ctrl = Mods { ctrl: true, ..NONE };
        for first in [ctrl, COMMAND] {
            for last in [ctrl, COMMAND] {
                let mut chord = ReleaseChord::default();
                assert!(!chord.change(first));
                assert!(!chord.change(CTRL_COMMAND));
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
        assert!(!chord.change(CTRL_COMMAND));
        chord.interrupt();
        assert!(!chord.change(COMMAND));
        assert!(!chord.change(CTRL_COMMAND));
        assert!(!chord.change(NONE));

        for extra in [Mods { alt: true, ..CTRL_COMMAND }, Mods { shift: true, ..CTRL_COMMAND }] {
            assert!(!chord.change(CTRL_COMMAND));
            assert!(!chord.change(extra));
            assert!(!chord.change(CTRL_COMMAND));
            assert!(!chord.change(NONE));
        }

        assert!(!chord.change(CTRL_COMMAND));
        chord.clear();
        assert!(!chord.change(NONE));
        assert!(!chord.change(COMMAND));
        assert!(!chord.change(NONE));
    }
}
