/*!
 * 自己的设备远程锁屏、重启、关机，macOS 只支持锁屏
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use anyhow::Result;
#[cfg(target_os = "macos")]
use anyhow::bail;

use crate::i18n::tr;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum PowerAction {
    Lock,
    Restart,
    Shutdown,
}

impl PowerAction {
    pub fn parse(word: &str) -> Option<PowerAction> {
        [PowerAction::Lock, PowerAction::Restart, PowerAction::Shutdown]
            .into_iter()
            .find(|action| action.word() == word)
    }

    /// 协议里的写法，也用作日志内容。
    pub fn word(self) -> &'static str {
        match self {
            PowerAction::Lock => "lock",
            PowerAction::Restart => "restart",
            PowerAction::Shutdown => "shutdown",
        }
    }
}

/// 在本机执行，`requester` 是发起设备的名称，重启和关机前会显示给坐在电脑前的人。
pub fn run(action: PowerAction, requester: &str, is_service: bool) -> Result<()> {
    if action == PowerAction::Lock {
        anyhow::ensure!(
            crate::privacy::lock_computer(is_service),
            "{}",
            tr("没能锁屏", "The screen could not be locked")
        );
        return Ok(());
    }

    #[cfg(windows)]
    return windows_power::shut_down(action == PowerAction::Restart, requester);
    #[cfg(target_os = "macos")]
    {
        let _ = requester;
        bail!("{}", tr("macOS 设备只支持远程锁屏", "Only locking works on macOS devices"));
    }
}

#[cfg(windows)]
mod windows_power {
    use anyhow::{Context, Result, ensure};
    use windows::{
        Win32::{
            Foundation::{CloseHandle, ERROR_NOT_ALL_ASSIGNED, GetLastError, HANDLE},
            Security::{
                AdjustTokenPrivileges, LUID_AND_ATTRIBUTES, LookupPrivilegeValueW, SE_PRIVILEGE_ENABLED,
                SE_SHUTDOWN_NAME, TOKEN_ADJUST_PRIVILEGES, TOKEN_PRIVILEGES, TOKEN_QUERY,
            },
            System::{
                Shutdown::{
                    InitiateSystemShutdownExW, SHTDN_REASON_FLAG_PLANNED, SHTDN_REASON_MAJOR_OTHER,
                    SHTDN_REASON_MINOR_OTHER,
                },
                Threading::{GetCurrentProcess, OpenProcessToken},
            },
        },
        core::{HSTRING, PCWSTR},
    };

    use crate::i18n::is_en;

    /// 留出时间把结果发回控制端，也让坐在电脑前的人看到提示。
    const DELAY_SECONDS: u32 = 5;

    pub(super) fn shut_down(is_restart: bool, requester: &str) -> Result<()> {
        enable_shutdown_privilege()?;
        let text = match (is_restart, is_en()) {
            (true, false) => format!("{requester} 通过 DeskLink 重启这台电脑"),
            (false, false) => format!("{requester} 通过 DeskLink 关闭这台电脑"),
            (true, true) => format!("{requester} is restarting this computer with DeskLink"),
            (false, true) => format!("{requester} is shutting down this computer with DeskLink"),
        };
        let message = HSTRING::from(text);
        let reason = SHTDN_REASON_MAJOR_OTHER | SHTDN_REASON_MINOR_OTHER | SHTDN_REASON_FLAG_PLANNED;
        // SAFETY: message 在调用期间有效，系统会复制一份。
        unsafe { InitiateSystemShutdownExW(PCWSTR::null(), &message, DELAY_SECONDS, true, is_restart, reason) }
            .context("InitiateSystemShutdownExW")
    }

    fn enable_shutdown_privilege() -> Result<()> {
        // SAFETY: 句柄在同一个函数里打开和关闭，结构体在调用期间有效。
        unsafe {
            let mut token = HANDLE::default();
            OpenProcessToken(GetCurrentProcess(), TOKEN_ADJUST_PRIVILEGES | TOKEN_QUERY, &mut token)?;
            let mut privileges = TOKEN_PRIVILEGES {
                PrivilegeCount: 1,
                Privileges: [LUID_AND_ATTRIBUTES { Attributes: SE_PRIVILEGE_ENABLED, ..Default::default() }],
            };
            let result = LookupPrivilegeValueW(PCWSTR::null(), SE_SHUTDOWN_NAME, &mut privileges.Privileges[0].Luid)
                .and_then(|()| AdjustTokenPrivileges(token, false, Some(&privileges), 0, None, None));
            // 权限没给全时函数仍算成功，要看错误码。
            let has_all = GetLastError() != ERROR_NOT_ALL_ASSIGNED;
            let _ = CloseHandle(token);
            result.context("AdjustTokenPrivileges")?;
            ensure!(has_all, "this account may not shut down the computer");
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_known_words_become_actions() {
        for action in [PowerAction::Lock, PowerAction::Restart, PowerAction::Shutdown] {
            assert_eq!(PowerAction::parse(action.word()), Some(action));
        }
        for word in ["", "LOCK", "restart ", "sleep"] {
            assert_eq!(PowerAction::parse(word), None);
        }
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn a_mac_refuses_to_restart_or_shut_down() {
        for action in [PowerAction::Restart, PowerAction::Shutdown] {
            assert!(run(action, "test", false).is_err());
        }
    }
}
