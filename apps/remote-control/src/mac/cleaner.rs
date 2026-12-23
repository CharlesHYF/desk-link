/*!
 * 登记卸载清理程序：应用从 Mac 上删除后，由它清掉登录项、数据和授权记录
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    ffi::CStr,
    fs,
    os::unix::ffi::OsStrExt,
    path::{Path, PathBuf},
    process::{Command, Stdio},
};

use anyhow::{Context, Result, bail};

const LABEL: &str = "com.charleshyf.desklink.cleanup";

/// 清理程序在应用里的文件名。它要在应用删除之后运行，所以要复制到应用外面。
const PROGRAM: &str = "desklink-cleanup";

/// 定期检查的间隔，单位秒，用来应对系统没有通知文件变化的情况。
const CHECK_INTERVAL: u32 = 600;

/// 登记或更新清理程序，从安装磁盘或编译目录直接运行时跳过。
pub fn register() -> Result<()> {
    let program = std::env::current_exe()?;
    let Some(app) = find_installed_app(&program) else {
        return Ok(());
    };

    let home = crate::macsys::home_dir();
    if Some(&home) != find_account_home().as_ref() {
        return Ok(());
    }

    let source = program.with_file_name(PROGRAM);
    let folder = home.join("Library/Application Support").join(LABEL);
    let target = folder.join(PROGRAM);
    let plist = home.join("Library/LaunchAgents").join(format!("{LABEL}.plist"));
    let body = build_plist(&target, &app);
    let is_same_program = is_same_content(&source, &target)?;
    if is_same_program && fs::read_to_string(&plist).is_ok_and(|current| current == body) && is_loaded() {
        return Ok(());
    }

    fs::create_dir_all(&folder)?;
    if !is_same_program {
        // 清理程序可能正在运行，先写到旁边再改名。
        let staged = folder.join(format!("{PROGRAM}.new"));
        fs::copy(&source, &staged).with_context(|| format!("copy {}", source.display()))?;
        fs::rename(&staged, &target)?;
    }

    if let Some(agents) = plist.parent() {
        fs::create_dir_all(agents)?;
    }

    fs::write(&plist, body)?;
    let domain = build_domain();
    let _ = run_launchctl(&["bootout", &format!("{domain}/{LABEL}")]);
    if !run_launchctl(&["bootstrap", &domain, &plist.to_string_lossy()])? {
        bail!("launchctl bootstrap {} failed", plist.display());
    }

    Ok(())
}

/// 查找正在运行的应用包，只认 "应用程序" 目录里的。
fn find_installed_app(program: &Path) -> Option<PathBuf> {
    let app = program.parent()?.parent()?.parent()?;
    let folder = app.parent()?;
    let is_applications = folder.file_name().is_some_and(|name| name == "Applications");
    (app.extension().is_some_and(|extension| extension == "app") && is_applications).then(|| app.to_path_buf())
}

/// 获取当前账号的个人目录，测试时环境变量 HOME 会指向别处。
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

fn is_same_content(first: &Path, second: &Path) -> Result<bool> {
    let expected = fs::read(first).with_context(|| format!("read {}", first.display()))?;
    Ok(fs::read(second).is_ok_and(|current| current == expected))
}

fn build_domain() -> String {
    // SAFETY: 没有参数，也不会失败。
    format!("gui/{}", unsafe { libc::getuid() })
}

fn is_loaded() -> bool {
    run_launchctl(&["print", &format!("{}/{LABEL}", build_domain())]).unwrap_or(false)
}

fn run_launchctl(arguments: &[&str]) -> Result<bool> {
    let status = Command::new("/bin/launchctl")
        .args(arguments)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .context("run launchctl")?;
    Ok(status.success())
}

fn build_plist(program: &Path, app: &Path) -> String {
    let escape = |path: &Path| path.to_string_lossy().replace('&', "&amp;").replace('<', "&lt;").replace('>', "&gt;");
    let (program, app) = (escape(program), escape(app));
    format!(
        r#"<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>{LABEL}</string>
    <key>AssociatedBundleIdentifiers</key>
    <string>com.charleshyf.desklink</string>
    <key>ProgramArguments</key>
    <array>
        <string>{program}</string>
        <string>--app</string>
        <string>{app}</string>
    </array>
    <key>WatchPaths</key>
    <array>
        <string>{app}</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>StartInterval</key>
    <integer>{CHECK_INTERVAL}</integer>
    <key>ProcessType</key>
    <string>Background</string>
</dict>
</plist>
"#
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_an_app_in_applications_registers() {
        let find = |path: &str| find_installed_app(Path::new(path));
        let installed = "/Applications/DeskLink.app/Contents/MacOS/desklink";
        assert_eq!(find(installed), Some(PathBuf::from("/Applications/DeskLink.app")));
        assert!(find("/Users/someone/Applications/DeskLink.app/Contents/MacOS/desklink").is_some());
        assert_eq!(find("/Volumes/DeskLink/DeskLink.app/Contents/MacOS/desklink"), None);
        assert_eq!(find("/work/target/debug/desklink"), None);
    }

    #[test]
    fn plist_escapes_paths() {
        let text = build_plist(Path::new("/a & b/desklink-cleanup"), Path::new("/Applications/DeskLink.app"));
        assert!(text.contains("<string>/a &amp; b/desklink-cleanup</string>"));
    }
}
