/*!
 * 加密保存用户选择记住的固定密码，每台电脑一条
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::{
    collections::BTreeMap,
    path::{Path, PathBuf},
};

use anyhow::{Context, Result};
use iroh::EndpointId;
use serde::{Deserialize, Serialize};

const FORMAT_VERSION: u32 = 1;

#[derive(Serialize, Deserialize)]
struct Saved {
    version: u32,
    passwords: BTreeMap<String, Vec<u8>>,
}

/// 与设备密钥放在同一目录的密码文件。
pub struct Vault {
    path: PathBuf,
    device_key: PathBuf,
}

impl Vault {
    pub fn beside(device_key: &Path) -> Vault {
        Vault { path: device_key.with_file_name("assist-remembered.json"), device_key: device_key.to_path_buf() }
    }

    /// 读取记住的密码，没有保存过时返回 None。
    pub fn read(&self, device: &EndpointId) -> Result<Option<String>> {
        let saved = self.load()?;
        let Some(sealed) = saved.passwords.get(&device.to_string()) else {
            return Ok(None);
        };
        let plain = cipher::open(&self.device_key, device.as_bytes(), sealed)?;
        Ok(Some(String::from_utf8(plain).context("remembered password is not text")?))
    }

    pub fn save(&self, device: &EndpointId, password: &str) -> Result<()> {
        let sealed = cipher::seal(&self.device_key, device.as_bytes(), password.as_bytes())?;
        let mut saved = self.load()?;
        saved.passwords.insert(device.to_string(), sealed);
        self.store(&saved)
    }

    pub fn remove(&self, device: &EndpointId) -> Result<()> {
        let mut saved = self.load()?;
        if saved.passwords.remove(&device.to_string()).is_none() {
            return Ok(());
        }
        self.store(&saved)
    }

    fn load(&self) -> Result<Saved> {
        let text = match std::fs::read(&self.path) {
            Ok(text) => text,
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => {
                return Ok(Saved { version: FORMAT_VERSION, passwords: BTreeMap::new() });
            }
            Err(error) => return Err(error).with_context(|| format!("read {}", self.path.display())),
        };
        let saved: Saved = serde_json::from_slice(&text).with_context(|| format!("parse {}", self.path.display()))?;
        anyhow::ensure!(saved.version == FORMAT_VERSION, "unknown password file version {}", saved.version);
        Ok(saved)
    }

    fn store(&self, saved: &Saved) -> Result<()> {
        crate::store::write_atomic_with(&self.path, &serde_json::to_vec(saved)?, &super::private_file())
    }
}

/// macOS 与 Linux：用设备密钥文件算出加密密钥，密钥文件只有当前账号能读。
#[cfg(not(windows))]
mod cipher {
    use std::path::Path;

    use aes_gcm::{
        Aes256Gcm, KeyInit, Nonce,
        aead::{Aead, Payload},
    };
    use anyhow::{Context, Result, anyhow};

    const NONCE_BYTES: usize = 12;
    const KEY_PURPOSE: &str = "desklink 2026-12-23 remembered assist passwords";

    fn create_cipher(device_key: &Path) -> Result<Aes256Gcm> {
        let secret = std::fs::read(device_key).with_context(|| format!("read {}", device_key.display()))?;
        anyhow::ensure!(!secret.is_empty(), "the device key is empty");
        Ok(Aes256Gcm::new(&blake3::derive_key(KEY_PURPOSE, &secret).into()))
    }

    /// 加密，结果开头是随机数；`owner` 一起参与校验，防止把一台电脑的密码换给另一台。
    pub fn seal(device_key: &Path, owner: &[u8], plain: &[u8]) -> Result<Vec<u8>> {
        let mut nonce = [0u8; NONCE_BYTES];
        getrandom::fill(&mut nonce).map_err(|error| anyhow!("random: {error}"))?;
        let sealed = create_cipher(device_key)?
            .encrypt(Nonce::from_slice(&nonce), Payload { msg: plain, aad: owner })
            .map_err(|_| anyhow!("could not encrypt the password"))?;
        let mut output = nonce.to_vec();
        output.extend(sealed);
        Ok(output)
    }

    pub fn open(device_key: &Path, owner: &[u8], sealed: &[u8]) -> Result<Vec<u8>> {
        anyhow::ensure!(sealed.len() > NONCE_BYTES, "remembered password is damaged");
        let (nonce, body) = sealed.split_at(NONCE_BYTES);
        create_cipher(device_key)?
            .decrypt(Nonce::from_slice(nonce), Payload { msg: body, aad: owner })
            .map_err(|_| anyhow!("remembered password is damaged or belongs to another key"))
    }
}

/// Windows：用系统的数据保护接口加密，只有当前 Windows 账号能解开。
#[cfg(windows)]
mod cipher {
    use std::path::Path;

    use anyhow::{Context, Result};
    use windows::{
        Win32::{
            Foundation::{HLOCAL, LocalFree},
            Security::Cryptography::{
                CRYPT_INTEGER_BLOB, CRYPTPROTECT_UI_FORBIDDEN, CryptProtectData, CryptUnprotectData,
            },
        },
        core::PCWSTR,
    };

    fn wrap(bytes: &[u8]) -> CRYPT_INTEGER_BLOB {
        CRYPT_INTEGER_BLOB { cbData: bytes.len() as u32, pbData: bytes.as_ptr().cast_mut() }
    }

    /// 复制系统分配的结果并释放它。
    fn take(blob: CRYPT_INTEGER_BLOB) -> Vec<u8> {
        // SAFETY: 调用成功后 pbData 指向 cbData 个字节，由系统用 LocalAlloc 分配，这里只释放一次。
        unsafe {
            let bytes = std::slice::from_raw_parts(blob.pbData, blob.cbData as usize).to_vec();
            let _ = LocalFree(Some(HLOCAL(blob.pbData.cast())));
            bytes
        }
    }

    pub fn seal(_device_key: &Path, owner: &[u8], plain: &[u8]) -> Result<Vec<u8>> {
        let (input, extra, mut output) = (wrap(plain), wrap(owner), CRYPT_INTEGER_BLOB::default());
        // SAFETY: 三个结构都指向调用期间有效的内存，输出由系统分配。
        unsafe {
            CryptProtectData(&input, PCWSTR::null(), Some(&extra), None, None, CRYPTPROTECT_UI_FORBIDDEN, &mut output)
        }
        .context("could not encrypt the password")?;
        Ok(take(output))
    }

    pub fn open(_device_key: &Path, owner: &[u8], sealed: &[u8]) -> Result<Vec<u8>> {
        let (input, extra, mut output) = (wrap(sealed), wrap(owner), CRYPT_INTEGER_BLOB::default());
        // SAFETY: 三个结构都指向调用期间有效的内存，输出由系统分配。
        unsafe { CryptUnprotectData(&input, None, Some(&extra), None, None, CRYPTPROTECT_UI_FORBIDDEN, &mut output) }
            .context("could not decrypt the remembered password")?;
        Ok(take(output))
    }
}

#[cfg(test)]
mod tests {
    use iroh::SecretKey;

    use super::*;

    fn create_folder(name: &str) -> PathBuf {
        let folder = std::env::temp_dir().join(format!("desklink-vault-{name}-{}", std::process::id()));
        std::fs::create_dir_all(&folder).unwrap();
        std::fs::write(folder.join("device.key"), [7u8; 32]).unwrap();
        folder
    }

    #[test]
    fn remembered_password_is_encrypted_and_can_be_removed() {
        let folder = create_folder("save");
        let vault = Vault::beside(&folder.join("device.key"));
        let (home, office) = (SecretKey::from_bytes(&[1; 32]).public(), SecretKey::from_bytes(&[2; 32]).public());
        assert_eq!(vault.read(&home).unwrap(), None);
        vault.save(&home, "Home-pass1").unwrap();
        vault.save(&office, "Office-pass2").unwrap();
        assert_eq!(vault.read(&home).unwrap().as_deref(), Some("Home-pass1"));
        assert_eq!(vault.read(&office).unwrap().as_deref(), Some("Office-pass2"));
        let text = std::fs::read_to_string(&vault.path).unwrap();
        assert!(!text.contains("Home-pass1") && !text.contains("Office-pass2"));
        vault.remove(&home).unwrap();
        assert_eq!(vault.read(&home).unwrap(), None);
        assert_eq!(vault.read(&office).unwrap().as_deref(), Some("Office-pass2"));
        std::fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn password_of_one_computer_does_not_open_for_another() {
        let folder = create_folder("swap");
        let vault = Vault::beside(&folder.join("device.key"));
        let (home, office) = (SecretKey::from_bytes(&[1; 32]).public(), SecretKey::from_bytes(&[2; 32]).public());
        vault.save(&home, "Home-pass1").unwrap();
        let mut saved = vault.load().unwrap();
        let moved = saved.passwords.remove(&home.to_string()).unwrap();
        saved.passwords.insert(office.to_string(), moved);
        vault.store(&saved).unwrap();
        assert!(vault.read(&office).is_err());
        std::fs::remove_dir_all(folder).unwrap();
    }

    #[cfg(not(windows))]
    #[test]
    fn password_does_not_open_with_another_device_key() {
        let folder = create_folder("key");
        let vault = Vault::beside(&folder.join("device.key"));
        let home = SecretKey::from_bytes(&[1; 32]).public();
        vault.save(&home, "Home-pass1").unwrap();
        std::fs::write(folder.join("device.key"), [8u8; 32]).unwrap();
        assert!(vault.read(&home).is_err());
        std::fs::remove_dir_all(folder).unwrap();
    }
}
