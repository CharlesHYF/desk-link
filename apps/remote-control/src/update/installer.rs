/*!
 * Windows 更新：静默运行新版安装包，新版没有正常启动时放回旧版文件
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    fs,
    os::windows::process::CommandExt,
    path::{Path, PathBuf},
    process::{Command, Stdio},
    sync::Mutex,
    time::{Duration, Instant},
};

use anyhow::{Context, Result, bail};

use crate::{
    install,
    lobby::handoff,
    log,
    reg::{HKEY_LOCAL_MACHINE, Key},
    setup, tailnet,
};

pub(super) const PACKAGE: &str = "setup.exe";

/// 更新用的目录，放在安装目录里，普通用户不能改里面的文件。
const FOLDER: &str = "update";
const UPDATER: &str = "desklink-update.exe";
const PREVIOUS: &str = "previous";
const UNINSTALLER: &str = "uninstall.exe";
const LICENSE: &str = "LICENSE.txt";
const UNINSTALL_KEY: &str = r"Software\Microsoft\Windows\CurrentVersion\Uninstall\com.charleshyf.desklink";

/// 安装包自己等程序退出和文件放开的时间都在这个范围内。
const SETUP_LIMIT: Duration = Duration::from_secs(180);
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

/// 更新前首页窗口的状态，None 表示没有打开。
static LOBBY_WAS_HIDDEN: Mutex<Option<bool>> = Mutex::new(None);

/// 只有安装包装好的后台服务能更新自己，它有权限写安装目录。
pub(super) fn can_install() -> Result<()> {
    let program = install::live_exe()?;
    let has_uninstaller = program.with_file_name(UNINSTALLER).is_file();
    let is_own_service = install::service_exe().is_some_and(|service| install::same_file(&service, &program));
    if !has_uninstaller || !is_own_service || !install::current_process_is_system() {
        bail!(
            "{}",
            crate::i18n::tr(
                "这份程序不是用安装包安装的，请下载安装包重新安装",
                "This copy was not installed with the installer; download the installer and run it",
            )
        );
    }

    Ok(())
}

pub(super) fn package_dir() -> Result<PathBuf> {
    Ok(find_install_dir()?.join(FOLDER))
}

/// 安装目录里的程序会被换掉，所以更新由一份复制出来的程序执行。
pub(super) fn prepare(_package: &Path, _version: &str) -> Result<PathBuf> {
    let updater = package_dir()?.join(UPDATER);
    fs::copy(install::live_exe()?, &updater).with_context(|| format!("copy to {}", updater.display()))?;
    Ok(updater)
}

pub(super) fn install(package: &Path, version: &str) -> Result<()> {
    let dir = find_install_dir()?;
    let program = dir.join(setup::PROGRAM);
    keep_previous(&dir)?;
    match handoff::close(&program) {
        Ok(was_hidden) => *LOBBY_WAS_HIDDEN.lock().unwrap_or_else(|poisoned| poisoned.into_inner()) = was_hidden,
        // 没能正常关闭时由安装包结束它。
        Err(error) => log!("update: close the window: {error:#}"),
    }

    run_hidden(Command::new(package).arg("/S"))?;
    verify_running(&program, version)
}

/// 放回更新前的文件并重新启动旧版，还没开始替换时什么都不做。
pub(super) fn restore(version: &str) -> Result<()> {
    let dir = find_install_dir()?;
    let previous = dir.join(FOLDER).join(PREVIOUS);
    if !previous.is_dir() {
        return Ok(());
    }

    let program = dir.join(setup::PROGRAM);
    setup::close_programs(&dir)?;
    for entry in fs::read_dir(&previous)? {
        let entry = entry?;
        let target = dir.join(entry.file_name());
        fs::copy(entry.path(), &target).with_context(|| format!("put back {}", target.display()))?;
    }

    if let Err(error) = Key::create(HKEY_LOCAL_MACHINE, UNINSTALL_KEY)
        .and_then(|key| key.set_text("DisplayVersion", version))
    {
        log!("update: write the version in the list of installed apps: {error}");
    }

    run_hidden(Command::new(&program).args(["setup", "install"]))?;
    verify_running(&program, version)
}

/// 按更新前的样子重新打开首页，再删掉旧版文件。
pub(super) fn finish(_is_updated: bool) {
    let was_hidden = LOBBY_WAS_HIDDEN.lock().unwrap_or_else(|poisoned| poisoned.into_inner()).take();
    let Ok(dir) = find_install_dir() else {
        return;
    };

    if let Some(is_hidden) = was_hidden
        && let Err(error) = handoff::open(&dir.join(setup::PROGRAM), is_hidden)
    {
        log!("update: open the window again: {error:#}");
    }

    let _ = fs::remove_dir_all(dir.join(FOLDER).join(PREVIOUS));
}

/// 更新程序自己正在运行时删不掉，由重新启动后的服务来删。
pub(super) fn clean_up() {
    if can_install().is_ok()
        && let Ok(folder) = package_dir()
        && folder.is_dir()
        && let Err(error) = fs::remove_dir_all(&folder)
    {
        log!("update: remove {}: {error}", folder.display());
    }
}

/// 更新程序在安装目录的 update 目录里，主程序就在安装目录里。
fn find_install_dir() -> Result<PathBuf> {
    let program = install::live_exe()?;
    let folder = program.parent().context("program directory")?;
    let is_updater = program.file_name().is_some_and(|name| name == UPDATER);
    let dir = if is_updater { folder.parent().context("install directory")? } else { folder };
    Ok(dir.to_path_buf())
}

fn keep_previous(dir: &Path) -> Result<()> {
    let previous = dir.join(FOLDER).join(PREVIOUS);
    let staged = dir.join(FOLDER).join("previous.new");
    let _ = fs::remove_dir_all(&staged);
    let _ = fs::remove_dir_all(&previous);
    fs::create_dir_all(&staged)?;
    for name in [setup::PROGRAM, tailnet::PROGRAM, UNINSTALLER, LICENSE] {
        let source = dir.join(name);
        fs::copy(&source, staged.join(name)).with_context(|| format!("keep {}", source.display()))?;
    }

    // 全部复制完才改成正式的名字，退回时见到这个目录就说明文件是完整的。
    fs::rename(&staged, &previous).context("keep the previous version")
}

fn run_hidden(command: &mut Command) -> Result<()> {
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .creation_flags(CREATE_NO_WINDOW)
        .spawn()
        .context("start the installer")?;
    let deadline = Instant::now() + SETUP_LIMIT;
    loop {
        if let Some(status) = child.try_wait()? {
            if !status.success() {
                bail!("the installer ended with {status}");
            }
            return Ok(());
        }

        if Instant::now() >= deadline {
            let _ = child.kill();
            let _ = child.wait();
            bail!("the installer did not finish");
        }

        std::thread::sleep(Duration::from_millis(200));
    }
}

/// 核对服务运行的是安装目录里的程序，版本正确，并且没有马上退出。
fn verify_running(program: &Path, version: &str) -> Result<()> {
    super::wait_until_ready(version)?;
    let pid = install::service_pid().context("the service is not running")?;
    let image = install::process_image_path(pid).context("read the service program")?;
    if !install::same_file(&image, program) {
        bail!("the service runs {}", image.display());
    }

    std::thread::sleep(Duration::from_secs(2));
    if install::service_pid() != Some(pid) {
        bail!("the service of version {version} ended");
    }

    Ok(())
}
