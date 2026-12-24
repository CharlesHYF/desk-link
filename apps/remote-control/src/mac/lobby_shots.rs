/*!
 * 把首页或文件传输窗口画到图片文件，不打开窗口，只在 preview 构建里使用
 * 创建日期：2026-12-23
 * 修改日期：2026-12-24
 */

use std::{
    path::Path,
    time::{Duration, Instant},
};

use anyhow::{Context as _, Result, anyhow, bail};
use egui::{Event, Key, Modifiers, PointerButton, Pos2, Rect, ViewportId, pos2, vec2};
use egui_wgpu::wgpu;

use super::{
    backend::Backend,
    host::LobbyApp,
    transfer::Transfers,
    ui::{self, App, TransferWindow},
};
use crate::files::{Host, Purpose, client};

const SCALE: f32 = 2.0;
const FORMAT: wgpu::TextureFormat = wgpu::TextureFormat::Bgra8Unorm;
const FRAME_GAP: Duration = Duration::from_millis(16);
/// 点击、输入后等动画结束再执行下一步。
const SETTLE_SECONDS: f32 = 0.7;

struct Canvas {
    device: wgpu::Device,
    queue: wgpu::Queue,
    renderer: egui_wgpu::Renderer,
    texture: wgpu::Texture,
    size: [u32; 2],
}

impl Canvas {
    fn new(size: [u32; 2]) -> Result<Canvas> {
        let mut desc = wgpu::InstanceDescriptor::new_without_display_handle();
        desc.backends = wgpu::Backends::METAL;
        let instance = wgpu::Instance::new(desc);
        let options = wgpu::RequestAdapterOptions::default();
        let adapter = pollster::block_on(instance.request_adapter(&options)).context("no Metal adapter")?;
        let (device, queue) =
            pollster::block_on(adapter.request_device(&wgpu::DeviceDescriptor::default())).context("request_device")?;
        let texture = device.create_texture(&wgpu::TextureDescriptor {
            label: Some("lobby-shot"),
            size: wgpu::Extent3d { width: size[0], height: size[1], depth_or_array_layers: 1 },
            mip_level_count: 1,
            sample_count: 1,
            dimension: wgpu::TextureDimension::D2,
            format: FORMAT,
            usage: wgpu::TextureUsages::RENDER_ATTACHMENT | wgpu::TextureUsages::COPY_SRC,
            view_formats: &[],
        });
        let renderer = egui_wgpu::Renderer::new(&device, FORMAT, egui_wgpu::RendererOptions::default());
        Ok(Canvas { device, queue, renderer, texture, size })
    }

    fn update_textures(&mut self, textures: &egui::TexturesDelta) {
        for (id, delta) in &textures.set {
            self.renderer.update_texture(&self.device, &self.queue, *id, delta);
        }
        for id in &textures.free {
            self.renderer.free_texture(id);
        }
    }

    fn paint(&mut self, clear: [f32; 4], shapes: &[egui::ClippedPrimitive]) {
        let screen = egui_wgpu::ScreenDescriptor { size_in_pixels: self.size, pixels_per_point: SCALE };
        let view = self.texture.create_view(&wgpu::TextureViewDescriptor::default());
        let mut encoder = self.device.create_command_encoder(&wgpu::CommandEncoderDescriptor::default());
        let extra = self.renderer.update_buffers(&self.device, &self.queue, &mut encoder, shapes, &screen);
        let [red, green, blue, _] = clear.map(f64::from);
        let load = wgpu::LoadOp::Clear(wgpu::Color { r: red, g: green, b: blue, a: 1.0 });
        let attachment = wgpu::RenderPassColorAttachment {
            view: &view,
            depth_slice: None,
            resolve_target: None,
            ops: wgpu::Operations { load, store: wgpu::StoreOp::Store },
        };
        let pass = encoder.begin_render_pass(&wgpu::RenderPassDescriptor {
            color_attachments: &[Some(attachment)],
            ..Default::default()
        });
        self.renderer.render(&mut pass.forget_lifetime(), shapes, &screen);
        self.queue.submit(extra.into_iter().chain([encoder.finish()]));
    }

    fn save(&self, path: &Path) -> Result<()> {
        let [width, height] = self.size;
        let stride = (width * 4).next_multiple_of(wgpu::COPY_BYTES_PER_ROW_ALIGNMENT);
        let buffer = self.device.create_buffer(&wgpu::BufferDescriptor {
            label: Some("lobby-shot"),
            size: u64::from(stride) * u64::from(height),
            usage: wgpu::BufferUsages::COPY_DST | wgpu::BufferUsages::MAP_READ,
            mapped_at_creation: false,
        });
        let mut encoder = self.device.create_command_encoder(&wgpu::CommandEncoderDescriptor::default());
        let layout = wgpu::TexelCopyBufferLayout { offset: 0, bytes_per_row: Some(stride), rows_per_image: None };
        encoder.copy_texture_to_buffer(
            self.texture.as_image_copy(),
            wgpu::TexelCopyBufferInfo { buffer: &buffer, layout },
            self.texture.size(),
        );
        self.queue.submit([encoder.finish()]);
        let slice = buffer.slice(..);
        slice.map_async(wgpu::MapMode::Read, |_| {});
        self.device.poll(wgpu::PollType::wait_indefinitely()).context("read the picture back")?;
        let mut pixels = Vec::with_capacity((width * height * 4) as usize);
        for row in slice.get_mapped_range().chunks(stride as usize) {
            for pixel in row[..(width * 4) as usize].chunks(4) {
                pixels.extend([pixel[2], pixel[1], pixel[0], 255]);
            }
        }
        let mut encoder = png::Encoder::new(std::fs::File::create(path)?, width, height);
        encoder.set_color(png::ColorType::Rgba);
        encoder.set_depth(png::BitDepth::Eight);
        encoder.write_header()?.write_image_data(&pixels)?;
        Ok(())
    }
}

struct Stage {
    context: egui::Context,
    app: Box<dyn LobbyApp>,
    canvas: Canvas,
    started: Instant,
}

impl Stage {
    /// 画一帧，返回这一帧复制到剪贴板的文字。
    fn draw_frame(&mut self, events: Vec<Event>) -> Option<String> {
        let [width, height] = ui::WINDOW_SIZE;
        let mut input = egui::RawInput {
            screen_rect: Some(Rect::from_min_size(Pos2::ZERO, vec2(width as f32, height as f32))),
            time: Some(self.started.elapsed().as_secs_f64()),
            events,
            ..Default::default()
        };
        if let Some(viewport) = input.viewports.get_mut(&ViewportId::ROOT) {
            viewport.native_pixels_per_point = Some(SCALE);
        }
        let app = &mut self.app;
        let output = self.context.run_ui(input, |ui| app.ui(ui));
        let shapes = self.context.tessellate(output.shapes, output.pixels_per_point);
        let clear = self.app.clear_color();
        self.canvas.update_textures(&output.textures_delta);
        self.canvas.paint(clear, &shapes);
        output.platform_output.commands.into_iter().find_map(|command| match command {
            egui::OutputCommand::CopyText(text) => Some(text),
            _ => None,
        })
    }

    fn run_for(&mut self, seconds: f32) {
        let until = Instant::now() + Duration::from_secs_f32(seconds);
        while Instant::now() < until {
            if let Some(text) = self.draw_frame(Vec::new()) {
                println!("copied: {text}");
            }
            std::thread::sleep(FRAME_GAP);
        }
    }

    fn click(&mut self, at: Pos2) {
        self.draw_frame(vec![Event::PointerMoved(at)]);
        for pressed in [true, false] {
            let press =
                Event::PointerButton { pos: at, button: PointerButton::Primary, pressed, modifiers: Modifiers::NONE };
            if let Some(text) = self.draw_frame(vec![press]) {
                println!("copied: {text}");
            }
        }
    }

    fn drag(&mut self, from: Pos2, to: Pos2, should_release: bool) {
        let button = |pos, pressed| Event::PointerButton {
            pos,
            button: PointerButton::Primary,
            pressed,
            modifiers: Modifiers::NONE,
        };
        self.draw_frame(vec![Event::PointerMoved(from)]);
        self.draw_frame(vec![button(from, true)]);
        for step in 1..=10 {
            self.draw_frame(vec![Event::PointerMoved(from.lerp(to, step as f32 / 10.0))]);
        }
        if should_release {
            self.draw_frame(vec![button(to, false)]);
        }
    }

    fn press(&mut self, key: Key) {
        for pressed in [true, false] {
            let event = Event::Key { key, physical_key: None, pressed, repeat: false, modifiers: Modifiers::NONE };
            self.draw_frame(vec![event]);
        }
    }

    fn run_step(&mut self, step: &str, folder: &Path) -> Result<()> {
        let (command, value) = step.split_once(' ').unwrap_or((step, ""));
        match command {
            "click" | "move" => {
                let (across, down) = value.split_once(' ').ok_or_else(|| anyhow!("{command} needs two numbers"))?;
                let at = pos2(across.parse()?, down.parse()?);
                if command == "click" {
                    self.click(at);
                } else {
                    self.draw_frame(vec![Event::PointerMoved(at)]);
                }
            }
            "drag" | "hold" => {
                let numbers: Vec<f32> = value.split(' ').map(str::parse).collect::<Result<_, _>>()?;
                let [x1, y1, x2, y2] = numbers[..] else { bail!("{command} needs four numbers") };
                self.drag(pos2(x1, y1), pos2(x2, y2), command == "drag");
            }
            "release" => {
                let at = self.context.pointer_latest_pos().unwrap_or_default();
                let button = PointerButton::Primary;
                let modifiers = Modifiers::NONE;
                self.draw_frame(vec![Event::PointerButton { pos: at, button, pressed: false, modifiers }]);
            }
            "close" => self.app.on_close(&self.context),
            "scroll" => {
                let delta = vec2(0.0, value.parse()?);
                let unit = egui::MouseWheelUnit::Point;
                let phase = egui::TouchPhase::Move;
                self.draw_frame(vec![Event::MouseWheel { unit, delta, phase, modifiers: Modifiers::NONE }]);
            }
            "type" => drop(self.draw_frame(vec![Event::Text(value.to_owned())])),
            "paste" => drop(self.draw_frame(vec![Event::Paste(value.replace("\\n", "\n"))])),
            "key" => self.press(Key::from_name(value).ok_or_else(|| anyhow!("no key named {value}"))?),
            "wait" => {
                self.run_for(value.parse()?);
                return Ok(());
            }
            "shot" => return self.canvas.save(&folder.join(format!("{value}.png"))),
            _ => bail!("unknown step {step}"),
        }
        self.run_for(SETTLE_SECONDS);
        Ok(())
    }
}

/// 文件传输窗口，右边连到同一进程里的接收端，两边都是这个用户的文件夹。
fn open_transfer_window() -> Result<TransferWindow> {
    let runtime = Box::leak(Box::new(tokio::runtime::Runtime::new()?));
    let (mut links, endpoints) = runtime.block_on(client::loopback_links(1))?;
    let (near, far) = links.pop().context("no loopback link")?;
    let peer = near.remote_id();
    runtime.spawn(async move {
        let _endpoints = endpoints;
        let host = Host::default();
        let served = host.serve(&far, far.remote_id(), false, None, Purpose::Browse, async || Some(true)).await;
        println!("file host ended: {served:?}");
    });
    let dial = move |_| {
        let link = near.clone();
        async { Ok(client::FileLink::direct(link)) }
    };
    Ok(TransferWindow::new(Transfers::new(peer, dial)?, "书房电脑".into()))
}

/// 按脚本操作窗口并存图，每行一步。
/// 鼠标：click X Y、move X Y、drag X Y X Y、hold X Y X Y（不松开）、release、scroll N。
/// 其他：type 文字、paste 文字、key 名称、wait 秒、close、shot 文件名。
pub fn run(script: &str, folder: &Path) -> Result<()> {
    std::fs::create_dir_all(folder)?;
    let key = folder.join("device.key");
    crate::i18n::init_from_key(&key);
    crate::theme::init_from_key(&key);
    let context = egui::Context::default();
    ui::setup(&context);
    let [width, height] = ui::WINDOW_SIZE;
    let size = [(width as f32 * SCALE) as u32, (height as f32 * SCALE) as u32];
    let app: Box<dyn LobbyApp> = if std::env::var("RC_PREVIEW_WINDOW").as_deref() == Ok("files") {
        Box::new(open_transfer_window()?)
    } else {
        Box::new(App::new(Backend::start(key, Vec::new(), true, true, false)?))
    };
    let mut stage = Stage { context, app, canvas: Canvas::new(size)?, started: Instant::now() };
    stage.run_for(SETTLE_SECONDS);
    for step in script.lines().map(str::trim).filter(|line| !line.is_empty()) {
        stage.run_step(step, folder).with_context(|| step.to_owned())?;
    }
    Ok(())
}
