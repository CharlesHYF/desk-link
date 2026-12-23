//! macOS viewer: decodes the host's frames with VideoToolbox and hands the
//! pictures to the session window (`macviewer`). A child of `view`, so it
//! shares the session state (`Shared`) with the Windows render loop.

use std::{
    path::Path,
    sync::{Arc, atomic::Ordering},
    time::{Duration, Instant},
};

use anyhow::{Result, bail};
use objc2::rc::autoreleasepool;

use super::{Shared, maybe_request_key};
use crate::{
    log,
    macdecode::Picture,
    macmedia::{
        CVPixelBufferGetBaseAddress, CVPixelBufferGetBytesPerRow, CVPixelBufferGetHeight, CVPixelBufferGetWidth,
        CVPixelBufferLockBaseAddress, CVPixelBufferUnlockBaseAddress, Cf, VTIsHardwareDecodeSupported,
        kCMVideoCodecType_HEVC,
    },
    macviewer::{Handle, ShowResult},
    proto::CAN_HEVC,
    video_rx::{Delivered, FrameQueue},
};

/// What this Mac decodes in hardware (sent in the hello).
pub fn hevc_caps() -> Result<u8> {
    // Apple silicon decodes HEVC 4:4:4 (Range Extensions) in hardware too.
    Ok(if unsafe { VTIsHardwareDecodeSupported(kCMVideoCodecType_HEVC) } {
        CAN_HEVC | if cfg!(target_arch = "aarch64") { crate::proto::CAN_HEVC444 } else { 0 }
    } else {
        0
    })
}

/// Returns the index of the latest keyframe in `batch` (or `0` when none), so
/// decoding skips older superseded frames and avoids spurious keyframe requests
/// when a keyframe is already queued behind earlier delta frames.
fn decode_batch_start(batch: &[Delivered]) -> usize {
    batch.iter().rposition(|f| f.header.key).unwrap_or(0)
}

/// Decodes every frame and shows the newest, until the session ends.
pub fn render_loop(sh: &Shared, frames: Arc<FrameQueue>, win: Handle) -> Result<()> {
    let mut dec = crate::macdecode::Decoder::default();
    let mut last_key_req: Option<Instant> = None;
    let mut last_shown: Option<Instant> = None;
    let mut last_pic: Option<Cf> = None;
    // The pool releases what CoreAnimation and VideoToolbox autorelease on this thread.
    while !sh.quit.load(Ordering::Relaxed) && autoreleasepool(|_| {
        // `--script` `shot FILE`: the picture shown now, half size.
        if let Some(pic) = &last_pic
            && let Some(path) = sh.shot.lock().unwrap().take()
        {
            let r = save_bmp(&Picture(pic.clone()), &path);
            log!("shot {}: {r:?}", path.display());
        }
        if let Some(pic) = &last_pic {
            super::reaction::record_baseline(&sh.reaction, |x, y| sample(&Picture(pic.clone()), x, y));
        }
        let Some(batch) = frames.take_wait(Duration::from_millis(50)) else {
            return false;
        };
        let start = decode_batch_start(&batch);
        let mut newest = None;
        for f in batch.into_iter().skip(start) {
            let t0 = Instant::now();
            match dec.decode(&f.data, f.header.hevc, f.header.key) {
                Ok(Some(pic)) => {
                    crate::trace::mark(f.frame, "decoded", None);
                    let mut rs = sh.render.lock().unwrap();
                    rs.decoded += 1;
                    rs.decode_ms.push(t0.elapsed().as_secs_f64() * 1000.0);
                    newest = Some((pic, f));
                }
                Ok(None) => maybe_request_key(sh, &mut last_key_req, Instant::now()),
                Err(e) => {
                    log!("decode: {e:#}");
                    sh.render.lock().unwrap().errors += 1;
                    dec = crate::macdecode::Decoder::default();
                    maybe_request_key(sh, &mut last_key_req, Instant::now());
                }
            }
        }
        if let Some((pic, f)) = newest {
            let size = (f.header.width as u32, f.header.height as u32);
            let displayed = pic.0.clone();
            let result = win.show(pic);
            if result == ShowResult::Skipped {
                return true;
            }
            crate::window::set_stream(size);
            let number = crate::macviewer::display_meter::submitted_count();
            super::reaction::check_change(&sh.reaction, number, |x, y| sample(&Picture(displayed.clone()), x, y));
            last_pic = Some(displayed);
            if result != ShowResult::Presented {
                return true;
            }
            crate::trace::mark(f.frame, "shown", None);
            let mut rs = sh.render.lock().unwrap();
            rs.presented += 1;
            rs.local_ms.push(f.complete_at.elapsed().as_secs_f64() * 1000.0);
            rs.host_ms.push(f.header.host_us as f64 / 1000.0);
            if win.take_gap_reset() {
                last_shown = None;
            }
            if let Some(t) = last_shown {
                rs.max_gap_ms = rs.max_gap_ms.max(t.elapsed().as_secs_f64() * 1000.0);
            }
            last_shown = Some(Instant::now());
            *sh.last_picture.lock().unwrap() = last_shown;
            drop(rs);
            super::note_first_present(true, &sh.first_present, || {
                sh.on_first_frame();
            });
        }
        true
    }) {}
    Ok(())
}

/// Average colour (B, G, R) of the pixels around a point of the picture.
fn sample(pic: &Picture, x: u16, y: u16) -> Option<[i32; 3]> {
    const RADIUS: usize = 4;
    let pb = pic.pixel_buffer();
    let mut sum = [0i32; 3];
    let mut count = 0;
    unsafe {
        if CVPixelBufferLockBaseAddress(pb, 1) != 0 {
            return None;
        }
        let base = CVPixelBufferGetBaseAddress(pb);
        let pitch = CVPixelBufferGetBytesPerRow(pb);
        let (w, h) = (CVPixelBufferGetWidth(pb), CVPixelBufferGetHeight(pb));
        let (cx, cy) = (x as usize * w / 65536, y as usize * h / 65536);
        if !base.is_null() {
            for py in cy.saturating_sub(RADIUS)..(cy + RADIUS).min(h) {
                let row = std::slice::from_raw_parts(base.add(py * pitch), w * 4);
                for px in cx.saturating_sub(RADIUS)..(cx + RADIUS).min(w) {
                    for (total, value) in sum.iter_mut().zip(&row[px * 4..px * 4 + 3]) {
                        *total += i32::from(*value);
                    }
                    count += 1;
                }
            }
        }
        CVPixelBufferUnlockBaseAddress(pb, 1);
    }
    (count > 0).then(|| sum.map(|total| total / count))
}

/// Saves a decoded (BGRA) picture as a 24-bit BMP, every other pixel.
fn save_bmp(pic: &Picture, path: &Path) -> Result<()> {
    let pb = pic.pixel_buffer();
    let mut rows: Vec<Vec<u8>> = Vec::new();
    let (w, h);
    unsafe {
        if CVPixelBufferLockBaseAddress(pb, 1) != 0 {
            bail!("the picture could not be read");
        }
        let base = CVPixelBufferGetBaseAddress(pb);
        let pitch = CVPixelBufferGetBytesPerRow(pb);
        let (fw, fh) = (CVPixelBufferGetWidth(pb), CVPixelBufferGetHeight(pb));
        (w, h) = (fw / 2, fh / 2);
        if !base.is_null() {
            for y in 0..h {
                let src = std::slice::from_raw_parts(base.add(y * 2 * pitch), fw * 4);
                rows.push((0..w).flat_map(|x| [src[x * 8], src[x * 8 + 1], src[x * 8 + 2]]).collect());
            }
        }
        CVPixelBufferUnlockBaseAddress(pb, 1);
    }
    if rows.len() != h || w == 0 {
        bail!("the picture could not be read");
    }
    let stride = (w * 3).div_ceil(4) * 4;
    let size = 54 + stride * h;
    let mut out = Vec::with_capacity(size);
    out.extend_from_slice(b"BM");
    out.extend_from_slice(&(size as u32).to_le_bytes());
    out.extend_from_slice(&0u32.to_le_bytes());
    out.extend_from_slice(&54u32.to_le_bytes());
    out.extend_from_slice(&40u32.to_le_bytes());
    out.extend_from_slice(&(w as i32).to_le_bytes());
    out.extend_from_slice(&(h as i32).to_le_bytes());
    out.extend_from_slice(&1u16.to_le_bytes());
    out.extend_from_slice(&24u16.to_le_bytes());
    out.extend_from_slice(&[0u8; 24]);
    for row in rows.iter().rev() {
        out.extend_from_slice(row);
        out.resize(out.len() + stride - row.len(), 0);
    }
    std::fs::write(path, out)?;
    Ok(())
}
