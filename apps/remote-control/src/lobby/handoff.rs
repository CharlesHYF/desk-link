//! Windows service updates run in the helper's desktop. The user's launcher
//! is independent of the helper; starting another copy merely wakes the old one.
use std::{
    os::windows::io::{AsRawHandle, FromRawHandle, OwnedHandle},
    path::Path,
    time::{Duration, Instant},
};

use anyhow::{Context, Result, ensure};
use windows::{
    Win32::{
        Foundation::{HANDLE, HWND, WAIT_OBJECT_0, WAIT_TIMEOUT},
        System::Threading::{OpenProcess, PROCESS_SYNCHRONIZE, WaitForSingleObject},
        UI::WindowsAndMessaging::{
            FindWindowExW, GetWindowThreadProcessId, IsWindowVisible, PostMessageW, SendMessageTimeoutW,
            SMTO_ABORTIFHUNG, SMTO_BLOCK, WM_CLOSE, WM_NULL,
        },
    },
    core::{PCWSTR, w},
};

use crate::{goaway, install};
#[cfg(not(test))]
use super::tray::CLASS as TRAY_CLASS;
#[cfg(test)]
const TRAY_CLASS: PCWSTR = w!("desklink-handoff-test-tray");
#[cfg(test)]
mod tests;

fn windows(class: PCWSTR, title: PCWSTR) -> impl Iterator<Item = (HWND, u32)> {
    let mut last = None;
    std::iter::from_fn(move || unsafe {
        let hwnd = FindWindowExW(None, last, class, title).ok()?;
        last = Some(hwnd);
        let mut pid = 0;
        GetWindowThreadProcessId(hwnd, Some(&mut pid));
        Some((hwnd, pid))
    })
}

fn window(pid: u32, class: PCWSTR, title: PCWSTR) -> Option<HWND> {
    windows(class, title).find_map(|(hwnd, owner)| (owner == pid).then_some(hwnd))
}

fn visible(pid: u32) -> Option<bool> {
    window(pid, PCWSTR::null(), w!("DeskLink")).map(|hwnd| unsafe { IsWindowVisible(hwnd).as_bool() })
}

fn ready(pid: u32, hidden: bool) -> bool {
    let Some(hwnd) = window(pid, PCWSTR::null(), w!("DeskLink")) else { return false };
    window(pid, TRAY_CLASS, PCWSTR::null()).is_some()
        && window(pid, goaway::WINDOW_CLASS, PCWSTR::null()).is_some()
        && unsafe {
            IsWindowVisible(hwnd).as_bool() != hidden
                && SendMessageTimeoutW(hwnd, WM_NULL, Default::default(), Default::default(),
                    SMTO_ABORTIFHUNG | SMTO_BLOCK, 250, None).0 != 0
        }
}

struct Lobby {
    pid: u32,
    // Pin the original process, not just its PID, across replacement and restart.
    process: OwnedHandle,
}

impl Lobby {
    fn open(pid: u32) -> Result<Self> {
        let handle = unsafe { OpenProcess(PROCESS_SYNCHRONIZE, false, pid)? };
        let process = unsafe { OwnedHandle::from_raw_handle(handle.0) };
        Ok(Self { pid, process })
    }

    fn running(&self) -> bool {
        unsafe { WaitForSingleObject(HANDLE(self.process.as_raw_handle()), 0) == WAIT_TIMEOUT }
    }
}

/// Match only this installation's tray on this desktop.
/// A service, helper or viewer sharing the same binary never owns a tray.
fn capture(target: &Path) -> Result<Option<Lobby>> {
    let mut lobby = None;
    for (_, pid) in windows(TRAY_CLASS, PCWSTR::null()) {
        let Some(image) = install::process_image_path(pid) else { continue };
        if !install::same_file(&image, target) { continue; }
        ensure!(lobby.is_none(), "multiple lobbies using this installation");
        lobby = Some(Lobby::open(pid)?);
    }
    Ok(lobby)
}

/// Ends the lobby running from `target` the way Windows would, before the
/// installer replaces its file. Some: there was one, and whether it only
/// showed its tray icon.
pub(crate) fn close(target: &Path) -> Result<Option<bool>> {
    let Some(old) = capture(target)? else { return Ok(None) };
    ensure!(old.running(), "the lobby already exited");
    let hidden = !visible(old.pid).context("the lobby window is unavailable")?;
    let exit = window(old.pid, goaway::WINDOW_CLASS, PCWSTR::null()).context("no lobby shutdown window")?;
    // WM_CLOSE on the *goaway* window runs goodbye(), not tray Quit (which
    // would stop the service). This also works on older versions.
    let mut owner = 0;
    unsafe { GetWindowThreadProcessId(exit, Some(&mut owner)); }
    ensure!(owner == old.pid && old.running() && window(owner, TRAY_CLASS, PCWSTR::null()).is_some(),
        "the lobby changed while it was closing");
    unsafe { PostMessageW(Some(exit), WM_CLOSE, Default::default(), Default::default())?; }
    let handle = HANDLE(old.process.as_raw_handle());
    ensure!(unsafe { WaitForSingleObject(handle, 5_000) } == WAIT_OBJECT_0, "the lobby did not exit");
    Ok(Some(hidden))
}

/// Opens the lobby in the console user's session and waits until it is there.
pub(crate) fn open(target: &Path, hidden: bool) -> Result<()> {
    let pid = install::spawn_in_active_console_user(target, hidden)?;
    wait_ready(pid, target, hidden)
}

fn wait_ready(pid: u32, target: &Path, hidden: bool) -> Result<()> {
    let lobby = Lobby::open(pid)?;
    ensure!(install::process_image_path(pid).is_some_and(|p| install::same_file(&p, target)), "lobby image mismatch");
    let deadline = Instant::now() + Duration::from_secs(8);
    loop {
        ensure!(lobby.running(), "the lobby exited before startup");
        if ready(pid, hidden) && lobby.running() { return Ok(()); }
        ensure!(Instant::now() < deadline, "the lobby did not become ready");
        std::thread::sleep(Duration::from_millis(100));
    }
}
