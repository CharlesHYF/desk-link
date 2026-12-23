/*!
 * 远程协助的验证码与固定密码：生成、核对、限次和分享文字
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

pub mod exchange;
pub mod find_id;
pub mod limiter;
pub mod password_file;
#[cfg(feature = "desktop")]
pub mod recent;
pub mod secret;
pub mod share;
#[cfg(feature = "desktop")]
pub mod vault;

/// 密码不对时回答的开头，首页据此不再使用记住的密码。
pub const WRONG_SECRET: &str = "wrong-secret: ";

/// 新建或覆盖文件的方式，只有当前账号能读。
fn private_file() -> std::fs::OpenOptions {
    let mut options = std::fs::OpenOptions::new();
    options.write(true).create(true).truncate(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options.mode(0o600);
    }
    options
}
