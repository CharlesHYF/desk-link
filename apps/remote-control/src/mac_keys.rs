//! Shortcuts of the host that a viewer offers in a menu: those its own
//! system would keep for itself (⌘Tab, Spotlight, Mission Control…) and
//! those its keyboard has no keys for. The scan codes are what the host is
//! sent, past `key_habits`; a Mac host maps Ctrl to ⌘, Win to ⌃ and Alt to ⌥
//! (`mac/inject.rs`). `pc` is what to type for the same (a test checks it).

use crate::i18n::tr;

const CTRL: u16 = 0x1D;
const WIN: u16 = 0xE05B;
const ALT: u16 = 0x38;
const SHIFT: u16 = 0x2A;

/// Force Quit (⌥⌘Esc) on a PC keyboard. A viewer's Ctrl+Alt+Del (Ctrl+Alt+End
/// in the Windows viewer) sends it too: a Mac host takes it as Force Quit.
pub const FORCE_QUIT_PC: &str = "Ctrl+Alt+Esc";

pub struct Shortcut {
    zh: &'static str,
    en: &'static str,
    /// As a Mac writes it (empty: a PC's own shortcut).
    #[cfg_attr(windows, allow(dead_code))]
    pub mac: &'static str,
    /// The same keys on a PC keyboard.
    pub pc: &'static str,
    /// Pressed in order, let go in reverse.
    pub scans: &'static [u16],
}

impl Shortcut {
    pub fn label(&self) -> &'static str {
        tr(self.zh, self.en)
    }
}

pub const SHORTCUTS: &[Shortcut] = &[
    Shortcut { zh: "切换应用", en: "Switch apps", mac: "⌘Tab", pc: "Alt+Tab", scans: &[CTRL, 0x0F] },
    Shortcut { zh: "聚焦搜索", en: "Spotlight", mac: "⌘Space", pc: "Win+S", scans: &[CTRL, 0x39] },
    Shortcut { zh: "调度中心", en: "Mission Control", mac: "⌃↑", pc: "Win+Tab", scans: &[WIN, 0xE048] },
    Shortcut { zh: "应用窗口", en: "App windows", mac: "⌃↓", pc: "Ctrl+Win+↓", scans: &[WIN, 0xE050] },
    Shortcut { zh: "左边的桌面", en: "Desktop on the left", mac: "⌃←", pc: "Ctrl+Win+←", scans: &[WIN, 0xE04B] },
    Shortcut { zh: "右边的桌面", en: "Desktop on the right", mac: "⌃→", pc: "Ctrl+Win+→", scans: &[WIN, 0xE04D] },
    Shortcut { zh: "切换输入法", en: "Input source", mac: "⌃Space", pc: "Win+Space", scans: &[WIN, 0x39] },
    Shortcut { zh: "截屏与录屏", en: "Screenshot", mac: "⇧⌘5", pc: "Win+Shift+S", scans: &[SHIFT, CTRL, 0x06] },
    Shortcut { zh: "强制退出应用", en: "Force Quit", mac: "⌥⌘Esc", pc: FORCE_QUIT_PC, scans: &[ALT, CTRL, 0x01] },
];

/// What a Mac keyboard has no keys for on a PC host.
#[cfg_attr(windows, allow(dead_code))]
pub const PC_SHORTCUTS: &[Shortcut] = &[
    Shortcut { zh: "文件资源管理器", en: "File Explorer", mac: "", pc: "Win+E", scans: &[WIN, 0x12] },
    Shortcut { zh: "显示桌面", en: "Show desktop", mac: "", pc: "Win+D", scans: &[WIN, 0x20] },
    Shortcut { zh: "运行", en: "Run", mac: "", pc: "Win+R", scans: &[WIN, 0x13] },
    Shortcut { zh: "系统设置", en: "Settings", mac: "", pc: "Win+I", scans: &[WIN, 0x17] },
    Shortcut { zh: "剪贴板历史", en: "Clipboard history", mac: "", pc: "Win+V", scans: &[WIN, 0x2F] },
    Shortcut { zh: "右键开始菜单", en: "Quick Link menu", mac: "", pc: "Win+X", scans: &[WIN, 0x2D] },
    Shortcut { zh: "窗口靠左", en: "Snap window left", mac: "", pc: "Win+←", scans: &[WIN, 0xE04B] },
    Shortcut { zh: "窗口靠右", en: "Snap window right", mac: "", pc: "Win+→", scans: &[WIN, 0xE04D] },
    Shortcut { zh: "最大化窗口", en: "Maximize window", mac: "", pc: "Win+↑", scans: &[WIN, 0xE048] },
];

/// Which PC key is which Mac key (`key_habits`, `mac/inject.rs`), in words:
/// the Windows UI font has no Mac key symbols.
#[cfg_attr(not(windows), allow(dead_code))]
pub fn key_map() -> [(&'static str, &'static str); 5] {
    [
        ("Ctrl", "Command"),
        ("Win", "Control"),
        ("Alt", "Option"),
        ("Alt+Tab", "Command+Tab"),
        ("Home / End", "Command+← / →"),
    ]
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn every_shortcut_lets_go_of_what_it_pressed() {
        for s in SHORTCUTS.iter().chain(PC_SHORTCUTS) {
            assert!(s.scans.len() >= 2, "{}", s.en);
            let mut seen = std::collections::HashSet::new();
            assert!(s.scans.iter().all(|k| seen.insert(*k)), "{}", s.en);
        }
    }
}
