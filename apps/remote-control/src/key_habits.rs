/*!
 * 按手上这台电脑的习惯转换快捷键，例如在 Mac 上按 Command+C，Windows 收到 Ctrl+C
 * 创建日期：2026-12-23
 * 修改日期：2026-12-24
 */

use crate::hotkeys::{ALT, CTRL, SHIFT, WIN};

/// 发给被控端的一次按键，依次为扫描码和是否按下。
pub type KeyStroke = (u16, bool);

const CTRL_SCAN: u16 = 0x1D;
const ALT_SCAN: u16 = 0x38;
const SHIFT_SCAN: u16 = 0x2A;
const WIN_SCAN: u16 = 0xE05B;

const ESC_SCAN: u16 = 0x01;
const TAB_SCAN: u16 = 0x0F;
const SPACE_SCAN: u16 = 0x39;
const BACKSPACE_SCAN: u16 = 0x0E;
const DELETE_SCAN: u16 = 0xE053;
const HOME_SCAN: u16 = 0xE047;
const END_SCAN: u16 = 0xE04F;
const UP_SCAN: u16 = 0xE048;
const DOWN_SCAN: u16 = 0xE050;
const LEFT_SCAN: u16 = 0xE04B;
const RIGHT_SCAN: u16 = 0xE04D;
const F4_SCAN: u16 = 0x3E;
const F_SCAN: u16 = 0x21;
const H_SCAN: u16 = 0x23;
const M_SCAN: u16 = 0x32;
const Q_SCAN: u16 = 0x10;
const S_SCAN: u16 = 0x1F;
const Y_SCAN: u16 = 0x15;
const Z_SCAN: u16 = 0x2C;
const DIGIT_3_SCAN: u16 = 0x04;
const DIGIT_4_SCAN: u16 = 0x05;
const DIGIT_5_SCAN: u16 = 0x06;
const LEFT_BRACKET_SCAN: u16 = 0x1A;
const RIGHT_BRACKET_SCAN: u16 = 0x1B;

/// 切换窗口的列表打开时，这些键仍然用来在列表里选择或取消。
const SWITCHER_SCANS: [u16; 6] = [TAB_SCAN, ESC_SCAN, UP_SCAN, DOWN_SCAN, LEFT_SCAN, RIGHT_SCAN];

/// 用哪一套规则转换。
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Habit {
    /// 两边系统相同，或者用户关掉了转换。
    #[default]
    Same,
    #[cfg_attr(windows, allow(dead_code))]
    MacToPc,
    #[cfg_attr(not(windows), allow(dead_code))]
    PcToMac,
}

/// 一条快捷键规则，修饰键没有写 Shift 时，Shift 按着也算符合并原样保留。
struct Rule {
    from_mods: u8,
    from_key: u16,
    to_mods: u8,
    to_key: u16,
}

const fn rule(from_mods: u8, from_key: u16, to_mods: u8, to_key: u16) -> Rule {
    Rule { from_mods, from_key, to_mods, to_key }
}

/// Mac 键盘控制 Windows，这里的 `WIN` 是 Command，写了 Shift 的规则排在前面。
const MAC_TO_PC: &[Rule] = &[
    rule(SHIFT | WIN, Z_SCAN, CTRL, Y_SCAN),
    rule(SHIFT | WIN, DIGIT_3_SCAN, WIN | SHIFT, S_SCAN),
    rule(SHIFT | WIN, DIGIT_4_SCAN, WIN | SHIFT, S_SCAN),
    rule(SHIFT | WIN, DIGIT_5_SCAN, WIN | SHIFT, S_SCAN),
    rule(ALT | WIN, ESC_SCAN, CTRL | SHIFT, ESC_SCAN),
    rule(WIN, TAB_SCAN, ALT, TAB_SCAN),
    rule(WIN, Q_SCAN, ALT, F4_SCAN),
    rule(WIN, M_SCAN, WIN, DOWN_SCAN),
    rule(WIN, H_SCAN, WIN, DOWN_SCAN),
    rule(WIN, SPACE_SCAN, WIN, S_SCAN),
    rule(WIN, LEFT_SCAN, 0, HOME_SCAN),
    rule(WIN, RIGHT_SCAN, 0, END_SCAN),
    rule(WIN, UP_SCAN, CTRL, HOME_SCAN),
    rule(WIN, DOWN_SCAN, CTRL, END_SCAN),
    rule(ALT, LEFT_SCAN, CTRL, LEFT_SCAN),
    rule(ALT, RIGHT_SCAN, CTRL, RIGHT_SCAN),
    rule(ALT, BACKSPACE_SCAN, CTRL, BACKSPACE_SCAN),
    rule(ALT, DELETE_SCAN, CTRL, DELETE_SCAN),
    rule(CTRL, LEFT_SCAN, CTRL | WIN, LEFT_SCAN),
    rule(CTRL, RIGHT_SCAN, CTRL | WIN, RIGHT_SCAN),
    rule(CTRL, UP_SCAN, WIN, TAB_SCAN),
    rule(CTRL, SPACE_SCAN, WIN, SPACE_SCAN),
];

/// Windows 键盘控制 Mac，Mac 把收到的 `CTRL` 当 Command、`WIN` 当 Control、`ALT` 当 Option。
const PC_TO_MAC: &[Rule] = &[
    rule(SHIFT | WIN, S_SCAN, SHIFT | CTRL, DIGIT_5_SCAN),
    rule(SHIFT | CTRL, ESC_SCAN, ALT | CTRL, ESC_SCAN),
    rule(ALT, TAB_SCAN, CTRL, TAB_SCAN),
    rule(ALT, F4_SCAN, CTRL, Q_SCAN),
    rule(ALT, LEFT_SCAN, CTRL, LEFT_BRACKET_SCAN),
    rule(ALT, RIGHT_SCAN, CTRL, RIGHT_BRACKET_SCAN),
    rule(WIN, DOWN_SCAN, CTRL, M_SCAN),
    rule(WIN, TAB_SCAN, WIN, UP_SCAN),
    rule(WIN, S_SCAN, CTRL, SPACE_SCAN),
    rule(0, HOME_SCAN, CTRL, LEFT_SCAN),
    rule(0, END_SCAN, CTRL, RIGHT_SCAN),
    rule(CTRL, HOME_SCAN, CTRL, UP_SCAN),
    rule(CTRL, END_SCAN, CTRL, DOWN_SCAN),
    rule(CTRL, LEFT_SCAN, ALT, LEFT_SCAN),
    rule(CTRL, RIGHT_SCAN, ALT, RIGHT_SCAN),
    rule(CTRL, UP_SCAN, ALT, UP_SCAN),
    rule(CTRL, DOWN_SCAN, ALT, DOWN_SCAN),
    rule(CTRL, BACKSPACE_SCAN, ALT, BACKSPACE_SCAN),
    rule(CTRL, DELETE_SCAN, ALT, DELETE_SCAN),
    rule(CTRL, TAB_SCAN, WIN, TAB_SCAN),
    rule(CTRL, Y_SCAN, SHIFT | CTRL, Z_SCAN),
    rule(CTRL, H_SCAN, ALT | CTRL, F_SCAN),
    rule(CTRL, SPACE_SCAN, WIN, SPACE_SCAN),
    rule(CTRL | WIN, LEFT_SCAN, WIN, LEFT_SCAN),
    rule(CTRL | WIN, RIGHT_SCAN, WIN, RIGHT_SCAN),
    rule(CTRL | WIN, UP_SCAN, WIN, UP_SCAN),
    rule(CTRL | WIN, DOWN_SCAN, WIN, DOWN_SCAN),
];

/// 键位转换的状态，记录手上按着哪些键、对方按着哪些键。
#[derive(Default)]
pub struct KeyHabits {
    habit: Habit,
    local_mods: Vec<u16>,
    remote_mods: Vec<u16>,
    /// 按着的普通键，依次为手上按的键和对方收到的键。
    held_keys: Vec<(u16, u16)>,
    /// 当前转换由哪些修饰键触发，不含 Shift，没有转换时为空。
    trigger: Option<u8>,
    is_switching: bool,
    /// 只按了 Win 或 Command，还没有和其他键组合。
    is_win_alone: bool,
}

impl KeyHabits {
    /// 换一套规则，换之前要先让对方松开全部按键。
    pub fn set_habit(&mut self, habit: Habit) {
        if self.habit != habit {
            *self = Self { habit, ..Self::default() };
        }
    }

    /// 返回手上按下或松开 `scan` 时要发送的按键。
    pub fn key(&mut self, scan: u16, is_down: bool) -> Vec<KeyStroke> {
        if self.habit == Habit::Same {
            return vec![(scan, is_down)];
        }
        match (modifier_bit(scan), is_down) {
            (Some(bit), true) => self.press_modifier(scan, bit),
            (Some(bit), false) => self.release_modifier(scan, bit),
            (None, true) => self.press_key(scan),
            (None, false) => self.release_key(scan),
        }
    }

    /// 返回按下鼠标键之前要发送的按键，Mac 的 Command 加点击按 Ctrl 加点击处理。
    pub fn prepare_click(&mut self) -> Vec<KeyStroke> {
        let mods = self.local_bits();
        if self.habit != Habit::MacToPc || mods & WIN == 0 || mods & CTRL != 0 {
            return self.prepare_wheel();
        }
        self.is_win_alone = false;
        if self.is_switching {
            return Vec::new();
        }
        self.trigger = Some(mods & !SHIFT);
        self.hold(self.scans_for(mods & !WIN | CTRL))
    }

    /// 返回滚动滚轮之前要发送的按键，转换用的修饰键不能影响滚动。
    pub fn prepare_wheel(&mut self) -> Vec<KeyStroke> {
        self.is_win_alone = false;
        if self.habit == Habit::Same || self.is_switching {
            return Vec::new();
        }
        self.trigger = None;
        self.hold(self.natural_mods())
    }

    /// 按了由 DeskLink 自己处理的键，松开 Win 或 Command 时不再打开搜索或开始菜单。
    pub fn interrupt(&mut self) {
        self.is_win_alone = false;
    }

    /// 对方已经松开全部按键。
    pub fn clear(&mut self) {
        *self = Self { habit: self.habit, ..Self::default() };
    }

    /// 返回让对方松开全部按键要发送的内容，`held_scans` 是手上还按着的键。
    #[cfg_attr(not(windows), allow(dead_code))]
    pub fn release_all(&mut self, held_scans: Vec<u16>) -> Vec<KeyStroke> {
        let mut strokes = Vec::new();
        if self.habit == Habit::Same {
            for scan in held_scans {
                strokes.push((scan, false));
            }
        }
        for (_, remote_scan) in &self.held_keys {
            strokes.push((*remote_scan, false));
        }
        for scan in &self.remote_mods {
            strokes.push((*scan, false));
        }
        self.clear();
        strokes
    }

    fn press_modifier(&mut self, scan: u16, bit: u8) -> Vec<KeyStroke> {
        if self.local_mods.contains(&scan) {
            return Vec::new();
        }
        self.is_win_alone = bit == WIN && self.local_mods.is_empty();
        self.local_mods.push(scan);
        if self.trigger.is_none() {
            return self.hold(self.natural_mods());
        }
        if self.is_deferred(scan) || self.remote_mods.contains(&scan) {
            return Vec::new();
        }
        self.remote_mods.push(scan);
        vec![(scan, true)]
    }

    fn release_modifier(&mut self, scan: u16, bit: u8) -> Vec<KeyStroke> {
        self.local_mods.retain(|held| *held != scan);
        let is_tap = self.is_win_alone && bit == WIN;
        self.is_win_alone = false;
        if self.is_trigger_held() {
            // 转换还在生效，例如切换窗口时松开 Shift，不能连带松开 Alt。
            let mut remote_mods = self.remote_mods.clone();
            remote_mods.retain(|held| *held != scan);
            return self.hold(remote_mods);
        }
        self.trigger = None;
        self.is_switching = false;
        let mut strokes = self.hold(self.natural_mods());
        if is_tap {
            strokes.extend(self.win_tap());
        }
        strokes
    }

    fn press_key(&mut self, scan: u16) -> Vec<KeyStroke> {
        self.is_win_alone = false;
        for (local_scan, remote_scan) in &self.held_keys {
            if *local_scan == scan {
                return vec![(*remote_scan, true)];
            }
        }
        let (remote_mods, remote_scan) = self.translate(scan);
        let mut strokes = self.hold(remote_mods);
        self.held_keys.push((scan, remote_scan));
        strokes.push((remote_scan, true));
        strokes
    }

    fn release_key(&mut self, scan: u16) -> Vec<KeyStroke> {
        let Some(index) = self.held_keys.iter().position(|(local_scan, _)| *local_scan == scan) else {
            return vec![(scan, false)];
        };
        let (_, remote_scan) = self.held_keys.remove(index);
        let mut strokes = vec![(remote_scan, false)];
        if self.trigger == Some(0) {
            // 手上没有按修饰键，补上的修饰键随这个键一起松开。
            self.trigger = None;
            strokes.extend(self.hold(self.natural_mods()));
        }
        strokes
    }

    /// 返回对方应该按着的修饰键和收到的键，并记下当前转换。
    fn translate(&mut self, scan: u16) -> (Vec<u16>, u16) {
        if self.is_switching && SWITCHER_SCANS.contains(&scan) {
            return (self.remote_mods.clone(), scan);
        }
        self.is_switching = false;
        let mods = self.local_bits();
        for rule in self.rules() {
            let ignored_mods = if rule.from_mods & SHIFT == 0 { SHIFT } else { 0 };
            if rule.from_key != scan || rule.from_mods != mods & !ignored_mods {
                continue;
            }
            self.trigger = Some(rule.from_mods & !SHIFT);
            self.is_switching = scan == TAB_SCAN && rule.to_key == TAB_SCAN && rule.from_mods != CTRL;
            return (self.scans_for(rule.to_mods | mods & ignored_mods), rule.to_key);
        }
        if self.habit == Habit::MacToPc && mods & WIN != 0 {
            self.trigger = Some(mods & !SHIFT);
            // Control 和 Command 一起按时，Control 已经是 Ctrl，Command 改当 Win 键。
            let remote_bits = if mods & CTRL == 0 { mods & !WIN | CTRL } else { mods };
            return (self.scans_for(remote_bits), scan);
        }
        self.trigger = None;
        (self.natural_mods(), scan)
    }

    fn rules(&self) -> &'static [Rule] {
        match self.habit {
            Habit::Same => &[],
            Habit::MacToPc => MAC_TO_PC,
            Habit::PcToMac => PC_TO_MAC,
        }
    }

    /// Command 单独按下时先不发送，等知道和什么键组合再决定。
    fn is_deferred(&self, scan: u16) -> bool {
        self.habit == Habit::MacToPc && modifier_bit(scan) == Some(WIN)
    }

    fn is_trigger_held(&self) -> bool {
        self.trigger.is_some_and(|trigger| self.local_bits() & trigger == trigger)
    }

    fn local_bits(&self) -> u8 {
        let mut bits = 0;
        for scan in &self.local_mods {
            bits |= modifier_bit(*scan).unwrap_or(0);
        }
        bits
    }

    /// 没有转换时对方应该按着的修饰键。
    fn natural_mods(&self) -> Vec<u16> {
        let mut scans = self.local_mods.clone();
        scans.retain(|scan| !self.is_deferred(*scan));
        scans
    }

    /// 尽量使用已经按着的那一个键，避免左右两个修饰键来回切换。
    fn scans_for(&self, bits: u8) -> Vec<u16> {
        let natural_mods = self.natural_mods();
        let mut scans = Vec::new();
        for (bit, default_scan) in [(CTRL, CTRL_SCAN), (ALT, ALT_SCAN), (SHIFT, SHIFT_SCAN), (WIN, WIN_SCAN)] {
            if bits & bit == 0 {
                continue;
            }
            let mut held_scans = self.remote_mods.iter().chain(&natural_mods);
            let held_scan = held_scans.find(|scan| modifier_bit(**scan) == Some(bit));
            scans.push(held_scan.copied().unwrap_or(default_scan));
        }
        scans
    }

    /// 先按新的再松开旧的，否则 Windows 会把单独按一下 Alt 或 Shift 当成快捷键。
    fn hold(&mut self, remote_mods: Vec<u16>) -> Vec<KeyStroke> {
        let mut strokes = Vec::new();
        for scan in &remote_mods {
            if !self.remote_mods.contains(scan) {
                strokes.push((*scan, true));
            }
        }
        for scan in &self.remote_mods {
            if !remote_mods.contains(scan) {
                strokes.push((*scan, false));
            }
        }
        self.remote_mods = remote_mods;
        strokes
    }

    /// 单独按一下：Windows 打开开始菜单，Mac 打开聚焦搜索。
    fn win_tap(&self) -> Vec<KeyStroke> {
        if self.habit == Habit::MacToPc {
            return vec![(WIN_SCAN, true), (WIN_SCAN, false)];
        }
        vec![(CTRL_SCAN, true), (SPACE_SCAN, true), (SPACE_SCAN, false), (CTRL_SCAN, false)]
    }
}

fn modifier_bit(scan: u16) -> Option<u8> {
    match scan {
        0x1D | 0xE01D => Some(CTRL),
        0x38 | 0xE038 => Some(ALT),
        0x2A | 0x36 => Some(SHIFT),
        0xE05B | 0xE05C => Some(WIN),
        _ => None,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const A_SCAN: u16 = 0x1E;
    const C_SCAN: u16 = 0x2E;
    const E_SCAN: u16 = 0x12;

    fn translator(habit: Habit) -> KeyHabits {
        let mut habits = KeyHabits::default();
        habits.set_habit(habit);
        habits
    }

    fn scans_of(mods: u8) -> Vec<u16> {
        let mut scans = Vec::new();
        for (bit, scan) in [(CTRL, CTRL_SCAN), (ALT, ALT_SCAN), (SHIFT, SHIFT_SCAN), (WIN, WIN_SCAN)] {
            if mods & bit != 0 {
                scans.push(scan);
            }
        }
        scans
    }

    /// 被控端收到按键后的状态，修饰键按位合并。
    #[derive(Default)]
    struct Remote {
        held: Vec<u16>,
        chords: Vec<(u8, u16)>,
    }

    impl Remote {
        fn receive(&mut self, strokes: Vec<KeyStroke>) {
            for (scan, is_down) in strokes {
                if !is_down {
                    assert!(self.held.contains(&scan), "松开了没有按下的键 {scan:#x}");
                    self.held.retain(|held| *held != scan);
                    continue;
                }
                if modifier_bit(scan).is_none() {
                    let mut mods = 0;
                    for held in &self.held {
                        mods |= modifier_bit(*held).unwrap_or(0);
                    }
                    self.chords.push((mods, scan));
                }
                if !self.held.contains(&scan) {
                    self.held.push(scan);
                }
            }
        }
    }

    /// 按下再松开一个组合键，返回被控端收到的组合键。
    fn chord(habit: Habit, mods: u8, key: u16) -> Vec<(u8, u16)> {
        let mut habits = translator(habit);
        let mut remote = Remote::default();
        let mut scans = scans_of(mods);
        scans.push(key);
        for scan in &scans {
            remote.receive(habits.key(*scan, true));
        }
        for scan in scans.iter().rev() {
            remote.receive(habits.key(*scan, false));
        }
        assert!(remote.held.is_empty(), "{mods} {key:#x} 松开后还按着 {:x?}", remote.held);
        remote.chords
    }

    #[test]
    fn every_rule_gives_its_chord_and_leaves_nothing_held() {
        for (habit, rules) in [(Habit::MacToPc, MAC_TO_PC), (Habit::PcToMac, PC_TO_MAC)] {
            for rule in rules {
                let received = chord(habit, rule.from_mods, rule.from_key);
                assert_eq!(received, vec![(rule.to_mods, rule.to_key)], "{habit:?} {:#x}", rule.from_key);
            }
        }
    }

    #[test]
    fn shift_is_kept_unless_the_rule_names_it() {
        assert_eq!(chord(Habit::MacToPc, SHIFT | WIN, LEFT_SCAN), vec![(SHIFT, HOME_SCAN)]);
        assert_eq!(chord(Habit::MacToPc, SHIFT | ALT, LEFT_SCAN), vec![(SHIFT | CTRL, LEFT_SCAN)]);
        assert_eq!(chord(Habit::PcToMac, SHIFT, HOME_SCAN), vec![(SHIFT | CTRL, LEFT_SCAN)]);
        assert_eq!(chord(Habit::PcToMac, SHIFT | CTRL, RIGHT_SCAN), vec![(SHIFT | ALT, RIGHT_SCAN)]);
    }

    #[test]
    fn command_with_any_other_key_is_ctrl() {
        for key in [A_SCAN, C_SCAN, E_SCAN, 0x02, 0x0C, 0x1C] {
            assert_eq!(chord(Habit::MacToPc, WIN, key), vec![(CTRL, key)]);
            assert_eq!(chord(Habit::MacToPc, SHIFT | WIN, key), vec![(CTRL | SHIFT, key)]);
        }
        assert_eq!(chord(Habit::MacToPc, ALT | WIN, C_SCAN), vec![(CTRL | ALT, C_SCAN)]);
        assert_eq!(chord(Habit::MacToPc, CTRL | WIN, C_SCAN), vec![(CTRL | WIN, C_SCAN)]);
        assert_eq!(chord(Habit::MacToPc, CTRL, C_SCAN), vec![(CTRL, C_SCAN)]);
        assert_eq!(chord(Habit::PcToMac, CTRL, C_SCAN), vec![(CTRL, C_SCAN)]);
        assert_eq!(chord(Habit::PcToMac, WIN, C_SCAN), vec![(WIN, C_SCAN)]);
    }

    #[test]
    fn a_tap_of_the_win_key_opens_the_menu_or_search() {
        let mut habits = translator(Habit::MacToPc);
        assert_eq!(habits.key(WIN_SCAN, true), vec![]);
        assert_eq!(habits.key(WIN_SCAN, false), vec![(WIN_SCAN, true), (WIN_SCAN, false)]);
        let mut remote = Remote::default();
        let mut habits = translator(Habit::PcToMac);
        remote.receive(habits.key(WIN_SCAN, true));
        remote.receive(habits.key(WIN_SCAN, false));
        assert_eq!(remote.chords, vec![(CTRL, SPACE_SCAN)]);
        assert!(remote.held.is_empty());
    }

    #[test]
    fn other_input_cancels_the_win_tap() {
        for habit in [Habit::MacToPc, Habit::PcToMac] {
            for step in ["interrupt", "click", "wheel", "key", "modifier"] {
                let mut habits = translator(habit);
                let mut remote = Remote::default();
                remote.receive(habits.key(WIN_SCAN, true));
                match step {
                    "interrupt" => habits.interrupt(),
                    "click" => remote.receive(habits.prepare_click()),
                    "wheel" => remote.receive(habits.prepare_wheel()),
                    "key" => {
                        remote.receive(habits.key(E_SCAN, true));
                        remote.receive(habits.key(E_SCAN, false));
                    }
                    _ => {
                        remote.receive(habits.key(CTRL_SCAN, true));
                        remote.receive(habits.key(CTRL_SCAN, false));
                    }
                }
                let chord_count = remote.chords.len();
                remote.receive(habits.key(WIN_SCAN, false));
                assert_eq!(remote.chords.len(), chord_count, "{habit:?} {step}");
                assert!(remote.held.is_empty(), "{habit:?} {step}");
            }
        }
    }

    #[test]
    fn window_switcher_stays_open_until_the_modifier_is_released() {
        for (habit, local_scan, remote_scan) in
            [(Habit::MacToPc, WIN_SCAN, ALT_SCAN), (Habit::PcToMac, ALT_SCAN, CTRL_SCAN)]
        {
            let mut habits = translator(habit);
            let mut remote = Remote::default();
            remote.receive(habits.key(local_scan, true));
            for scan in [TAB_SCAN, SHIFT_SCAN, TAB_SCAN, LEFT_SCAN, ESC_SCAN] {
                remote.receive(habits.key(scan, true));
                assert!(remote.held.contains(&remote_scan), "{habit:?} {scan:#x}");
                remote.receive(habits.key(scan, false));
                assert!(remote.held.contains(&remote_scan), "{habit:?} {scan:#x}");
            }
            assert_eq!(habits.prepare_click(), vec![]);
            remote.receive(habits.key(local_scan, false));
            assert!(remote.held.is_empty(), "{habit:?}");
        }
    }

    #[test]
    fn new_modifiers_go_down_before_the_old_ones_go_up() {
        let mut habits = translator(Habit::MacToPc);
        assert_eq!(habits.key(ALT_SCAN, true), vec![(ALT_SCAN, true)]);
        let strokes = habits.key(LEFT_SCAN, true);
        assert_eq!(strokes, vec![(CTRL_SCAN, true), (ALT_SCAN, false), (LEFT_SCAN, true)]);
        assert_eq!(habits.key(LEFT_SCAN, true), vec![(LEFT_SCAN, true)]);
        assert_eq!(habits.key(LEFT_SCAN, false), vec![(LEFT_SCAN, false)]);
        assert_eq!(habits.key(ALT_SCAN, false), vec![(CTRL_SCAN, false)]);
    }

    #[test]
    fn the_pointer_never_uses_a_leftover_modifier() {
        let mut habits = translator(Habit::MacToPc);
        habits.key(WIN_SCAN, true);
        assert_eq!(habits.prepare_click(), vec![(CTRL_SCAN, true)]);
        assert_eq!(habits.prepare_wheel(), vec![(CTRL_SCAN, false)]);
        assert_eq!(habits.key(WIN_SCAN, false), vec![]);
        habits.key(ALT_SCAN, true);
        habits.key(LEFT_SCAN, true);
        habits.key(LEFT_SCAN, false);
        assert_eq!(habits.prepare_click(), vec![(ALT_SCAN, true), (CTRL_SCAN, false)]);
        assert_eq!(habits.key(ALT_SCAN, false), vec![(ALT_SCAN, false)]);
    }

    #[test]
    fn typing_goes_on_when_keys_overlap() {
        let mut habits = translator(Habit::MacToPc);
        let mut remote = Remote::default();
        for (scan, is_down) in [
            (A_SCAN, true),
            (WIN_SCAN, true),
            (C_SCAN, true),
            (A_SCAN, false),
            (WIN_SCAN, false),
            (C_SCAN, false),
            (E_SCAN, true),
            (E_SCAN, false),
        ] {
            remote.receive(habits.key(scan, is_down));
        }
        assert_eq!(remote.chords, vec![(0, A_SCAN), (CTRL, C_SCAN), (0, E_SCAN)]);
        assert!(remote.held.is_empty());
    }

    #[test]
    fn releasing_everything_matches_what_the_other_side_holds() {
        for habit in [Habit::MacToPc, Habit::PcToMac] {
            let mut habits = translator(habit);
            let mut remote = Remote::default();
            for scan in [ALT_SCAN, TAB_SCAN, SHIFT_SCAN, LEFT_SCAN] {
                remote.receive(habits.key(scan, true));
            }
            remote.receive(habits.release_all(vec![ALT_SCAN, TAB_SCAN]));
            assert!(remote.held.is_empty());
            assert_eq!(habits.key(ALT_SCAN, false), vec![]);
        }
        let mut habits = translator(Habit::Same);
        assert_eq!(habits.key(CTRL_SCAN, true), vec![(CTRL_SCAN, true)]);
        assert_eq!(habits.key(LEFT_SCAN, true), vec![(LEFT_SCAN, true)]);
        assert_eq!(habits.prepare_click(), vec![]);
        assert_eq!(habits.release_all(vec![CTRL_SCAN]), vec![(CTRL_SCAN, false)]);
    }

    #[test]
    fn the_pc_keys_in_the_mac_menu_do_the_same_as_the_menu() {
        for shortcut in crate::mac_keys::SHORTCUTS {
            let mut mods = 0;
            let mut key = 0;
            for name in shortcut.pc.split('+') {
                match name {
                    "Ctrl" => mods |= CTRL,
                    "Alt" => mods |= ALT,
                    "Shift" => mods |= SHIFT,
                    "Win" => mods |= WIN,
                    "Tab" => key = TAB_SCAN,
                    "Space" => key = SPACE_SCAN,
                    "Esc" => key = ESC_SCAN,
                    "S" => key = S_SCAN,
                    "↑" => key = UP_SCAN,
                    "↓" => key = DOWN_SCAN,
                    "←" => key = LEFT_SCAN,
                    "→" => key = RIGHT_SCAN,
                    _ => panic!("不认识的键名 {name}"),
                }
            }
            let mut remote = Remote::default();
            for scan in shortcut.scans {
                remote.receive(vec![(*scan, true)]);
            }
            assert_eq!(chord(Habit::PcToMac, mods, key), remote.chords, "{}", shortcut.pc);
        }
    }
}
