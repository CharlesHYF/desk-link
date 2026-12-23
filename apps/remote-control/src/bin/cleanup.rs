/*!
 * 应用从 Mac 上删除后，清理它留下的登录项、数据和授权记录
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

#[cfg(target_os = "macos")]
#[path = "cleanup/mac.rs"]
mod mac;

#[cfg(target_os = "macos")]
fn main() -> anyhow::Result<()> {
    mac::main()
}

#[cfg(not(target_os = "macos"))]
fn main() {
    eprintln!("desklink-cleanup: only used on macOS");
    std::process::exit(1);
}
