/*!
 * Windows 防窥遮罩的动态效果：每个遮罩窗口一份画面，由定时器推进
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::{cell::RefCell, collections::HashMap, time::Instant};

use windows::Win32::{
    Foundation::{HWND, RECT},
    Graphics::Gdi::{
        BITMAPINFO, BITMAPINFOHEADER, DIB_RGB_COLORS, HDC, InvalidateRect, SRCCOPY, StretchDIBits,
    },
    UI::WindowsAndMessaging::GetClientRect,
};

use crate::privacy_look::{CoverArt, CoverLook, FRAMES_PER_SECOND};

pub(super) const TIMER_ID: usize = 2;
pub(super) const TIMER_MS: u32 = 1000 / FRAMES_PER_SECOND;

struct Artwork {
    look: CoverLook,
    started: Instant,
    canvases: HashMap<isize, CoverArt>,
}

thread_local! {
    static ARTWORK: RefCell<Option<Artwork>> = const { RefCell::new(None) };
}

/// 默认效果是纯黑，不需要画面和定时器。
pub(super) fn start(look: CoverLook) {
    let artwork = look.is_animated().then(|| Artwork { look, started: Instant::now(), canvases: HashMap::new() });
    ARTWORK.with(|cell| *cell.borrow_mut() = artwork);
}

pub(super) fn is_animated() -> bool {
    ARTWORK.with(|cell| cell.borrow().is_some())
}

/// 画出当前这一帧，没有动态效果或画不了时返回假，由调用方填黑。
pub(super) fn paint(window: HWND, target: HDC) -> bool {
    let mut area = RECT::default();
    // SAFETY: `window` 是正在处理消息的遮罩窗口。
    if unsafe { GetClientRect(window, &mut area) }.is_err() || area.right <= 0 || area.bottom <= 0 {
        return false;
    }
    ARTWORK.with(|cell| {
        let mut artwork = cell.borrow_mut();
        let Some(Artwork { look, started, canvases }) = artwork.as_mut() else { return false };
        let (width, height) = (area.right as u32, area.bottom as u32);
        let art = canvases.entry(window.0 as isize).or_insert_with(|| CoverArt::for_screen(*look, width, height));
        art.draw(started.elapsed().as_secs_f32());
        copy_to(target, art, height)
    })
}

/// 按整数倍放大，右边和下边超出窗口的部分由系统裁掉。
fn copy_to(target: HDC, art: &CoverArt, screen_height: u32) -> bool {
    let (width, height) = (art.width() as i32, art.height() as i32);
    let scale = CoverArt::scale_for(screen_height) as i32;
    let info = BITMAPINFO {
        bmiHeader: BITMAPINFOHEADER {
            biSize: size_of::<BITMAPINFOHEADER>() as u32,
            biWidth: width,
            // 高度写成负数表示从上往下排列
            biHeight: -height,
            biPlanes: 1,
            biBitCount: 32,
            ..Default::default()
        },
        ..Default::default()
    };
    // SAFETY: 像素数量等于宽乘高，和 `info` 写的一致，指针在调用期间有效。
    let copied = unsafe {
        StretchDIBits(
            target,
            0,
            0,
            width * scale,
            height * scale,
            0,
            0,
            width,
            height,
            Some(art.pixels().as_ptr().cast()),
            &info,
            DIB_RGB_COLORS,
            SRCCOPY,
        )
    };
    copied != 0
}

/// 定时器到时，让所有遮罩窗口重画。
pub(super) fn repaint(windows: &[HWND]) {
    for window in windows {
        // SAFETY: 窗口由本线程创建，已经销毁的句柄只会返回失败。
        let _ = unsafe { InvalidateRect(Some(*window), None, false) };
    }
}

/// 窗口销毁后不再保留它的画面。
pub(super) fn forget(window: HWND) {
    ARTWORK.with(|cell| {
        if let Some(artwork) = cell.borrow_mut().as_mut() {
            artwork.canvases.remove(&(window.0 as isize));
        }
    });
}
