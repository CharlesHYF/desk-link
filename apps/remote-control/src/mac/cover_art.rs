/*!
 * Mac 防窥遮罩的动态效果：画面贴在遮罩窗口最下面的图层上，文字在它上面
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::time::Instant;

use objc2::{MainThreadMarker, MainThreadOnly, rc::Retained, runtime::AnyObject};
use objc2_app_kit::{NSView, NSWindow};
use objc2_core_foundation::{CFData, CFRetained, CGRect};
use objc2_core_graphics::{
    CGBitmapInfo, CGColorRenderingIntent, CGColorSpace, CGDataProvider, CGImage, CGImageAlphaInfo,
    CGImageByteOrderInfo,
};
use objc2_quartz_core::{CALayer, CATransaction, kCAFilterNearest, kCAGravityTopLeft};

use crate::privacy_look::{CoverArt, CoverLook};

/// 一个遮罩窗口的画面。
pub struct ArtLayer {
    layer: Retained<CALayer>,
    art: CoverArt,
}

impl ArtLayer {
    /// 在窗口里放好图层，默认效果不需要。
    pub fn attach(window: &NSWindow, look: CoverLook, mtm: MainThreadMarker) -> Option<Self> {
        let content = window.contentView().filter(|_| look.is_animated())?;
        let bounds = content.bounds();
        let art = Self::new(bounds, window.backingScaleFactor(), look);
        let view = NSView::initWithFrame(NSView::alloc(mtm), bounds);
        view.setLayer(Some(&art.layer));
        view.setWantsLayer(true);
        content.addSubview(&view);
        Some(art)
    }

    fn new(bounds: CGRect, pixels_per_point: f64, look: CoverLook) -> Self {
        let screen_width = (bounds.size.width * pixels_per_point) as u32;
        let screen_height = (bounds.size.height * pixels_per_point) as u32;
        let layer = CALayer::new();
        layer.setFrame(bounds);
        // 每个画面像素占整数个屏幕像素，字形边缘才清楚
        layer.setContentsScale(pixels_per_point / f64::from(CoverArt::scale_for(screen_height)));
        layer.setContentsGravity(unsafe { kCAGravityTopLeft });
        layer.setMagnificationFilter(unsafe { kCAFilterNearest });
        layer.setMasksToBounds(true);
        Self { layer, art: CoverArt::for_screen(look, screen_width, screen_height) }
    }

    pub fn draw(&mut self, started: Instant) {
        self.show_frame(started.elapsed().as_secs_f32());
    }

    fn show_frame(&mut self, seconds: f32) {
        self.art.draw(seconds);
        let Some(image) = to_image(&self.art) else { return };
        CATransaction::begin();
        CATransaction::setDisableActions(true);
        let contents: &AnyObject = image.as_ref();
        // SAFETY: 图层的内容可以是 CGImage，图层自己会保留它。
        unsafe { self.layer.setContents(Some(contents)) };
        CATransaction::commit();
    }
}

fn to_image(art: &CoverArt) -> Option<CFRetained<CGImage>> {
    const BYTES_PER_PIXEL: usize = 4;
    let bytes: Vec<u8> = art.pixels().iter().flat_map(|pixel| pixel.to_le_bytes()).collect();
    let provider = CGDataProvider::with_cf_data(Some(&CFData::from_bytes(&bytes)))?;
    let space = CGColorSpace::new_device_rgb()?;
    let layout = CGBitmapInfo(CGImageByteOrderInfo::Order32Little.0 | CGImageAlphaInfo::NoneSkipFirst.0);
    // SAFETY: 每行字节数和总长度跟 `bytes` 一致，系统会保留数据的副本。
    unsafe {
        CGImage::new(
            art.width(),
            art.height(),
            8,
            8 * BYTES_PER_PIXEL,
            art.width() * BYTES_PER_PIXEL,
            Some(&space),
            layout,
            Some(&provider),
            std::ptr::null(),
            false,
            CGColorRenderingIntent::RenderingIntentDefault,
        )
    }
}

#[cfg(test)]
mod tests {
    use objc2_core_foundation::{CGPoint, CGSize};
    use objc2_core_graphics::CGBitmapContextCreate;

    use super::*;

    /// 图层画出来的每个屏幕像素，都等于画面里对应的那个像素。
    #[test]
    fn layer_shows_the_art_upright_and_in_its_colors() {
        const PIXELS_PER_POINT: usize = 2;
        let (width, height) = (960, 540);
        let bounds = CGRect::new(CGPoint::ZERO, CGSize::new(width as f64, height as f64));
        let mut shown = ArtLayer::new(bounds, PIXELS_PER_POINT as f64, CoverLook::Aurora);
        shown.show_frame(4.0);
        let mut drawn = vec![0u32; width * height];
        let space = CGColorSpace::new_device_rgb().expect("rgb color space");
        let layout = CGImageByteOrderInfo::Order32Little.0 | CGImageAlphaInfo::PremultipliedFirst.0;
        // SAFETY: `drawn` 的大小等于宽乘高乘四字节，在画完之前一直有效。
        let context = unsafe {
            CGBitmapContextCreate(drawn.as_mut_ptr().cast(), width, height, 8, width * 4, Some(&space), layout)
        };
        shown.layer.renderInContext(&context.expect("bitmap context"));
        let expected = shown.art.pixels();
        assert_eq!((shown.art.width(), shown.art.height()), (width, height));
        let wrong = drawn.iter().zip(expected).filter(|(got, want)| *got & 0xff_ffff != **want).count();
        assert_eq!(wrong, 0, "{wrong} of {} pixels differ", drawn.len());
    }
}
