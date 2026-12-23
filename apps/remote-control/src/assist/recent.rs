/*!
 * 记录最近用验证码或固定密码连过的电脑，不含任何密码
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

use std::path::{Path, PathBuf};

use anyhow::{Context, Result};
use iroh::EndpointId;
use serde::{Deserialize, Serialize};

const FORMAT_VERSION: u32 = 1;
const MAX_RECENTS: usize = 10;

/// 一次成功连接留下的记录。
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Recent {
    pub device: EndpointId,
    pub name: String,
    pub platform: u8,
    pub form: u8,
    /// 上次连上的时间，Unix 秒
    pub seen_at: u64,
    /// 是否已保存固定密码，点一下就能直接连
    pub is_remembered: bool,
}

#[derive(Serialize, Deserialize)]
struct Saved {
    version: u32,
    recents: Vec<Recent>,
}

/// 最近连接的列表，新的在前。
pub struct RecentList {
    path: PathBuf,
    recents: Vec<Recent>,
}

impl RecentList {
    /// 读取与设备密钥同目录的记录，读不出来时从空列表开始。
    pub fn beside(device_key: &Path) -> RecentList {
        let path = device_key.with_file_name("assist-recent.json");
        let recents = load(&path).unwrap_or_else(|error| {
            crate::log!("assist: recent computers: {error:#}");
            Vec::new()
        });
        RecentList { path, recents }
    }

    pub fn items(&self) -> &[Recent] {
        &self.recents
    }

    /// 放到最前面，同一台电脑只留一条，超出数量时返回被挤掉的电脑。
    pub fn record(&mut self, recent: Recent) -> Result<Vec<EndpointId>> {
        self.recents.retain(|old| old.device != recent.device);
        self.recents.insert(0, recent);
        let mut dropped = Vec::new();
        for old in self.recents.drain(self.recents.len().min(MAX_RECENTS)..) {
            dropped.push(old.device);
        }
        self.store()?;
        Ok(dropped)
    }

    pub fn remove(&mut self, device: &EndpointId) -> Result<()> {
        self.recents.retain(|old| old.device != *device);
        self.store()
    }

    /// 更新是否记住了密码。
    pub fn set_remembered(&mut self, device: &EndpointId, is_remembered: bool) -> Result<()> {
        let Some(recent) = self.recents.iter_mut().find(|old| old.device == *device) else {
            return Ok(());
        };
        if recent.is_remembered == is_remembered {
            return Ok(());
        }
        recent.is_remembered = is_remembered;
        self.store()
    }

    fn store(&self) -> Result<()> {
        let saved = Saved { version: FORMAT_VERSION, recents: self.recents.clone() };
        crate::store::write_atomic_with(&self.path, &serde_json::to_vec(&saved)?, &super::private_file())
    }
}

fn load(path: &Path) -> Result<Vec<Recent>> {
    let text = match std::fs::read(path) {
        Ok(text) => text,
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => return Ok(Vec::new()),
        Err(error) => return Err(error).with_context(|| format!("read {}", path.display())),
    };
    let saved: Saved = serde_json::from_slice(&text).with_context(|| format!("parse {}", path.display()))?;
    anyhow::ensure!(saved.version == FORMAT_VERSION, "unknown recent list version {}", saved.version);
    Ok(saved.recents)
}

#[cfg(test)]
mod tests {
    use iroh::SecretKey;

    use super::*;

    fn create_recent(number: u8) -> Recent {
        Recent {
            device: SecretKey::from_bytes(&[number; 32]).public(),
            name: format!("PC {number}"),
            platform: 0,
            form: 1,
            seen_at: u64::from(number),
            is_remembered: false,
        }
    }

    #[test]
    fn newest_comes_first_and_the_oldest_is_dropped() {
        let folder = std::env::temp_dir().join(format!("desklink-recent-{}", std::process::id()));
        let key = folder.join("device.key");
        let mut list = RecentList::beside(&key);
        for number in 1..=10 {
            assert!(list.record(create_recent(number)).unwrap().is_empty());
        }
        assert!(list.record(create_recent(3)).unwrap().is_empty());
        assert_eq!(list.items().len(), MAX_RECENTS);
        assert_eq!(list.items()[0], create_recent(3));
        assert_eq!(list.record(create_recent(11)).unwrap(), [create_recent(1).device]);
        list.set_remembered(&create_recent(11).device, true).unwrap();
        list.remove(&create_recent(3).device).unwrap();
        let again = RecentList::beside(&key);
        assert_eq!(again.items(), list.items());
        assert!(again.items()[0].is_remembered);
        std::fs::write(&list.path, "{").unwrap();
        assert!(RecentList::beside(&key).items().is_empty());
        std::fs::remove_dir_all(folder).unwrap();
    }
}
