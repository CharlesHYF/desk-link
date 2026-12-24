//! Exercise real Windows image replacement and the existing graceful-shutdown
//! window without touching the installed service, user profile or production tray.
use super::*;
use std::{fs, os::windows::process::CommandExt, process::Command};
use windows::Win32::{
    Foundation::{LPARAM, LRESULT, WPARAM},
    System::LibraryLoader::GetModuleHandleW,
    UI::WindowsAndMessaging::{
        CreateWindowExW, DefWindowProcW, DispatchMessageW, MSG, PM_REMOVE, PeekMessageW, RegisterClassW,
        SW_SHOWNOACTIVATE, ShowWindow, WNDCLASSW, WS_EX_NOACTIVATE, WS_EX_TOOLWINDOW, WS_POPUP,
    },
};

#[test]
#[ignore = "child process for windows_lobby_update_handoff"]
fn lobby_child() {
    let hidden = std::env::var("RC_TEST_LOBBY_HIDDEN").unwrap() == "1";
    goaway::install(false);
    unsafe {
        let instance = GetModuleHandleW(None).unwrap();
        extern "system" fn wndproc(hwnd: HWND, msg: u32, wp: WPARAM, lp: LPARAM) -> LRESULT {
            unsafe { DefWindowProcW(hwnd, msg, wp, lp) }
        }
        let class = WNDCLASSW {
            hInstance: instance.into(), lpszClassName: TRAY_CLASS,
            lpfnWndProc: Some(wndproc), ..Default::default()
        };
        assert_ne!(RegisterClassW(&class), 0);
        let create = |class: PCWSTR, title: PCWSTR| {
            CreateWindowExW(
                WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW, class, title, WS_POPUP,
                -32000, -32000, 1, 1, None, None, Some(instance.into()), None,
            ).unwrap()
        };
        let _tray = create(TRAY_CLASS, w!(""));
        let main = create(w!("STATIC"), w!("DeskLink"));
        if !hidden { let _ = ShowWindow(main, SW_SHOWNOACTIVATE); }
        let deadline = Instant::now() + Duration::from_secs(25);
        while !goaway::requested() {
            assert!(Instant::now() < deadline, "fixture shutdown timeout");
            let mut msg = MSG::default();
            while PeekMessageW(&mut msg, None, 0, 0, PM_REMOVE).as_bool() { DispatchMessageW(&msg); }
            std::thread::sleep(Duration::from_millis(20));
        }
    }
}

#[test]
fn windows_lobby_update_handoff() -> Result<()> {
    let stamp = std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH)?.as_micros();
    let root = std::env::temp_dir().join(format!("rc-handoff-{}-{stamp}", std::process::id()));
    fs::create_dir(&root)?;
    let result = exercise(&root, false).and_then(|()| exercise(&root, true));
    // Windows may keep a just-exited image mapped briefly. Never reuse its path.
    let deadline = Instant::now() + Duration::from_secs(6);
    loop {
        match fs::remove_dir_all(&root) {
            Ok(()) => break,
            Err(e) if matches!(e.raw_os_error(), Some(5 | 32 | 33)) && Instant::now() < deadline => {
                std::thread::sleep(Duration::from_millis(150));
            }
            Err(e) => return result.and(Err(e).context("remove isolated lobby fixtures")),
        }
    }
    result
}

fn exercise(root: &Path, hidden: bool) -> Result<()> {
    let dir = root.join(if hidden { "tray" } else { "visible" });
    fs::create_dir(&dir)?;
    let target = dir.join("fixture.exe");
    let other = dir.join("other.exe");
    let exe = std::env::current_exe()?;
    fs::copy(&exe, &target).context("copy the fixture")?;
    fs::copy(&exe, &other).context("copy another fixture")?;
    let spawn = || {
        Command::new(&target)
            .args(["--exact", "lobby::handoff::tests::lobby_child", "--ignored"])
            .env("RC_TEST_LOBBY_HIDDEN", if hidden { "1" } else { "0" })
            .creation_flags(0x08000000) // CREATE_NO_WINDOW
            .spawn()
    };
    assert_eq!(close(&target)?, None);

    let mut child = spawn().context("start the lobby")?;
    wait_ready(child.id(), &target, hidden)?;
    // A lobby of another installation stays open.
    assert_eq!(close(&other)?, None);
    assert!(child.try_wait()?.is_none());
    assert_eq!(close(&target)?, Some(hidden));
    assert!(child.wait()?.success());

    // The file is free soon: the installer waits for that, replaces it and opens it again.
    crate::setup::wait_for_release(&target)?;
    fs::copy(&other, &target).context("replace the fixture")?;
    let mut next = spawn().context("start the lobby again")?;
    wait_ready(next.id(), &target, hidden)?;
    assert_eq!(close(&target)?, Some(hidden));
    assert!(next.wait()?.success());
    Ok(())
}
