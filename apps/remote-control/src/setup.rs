/*!
 * Windows 安装包和卸载程序调用的命令：关闭正在运行的程序、装好后台服务、清理本机留下的内容
 * 创建日期：2026-12-23
 * 修改日期：2026-12-25
 */

mod location;

use std::{
    ffi::c_void,
    fs::OpenOptions,
    io::ErrorKind,
    os::windows::fs::OpenOptionsExt,
    path::{Path, PathBuf},
    time::{Duration, Instant},
};

use anyhow::{Context, Result, bail};
use clap::Subcommand;
use windows::{
    Win32::{
        Foundation::{CloseHandle, HLOCAL, LocalFree},
        Security::{Authorization::ConvertSidToStringSidW, LookupAccountNameW, PSID, SID_NAME_USE},
        System::{
            Diagnostics::ToolHelp::{
                CreateToolhelp32Snapshot, PROCESSENTRY32W, Process32FirstW, Process32NextW, TH32CS_SNAPPROCESS,
            },
            RemoteDesktop::{
                ProcessIdToSessionId, WTS_CURRENT_SERVER_HANDLE, WTS_INFO_CLASS, WTSDomainName, WTSFreeMemory,
                WTSGetActiveConsoleSessionId, WTSQuerySessionInformationW, WTSUserName,
            },
            Threading::{OpenProcess, PROCESS_SYNCHRONIZE, PROCESS_TERMINATE, TerminateProcess, WaitForSingleObject},
        },
    },
    core::{HSTRING, PWSTR},
};

use crate::{
    install, net,
    reg::{HKEY_LOCAL_MACHINE, HKEY_USERS, Key},
    tailnet,
};

/// 安装目录里主程序的文件名。
pub(crate) const PROGRAM: &str = "desklink.exe";

/// 系统记录各用户目录位置的注册表项。
const PROFILE_LIST: &str = r"SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList";

/// 等一个进程结束的上限，单位毫秒。
const PROCESS_EXIT_LIMIT_MS: u32 = 5000;

/// 等其他程序放开文件的上限，杀毒软件可能正在扫描刚退出的程序。
const FILE_RELEASE_LIMIT: Duration = Duration::from_secs(15);
const FILE_RELEASE_INTERVAL: Duration = Duration::from_millis(200);

#[derive(Subcommand)]
pub enum SetupCmd {
    /// 检查程序能不能装在指定的文件夹里，不能时以非 0 退出。
    CheckDir {
        #[arg(long)]
        dir: PathBuf,
        /// 安装程序已经设好这个文件夹的权限，连它一起检查。
        #[arg(long)]
        protected: bool,
    },
    /// 停止服务，并结束从指定目录运行的程序。
    Close {
        #[arg(long)]
        dir: PathBuf,
    },
    /// 用正在使用桌面的用户的数据目录装好后台服务。
    Install,
    /// 删除服务、防火墙规则和自启动项。
    Uninstall {
        /// 保留设备列表和设置。
        #[arg(long)]
        keep_data: bool,
    },
}

pub fn run(command: SetupCmd) -> Result<()> {
    match command {
        SetupCmd::CheckDir { dir, protected } => location::check_folders(&dir, protected),
        SetupCmd::Close { dir } => close_programs(&dir).inspect_err(|_| {
            // 没关成就不会继续安装，让原来的后台服务恢复运行
            let _ = install::start_service();
        }),
        SetupCmd::Install => install_service(),
        SetupCmd::Uninstall { keep_data } => remove_everything(keep_data),
    }
}

/// 停止服务并结束从安装目录运行的程序，等到文件可以被替换。
pub(crate) fn close_programs(dir: &Path) -> Result<()> {
    install::stop_service_if_any()?;
    let programs = [dir.join(PROGRAM), dir.join(tailnet::PROGRAM)];
    for pid in find_processes(&programs) {
        // SAFETY: 句柄来自 OpenProcess，用完后关闭。
        unsafe {
            let Ok(process) = OpenProcess(PROCESS_TERMINATE | PROCESS_SYNCHRONIZE, false, pid) else {
                continue;
            };

            if TerminateProcess(process, 0).is_ok() {
                let _ = WaitForSingleObject(process, PROCESS_EXIT_LIMIT_MS);
                println!("  closed process {pid}");
            }

            let _ = CloseHandle(process);
        }
    }

    let left = find_processes(&programs);
    if !left.is_empty() {
        bail!("programs still running from {}: {left:?}", dir.display());
    }

    // 从安装目录运行时本程序自己占用着文件，不用等。
    let own = install::live_exe()?;
    for program in &programs {
        if !install::same_file(program, &own) {
            wait_for_release(program)?;
        }
    }

    Ok(())
}

/// 等到文件可以被替换。
pub(crate) fn wait_for_release(path: &Path) -> Result<()> {
    let deadline = Instant::now() + FILE_RELEASE_LIMIT;
    loop {
        match OpenOptions::new().write(true).share_mode(0).open(path) {
            Ok(_) => return Ok(()),
            Err(error) if error.kind() == ErrorKind::NotFound => return Ok(()),
            Err(error) if Instant::now() >= deadline => {
                return Err(error).with_context(|| format!("{} is in use", path.display()));
            }
            Err(_) => std::thread::sleep(FILE_RELEASE_INTERVAL),
        }
    }
}

/// 查找从指定的可执行文件运行的进程，不含本进程。
fn find_processes(programs: &[PathBuf]) -> Vec<u32> {
    let mut images = Vec::new();
    for program in programs {
        images.push(program.to_string_lossy().to_lowercase());
    }

    let mut found = Vec::new();
    for pid in list_processes() {
        if pid == std::process::id() {
            continue;
        }

        let Some(image) = install::process_image_path(pid) else {
            continue;
        };

        if images.contains(&image.to_string_lossy().to_lowercase()) {
            found.push(pid);
        }
    }

    found
}

fn list_processes() -> Vec<u32> {
    let mut pids = Vec::new();
    // SAFETY: entry 的 dwSize 已按要求填写，快照句柄用完后关闭。
    unsafe {
        let Ok(snapshot) = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0) else {
            return pids;
        };

        let mut entry = PROCESSENTRY32W { dwSize: size_of::<PROCESSENTRY32W>() as u32, ..Default::default() };
        let mut has_entry = Process32FirstW(snapshot, &mut entry).is_ok();
        while has_entry {
            pids.push(entry.th32ProcessID);
            has_entry = Process32NextW(snapshot, &mut entry).is_ok();
        }

        let _ = CloseHandle(snapshot);
    }

    pids
}

fn install_service() -> Result<()> {
    // 覆盖安装时沿用现有服务的数据目录，换一个管理员账号升级也不会换掉设备身份。
    let current = install::service_data_dir().map(|dir| dir.join("device.key"));
    let key = current.or_else(find_desktop_user_key).unwrap_or_else(net::default_key_path);
    install::install(&[], Some(&key), None)
}

/// 查找正在使用桌面的用户的密钥路径，安装包可能是用另一个管理员账号授权运行的。
fn find_desktop_user_key() -> Option<PathBuf> {
    let session = find_desktop_session()?;
    let user = query_session_text(session, WTSUserName)?;
    let domain = query_session_text(session, WTSDomainName)?;
    let sid = find_account_sid(&format!("{domain}\\{user}"))?;
    let roaming =
        match Key::open(HKEY_USERS, &format!(r"{sid}\Volatile Environment")).and_then(|key| key.text("APPDATA")) {
            Ok(path) => PathBuf::from(path),
            Err(_) => find_profile_dir(&sid)?.join(r"AppData\Roaming"),
        };
    Some(roaming.join(net::DATA_DIR_NAME).join("device.key"))
}

fn find_desktop_session() -> Option<u32> {
    let mut session = 0;
    // SAFETY: 只写入 session。
    let is_known = unsafe { ProcessIdToSessionId(std::process::id(), &mut session) }.is_ok();
    if is_known && session != 0 {
        return Some(session);
    }

    // SAFETY: 没有参数，没有用户登录时返回 u32::MAX。
    let console = unsafe { WTSGetActiveConsoleSessionId() };
    (console != u32::MAX).then_some(console)
}

fn query_session_text(session: u32, class: WTS_INFO_CLASS) -> Option<String> {
    let mut buffer = PWSTR::null();
    let mut size = 0;
    // SAFETY: 成功时 buffer 指向系统分配的以 0 结尾的字符串，读完后交还系统。
    let text = unsafe {
        WTSQuerySessionInformationW(Some(WTS_CURRENT_SERVER_HANDLE), session, class, &mut buffer, &mut size).ok()?;
        let text = buffer.to_string();
        WTSFreeMemory(buffer.0 as *mut c_void);
        text.ok()?
    };
    (!text.is_empty()).then_some(text)
}

fn find_account_sid(account: &str) -> Option<String> {
    let account = HSTRING::from(account);
    let mut sid = vec![0_u8; 256];
    let mut sid_size = sid.len() as u32;
    let mut domain = vec![0_u16; 256];
    let mut domain_size = domain.len() as u32;
    let mut usage = SID_NAME_USE::default();
    let mut text = PWSTR::null();
    let sid_pointer = PSID(sid.as_mut_ptr().cast());
    // SAFETY: 两个缓冲区的长度随调用传入，text 由系统分配，读完后释放。
    unsafe {
        let domain_pointer = Some(PWSTR(domain.as_mut_ptr()));
        LookupAccountNameW(
            None,
            &account,
            Some(sid_pointer),
            &mut sid_size,
            domain_pointer,
            &mut domain_size,
            &mut usage,
        )
        .ok()?;
        ConvertSidToStringSidW(sid_pointer, &mut text).ok()?;
        let result = text.to_string().ok();
        let _ = LocalFree(Some(HLOCAL(text.0.cast())));
        result
    }
}

fn find_profile_dir(sid: &str) -> Option<PathBuf> {
    let key = Key::open(HKEY_LOCAL_MACHINE, &format!(r"{PROFILE_LIST}\{sid}")).ok()?;
    key.text("ProfileImagePath").ok().map(PathBuf::from)
}

fn remove_everything(keep_data: bool) -> Result<()> {
    let dir = install::live_exe()?.parent().context("program directory")?.to_path_buf();
    let service_data = install::service_data_dir();
    install::uninstall(None, None)?;
    close_programs(&dir)?;
    install::remove_backup_key();

    let mut data_dirs: Vec<PathBuf> = service_data.into_iter().collect();
    for sid in Key::open(HKEY_LOCAL_MACHINE, PROFILE_LIST)?.subkeys() {
        install::remove_autostart_of(&sid);
        if let Some(profile) = find_profile_dir(&sid) {
            data_dirs.push(profile.join(r"AppData\Roaming").join(net::DATA_DIR_NAME));
            data_dirs.push(profile.join(r"AppData\Local").join(net::DATA_DIR_NAME));
        }
    }

    if keep_data {
        return Ok(());
    }

    for data_dir in data_dirs {
        remove_data_dir(&data_dir)?;
    }

    Ok(())
}

/// 删除一个用户的数据目录，只删除名称和本程序一致的目录。
fn remove_data_dir(dir: &Path) -> Result<()> {
    if dir.file_name().is_none_or(|name| name != net::DATA_DIR_NAME) {
        return Ok(());
    }

    let deadline = Instant::now() + FILE_RELEASE_LIMIT;
    loop {
        match std::fs::remove_dir_all(dir) {
            Ok(()) => {
                println!("  removed {}", dir.display());
                return Ok(());
            }
            Err(error) if error.kind() == ErrorKind::NotFound => return Ok(()),
            Err(error) if Instant::now() >= deadline => {
                return Err(error).with_context(|| format!("remove {}", dir.display()));
            }
            Err(_) => std::thread::sleep(FILE_RELEASE_INTERVAL),
        }
    }
}
