/*!
 * 保存和读取固定密码的核对依据，文件里没有密码原文
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::path::{Path, PathBuf};

use anyhow::{Context, Result};
use serde::{Deserialize, Serialize};

use super::secret::{KEY_BYTES, SALT_BYTES, SecretKind, Verifier};

const FORMAT_VERSION: u32 = 1;

#[derive(Serialize, Deserialize)]
struct Saved {
    version: u32,
    salt: [u8; SALT_BYTES],
    key: [u8; KEY_BYTES],
}

/// 获取与设备密钥同目录的文件路径。
pub fn password_path(device_key: &Path) -> PathBuf {
    device_key.with_file_name("assist-password.json")
}

/// 读取核对依据，文件不存在时返回 None。
pub fn load(path: &Path) -> Result<Option<Verifier>> {
    let text = match std::fs::read(path) {
        Ok(text) => text,
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error).with_context(|| format!("read {}", path.display())),
    };
    let saved: Saved = serde_json::from_slice(&text).with_context(|| format!("parse {}", path.display()))?;
    anyhow::ensure!(saved.version == FORMAT_VERSION, "unknown password file version {}", saved.version);
    Ok(Some(Verifier { kind: SecretKind::Password, salt: saved.salt, key: saved.key }))
}

/// 保存核对依据，只有当前账号能读。
pub fn save(path: &Path, verifier: &Verifier) -> Result<()> {
    let saved = Saved { version: FORMAT_VERSION, salt: verifier.salt, key: verifier.key };
    let mut options = std::fs::OpenOptions::new();
    options.write(true).create(true).truncate(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options.mode(0o600);
    }
    crate::store::write_atomic_with(path, &serde_json::to_vec(&saved)?, &options)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn saved_password_can_be_read_back() {
        let folder = std::env::temp_dir().join(format!("desklink-password-{}", std::process::id()));
        let path = password_path(&folder.join("device.key"));
        assert!(load(&path).unwrap().is_none());
        let verifier = Verifier::create(SecretKind::Password, "Home-pass1").unwrap();
        save(&path, &verifier).unwrap();
        assert!(load(&path).unwrap().is_some_and(|loaded| loaded == verifier));
        assert!(!std::fs::read_to_string(&path).unwrap().contains("Home-pass1"));
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert_eq!(std::fs::metadata(&path).unwrap().permissions().mode() & 0o777, 0o600);
        }
        std::fs::write(&path, "{}").unwrap();
        assert!(load(&path).is_err());
        std::fs::remove_dir_all(folder).unwrap();
    }
}
