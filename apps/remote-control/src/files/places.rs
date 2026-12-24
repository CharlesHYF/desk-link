/*!
 * 文件传输窗口位置菜单里的内容：各个磁盘和用户的常用文件夹
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::path::{Path, PathBuf};

use rc_proto::files::{Place, PlaceKind};

/// 本机的磁盘和当前用户的常用文件夹，不存在的文件夹不列出。
pub(crate) fn list(home: &Path) -> Vec<Place> {
    let folders = [
        (PlaceKind::Home, Some(home.to_owned())),
        (PlaceKind::Desktop, user_folder(home, PlaceKind::Desktop)),
        (PlaceKind::Documents, user_folder(home, PlaceKind::Documents)),
        (PlaceKind::Pictures, user_folder(home, PlaceKind::Pictures)),
        (PlaceKind::Videos, user_folder(home, PlaceKind::Videos)),
        (PlaceKind::Music, user_folder(home, PlaceKind::Music)),
        (PlaceKind::Downloads, user_folder(home, PlaceKind::Downloads)),
    ];
    let mut places = disks();
    for (kind, path) in folders {
        let Some(path) = path.filter(|path| std::fs::symlink_metadata(path).is_ok_and(|meta| meta.is_dir())) else {
            continue;
        };
        if let Ok(path) = path.into_os_string().into_string() {
            places.push(Place { kind, path, label: String::new() });
        }
    }
    places
}

#[cfg(unix)]
fn user_folder(home: &Path, kind: PlaceKind) -> Option<PathBuf> {
    let name = match kind {
        PlaceKind::Desktop => "Desktop",
        PlaceKind::Documents => "Documents",
        PlaceKind::Downloads => "Downloads",
        PlaceKind::Pictures => "Pictures",
        PlaceKind::Videos if cfg!(target_os = "macos") => "Movies",
        PlaceKind::Videos => "Videos",
        PlaceKind::Music => "Music",
        PlaceKind::Home | PlaceKind::Disk => return None,
    };
    Some(home.join(name))
}

/// 启动磁盘的名称取自 `/Volumes` 里指向 "/" 的链接，其他磁盘的名称就是文件夹名。
#[cfg(unix)]
fn disks() -> Vec<Place> {
    let mut startup = Place { kind: PlaceKind::Disk, path: "/".into(), label: String::new() };
    let mut others = Vec::new();
    for item in std::fs::read_dir("/Volumes").into_iter().flatten().flatten() {
        let Ok(label) = item.file_name().into_string() else { continue };
        let Ok(kind) = item.file_type() else { continue };
        if kind.is_dir() && !label.starts_with('.') {
            others.push(Place { kind: PlaceKind::Disk, path: format!("/Volumes/{label}"), label });
        } else if std::fs::read_link(item.path()).is_ok_and(|target| target == Path::new("/")) {
            startup.label = label;
        }
    }
    others.sort_by(|a, b| a.path.cmp(&b.path));
    others.insert(0, startup);
    others
}

/// 问系统要实际位置，桌面和文档可能在其他磁盘或 OneDrive 里。
#[cfg(windows)]
fn user_folder(_home: &Path, kind: PlaceKind) -> Option<PathBuf> {
    use std::{ffi::OsString, os::windows::ffi::OsStringExt};
    use windows::Win32::{
        Foundation::{CloseHandle, HANDLE},
        Security::{TOKEN_IMPERSONATE, TOKEN_QUERY},
        System::{
            Com::CoTaskMemFree,
            Threading::{GetCurrentThread, OpenThreadToken},
        },
        UI::Shell::{
            FOLDERID_Desktop, FOLDERID_Documents, FOLDERID_Downloads, FOLDERID_Music, FOLDERID_Pictures,
            FOLDERID_Videos, KF_FLAG_DONT_VERIFY, SHGetKnownFolderPath,
        },
    };
    let id = match kind {
        PlaceKind::Desktop => FOLDERID_Desktop,
        PlaceKind::Documents => FOLDERID_Documents,
        PlaceKind::Downloads => FOLDERID_Downloads,
        PlaceKind::Pictures => FOLDERID_Pictures,
        PlaceKind::Videos => FOLDERID_Videos,
        PlaceKind::Music => FOLDERID_Music,
        PlaceKind::Home | PlaceKind::Disk => return None,
    };
    // SAFETY: 令牌和返回的字符串都只在这里使用，用完后释放。
    unsafe {
        // 后台服务以登录用户的身份读文件，这时线程上有那个用户的令牌
        let mut token = HANDLE::default();
        let access = TOKEN_QUERY | TOKEN_IMPERSONATE;
        let is_user = OpenThreadToken(GetCurrentThread(), access, true, &mut token).is_ok();
        let found = SHGetKnownFolderPath(&id, KF_FLAG_DONT_VERIFY, is_user.then_some(token));
        if is_user {
            let _ = CloseHandle(token);
        }
        let text = found.ok()?;
        let path = PathBuf::from(OsString::from_wide(text.as_wide()));
        CoTaskMemFree(Some(text.0 as *const _));
        Some(path)
    }
}

/// 网络磁盘不读取名称，断开的网络磁盘会等很久。没有放光盘的光驱不列出。
#[cfg(windows)]
fn disks() -> Vec<Place> {
    use windows::{
        Win32::{
            Storage::FileSystem::{GetDriveTypeW, GetLogicalDrives, GetVolumeInformationW},
            System::Diagnostics::Debug::{SEM_FAILCRITICALERRORS, SetThreadErrorMode, THREAD_ERROR_MODE},
        },
        core::HSTRING,
    };
    /// `GetDriveTypeW` 对网络磁盘返回的值。
    const REMOTE: u32 = 4;
    let mut places = Vec::new();
    let mut previous = THREAD_ERROR_MODE::default();
    // SAFETY: 只查询盘符和名称，缓冲区的长度由切片给出。改过的错误提示方式在最后还原。
    unsafe {
        let _ = SetThreadErrorMode(SEM_FAILCRITICALERRORS, Some(&mut previous));
        let present = GetLogicalDrives();
        for index in (0..26u8).filter(|index| present >> index & 1 == 1) {
            let path = format!("{}:\\", char::from(b'A' + index));
            let root = HSTRING::from(&path);
            let mut label = String::new();
            if GetDriveTypeW(&root) != REMOTE {
                let mut name = [0u16; 261];
                if GetVolumeInformationW(&root, Some(&mut name), None, None, None, None).is_err() {
                    continue;
                }
                let end = name.iter().position(|unit| *unit == 0).unwrap_or(name.len());
                label = String::from_utf16_lossy(&name[..end]);
            }
            places.push(Place { kind: PlaceKind::Disk, path, label });
        }
        let _ = SetThreadErrorMode(previous, None);
    }
    places
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn places_start_with_disks_and_leave_out_missing_folders() -> anyhow::Result<()> {
        let home = std::env::temp_dir().join(format!("rc-places-{:032x}", crate::files::nonce()?));
        std::fs::create_dir_all(home.join("Desktop"))?;
        let places = list(&home);
        assert_eq!(places.first().map(|place| place.kind), Some(PlaceKind::Disk));
        let at_home = places.iter().find(|place| place.kind == PlaceKind::Home);
        assert_eq!(at_home.map(|place| Path::new(&place.path)), Some(home.as_path()));
        #[cfg(unix)]
        {
            let folders: Vec<_> = places.iter().skip_while(|place| place.kind == PlaceKind::Disk).collect();
            assert_eq!(folders.len(), 2, "{folders:?}");
        }
        std::fs::remove_dir_all(home)?;
        Ok(())
    }
}
