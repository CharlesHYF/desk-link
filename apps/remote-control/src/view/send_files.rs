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
/// 首页写给会话窗口的两种行。
pub(crate) const PROGRESS: &str = "files-progress\t";
pub(crate) const NOTICE: &str = "files-notice\t";

/// 首页是否在读这个窗口的输出。
static HAS_LOBBY: AtomicBool = AtomicBool::new(false);
/// 菜单里显示的发送进度，没有在发送时为空。
static SENDING: Mutex<String> = Mutex::new(String::new());

/// 从首页打开并且能操作对方时才能发送文件。
pub(crate) fn is_available() -> bool {
    HAS_LOBBY.load(Ordering::Relaxed) && window::input()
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

/// 打开系统的选文件窗口，选好后发送。
#[cfg(windows)]
pub(crate) fn choose() {
    static IS_OPEN: AtomicBool = AtomicBool::new(false);
    if !is_available() || IS_OPEN.swap(true, Ordering::AcqRel) {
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
