/*!
 * 判断应用是否真的被删除，确认后依次清理，由登录代理 desklink-cleanup 启动
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    ffi::CString,
    fs,
    io::ErrorKind,
    os::unix::ffi::OsStrExt,
    path::{Path, PathBuf},
    process::{Command, Stdio},
    time::Duration,
};

use anyhow::{Context, Result, bail};

const BUNDLE_ID: &str = "com.charleshyf.desklink";

/// 发现应用不见之后再等这么久，期间放回原处就什么都不删。
const PUT_BACK_WAIT: Duration = Duration::from_secs(60);

const LSREGISTER: &str =
    "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister";

struct Options {
    app: PathBuf,
    home: PathBuf,
    bundle_id: String,
    wait: Duration,
}

pub fn main() -> Result<()> {
    let options = parse_options(std::env::args().skip(1))?;
    if is_installed(&options.app) {
        return Ok(());
    }

    std::thread::sleep(options.wait);
    // 应用只是换了位置时，从新位置打开就会更新登录项，数据要留着。
    if is_installed(&options.app) || has_other_copy(&options.bundle_id)? {
        return Ok(());
    }

    remove_everything(&options);
    Ok(())
}

/// 解析命令行，除应用路径外的参数只有测试会传。
fn parse_options(mut arguments: impl Iterator<Item = String>) -> Result<Options> {
    let home = std::env::var_os("HOME").map(PathBuf::from).context("HOME is not set")?;
    let mut options = Options { app: PathBuf::new(), home, bundle_id: BUNDLE_ID.to_owned(), wait: PUT_BACK_WAIT };
    while let Some(name) = arguments.next() {
        let value = arguments.next().with_context(|| format!("{name} needs a value"))?;
        match name.as_str() {
            "--app" => options.app = PathBuf::from(value),
            "--home" => options.home = PathBuf::from(value),
            "--bundle-id" => options.bundle_id = value,
            "--wait" => options.wait = Duration::from_secs(value.parse()?),
            _ => bail!("unknown argument {name}"),
        }
    }

    let is_app = options.app.is_absolute() && options.app.extension().is_some_and(|extension| extension == "app");
    if !is_app || !options.home.is_absolute() || options.bundle_id.is_empty() || options.bundle_id.contains('/') {
        bail!("--app must be the absolute path of an app");
    }

    Ok(options)
}

fn is_installed(app: &Path) -> bool {
    app.join("Contents/Info.plist").exists()
}

/// 查找废纸篓和安装磁盘之外有没有同一个应用。
fn has_other_copy(bundle_id: &str) -> Result<bool> {
    let query = format!("kMDItemCFBundleIdentifier == '{bundle_id}'");
    let output = Command::new("/usr/bin/mdfind").arg(query).stderr(Stdio::null()).output().context("run mdfind")?;
    for line in String::from_utf8_lossy(&output.stdout).lines() {
        let path = Path::new(line);
        if is_installed(path) && !is_in_trash(path) && !is_read_only(path) {
            println!("still installed at {line}");
            return Ok(true);
        }
    }

    Ok(false)
}

fn is_in_trash(path: &Path) -> bool {
    path.components().any(|part| part.as_os_str() == ".Trash" || part.as_os_str() == ".Trashes")
}

/// 判断路径所在的磁盘是否只读，打开的安装磁盘就是只读的。
fn is_read_only(path: &Path) -> bool {
    let Ok(text) = CString::new(path.as_os_str().as_bytes()) else {
        return false;
    };

    let mut info = std::mem::MaybeUninit::<libc::statfs>::uninit();
    // SAFETY: text 以 0 结尾，返回 0 时 info 已由系统写满。
    unsafe {
        libc::statfs(text.as_ptr(), info.as_mut_ptr()) == 0 && info.assume_init().f_flags & libc::MNT_RDONLY as u32 != 0
    }
}

/// 依次清理，某一项失败时记录下来并继续。
fn remove_everything(options: &Options) {
    let library = options.home.join("Library");
    let agents = library.join("LaunchAgents");
    let own_dir = library.join("Application Support").join(format!("{}.cleanup", options.bundle_id));
    let id = &options.bundle_id;

    report("stop the lobby", stop_agent(&format!("{id}.lobby")));
    report("close the programs", close_programs(&options.app));
    report("forget the permissions", reset_permissions(id, &own_dir));
    report("delete the settings", run_quietly("/usr/bin/defaults", &["delete", id]));

    for path in [
        agents.join(format!("{id}.lobby.plist")),
        library.join("Application Support").join(id),
        library.join("Caches").join(id),
        library.join("HTTPStorages").join(id),
        library.join("Preferences").join(format!("{id}.plist")),
        library.join("Saved Application State").join(format!("{id}.savedState")),
        agents.join(format!("{id}.cleanup.plist")),
        own_dir,
    ] {
        report(&format!("remove {}", path.display()), remove_path(&path));
    }

    // 停止自己的登录代理会结束本进程，所以放在最后。
    report("stop this agent", stop_agent(&format!("{id}.cleanup")));
}

fn report(step: &str, result: Result<()>) {
    match result {
        Ok(()) => println!("{step}: ok"),
        Err(error) => println!("{step}: {error:#}"),
    }
}

fn run_quietly(program: &str, arguments: &[&str]) -> Result<()> {
    let status = Command::new(program).args(arguments).stdout(Stdio::null()).stderr(Stdio::null()).status()?;
    if !status.success() {
        bail!("{program} {status}");
    }

    Ok(())
}

fn stop_agent(label: &str) -> Result<()> {
    // SAFETY: 没有参数，也不会失败。
    let user = unsafe { libc::getuid() };
    run_quietly("/bin/launchctl", &["bootout", &format!("gui/{user}/{label}")])
}

fn close_programs(app: &Path) -> Result<()> {
    let mut pattern = String::from("^");
    for letter in app.join("Contents/MacOS/").to_string_lossy().chars() {
        if r".[]{}()\*+?^$|".contains(letter) {
            pattern.push('\\');
        }
        pattern.push(letter);
    }

    // 退出码 1 表示没有正在运行的程序。
    let status = Command::new("/usr/bin/pkill").args(["-f", &pattern]).status()?;
    if !matches!(status.code(), Some(0 | 1)) {
        bail!("pkill {status}");
    }

    Ok(())
}

/// 清除授权记录。tccutil 要求系统里还有这个标识的应用，所以临时登记一个空的应用。
fn reset_permissions(bundle_id: &str, folder: &Path) -> Result<()> {
    let app = folder.join("Placeholder.app");
    let programs = app.join("Contents/MacOS");
    fs::create_dir_all(&programs)?;
    fs::copy("/usr/bin/true", programs.join("placeholder"))?;
    fs::write(app.join("Contents/Info.plist"), build_placeholder_plist(bundle_id))?;
    let app_text = app.to_string_lossy();
    run_quietly(LSREGISTER, &["-f", &app_text])?;
    let result = run_quietly("/usr/bin/tccutil", &["reset", "All", bundle_id]);
    let _ = run_quietly(LSREGISTER, &["-u", &app_text]);
    fs::remove_dir_all(&app)?;
    result
}

fn build_placeholder_plist(bundle_id: &str) -> String {
    format!(
        r#"<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleIdentifier</key>
    <string>{bundle_id}</string>
    <key>CFBundleExecutable</key>
    <string>placeholder</string>
    <key>CFBundlePackageType</key>
    <string>APPL</string>
    <key>CFBundleVersion</key>
    <string>1</string>
</dict>
</plist>
"#
    )
}

fn remove_path(path: &Path) -> Result<()> {
    let result = match fs::symlink_metadata(path) {
        Ok(info) if info.is_dir() => fs::remove_dir_all(path),
        Ok(_) => fs::remove_file(path),
        Err(error) => Err(error),
    };
    match result {
        Err(error) if error.kind() != ErrorKind::NotFound => Err(error.into()),
        _ => Ok(()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn parse(arguments: &[&str]) -> Result<Options> {
        parse_options(arguments.iter().map(|argument| argument.to_string()))
    }

    #[test]
    fn requires_an_absolute_app_path() {
        assert!(parse(&["--app", "/Applications/DeskLink.app"]).is_ok());
        for wrong in ["DeskLink.app", "/Applications", "/"] {
            assert!(parse(&["--app", wrong]).is_err(), "{wrong}");
        }
        assert!(parse(&[]).is_err());
        assert!(parse(&["--app", "/Applications/DeskLink.app", "--bundle-id", "../x"]).is_err());
    }

    #[test]
    fn copies_in_the_trash_do_not_count() {
        assert!(is_in_trash(Path::new("/Users/someone/.Trash/DeskLink.app")));
        assert!(is_in_trash(Path::new("/Volumes/Disk/.Trashes/501/DeskLink.app")));
        assert!(!is_in_trash(Path::new("/Applications/DeskLink.app")));
    }

    #[test]
    fn removing_a_missing_path_is_fine() {
        assert!(remove_path(Path::new("/nonexistent/desklink")).is_ok());
    }
}
