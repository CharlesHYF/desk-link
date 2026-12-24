/*!
 * 会话窗口里的发送文件：选好的文件交给首页发送，首页把进度写回来
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{
    path::PathBuf,
    sync::{
        Mutex, PoisonError,
        atomic::{AtomicBool, Ordering},
    },
};

use crate::{i18n::tr, log, window};

/// 会话窗口写给首页的一行：后面是文件路径的 JSON 数组。
pub(crate) const REQUEST: &str = "@files\t";
/// 会话窗口写给首页的一行：打开和对方的文件传输窗口。
pub(crate) const BROWSE_REQUEST: &str = "@browse";
/// 首页写给会话窗口的两种行。
pub(crate) const PROGRESS: &str = "files-progress\t";
pub(crate) const NOTICE: &str = "files-notice\t";

/// 首页是否在读这个窗口的输出。
static HAS_LOBBY: AtomicBool = AtomicBool::new(false);
/// 对方是自己的设备，能打开文件传输窗口。
static CAN_BROWSE: AtomicBool = AtomicBool::new(false);
/// 菜单里显示的发送进度，没有在发送时为空。
static SENDING: Mutex<String> = Mutex::new(String::new());

/// 从首页打开并且能操作对方时才能发送文件。
pub(crate) fn is_available() -> bool {
    HAS_LOBBY.load(Ordering::Relaxed) && window::input()
}

/// 这个会话的对方是不是自己的设备，由首页在启动参数里说明。
pub(super) fn set_can_browse(can_browse: bool) {
    CAN_BROWSE.store(can_browse, Ordering::Relaxed);
}

/// 菜单项的名称：自己的设备打开双栏窗口，其他设备选好文件直接发送。
pub(crate) fn menu_title() -> &'static str {
    if CAN_BROWSE.load(Ordering::Relaxed) {
        tr("文件传输…", "File transfer…")
    } else {
        tr("发送文件…", "Send files…")
    }
}

/// 请首页打开文件传输窗口，对方不是自己的设备时返回 `false`。
pub(crate) fn open_window() -> bool {
    let can_open = is_available() && CAN_BROWSE.load(Ordering::Relaxed);
    if can_open {
        println!("{BROWSE_REQUEST}");
    }
    can_open
}

/// 菜单里显示的发送进度，没有在发送时为空。
pub(crate) fn progress() -> String {
    SENDING.lock().unwrap_or_else(PoisonError::into_inner).clone()
}

/// 开始读首页写来的进度，标准输入关闭后结束。
pub(super) fn listen() {
    let reader = std::thread::Builder::new().name("lobby lines".into()).spawn(|| {
        for line in std::io::stdin().lines() {
            let Ok(line) = line else { break };
            read_line(&line);
        }
    });
    match reader {
        Ok(_) => HAS_LOBBY.store(true, Ordering::Relaxed),
        Err(e) => log!("lobby lines: {e}"),
    }
}

fn read_line(line: &str) {
    if let Some(text) = line.strip_prefix(PROGRESS) {
        *SENDING.lock().unwrap_or_else(PoisonError::into_inner) = text.to_owned();
    } else if let Some(text) = line.strip_prefix(NOTICE) {
        let (title, detail) = text.split_once('\t').unwrap_or((text, ""));
        window::show_notice(title, detail);
    }
}

/// 把选好的文件交给首页发送。
pub(crate) fn send(paths: &[PathBuf]) {
    if paths.is_empty() {
        return;
    }
    match serde_json::to_string(paths) {
        Ok(list) => println!("{REQUEST}{list}"),
        Err(e) => {
            log!("send files: {e}");
            window::show_notice(tr("文件没有发出去", "Files not sent"), tr("文件名无法识别", "Unsupported file name"));
        }
    }
}

/// 拖进画面的文件存到对方的接收目录，不打开窗口。
#[cfg(windows)]
pub(crate) fn take_drop(files: windows::Win32::UI::Shell::HDROP) {
    use std::{ffi::OsString, os::windows::ffi::OsStringExt};
    use windows::Win32::UI::Shell::{DragFinish, DragQueryFileW};
    let mut paths = Vec::new();
    // SAFETY: `files` 来自 `WM_DROPFILES`，由收到消息的窗口释放，之后不再使用。
    unsafe {
        for index in 0..DragQueryFileW(files, u32::MAX, None) {
            let len = DragQueryFileW(files, index, None) as usize;
            let mut path = vec![0; len + 1];
            DragQueryFileW(files, index, Some(&mut path));
            paths.push(PathBuf::from(OsString::from_wide(&path[..len])));
        }
        DragFinish(files);
    }
    if is_available() {
        send(&paths);
    } else {
        window::show_notice(tr("这个会话不能发送文件", "This session cannot send files"), "");
    }
}

/// 对方是自己的设备时打开文件传输窗口，否则打开系统的选文件窗口，选好后发送。
#[cfg(windows)]
pub(crate) fn choose() {
    static IS_OPEN: AtomicBool = AtomicBool::new(false);
    if open_window() || !is_available() || IS_OPEN.swap(true, Ordering::AcqRel) {
        return;
    }
    let owner = window::this_window();
    let picker = std::thread::Builder::new().name("file picker".into()).spawn(move || {
        match crate::lobby::pick_files(owner) {
            Ok(paths) => send(&paths),
            Err(e) => {
                log!("file picker: {e:#}");
                window::show_notice(tr("无法打开选择文件的窗口", "Could not open the file picker"), "");
            }
        }
        IS_OPEN.store(false, Ordering::Release);
    });
    if let Err(e) = picker {
        log!("file picker: {e}");
        IS_OPEN.store(false, Ordering::Release);
    }
}
