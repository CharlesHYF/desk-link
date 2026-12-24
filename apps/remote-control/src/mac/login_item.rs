/*!
 * 登录后自动启动的真实状态，以及崩溃后由系统重新拉起
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    ffi::CStr,
    fs,
    io::{Read, Seek, SeekFrom, Write},
    os::unix::ffi::OsStrExt,
    path::{Path, PathBuf},
    process::{Command, Stdio},
    sync::Mutex,
};

use anyhow::{Context, Result, ensure};
use objc2::{msg_send, runtime::AnyClass};
use objc2_foundation::{NSString, NSURL};

/// 锁文件里的内容，正常退出时写入，被强制结束或崩溃时不会写
const CLOSED: &[u8] = b"closed";

#[link(name = "ServiceManagement", kind = "framework")]
unsafe extern "C" {}

/// 系统里登录项的状态
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum LoginItem {
    Off,
    On,
    /// 用户在系统设置的 "登录项" 里关掉了，程序自己打不开
    Blocked,
}

/// 读取系统记录的状态，不是只看登录项文件在不在
pub(crate) fn read_state(plist: &Path) -> LoginItem {
    if !plist.exists() {
        return LoginItem::Off;
    }

    let Some(class) = AnyClass::get(c"SMAppService") else {
        return LoginItem::On;
    };
    let url = NSURL::fileURLWithPath(&NSString::from_str(&plist.to_string_lossy()));
    // SAFETY: statusForLegacyURL: 从 macOS 13 起提供，参数是文件地址，返回整数枚举。
    let status: isize = unsafe { msg_send![class, statusForLegacyURL: &*url] };
    interpret_status(status)
}

/// 0 未登记，1 已启用，2 等用户同意，3 找不到
fn interpret_status(status: isize) -> LoginItem {
    if status == 2 { LoginItem::Blocked } else { LoginItem::On }
}

/// 打开系统设置的登录项页面
pub(crate) fn open_settings() {
    if let Some(class) = AnyClass::get(c"SMAppService") {
        // SAFETY: openSystemSettingsLoginItems 从 macOS 13 起提供，没有参数和返回值。
        let _: () = unsafe { msg_send![class, openSystemSettingsLoginItems] };
    }
}

/// 当前进程是不是由系统按登录项启动的，这样的进程崩溃后系统会重新拉起
pub(crate) fn is_started_by_system(label: &str) -> bool {
    std::env::var("XPC_SERVICE_NAME").is_ok_and(|name| name == label)
}

/// 用户自己打开应用时，让系统另起一个进程等着，应用意外退出后由它接上。
/// 登录项内容变了也在这里让系统重新读取
pub(crate) fn start_standby(label: &str, plist: &Path, has_changed: bool) -> Result<()> {
    if is_started_by_system(label) || !is_real_home() {
        return Ok(());
    }

    let service = format!("{}/{label}", build_domain());
    let mut is_loaded = run_launchctl(&["print", &service])?;
    if is_loaded && has_changed {
        run_launchctl(&["bootout", &service])?;
        is_loaded = false;
    }

    let is_started = if is_loaded {
        run_launchctl(&["kickstart", &service])?
    } else {
        run_launchctl(&["bootstrap", &build_domain(), &plist.to_string_lossy()])?
    };
    ensure!(is_started, "launchctl could not start {service}");
    Ok(())
}

/// 关掉自动启动时一起结束等着的进程，不能结束自己
pub(crate) fn stop_standby(label: &str) -> Result<()> {
    if is_started_by_system(label) || !is_real_home() {
        return Ok(());
    }

    run_launchctl(&["bootout", &format!("{}/{label}", build_domain())])?;
    Ok(())
}

/// 等正在运行的应用退出，意外退出时返回 true，由当前进程接上
pub(crate) fn wait_for_crash(lock: &mut fs::File) -> Result<bool> {
    lock.lock()?;
    let mut content = Vec::new();
    lock.seek(SeekFrom::Start(0))?;
    lock.read_to_end(&mut content)?;
    Ok(content != CLOSED)
}

static RUNNING: Mutex<Option<fs::File>> = Mutex::new(None);

/// 应用运行期间一直占着锁。正常退出时记下来，等着的进程据此一起退出，被强制结束或崩溃时来不及记
pub(crate) fn keep_lock(mut lock: fs::File) -> Result<()> {
    write_mark(&mut lock, b"")?;
    *RUNNING.lock().unwrap_or_else(|poisoned| poisoned.into_inner()) = Some(lock);
    // SAFETY: mark_closed 没有参数，不会引发 panic，在整个进程期间有效。
    ensure!(unsafe { libc::atexit(mark_closed) } == 0, "atexit failed");
    Ok(())
}

extern "C" fn mark_closed() {
    if let Ok(mut running) = RUNNING.try_lock()
        && let Some(lock) = running.as_mut()
    {
        let _ = write_mark(lock, CLOSED);
    }
}

fn write_mark(lock: &mut fs::File, content: &[u8]) -> Result<()> {
    lock.set_len(0)?;
    lock.seek(SeekFrom::Start(0))?;
    lock.write_all(content)?;
    Ok(())
}

/// 当前账号的个人目录和环境变量 HOME 一致，测试时 HOME 会指向别处
pub(crate) fn is_real_home() -> bool {
    Some(crate::macsys::home_dir()) == find_account_home()
}

fn find_account_home() -> Option<PathBuf> {
    // SAFETY: getpwuid 返回的内容在下次调用前有效，这里立即复制。
    unsafe {
        let entry = libc::getpwuid(libc::getuid());
        if entry.is_null() || (*entry).pw_dir.is_null() {
            return None;
        }

        Some(PathBuf::from(std::ffi::OsStr::from_bytes(CStr::from_ptr((*entry).pw_dir).to_bytes())))
    }
}

/// 当前用户图形会话在 launchd 里的名字
pub(crate) fn build_domain() -> String {
    // SAFETY: 没有参数，也不会失败。
    format!("gui/{}", unsafe { libc::getuid() })
}

pub(crate) fn run_launchctl(arguments: &[&str]) -> Result<bool> {
    let status = Command::new("/bin/launchctl")
        .args(arguments)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .context("run launchctl")?;
    Ok(status.success())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn open_lock(path: &Path) -> fs::File {
        fs::OpenOptions::new().create(true).truncate(false).read(true).write(true).open(path).expect("lock file")
    }

    #[test]
    fn only_a_crash_hands_the_work_to_the_waiting_process() {
        let path = std::env::temp_dir().join(format!("desklink-standby-{}", std::process::id()));
        for (is_closed, should_take_over) in [(false, true), (true, false), (false, true)] {
            let mut running = open_lock(&path);
            running.lock().expect("lock");
            write_mark(&mut running, b"").expect("mark");
            let mut waiting = open_lock(&path);
            let waiter = std::thread::spawn(move || wait_for_crash(&mut waiting).expect("wait"));
            std::thread::sleep(std::time::Duration::from_millis(50));
            assert!(!waiter.is_finished());
            if is_closed {
                write_mark(&mut running, CLOSED).expect("mark");
            }

            drop(running);
            assert_eq!(waiter.join().expect("waiter"), should_take_over);
        }

        fs::remove_file(path).expect("remove the lock file");
    }

    #[test]
    fn a_switch_turned_off_in_system_settings_is_reported() {
        assert_eq!(interpret_status(2), LoginItem::Blocked);
        assert_eq!(interpret_status(1), LoginItem::On);
        assert_eq!(read_state(Path::new("/nonexistent/desklink.plist")), LoginItem::Off);
    }
}
