/*!
 * 导出诊断包：把设置、设备状态和运行日志去敏后存成一个文本文件，只保存在本机
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

mod redact;

use std::{
    fmt::Write as _,
    io::{Read, Seek, SeekFrom},
    path::{Path, PathBuf},
    time::SystemTime,
};

use anyhow::{Context, Result};

use self::redact::Redactor;
use super::backend::{Dev, Snap};
use crate::{
    assist::recent::Recent,
    i18n::tr,
    store::{relay_urls, write_atomic},
};

const FOLDER: &str = "diagnostics";
const FILE_PREFIX: &str = "DeskLink-";
/// 每个日志只取末尾这么多，够看最近几次连接
const MAX_LOG_BYTES: u64 = 1 << 20;
const MAX_LOG_FILES: usize = 16;

/// 诊断包要用到的内容，都还没有去敏。
pub struct Material {
    /// 数据目录，日志就在里面
    pub data_dir: PathBuf,
    pub snap: Snap,
    pub recents: Vec<Recent>,
    /// 用户检测过网络时的报告
    pub network_report: Option<String>,
    /// 后台服务的日志，普通用户不能直接读它的文件
    pub service_log: Option<String>,
}

struct LogText {
    name: String,
    text: String,
}

/// 生成诊断包，返回文件位置。
pub fn export(material: &Material) -> Result<PathBuf> {
    let logs = read_logs(&material.data_dir)?;
    let report = build_report(material, &logs);
    save_report(&material.data_dir.join(FOLDER), &report)
}

fn build_report(material: &Material, logs: &[LogText]) -> String {
    let mut raw = String::new();
    write_system(&mut raw);
    write_settings(&mut raw, &material.snap);
    write_devices(&mut raw, &material.snap);
    if let Some(report) = &material.network_report {
        write_section(&mut raw, "network check", report);
    }
    if let Some(log) = &material.service_log {
        write_section(&mut raw, "service: helper.log", log);
    }
    for log in logs {
        write_section(&mut raw, &log.name, &log.text);
    }
    let mut redactor = create_redactor(&material.snap, &material.recents);
    let intro = tr(
        "DeskLink 诊断包\n\
         文件里的 IP、设备 ID、电脑名、账号、验证码和密码已经去掉，相同的内容用同一个代号表示，例如 <设备-1>。\n\
         这个文件只保存在本机，DeskLink 不会上传。发给别人之前可以先打开看一遍。\n",
        "DeskLink diagnostics\n\
         IP addresses, device IDs, computer names, accounts, codes and passwords are removed; the same value always has \
         the same label, such as <设备-1>.\n\
         This file stays on this computer; DeskLink never uploads it. You can read it before you share it.\n",
    );
    format!("{intro}\n{}", redactor.redact(&raw))
}

fn create_redactor(snap: &Snap, recents: &[Recent]) -> Redactor {
    let mut redactor = Redactor::default();
    let own_names = [snap.name.clone(), snap.set_name.clone(), read_host_name()];
    redactor.add_this_computer(&snap.me, &own_names);
    if let Some(user) = read_user_name() {
        redactor.add_name(&user, "<用户>");
    }
    for device in &snap.devs {
        redactor.add_device(&device.id, &device.name);
    }
    for recent in recents {
        redactor.add_device(&recent.device, &recent.name);
    }
    // 正在控制本机的可能是没有保存过的电脑，只知道名字。
    for name in snap.hosting.iter().chain(&snap.asking) {
        redactor.add_name(name, "<对方电脑>");
    }
    for relay in &snap.relays {
        for url in relay_urls(&relay.url) {
            redactor.add_name(url.host_str().unwrap_or_default(), "<自建中转>");
        }
    }
    redactor.add_name(&snap.assist.code, "<验证码>");
    if let Some(tailscale) = &snap.tailscale {
        redactor.add_name(&tailscale.account, "<Tailscale 账号>");
    }
    redactor
}

fn write_section(output: &mut String, title: &str, text: &str) {
    let _ = writeln!(output, "\n######## {title}\n{}", text.trim_end());
}

fn write_system(output: &mut String) {
    let (year, month, day, hour, minute, second) = super::local_time();
    let text = format!(
        "version={}\nsystem={} {}\narch={}\ntime={year:04}-{month:02}-{day:02} {hour:02}:{minute:02}:{second:02}",
        crate::release::APP_VERSION,
        std::env::consts::OS,
        read_system_version(),
        std::env::consts::ARCH,
    );
    write_section(output, "system", &text);
}

fn write_settings(output: &mut String, snap: &Snap) {
    let mut text = String::new();
    let switches = [
        ("service", snap.service),
        ("allow_control", snap.allow_control),
        ("allow_commands", snap.allow_commands),
        ("allow_admin", snap.allow_admin),
        ("allow_assist", snap.assist.allowed),
        ("allow_password", snap.assist.allow_password),
        ("has_password", snap.assist.has_password),
        ("privacy_screen", snap.privacy_screen),
        ("boot_online", snap.boot),
        ("lock_control", snap.lock),
        ("keep_awake", snap.awake),
        ("wake_display", snap.wake_display_on_connect),
        ("public_nodes", snap.public),
        ("lan_visible", snap.lan),
        ("bypass_proxy", snap.bypass_proxy),
        ("host_only", snap.host_only),
        ("being_controlled", snap.hosting.is_some()),
    ];
    for (name, is_on) in switches {
        let _ = writeln!(text, "{name}={is_on}");
    }
    let _ = writeln!(text, "update={:?} {}", snap.update.phase, snap.update.problem);
    if let Some(tailscale) = &snap.tailscale {
        let _ = writeln!(
            text,
            "tailscale={} state={} address={} key_expiry={} problem={}",
            tailscale.on, tailscale.state, tailscale.address, tailscale.key_expiry, tailscale.problem
        );
    }
    for relay in &snap.relays {
        let _ = writeln!(text, "relay={} state={} rtt_ms={:?}", relay.url, relay.state, relay.rtt_ms);
    }
    write_section(output, "settings", &text);
}

fn write_devices(output: &mut String, snap: &Snap) {
    let mut text = String::new();
    for device in &snap.devs {
        let Dev { id, listed, auto, met, status, on_lan, platform, version, cause, .. } = device;
        let _ = writeln!(
            text,
            "{} status={status:?} cause={cause:?} on_lan={on_lan} met={met} listed={listed} auto={auto} \
             platform={platform} version={version}",
            id.fmt_short()
        );
    }
    write_section(output, "devices", &text);
}

/// 读取数据目录里最近写过的日志，新的在前。
fn read_logs(data_dir: &Path) -> Result<Vec<LogText>> {
    let mut files: Vec<(SystemTime, PathBuf)> = Vec::new();
    let entries = std::fs::read_dir(data_dir).with_context(|| data_dir.display().to_string())?;
    for entry in entries.flatten() {
        let path = entry.path();
        let Ok(metadata) = entry.metadata() else { continue };
        if metadata.is_file() && path.extension().is_some_and(|extension| extension == "log") {
            files.push((metadata.modified().unwrap_or(SystemTime::UNIX_EPOCH), path));
        }
    }
    files.sort_by_key(|(written_at, _)| std::cmp::Reverse(*written_at));
    files.truncate(MAX_LOG_FILES);

    let mut logs = Vec::new();
    for (_, path) in files {
        let name = path.file_name().unwrap_or_default().to_string_lossy().into_owned();
        // 一个日志读不出来不影响其他日志，原因写进诊断包。
        let text = read_tail(&path).unwrap_or_else(|error| format!("(unreadable: {error})"));
        logs.push(LogText { name, text });
    }
    Ok(logs)
}

fn read_tail(path: &Path) -> std::io::Result<String> {
    let mut file = std::fs::File::open(path)?;
    let length = file.metadata()?.len();
    let skipped = length.saturating_sub(MAX_LOG_BYTES);
    file.seek(SeekFrom::Start(skipped))?;
    let mut bytes = Vec::new();
    file.take(MAX_LOG_BYTES).read_to_end(&mut bytes)?;
    let text = String::from_utf8_lossy(&bytes);
    if skipped == 0 {
        return Ok(text.into_owned());
    }
    // 第一行可能从中间开始，地址只剩半截时认不出来，整行去掉。
    let whole = text.split_once('\n').map_or("", |(_, rest)| rest);
    Ok(format!("(first {skipped} bytes left out)\n{whole}"))
}

/// 保存诊断包，同时删掉以前导出的，避免越积越多。
fn save_report(folder: &Path, report: &str) -> Result<PathBuf> {
    std::fs::create_dir_all(folder).with_context(|| folder.display().to_string())?;
    for entry in std::fs::read_dir(folder)?.flatten() {
        let name = entry.file_name().to_string_lossy().into_owned();
        if name.starts_with(FILE_PREFIX) && name.ends_with(".txt") {
            let _ = std::fs::remove_file(entry.path());
        }
    }
    let (year, month, day, hour, minute, second) = super::local_time();
    let kind = tr("诊断包", "diagnostics");
    let name = format!("{FILE_PREFIX}{kind}-{year:04}{month:02}{day:02}-{hour:02}{minute:02}{second:02}.txt");
    let path = folder.join(name);
    // 记事本靠开头的 BOM 认出 UTF-8。
    write_atomic(&path, format!("\u{FEFF}{report}").as_bytes())?;
    Ok(path)
}

/// 在访达或资源管理器里打开所在文件夹并选中文件。
pub fn reveal(path: &Path) -> Result<()> {
    #[cfg(windows)]
    let child = {
        use std::os::windows::process::CommandExt;
        std::process::Command::new("explorer.exe").raw_arg(format!("/select,\"{}\"", path.display())).spawn()
    };
    #[cfg(not(windows))]
    let child = std::process::Command::new("/usr/bin/open").arg("-R").arg(path).spawn();
    let mut child = child.context("open the folder")?;
    std::thread::spawn(move || {
        let _ = child.wait();
    });
    Ok(())
}

#[cfg(windows)]
fn read_host_name() -> String {
    std::env::var("COMPUTERNAME").unwrap_or_default()
}

#[cfg(not(windows))]
fn read_host_name() -> String {
    crate::macsys::hostname()
}

fn read_user_name() -> Option<String> {
    std::env::var(if cfg!(windows) { "USERNAME" } else { "USER" }).ok()
}

#[cfg(windows)]
fn read_system_version() -> String {
    let path = r"SOFTWARE\Microsoft\Windows NT\CurrentVersion";
    let Ok(key) = crate::reg::Key::open(crate::reg::HKEY_LOCAL_MACHINE, path) else { return String::new() };
    let values = ["ProductName", "DisplayVersion", "CurrentBuildNumber"].map(|name| key.text(name).unwrap_or_default());
    values.join(" ")
}

#[cfg(not(windows))]
fn read_system_version() -> String {
    objc2_foundation::NSProcessInfo::processInfo().operatingSystemVersionString().to_string()
}

#[cfg(test)]
mod tests {
    use iroh::EndpointId;

    use super::*;
    use crate::lobby::backend::{Ask, Status};

    fn create_id(seed: u8) -> EndpointId {
        iroh::SecretKey::from_bytes(&[seed; 32]).public()
    }

    fn create_folder(name: &str) -> PathBuf {
        let folder = std::env::temp_dir().join(format!("desklink-diagnostics-{}-{name}", std::process::id()));
        let _ = std::fs::remove_dir_all(&folder);
        std::fs::create_dir_all(&folder).unwrap();
        folder
    }

    fn create_material(data_dir: &Path) -> Material {
        let mut snap = Snap { me: create_id(1).to_string(), name: "书房电脑".into(), ..Snap::default() };
        snap.assist.code = "K7WQ2MZX".into();
        snap.assist.id = "493 327 013".into();
        snap.devs.push(Dev {
            id: create_id(2),
            listed: true,
            auto: true,
            met: "lan".into(),
            status: Status::Offline,
            on_lan: false,
            name: "Office-PC".into(),
            ask: Ask::None,
            phone: false,
            platform: 0,
            form: 0,
            version: "1.3.6".into(),
            cause: None,
        });
        Material { data_dir: data_dir.to_owned(), snap, recents: Vec::new(), network_report: None, service_log: None }
    }

    #[test]
    fn the_exported_file_holds_no_private_value() {
        let folder = create_folder("export");
        let (own, other) = (create_id(1), create_id(2));
        let log = format!(
            "node: device id {own}\naddresses now: 203.0.113.9:47830, 192.168.1.20:47830\nmet {} via direct [2001:db8::9]:1\n\
             lobby: 「Office-PC」正在重启 K7WQ2MZX 493 327 013 书房电脑\n",
            other.fmt_short()
        );
        std::fs::write(folder.join("lobby.log"), &log).unwrap();
        std::fs::write(folder.join(format!("session-{}.log", other.fmt_short())), "connected in 90 ms\n").unwrap();
        std::fs::write(folder.join("device.key"), "SECRET-KEY-FILE").unwrap();

        let path = export(&create_material(&folder)).unwrap();
        let report = std::fs::read_to_string(&path).unwrap();
        for private in [
            &own.to_string()[..10],
            &other.to_string()[..10],
            "203.0.113.9",
            "192.168.1.20",
            "2001:db8",
            "Office-PC",
            "书房电脑",
            "K7WQ2MZX",
            "493 327 013",
            "SECRET-KEY-FILE",
        ] {
            assert!(!report.contains(private), "{private} is still in the report");
        }
        assert!(report.contains("node: device id <本机>"));
        assert!(report.contains("######## session-<设备-1>.log\nconnected in 90 ms"));
        assert!(report.contains("<设备-1> status=Offline"));
        std::fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn a_new_export_replaces_the_previous_one() {
        let folder = create_folder("replace");
        std::fs::write(folder.join("notes.txt"), "mine").unwrap();
        std::fs::write(folder.join("DeskLink-诊断包-20260101-000000.txt"), "old").unwrap();
        let path = save_report(&folder, "new").unwrap();
        let mut names = Vec::new();
        for entry in std::fs::read_dir(&folder).unwrap() {
            names.push(entry.unwrap().path());
        }
        names.sort();
        assert_eq!(names, [path, folder.join("notes.txt")]);
        std::fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn a_long_log_keeps_whole_lines_from_its_end() {
        let folder = create_folder("tail");
        let path = folder.join("lobby.log");
        let line = "0123456789 abcdef\n";
        std::fs::write(&path, line.repeat(MAX_LOG_BYTES as usize / line.len() + 100)).unwrap();
        let text = read_tail(&path).unwrap();
        assert!(text.starts_with("(first "));
        assert!(text.lines().skip(1).all(|kept| kept == line.trim_end()));
        std::fs::remove_dir_all(folder).unwrap();
    }
}
