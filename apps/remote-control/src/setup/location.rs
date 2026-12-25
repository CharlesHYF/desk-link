/*!
 * 检查安装位置的上级文件夹，普通用户能改名或替换它们时不能安装
 * 创建日期：2026-12-24
 * 修改日期：2026-12-25
 */

use std::{
    ffi::c_void,
    io::ErrorKind,
    os::windows::fs::MetadataExt,
    path::{Component, Path},
    ptr,
};

use anyhow::{Context, Result, bail};
use windows::{
    Win32::{
        Foundation::{GENERIC_ALL, HLOCAL, LocalFree},
        Security::{
            ACCESS_ALLOWED_ACE, ACE_HEADER, ACL,
            Authorization::{ConvertSidToStringSidW, GetNamedSecurityInfoW, SE_FILE_OBJECT},
            CONTAINER_INHERIT_ACE, DACL_SECURITY_INFORMATION, GetAce, INHERIT_ONLY_ACE, OWNER_SECURITY_INFORMATION,
            PSECURITY_DESCRIPTOR, PSID,
        },
        Storage::FileSystem::{DELETE, FILE_ATTRIBUTE_REPARSE_POINT, FILE_DELETE_CHILD, WRITE_DAC, WRITE_OWNER},
    },
    core::{HSTRING, PWSTR},
};

/// 允许访问的两种权限项，windows 库里的同名常量要多开一个功能才有。
const ALLOWED: u8 = 0;
const ALLOWED_WITH_CONDITION: u8 = 9;

/// 本来就能改动系统的身份：系统、管理员组、TrustedInstaller、文件夹的创建者和所有者。
/// 所有者单独检查，安装程序新建的文件夹归管理员组所有。
const TRUSTED: [&str; 5] = [
    "S-1-5-18",
    "S-1-5-32-544",
    "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464",
    "S-1-3-0",
    "S-1-3-4",
];

/// 有其中一项就能换掉里面的文件夹，或者给自己加上这样的权限。
const REPLACE_CHILD: u32 = FILE_DELETE_CHILD.0 | WRITE_DAC.0 | WRITE_OWNER.0 | GENERIC_ALL.0;

/// 权限列表里的一项。
struct Entry {
    account: String,
    rights: u32,
    flags: u32,
}

/// 一个文件夹的所有者和权限，没有权限列表时谁都能修改。
struct Access {
    owner: String,
    entries: Option<Vec<Entry>>,
}

impl Access {
    /// 除了管理员和系统，还有谁拥有 `rights` 中的一项。
    fn has_other_writer(&self, rights: u32, is_counted: impl Fn(&Entry) -> bool) -> bool {
        let Some(entries) = &self.entries else { return true };
        entries
            .iter()
            .any(|entry| is_counted(entry) && entry.rights & rights != 0 && !TRUSTED.contains(&entry.account.as_str()))
    }

    /// 普通用户能不能换掉这个文件夹里的内容，或者给它改名。磁盘根目录不能改名。
    fn is_replaceable(&self, is_root: bool) -> bool {
        let rights = if is_root { REPLACE_CHILD } else { REPLACE_CHILD | DELETE.0 };
        !TRUSTED.contains(&self.owner.as_str())
            || self.has_other_writer(rights, |entry| entry.flags & INHERIT_ONLY_ACE.0 == 0)
    }

    /// 在这里新建的文件夹会不会继承到能被普通用户改名的权限。
    fn makes_replaceable(&self) -> bool {
        self.has_other_writer(REPLACE_CHILD | DELETE.0, |entry| entry.flags & CONTAINER_INHERIT_ACE.0 != 0)
    }
}

/// 后台服务以系统权限运行，只有管理员和系统能改动它的路径时才能安装。
/// 程序所在的文件夹由安装程序设置权限，设好之前只检查它的各级上级文件夹。
pub(super) fn check_folders(dir: &Path, is_protected: bool) -> Result<()> {
    let mut is_missing = false;
    for folder in dir.ancestors().skip(usize::from(!is_protected)) {
        if !matches!(folder.components().next(), Some(Component::Prefix(_))) {
            bail!("{} is not a full path", dir.display());
        }

        match folder.symlink_metadata() {
            Err(error) if error.kind() == ErrorKind::NotFound => {
                is_missing = true;
                continue;
            }
            Err(error) => return Err(error).with_context(|| format!("read {}", folder.display())),
            Ok(found) if found.file_attributes() & FILE_ATTRIBUTE_REPARSE_POINT.0 != 0 => {
                bail!("{} is a link", folder.display());
            }
            Ok(_) => {}
        }

        let access = read_access(folder).with_context(|| format!("read the permissions of {}", folder.display()))?;
        let is_root = folder.parent().is_none();
        if access.is_replaceable(is_root) || (is_missing && access.makes_replaceable()) {
            bail!("other users can replace folders in {}", folder.display());
        }
        is_missing = false;
    }

    Ok(())
}

fn read_access(folder: &Path) -> Result<Access> {
    let name = HSTRING::from(folder.as_os_str());
    let wanted = OWNER_SECURITY_INFORMATION | DACL_SECURITY_INFORMATION;
    let mut owner = PSID::default();
    let mut list = ptr::null_mut();
    let mut descriptor = PSECURITY_DESCRIPTOR::default();
    // SAFETY: 输出参数都是本函数的变量，所有者和列表指向 descriptor，读完才释放它。
    unsafe {
        GetNamedSecurityInfoW(
            &name,
            SE_FILE_OBJECT,
            wanted,
            Some(&mut owner),
            None,
            Some(&mut list),
            None,
            &mut descriptor,
        )
        .ok()?;
        let access = copy_access(owner, list);
        let _ = LocalFree(Some(HLOCAL(descriptor.0)));
        access
    }
}

/// 把系统返回的所有者和权限列表复制出来，只取允许访问的项。
///
/// # Safety
/// `owner` 和 `list` 要指向同一个有效的安全描述符，`list` 可以为空。
unsafe fn copy_access(owner: PSID, list: *const ACL) -> Result<Access> {
    // SAFETY: 由调用方保证指针有效，GetAce 返回的项在列表的范围内。
    unsafe {
        let owner = describe_account(owner)?;
        if list.is_null() {
            return Ok(Access { owner, entries: None });
        }

        let mut entries = Vec::new();
        for index in 0..u32::from((*list).AceCount) {
            let mut found: *mut c_void = ptr::null_mut();
            GetAce(list, index, &mut found)?;
            let header = found.cast::<ACE_HEADER>().read();
            if !matches!(header.AceType, ALLOWED | ALLOWED_WITH_CONDITION) {
                continue;
            }

            let allowed = found.cast::<ACCESS_ALLOWED_ACE>();
            let account = PSID(ptr::addr_of_mut!((*allowed).SidStart).cast());
            entries.push(Entry {
                account: describe_account(account)?,
                rights: (*allowed).Mask,
                flags: u32::from(header.AceFlags),
            });
        }

        Ok(Access { owner, entries: Some(entries) })
    }
}

/// 把账号写成 "S-1-5-18" 这样的文字。
///
/// # Safety
/// `account` 要指向有效的 SID。
unsafe fn describe_account(account: PSID) -> Result<String> {
    let mut text = PWSTR::null();
    // SAFETY: 由调用方保证 SID 有效，返回的文字复制后释放。
    unsafe {
        ConvertSidToStringSidW(account, &mut text)?;
        let copied = text.to_string();
        let _ = LocalFree(Some(HLOCAL(text.0.cast())));
        Ok(copied?)
    }
}

#[cfg(test)]
mod tests {
    use windows::{
        Win32::Security::{
            Authorization::{ConvertStringSecurityDescriptorToSecurityDescriptorW, SDDL_REVISION_1},
            GetSecurityDescriptorDacl, GetSecurityDescriptorOwner,
        },
        core::BOOL,
    };

    use super::*;

    /// 从 SDDL（Windows 描述权限的文字格式）得到权限。
    fn parse_access(sddl: &str) -> Result<Access> {
        let mut descriptor = PSECURITY_DESCRIPTOR::default();
        let (mut owner, mut list) = (PSID::default(), ptr::null_mut());
        let (mut is_present, mut is_default) = (BOOL(0), BOOL(0));
        // SAFETY: 输出参数都是本函数的变量，读完才释放描述符。
        unsafe {
            let text = HSTRING::from(sddl);
            ConvertStringSecurityDescriptorToSecurityDescriptorW(&text, SDDL_REVISION_1, &mut descriptor, None)?;
            GetSecurityDescriptorOwner(descriptor, &mut owner, &mut is_default)?;
            GetSecurityDescriptorDacl(descriptor, &mut is_present, &mut list, &mut is_default)?;
            let access = copy_access(owner, list);
            let _ = LocalFree(Some(HLOCAL(descriptor.0)));
            access
        }
    }

    #[test]
    fn only_folders_others_cannot_replace_pass() -> Result<()> {
        // 依次是权限、作为磁盘根目录时能否被替换、作为普通文件夹时能否被替换
        for (sddl, as_root, as_folder) in [
            // 新格式化的磁盘根目录：登录用户有 "修改" 权限，包含删除自己，不含删除里面的内容
            ("O:BAD:(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1301bf;;;AU)(A;OICI;0x1200a9;;;BU)", false, true),
            // Program Files 的权限
            ("O:SYD:(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)(A;OICIIO;GA;;;CO)", false, false),
            // 所有人都有完全控制权
            ("O:BAD:(A;OICI;FA;;;WD)", true, true),
            // 普通用户拥有的文件夹，所有者随时能改权限
            ("O:BUD:(A;OICI;FA;;;BA)", true, true),
            // 权限只给里面的内容，文件夹自己不受影响
            ("O:BAD:(A;OICI;FA;;;BA)(A;OICIIO;FA;;;AU)", false, false),
        ] {
            let access = parse_access(sddl)?;
            assert_eq!((access.is_replaceable(true), access.is_replaceable(false)), (as_root, as_folder), "{sddl}");
        }
        Ok(())
    }

    #[test]
    fn new_folders_count_with_the_rights_they_inherit() -> Result<()> {
        assert!(parse_access("O:BAD:(A;OICI;FA;;;BA)(A;OICIIO;0x1301bf;;;AU)")?.makes_replaceable());
        assert!(!parse_access("O:BAD:(A;OICI;FA;;;BA)(A;;0x1301bf;;;AU)(A;OICIIO;GA;;;CO)")?.makes_replaceable());
        Ok(())
    }

    #[test]
    fn real_folders_are_judged_by_every_level() {
        for dir in [r"C:\DeskLink", r"C:\Program Files\DeskLink", r"C:\Program Files\desklink-new\sub\DeskLink"] {
            assert!(check_folders(Path::new(dir), false).is_ok(), "{dir}: {:?}", check_folders(Path::new(dir), false));
        }
        // 桌面归用户所有；C 盘下新建的文件夹会继承 "修改" 权限；"Documents and Settings" 是链接
        let desktop = std::env::var("USERPROFILE").map(|home| format!(r"{home}\Desktop\DeskLink")).unwrap_or_default();
        for dir in
            [desktop.as_str(), r"C:\desklink-new\DeskLink", r"C:\Documents and Settings\DeskLink", r"tools\DeskLink"]
        {
            assert!(check_folders(Path::new(dir), false).is_err(), "{dir}");
        }
        // 设好权限后连文件夹自己一起检查：用户自己的文件夹不行，不存在的也不行
        assert!(check_folders(Path::new(r"C:\Program Files"), true).is_ok());
        for dir in [desktop.trim_end_matches(r"\DeskLink"), r"C:\desklink-new"] {
            assert!(check_folders(Path::new(dir), true).is_err(), "{dir}");
        }
    }
}
