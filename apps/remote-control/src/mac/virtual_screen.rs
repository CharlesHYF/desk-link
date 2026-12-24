/*!
 * 没有实体屏幕的 Mac 被控时自动建一块虚拟屏
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 */

/*
 * 建屏的参数和已知限制参考 uulan 的 host/Sources/CVirtualDisplay/virtual_display.m
 * 与 host/Sources/UulanMac/VirtualScreen.swift，Copyright (c) 2026 jizizr，MIT 许可
 */

use std::{
    sync::{
        Mutex, MutexGuard,
        atomic::{AtomicBool, Ordering},
    },
    time::{Duration, Instant},
};

use anyhow::{Context, Result, ensure};
use dispatch2::DispatchQueue;
use objc2::{
    encode::{Encode, Encoding},
    msg_send,
    rc::{Retained, autoreleasepool},
    runtime::{AnyClass, AnyObject},
};
use objc2_foundation::{NSArray, NSString};

use crate::{
    log,
    macsys::{self, CGDirectDisplayID},
    monitors::{self, Selection},
};

/// 会话断开后再留这么久，期间重连能看到原来的窗口
const KEEP_AFTER_SESSION: Duration = Duration::from_secs(120);
/// 显示器唤醒或重新插拔时会短暂消失，持续这么久没有屏幕才建
const CONFIRM_HEADLESS: Duration = Duration::from_secs(1);
const ONLINE_TIMEOUT: Duration = Duration::from_secs(3);
const POLL_EVERY: Duration = Duration::from_millis(50);

/// 自己的虚拟屏用的厂商编号，不是合法的编号，不会和真显示器相同
const OWN_VENDOR: u32 = 0x7D4C;
/// 系统在没有显示器时给出的 1080p 占位屏，厂商为 unkn，型号为 virt
const PLACEHOLDER_VENDOR: u32 = u32::from_be_bytes(*b"unkn");
const PLACEHOLDER_MODEL: u32 = u32::from_be_bytes(*b"virt");

const DEFAULT_SIZE: (u32, u32) = (1920, 1080);
const MIN_SIZE: (u32, u32) = (1024, 640);
const MAX_SIZE: (u32, u32) = (3840, 2400);
/// 超过这个像素数时按两倍缩放显示，否则文字太小
const HIDPI_ABOVE: (u32, u32) = (3440, 1800);
const POINTS_PER_INCH: f64 = 110.0;
const MM_PER_INCH: f64 = 25.4;

/// 一块虚拟屏的像素大小、缩放和刷新率
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct ScreenSpec {
    width: u32,
    height: u32,
    is_hidpi: bool,
    hz: u32,
}

impl ScreenSpec {
    /// 按控制端屏幕的像素大小选择，没有给出大小时用 1080p
    fn from_viewer(size: (u32, u32), fps: u32) -> Self {
        let (width, height) = if size.0 == 0 || size.1 == 0 { DEFAULT_SIZE } else { size };
        let fit = (MAX_SIZE.0 as f64 / width as f64).min(MAX_SIZE.1 as f64 / height as f64).min(1.0);
        let even = |length: u32, least: u32| ((length as f64 * fit) as u32).max(least) & !1;
        let (width, height) = (even(width, MIN_SIZE.0), even(height, MIN_SIZE.1));
        Self {
            width,
            height,
            is_hidpi: width > HIDPI_ABOVE.0 || height > HIDPI_ABOVE.1,
            hz: if fps > 60 { 120 } else { 60 },
        }
    }

    fn points(self) -> (u32, u32) {
        let scale = if self.is_hidpi { 2 } else { 1 };
        (self.width / scale, self.height / scale)
    }

    /// 系统按厂商和序列号记住每块屏的分辨率和位置，每种规格用不同的序列号
    fn serial(self) -> u32 {
        (u32::from(self.is_hidpi) << 31) | (u32::from(self.hz > 60) << 30) | (self.width << 14) | self.height
    }
}

#[repr(C)]
#[derive(Clone, Copy)]
struct Pair {
    first: f64,
    second: f64,
}

/// 传给系统的是 CGSize
#[repr(transparent)]
#[derive(Clone, Copy)]
struct SizeArg(Pair);

/// 传给系统的是 CGPoint
#[repr(transparent)]
#[derive(Clone, Copy)]
struct PointArg(Pair);

const PAIR_FIELDS: &[Encoding] = &[Encoding::Double, Encoding::Double];

// SAFETY: 内存布局与 CoreGraphics 的 CGSize 相同，都是两个 double。
unsafe impl Encode for SizeArg {
    const ENCODING: Encoding = Encoding::Struct("CGSize", PAIR_FIELDS);
}

// SAFETY: 内存布局与 CoreGraphics 的 CGPoint 相同，都是两个 double。
unsafe impl Encode for PointArg {
    const ENCODING: Encoding = Encoding::Struct("CGPoint", PAIR_FIELDS);
}

#[link(name = "CoreGraphics", kind = "framework")]
unsafe extern "C" {
    fn CGBeginDisplayConfiguration(config: *mut *mut std::ffi::c_void) -> i32;
    fn CGConfigureDisplayOrigin(config: *mut std::ffi::c_void, display: CGDirectDisplayID, x: i32, y: i32) -> i32;
    fn CGCompleteDisplayConfiguration(config: *mut std::ffi::c_void, option: u32) -> i32;
}

const CONFIGURE_FOR_SESSION: u32 = 1;

/// 系统的 CGVirtualDisplay 对象，释放后屏幕随之消失
struct VirtualScreen {
    _display: Retained<AnyObject>,
    id: CGDirectDisplayID,
    spec: ScreenSpec,
}

// SAFETY: 对象只在建立和释放时访问，外面有锁，不会同时在两个线程使用。
unsafe impl Send for VirtualScreen {}

/// 建好的屏幕编号和规格。建屏的进程自己读不到它的显示模式，要从这里取像素大小和刷新率
static MADE: Mutex<Vec<(CGDirectDisplayID, ScreenSpec)>> = Mutex::new(Vec::new());

fn lock_made() -> MutexGuard<'static, Vec<(CGDirectDisplayID, ScreenSpec)>> {
    MADE.lock().unwrap_or_else(|poisoned| poisoned.into_inner())
}

/// 自己建的屏幕的宽、高和刷新率，不是自己建的返回空
pub(crate) fn find_mode(id: CGDirectDisplayID) -> Option<(u32, u32, u32)> {
    lock_made().iter().find(|(made, _)| *made == id).map(|(_, spec)| (spec.width, spec.height, spec.hz))
}

impl Drop for VirtualScreen {
    fn drop(&mut self) {
        lock_made().retain(|(made, _)| *made != self.id);
    }
}

impl VirtualScreen {
    /// 建屏并等它出现，系统没有公开这组接口，任何一步不符合预期都返回错误
    fn create(spec: ScreenSpec) -> Result<Self> {
        let screen = autoreleasepool(|_| Self::request(spec))?;
        let deadline = Instant::now() + ONLINE_TIMEOUT;
        while !macsys::try_active_displays()?.contains(&screen.id) {
            ensure!(Instant::now() < deadline, "虚拟屏 {} 没有在 3 秒内出现", screen.id);
            std::thread::sleep(POLL_EVERY);
        }

        make_main(screen.id, spec);
        log!(
            "virtual screen {} made: {}x{} at {} Hz, hidpi {}",
            screen.id,
            spec.width,
            spec.height,
            spec.hz,
            spec.is_hidpi
        );
        Ok(screen)
    }

    fn request(spec: ScreenSpec) -> Result<Self> {
        let descriptor = new_object(c"CGVirtualDisplayDescriptor")?;
        let queue = DispatchQueue::new("com.charleshyf.desklink.virtual-screen", None);
        let scale = if spec.is_hidpi { 2.0 } else { 1.0 };
        let mm_per_pixel = MM_PER_INCH / (POINTS_PER_INCH * scale);
        let size = SizeArg(Pair { first: spec.width as f64 * mm_per_pixel, second: spec.height as f64 * mm_per_pixel });
        let point = |first, second| PointArg(Pair { first, second });
        let queue_object: *const AnyObject = (&raw const *queue).cast();
        // SAFETY: 选择子和参数类型与系统的 CGVirtualDisplayDescriptor 一致，队列由描述对象持有。
        unsafe {
            let _: () = msg_send![&*descriptor, setDispatchQueue: queue_object];
            let _: () = msg_send![&*descriptor, setName: &*NSString::from_str("DeskLink")];
            let _: () = msg_send![&*descriptor, setMaxPixelsWide: spec.width];
            let _: () = msg_send![&*descriptor, setMaxPixelsHigh: spec.height];
            let _: () = msg_send![&*descriptor, setSizeInMillimeters: size];
            let _: () = msg_send![&*descriptor, setVendorID: OWN_VENDOR];
            let _: () = msg_send![&*descriptor, setProductID: 1u32];
            let _: () = msg_send![&*descriptor, setSerialNum: spec.serial()];
            let _: () = msg_send![&*descriptor, setRedPrimary: point(0.64, 0.33)];
            let _: () = msg_send![&*descriptor, setGreenPrimary: point(0.30, 0.60)];
            let _: () = msg_send![&*descriptor, setBluePrimary: point(0.15, 0.06)];
            let _: () = msg_send![&*descriptor, setWhitePoint: point(0.3127, 0.3290)];
        }

        let class = find_class(c"CGVirtualDisplay")?;
        // SAFETY: initWithDescriptor: 消耗 alloc 的结果，返回自己持有的对象或空。
        let display: Option<Retained<AnyObject>> = unsafe {
            let allocated: objc2::rc::Allocated<AnyObject> = msg_send![class, alloc];
            msg_send![allocated, initWithDescriptor: &*descriptor]
        };
        let display = display.context("系统拒绝建虚拟屏")?;
        // SAFETY: displayID 是只读的 32 位整数属性。
        let id: CGDirectDisplayID = unsafe { msg_send![&*display, displayID] };
        ensure!(id != 0, "虚拟屏没有编号");
        ensure!(apply_mode(&display, spec)?, "系统不接受虚拟屏的分辨率 {spec:?}");
        lock_made().push((id, spec));
        Ok(Self { _display: display, id, spec })
    }
}

/// 只给一种分辨率，屏幕出现时就用它，不需要再切换
fn apply_mode(display: &AnyObject, spec: ScreenSpec) -> Result<bool> {
    let (width, height) = spec.points();
    let mode_class = find_class(c"CGVirtualDisplayMode")?;
    let settings = new_object(c"CGVirtualDisplaySettings")?;
    // SAFETY: 参数依次是两个 32 位整数和一个 double，返回自己持有的对象或空。
    let mode: Option<Retained<AnyObject>> = unsafe {
        let allocated: objc2::rc::Allocated<AnyObject> = msg_send![mode_class, alloc];
        msg_send![allocated, initWithWidth: width, height: height, refreshRate: spec.hz as f64]
    };
    let modes = NSArray::from_retained_slice(&[mode.context("无法建立显示模式")?]);
    // SAFETY: modes 是数组属性，hiDPI 是 32 位整数属性，applySettings: 返回 BOOL。
    unsafe {
        let _: () = msg_send![&*settings, setModes: &*modes];
        let _: () = msg_send![&*settings, setHiDPI: u32::from(spec.is_hidpi)];
        Ok(msg_send![display, applySettings: &*settings])
    }
}

fn find_class(name: &std::ffi::CStr) -> Result<&'static AnyClass> {
    AnyClass::get(name).with_context(|| format!("这个系统版本没有 {}", name.to_string_lossy()))
}

fn new_object(name: &std::ffi::CStr) -> Result<Retained<AnyObject>> {
    let class = find_class(name)?;
    // SAFETY: new 返回自己持有的对象，这几个类都允许无参数建立。
    let object: Option<Retained<AnyObject>> = unsafe { msg_send![class, new] };
    object.with_context(|| format!("无法建立 {}", name.to_string_lossy()))
}

/// 只剩占位屏时把虚拟屏设为主屏，菜单栏和新窗口才会出现在上面
fn make_main(id: CGDirectDisplayID, spec: ScreenSpec) {
    let others = macsys::active_displays().into_iter().filter(|&display| display != id).collect::<Vec<_>>();
    if others.is_empty() || !others.iter().all(|&display| is_placeholder(display)) {
        return;
    }

    let mut config = std::ptr::null_mut();
    // SAFETY: 配置对象由开始函数给出，完成函数负责释放，中间只用列表里存在的屏幕编号。
    let status = unsafe {
        let mut status = CGBeginDisplayConfiguration(&mut config);
        if status == 0 {
            CGConfigureDisplayOrigin(config, id, 0, 0);
            for display in others {
                CGConfigureDisplayOrigin(config, display, spec.points().0 as i32, 0);
            }

            status = CGCompleteDisplayConfiguration(config, CONFIGURE_FOR_SESSION);
        }

        status
    };
    if status != 0 {
        log!("virtual screen {id} could not become the main display ({status})");
    }
}

/// 系统在没有显示器时给出的占位屏
pub(crate) fn is_placeholder(id: CGDirectDisplayID) -> bool {
    // SAFETY: 只读查询，编号失效时返回固定值。
    unsafe {
        macsys::CGDisplayVendorNumber(id) == PLACEHOLDER_VENDOR && macsys::CGDisplayModelNumber(id) == PLACEHOLDER_MODEL
    }
}

fn is_own(id: CGDirectDisplayID) -> bool {
    // SAFETY: 只读查询，编号失效时返回固定值。
    unsafe { macsys::CGDisplayVendorNumber(id) == OWN_VENDOR }
}

/// 没有任何实体屏幕，睡着的屏幕也算有，查询失败时当作有
fn is_headless() -> bool {
    macsys::try_online_displays().is_ok_and(|ids| ids.into_iter().all(|id| is_placeholder(id) || is_own(id)))
}

#[derive(Default)]
struct Shared {
    screen: Option<VirtualScreen>,
    users: usize,
    /// 每次有会话开始或结束就加一，过期的撤屏任务据此作废
    epoch: u64,
}

static SHARED: Mutex<Shared> = Mutex::new(Shared { screen: None, users: 0, epoch: 0 });

fn lock_shared() -> MutexGuard<'static, Shared> {
    SHARED.lock().unwrap_or_else(|poisoned| poisoned.into_inner())
}

/// 会话对虚拟屏的占用，放手后过 2 分钟撤掉
struct ScreenLease {
    id: CGDirectDisplayID,
}

impl ScreenLease {
    fn acquire(spec: ScreenSpec) -> Result<Self> {
        let mut shared = lock_shared();
        let is_usable = shared.screen.as_ref().is_some_and(|screen| {
            (screen.spec == spec || shared.users > 0)
                && macsys::try_active_displays().is_ok_and(|ids| ids.contains(&screen.id))
        });
        if !is_usable {
            shared.screen = None;
            shared.screen = Some(VirtualScreen::create(spec)?);
        }

        let id = shared.screen.as_ref().context("虚拟屏没有建成")?.id;
        shared.users += 1;
        shared.epoch += 1;
        Ok(Self { id })
    }
}

impl Drop for ScreenLease {
    fn drop(&mut self) {
        let mut shared = lock_shared();
        shared.users -= 1;
        shared.epoch += 1;
        if shared.users > 0 {
            return;
        }

        let epoch = shared.epoch;
        let removal = std::thread::Builder::new().name("virtual-screen".into()).spawn(move || {
            std::thread::sleep(KEEP_AFTER_SESSION);
            let mut shared = lock_shared();
            if shared.epoch == epoch && shared.screen.take().is_some() {
                log!("virtual screen removed: no session for {} s", KEEP_AFTER_SESSION.as_secs());
            }
        });
        if let Err(error) = removal {
            shared.screen = None;
            log!("virtual screen removed at once: {error}");
        }
    }
}

/// 一个会话在没有实体屏幕时使用的虚拟屏
#[derive(Default)]
pub(crate) struct SessionScreen {
    lease: Option<ScreenLease>,
    /// 建不出来就不再试，沿用系统的占位屏
    has_failed: bool,
}

impl SessionScreen {
    /// 采集开始前调用：没有实体屏幕就建虚拟屏，实体屏幕回来就换回去
    pub fn follow(&mut self, monitors: &Selection, size: (u32, u32), fps: u32, stop: &AtomicBool) {
        if let Some(lease) = &self.lease {
            if !is_headless() {
                log!("virtual screen {} given up: a real display is back", lease.id);
                self.lease = None;
                monitors::set_wanted_id(monitors, None, false);
            }

            return;
        }

        if self.has_failed || !stays_headless(stop) {
            return;
        }

        match ScreenLease::acquire(ScreenSpec::from_viewer(size, fps)) {
            Ok(lease) => {
                monitors::set_wanted_id(monitors, Some(monitors::stable_id(lease.id)), false);
                self.lease = Some(lease);
            }
            Err(error) => {
                self.has_failed = true;
                log!("virtual screen unavailable, using what macOS shows: {error:#}");
            }
        }
    }

    /// 会话进行中屏幕有增减，需要重新选择采集哪一块
    pub fn should_switch(&self) -> bool {
        !self.has_failed && self.lease.is_some() != is_headless()
    }
}

fn stays_headless(stop: &AtomicBool) -> bool {
    let started = Instant::now();
    while is_headless() && !stop.load(Ordering::Relaxed) {
        if started.elapsed() >= CONFIRM_HEADLESS {
            return true;
        }

        std::thread::sleep(POLL_EVERY);
    }

    false
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_screen_follows_the_viewers_pixels() {
        let spec = ScreenSpec::from_viewer((2560, 1440), 60);
        assert_eq!((spec.width, spec.height, spec.is_hidpi, spec.hz), (2560, 1440, false, 60));
        assert_eq!(ScreenSpec::from_viewer((0, 0), 60).points(), DEFAULT_SIZE);
        assert_eq!(ScreenSpec::from_viewer((2561, 1441), 144).hz, 120);
        assert_eq!(ScreenSpec::from_viewer((2561, 1441), 60).points(), (2560, 1440));
    }

    #[test]
    fn a_4k_viewer_gets_readable_text_and_huge_ones_are_limited() {
        let spec = ScreenSpec::from_viewer((3840, 2160), 60);
        assert!(spec.is_hidpi);
        assert_eq!(spec.points(), (1920, 1080));
        let huge = ScreenSpec::from_viewer((7680, 4320), 60);
        assert_eq!((huge.width, huge.height), (3840, 2160));
        assert_eq!(ScreenSpec::from_viewer((320, 200), 60).points(), MIN_SIZE);
    }

    #[test]
    fn every_spec_has_its_own_serial_number() {
        let mut serials = Vec::new();
        for size in [(1920, 1080), (1920, 1200), (2560, 1440), (3840, 2160), (3840, 2400)] {
            for fps in [60, 120] {
                serials.push(ScreenSpec::from_viewer(size, fps).serial());
            }
        }

        serials.sort_unstable();
        serials.dedup();
        assert_eq!(serials.len(), 10);
    }

    /// 会在这台 Mac 的桌面上多出一块屏幕约 2 秒，平时不运行
    #[test]
    #[ignore = "changes the display arrangement for two seconds"]
    fn a_virtual_screen_comes_online_and_goes_away() {
        let before = macsys::active_displays();
        for (size, fps) in [((2560, 1440), 60), ((3840, 2160), 120)] {
            let spec = ScreenSpec::from_viewer(size, fps);
            let screen = VirtualScreen::create(spec).expect("a virtual screen");
            let bounds = macsys::display_bounds(screen.id);
            println!(
                "{spec:?}: pixels {:?}, points {bounds:?}, {} Hz",
                macsys::display_pixels(screen.id),
                macsys::display_hz(screen.id)
            );
            assert_eq!(macsys::display_pixels(screen.id), (spec.width, spec.height));
            assert_eq!(macsys::display_hz(screen.id), spec.hz);
            assert_eq!((bounds.width() as u32, bounds.height() as u32), spec.points());
            assert!(is_own(screen.id) && !is_placeholder(screen.id));
            let id = screen.id;
            drop(screen);
            let deadline = Instant::now() + ONLINE_TIMEOUT;
            while macsys::active_displays().contains(&id) && Instant::now() < deadline {
                std::thread::sleep(POLL_EVERY);
            }
        }

        assert_eq!(macsys::active_displays(), before);
    }
}
