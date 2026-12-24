/*!
 * macOS 更新：核对新版应用包后和正在使用的互换，新版没有正常启动时再换回来
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    ffi::CString,
    fs, io,
    os::unix::ffi::OsStrExt,
    path::{Path, PathBuf},
    process::{Command, Stdio},
    sync::atomic::{AtomicBool, Ordering},
    time::Duration,
};

use anyhow::{Context, Result, bail};

use crate::{cleaner, i18n::tr, log, login_item, service};

pub(super) const PACKAGE: &str = "DeskLink-update.zip";

const APP_NAME: &str = "DeskLink.app";
const BUNDLE_ID: &str = "com.charleshyf.desklink";
const PROGRAM: &str = "Contents/MacOS/desklink";
/// 系统记录里一个进程的路径最长这么多字节。
const PATH_LIMIT: usize = 4096;

/// 新旧应用包是否已经互换，退回时据此判断要不要换回来。
static IS_SWAPPED: AtomicBool = AtomicBool::new(false);

/// 装在 "应用程序" 里并且当前用户能改时才能更新自己。
pub(super) fn can_install() -> Result<()> {
    let Some(app) = find_app()? else {
        bail!("{}", tr("请先把 DeskLink 放进 \"应用程序\" 文件夹", "Move DeskLink to the Applications folder first"));
    };

    let folder = app.parent().context("applications folder")?;
    if !is_writable(folder) || !is_writable(&app) {
        bail!(
            "{}",
            tr(
                "当前用户没有权限更新 \"应用程序\" 里的 DeskLink，请用管理员账号更新",
                "This user may not change DeskLink in the Applications folder; update from an administrator account",
            )
        );
    }

    Ok(())
}

pub(super) fn package_dir() -> Result<PathBuf> {
    Ok(service::data_dir().join("update"))
}

/// 退出前先解压并核对，安装包有问题时应用照常运行。
pub(super) fn prepare(package: &Path, version: &str) -> Result<PathBuf> {
    if let Err(error) = unpack(package, version) {
        log!("update: {error:#}");
        clean_up();
        bail!("{}", tr("下载的新版不完整，没有更新", "The new version is incomplete; nothing was updated"));
    }

    Ok(std::env::current_exe()?)
}

fn unpack(package: &Path, version: &str) -> Result<()> {
    let folder = staged_dir()?;
    let _ = fs::remove_dir_all(&folder);
    fs::create_dir_all(&folder)?;
    run(Command::new("/usr/bin/ditto").args(["-x", "-k"]).arg(package).arg(&folder)).context("unpack the update")?;
    check_app(&folder.join(APP_NAME), version)
}

pub(super) fn install(_package: &Path, version: &str) -> Result<()> {
    let app = find_app()?.context("DeskLink is not in the Applications folder")?;
    let staged = staged_dir()?.join(APP_NAME);
    // 解压后内容可能被别的程序改过，互换前再核对一次。
    check_app(&staged, version)?;
    swap(&staged, &app)?;
    IS_SWAPPED.store(true, Ordering::SeqCst);
    launch(&app)?;
    super::wait_until_ready(version)
}

/// 换回旧版并重新打开，还没互换时只重新打开。
pub(super) fn restore(version: &str) -> Result<()> {
    let app = find_app()?.context("DeskLink is not in the Applications folder")?;
    if IS_SWAPPED.swap(false, Ordering::SeqCst) {
        stop_programs(&app);
        swap(&staged_dir()?.join(APP_NAME), &app)?;
    }

    launch(&app)?;
    super::wait_until_ready(version)
}

pub(super) fn finish(_is_updated: bool) {
    clean_up();
}

pub(super) fn clean_up() {
    if let Ok(folder) = staged_dir()
        && folder.is_dir()
        && let Err(error) = fs::remove_dir_all(&folder)
    {
        log!("update: remove {}: {error}", folder.display());
    }
}

fn staged_dir() -> Result<PathBuf> {
    Ok(package_dir()?.join("staged"))
}

/// 更新程序从应用包里启动，互换之后仍按启动时的路径查找。
fn find_app() -> Result<Option<PathBuf>> {
    Ok(cleaner::find_installed_app(&std::env::current_exe()?))
}

fn is_writable(path: &Path) -> bool {
    let Ok(text) = CString::new(path.as_os_str().as_bytes()) else {
        return false;
    };

    // SAFETY: text 以 0 结尾，在调用期间有效。
    unsafe { libc::access(text.as_ptr(), libc::W_OK) == 0 }
}

/// 核对应用包的标识、版本和签名，签名能查出解压后缺少或改动的文件。
fn check_app(app: &Path, version: &str) -> Result<()> {
    let info = app.join("Contents/Info.plist");
    let id = read_info(&info, "CFBundleIdentifier")?;
    if id != BUNDLE_ID {
        bail!("the update is another app: {id}");
    }

    let found = read_info(&info, "CFBundleShortVersionString")?;
    if found != version {
        bail!("the update has version {found}, expected {version}");
    }

    run(Command::new("/usr/bin/codesign").args(["--verify", "--deep", "--strict"]).arg(app))
        .context("the update is damaged")
}

fn read_info(info: &Path, key: &str) -> Result<String> {
    let output = Command::new("/usr/bin/plutil").args(["-extract", key, "raw", "-o", "-"]).arg(info).output()?;
    if !output.status.success() {
        bail!("no {key} in {}", info.display());
    }

    Ok(String::from_utf8_lossy(&output.stdout).trim().to_owned())
}

fn run(command: &mut Command) -> Result<()> {
    let output = command.stdin(Stdio::null()).output()?;
    if !output.status.success() {
        bail!("{} {}", output.status, String::from_utf8_lossy(&output.stderr).trim());
    }

    Ok(())
}

/// 一步互换两个目录，中途断电也总有一个完整的应用在原处。
fn swap(first: &Path, second: &Path) -> Result<()> {
    let first_text = CString::new(first.as_os_str().as_bytes())?;
    let second_text = CString::new(second.as_os_str().as_bytes())?;
    // SAFETY: 两个路径都以 0 结尾，在调用期间有效。
    if unsafe { libc::renamex_np(first_text.as_ptr(), second_text.as_ptr(), libc::RENAME_SWAP) } != 0 {
        return Err(io::Error::last_os_error()).with_context(|| format!("replace {}", second.display()));
    }

    Ok(())
}

fn launch(app: &Path) -> Result<()> {
    // HOME 指向别处时说明在测试，open 会让应用用回真正的个人目录。
    if login_item::is_real_home() {
        return run(Command::new("/usr/bin/open").arg("-n").arg(app)).context("open DeskLink");
    }

    let mut command = Command::new(app.join(PROGRAM));
    command.stdin(Stdio::null()).stdout(Stdio::null()).stderr(Stdio::null());
    super::detach(&mut command);
    command.spawn().context("open DeskLink")?;
    Ok(())
}

/// 结束从应用包里运行的其他程序，新版可能启动了但没有响应。
fn stop_programs(app: &Path) {
    let folder = app.join("Contents/MacOS");
    let own = std::process::id() as i32;
    for signal in [libc::SIGTERM, libc::SIGKILL] {
        let mut has_any = false;
        for pid in list_processes() {
            if pid != own && find_program(pid).is_some_and(|program| program.starts_with(&folder)) {
                has_any = true;
                // SAFETY: 只发送信号，进程刚好退出时返回错误，不用处理。
                unsafe { libc::kill(pid, signal) };
            }
        }

        if !has_any {
            return;
        }

        std::thread::sleep(Duration::from_secs(2));
    }
}

fn list_processes() -> Vec<i32> {
    // SAFETY: 第一次调用只返回数量，第二次写入的长度不超过 pids 的大小。
    unsafe {
        let count = libc::proc_listallpids(std::ptr::null_mut(), 0).max(0) as usize + 64;
        let mut pids = vec![0_i32; count];
        let size = (pids.len() * size_of::<i32>()) as i32;
        let found = libc::proc_listallpids(pids.as_mut_ptr().cast(), size).max(0) as usize;
        pids.truncate(found);
        pids
    }
}

fn find_program(pid: i32) -> Option<PathBuf> {
    let mut buffer = vec![0_u8; PATH_LIMIT];
    // SAFETY: 写入的长度不超过 buffer 的大小。
    let size = unsafe { libc::proc_pidpath(pid, buffer.as_mut_ptr().cast(), PATH_LIMIT as u32) };
    if size <= 0 {
        return None;
    }

    buffer.truncate(size as usize);
    Some(PathBuf::from(std::ffi::OsStr::from_bytes(&buffer)))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn two_app_folders_trade_places() {
        let dir = std::env::temp_dir().join(format!("desklink-swap-{}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        for name in ["old", "new"] {
            fs::create_dir_all(dir.join(name)).unwrap();
            fs::write(dir.join(name).join("version"), name).unwrap();
        }

        let read = |folder: &str| fs::read_to_string(dir.join(folder).join("version")).unwrap();
        swap(&dir.join("new"), &dir.join("old")).unwrap();
        assert_eq!((read("old").as_str(), read("new").as_str()), ("new", "old"));
        swap(&dir.join("new"), &dir.join("old")).unwrap();
        assert_eq!((read("old").as_str(), read("new").as_str()), ("old", "new"));
        assert!(swap(&dir.join("missing"), &dir.join("old")).is_err());
        assert_eq!(read("old"), "old");
        fs::remove_dir_all(&dir).unwrap();
    }

    #[test]
    fn finds_its_own_program() {
        let own = std::process::id() as i32;
        assert!(list_processes().contains(&own));
        let program = find_program(own).unwrap();
        assert_eq!(program.canonicalize().unwrap(), std::env::current_exe().unwrap().canonicalize().unwrap());
    }

    #[test]
    fn another_app_is_not_an_update() {
        let dir = std::env::temp_dir().join(format!("desklink-check-{}", std::process::id())).join(APP_NAME);
        fs::create_dir_all(dir.join("Contents")).unwrap();
        let info = |id: &str, version: &str| {
            format!(
                "<?xml version=\"1.0\" encoding=\"UTF-8\"?><plist version=\"1.0\"><dict><key>CFBundleIdentifier</key>\
                 <string>{id}</string><key>CFBundleShortVersionString</key><string>{version}</string></dict></plist>"
            )
        };
        let check = |id: &str, version: &str| {
            fs::write(dir.join("Contents/Info.plist"), info(id, version)).unwrap();
            check_app(&dir, "1.4.0").unwrap_err().to_string()
        };
        assert!(check("com.example.other", "1.4.0").contains("another app"));
        assert!(check(BUNDLE_ID, "1.3.9").contains("expected 1.4.0"));
        assert!(check(BUNDLE_ID, "1.4.0").contains("damaged"));
        fs::remove_dir_all(dir.parent().unwrap()).unwrap();
    }
}
