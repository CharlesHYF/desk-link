/*!
 * 识别和上一帧完全相同的采集画面，防窥动画播放时不用重复编码
 * 创建日期：2026-12-24
 * 修改日期：2026-12-24
 */

use std::time::{Duration, Instant};

use anyhow::{Context, Result, ensure};
use windows::{
    Win32::{
        Foundation::S_OK,
        Graphics::{
            Direct3D::D3D_PRIMITIVE_TOPOLOGY_TRIANGLELIST,
            Direct3D11::{
                D3D11_BIND_RENDER_TARGET, D3D11_CULL_NONE, D3D11_FILL_SOLID, D3D11_QUERY_DESC,
                D3D11_QUERY_OCCLUSION_PREDICATE, D3D11_RASTERIZER_DESC, D3D11_TEXTURE2D_DESC, D3D11_USAGE_DEFAULT,
                D3D11_VIEWPORT, ID3D11PixelShader, ID3D11Query, ID3D11RasterizerState, ID3D11RenderTargetView,
                ID3D11ShaderResourceView, ID3D11Texture2D, ID3D11VertexShader,
            },
            Dxgi::Common::{DXGI_FORMAT_R8_UNORM, DXGI_SAMPLE_DESC},
        },
    },
    core::{BOOL, Interface, s},
};

use crate::{
    gpu::{Gpu, compile_hlsl},
    log,
};

/// 每个输出像素比较这么大的一块，和着色器里的 `BLOCK` 一致。
const BLOCK: u32 = 8;
/// 显卡这么久还没有比完就当作画面有变化。
const RESULT_WAIT: Duration = Duration::from_millis(50);
const RESULT_POLL: Duration = Duration::from_micros(200);
/// 连续这么多帧都有变化就说明画面在动，之后每隔 `MOVING_PAUSE` 才比较一次。
/// 比较本身也占显卡时间，没有显卡的虚拟机里每帧都比较会让帧率下降三成。
const MOVING_FRAMES: u32 = 3;
const MOVING_PAUSE: Duration = Duration::from_millis(500);
/// 连续这么多帧相同才算画面停下，画面在动时也会夹着个别相同的帧。
const STILL_FRAMES: u32 = 3;

const HLSL: &str = r#"
static const int BLOCK = 8;
Texture2D<float4> current : register(t0);
Texture2D<float4> previous : register(t1);

float4 vs_main(uint id : SV_VertexID) : SV_Position {
    float2 corner = float2((id << 1) & 2, id & 2);
    return float4(corner * float2(2.0, -2.0) + float2(-1.0, 1.0), 0.0, 1.0);
}

float ps_main(float4 position : SV_Position) : SV_Target {
    int2 start = int2(position.xy) * BLOCK;
    bool differs = false;
    [loop] for (int i = 0; i < BLOCK * BLOCK && !differs; i++) {
        int3 at = int3(start + int2(i % BLOCK, i / BLOCK), 0);
        differs = any(current.Load(at).rgb != previous.Load(at).rgb);
    }
    if (!differs) discard;
    return 1.0;
}
"#;

/// 遮罩窗口每次重画，系统都会送来一帧采集画面，即使控制端看到的内容没有变。
pub struct RepeatCheck {
    vertex_shader: ID3D11VertexShader,
    pixel_shader: ID3D11PixelShader,
    rasterizer: ID3D11RasterizerState,
    target: ID3D11RenderTargetView,
    viewport: D3D11_VIEWPORT,
    /// 有任意一块不同时，查询结果为真。
    query: ID3D11Query,
    sources: Vec<(ID3D11Texture2D, ID3D11ShaderResourceView)>,
    previous: ID3D11Texture2D,
    previous_view: ID3D11ShaderResourceView,
    has_previous: bool,
    /// 什么时候留下的 `previous`。
    kept_at: Option<Instant>,
    /// 画面停下后有多少帧有变化或没有比较。
    changed_frames: u32,
    /// 连续多少帧和上一帧相同。
    still_frames: u32,
    usage: Usage,
}

/// 写进日志的用量，用来判断比较画面在被控端上值不值得。
#[derive(Clone, Copy, Default)]
struct Usage {
    frames: u32,
    compared: u32,
    skipped: u32,
    compare_time: Duration,
}

impl RepeatCheck {
    /// `sources` 是采集画面会出现的几张纹理，大小和格式都相同。
    pub fn new(gpu: &Gpu, sources: &[ID3D11Texture2D]) -> Result<Self> {
        let first = sources.first().context("no capture texture")?;
        let mut shape = D3D11_TEXTURE2D_DESC::default();
        // SAFETY: `first` 是有效的纹理，`shape` 在调用期间有效。
        unsafe { first.GetDesc(&mut shape) };
        ensure!(shape.Width > 0 && shape.Height > 0, "empty capture texture");

        let create_view = |texture: &ID3D11Texture2D| -> Result<ID3D11ShaderResourceView> {
            let mut view = None;
            // SAFETY: 纹理和设备都有效，用纹理自己的格式建立视图。
            unsafe { gpu.device.CreateShaderResourceView(texture, None, Some(&mut view)) }
                .context("CreateShaderResourceView(repeat frame)")?;
            view.context("no view for the repeat frame check")
        };
        let mut views = Vec::with_capacity(sources.len());
        for source in sources {
            views.push((source.clone(), create_view(source)?));
        }
        // 采集纹理带跨进程共享标记，留作比较的这一张不需要
        let previous = create_texture(gpu, &D3D11_TEXTURE2D_DESC { MiscFlags: 0, ..shape })?;
        let previous_view = create_view(&previous)?;

        let (columns, rows) = (shape.Width.div_ceil(BLOCK), shape.Height.div_ceil(BLOCK));
        let (vertex_shader, pixel_shader) = create_shaders(gpu)?;
        Ok(Self {
            vertex_shader,
            pixel_shader,
            rasterizer: create_rasterizer(gpu)?,
            target: create_target(gpu, columns, rows)?,
            viewport: D3D11_VIEWPORT {
                Width: columns as f32,
                Height: rows as f32,
                MaxDepth: 1.0,
                ..Default::default()
            },
            query: create_query(gpu)?,
            sources: views,
            previous,
            previous_view,
            has_previous: false,
            kept_at: None,
            changed_frames: 0,
            still_frames: 0,
            usage: Usage::default(),
        })
    }

    /// 和上一帧完全相同时返回真。没有比较或拿不到比较结果时当作不同，画面停下后最多多发 `MOVING_PAUSE` 这么久。
    pub fn is_repeat(&mut self, gpu: &Gpu, source: usize, now: Instant) -> bool {
        let Some((texture, view)) = self.sources.get(source) else { return false };
        self.usage.frames += 1;
        if self.has_previous {
            let start = Instant::now();
            let is_same = self.compare(gpu, view) == Some(true);
            self.usage.compared += 1;
            self.usage.compare_time += start.elapsed();
            if is_same {
                self.usage.skipped += 1;
                self.still_frames += 1;
                if self.still_frames >= STILL_FRAMES {
                    self.changed_frames = 0;
                }
                return true;
            }
        }
        self.still_frames = 0;
        self.changed_frames = self.changed_frames.saturating_add(1);
        let is_due = self.kept_at.is_none_or(|kept| now.saturating_duration_since(kept) >= MOVING_PAUSE);
        self.has_previous = self.changed_frames < MOVING_FRAMES || is_due;
        if self.has_previous {
            self.kept_at = Some(now);
            // SAFETY: 两张纹理的大小和格式相同，都属于这个设备。
            unsafe { gpu.ctx.CopyResource(&self.previous, texture) };
        }
        false
    }

    /// 上一帧没有编码就被放弃时调用，下一帧即使相同也要发送。
    pub fn forget(&mut self) {
        self.has_previous = false;
        self.changed_frames = 0;
        self.still_frames = 0;
    }

    fn compare(&self, gpu: &Gpu, current: &ID3D11ShaderResourceView) -> Option<bool> {
        let context = &gpu.ctx;
        // SAFETY: 用到的对象都由这个设备创建，画完后解除绑定，不影响后面的颜色转换。
        unsafe {
            context.IASetInputLayout(None);
            context.IASetPrimitiveTopology(D3D_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
            context.VSSetShader(&self.vertex_shader, None);
            context.PSSetShader(&self.pixel_shader, None);
            context.RSSetState(&self.rasterizer);
            context.RSSetViewports(Some(&[self.viewport]));
            context.OMSetBlendState(None, None, u32::MAX);
            context.OMSetDepthStencilState(None, 0);
            context.OMSetRenderTargets(Some(&[Some(self.target.clone())]), None);
            context.PSSetShaderResources(0, Some(&[Some(current.clone()), Some(self.previous_view.clone())]));
            context.Begin(&self.query);
            context.Draw(3, 0);
            context.End(&self.query);
            context.OMSetRenderTargets(Some(&[None]), None);
            context.PSSetShaderResources(0, Some(&[None, None]));
        }
        self.wait_result(gpu).map(|has_difference| !has_difference)
    }

    fn wait_result(&self, gpu: &Gpu) -> Option<bool> {
        let deadline = Instant::now() + RESULT_WAIT;
        loop {
            let mut has_difference = BOOL(0);
            // SAFETY: 缓冲区大小就是 `BOOL` 的大小。封装过的方法分不清成功和还没有结果，所以直接看返回值。
            let status = unsafe {
                (Interface::vtable(&gpu.ctx).GetData)(
                    Interface::as_raw(&gpu.ctx),
                    Interface::as_raw(&self.query),
                    (&raw mut has_difference).cast(),
                    size_of::<BOOL>() as u32,
                    0,
                )
            };
            if status == S_OK {
                return Some(has_difference.as_bool());
            }
            if status.is_err() || Instant::now() >= deadline {
                return None;
            }
            std::thread::sleep(RESULT_POLL);
        }
    }
}

impl Drop for RepeatCheck {
    fn drop(&mut self) {
        let Usage { frames, compared, skipped, compare_time } = self.usage;
        let average = compare_time.as_secs_f64() * 1e3 / f64::from(compared.max(1));
        log!(
            "animated cover: {frames} frames, {compared} compared ({average:.1} ms each), {skipped} not encoded"
        );
    }
}

fn create_texture(gpu: &Gpu, shape: &D3D11_TEXTURE2D_DESC) -> Result<ID3D11Texture2D> {
    let mut texture = None;
    // SAFETY: `shape` 在调用期间有效，不提供初始内容。
    unsafe { gpu.device.CreateTexture2D(shape, None, Some(&mut texture)) }.context("CreateTexture2D(repeat frame)")?;
    texture.context("no texture for the repeat frame check")
}

fn create_target(gpu: &Gpu, width: u32, height: u32) -> Result<ID3D11RenderTargetView> {
    let texture = create_texture(
        gpu,
        &D3D11_TEXTURE2D_DESC {
            Width: width,
            Height: height,
            MipLevels: 1,
            ArraySize: 1,
            Format: DXGI_FORMAT_R8_UNORM,
            SampleDesc: DXGI_SAMPLE_DESC { Count: 1, Quality: 0 },
            Usage: D3D11_USAGE_DEFAULT,
            BindFlags: D3D11_BIND_RENDER_TARGET.0 as u32,
            ..Default::default()
        },
    )?;
    let mut view = None;
    // SAFETY: 纹理刚用同一个设备创建，带有渲染目标标记。
    unsafe { gpu.device.CreateRenderTargetView(&texture, None, Some(&mut view)) }
        .context("CreateRenderTargetView(repeat frame)")?;
    view.context("no render target for the repeat frame check")
}

fn create_shaders(gpu: &Gpu) -> Result<(ID3D11VertexShader, ID3D11PixelShader)> {
    let vertex_code = compile_hlsl(HLSL, s!("vs_main"), s!("vs_5_0"))?;
    let pixel_code = compile_hlsl(HLSL, s!("ps_main"), s!("ps_5_0"))?;
    let (mut vertex_shader, mut pixel_shader) = (None, None);
    // SAFETY: 两段代码都是刚编译出来的着色器。
    unsafe {
        gpu.device
            .CreateVertexShader(&vertex_code, None, Some(&mut vertex_shader))
            .context("CreateVertexShader(repeat frame)")?;
        gpu.device
            .CreatePixelShader(&pixel_code, None, Some(&mut pixel_shader))
            .context("CreatePixelShader(repeat frame)")?;
    }
    Ok((vertex_shader.context("no vertex shader")?, pixel_shader.context("no pixel shader")?))
}

fn create_rasterizer(gpu: &Gpu) -> Result<ID3D11RasterizerState> {
    let rules = D3D11_RASTERIZER_DESC { FillMode: D3D11_FILL_SOLID, CullMode: D3D11_CULL_NONE, ..Default::default() };
    let mut state = None;
    // SAFETY: `rules` 在调用期间有效。
    unsafe { gpu.device.CreateRasterizerState(&rules, Some(&mut state)) }
        .context("CreateRasterizerState(repeat frame)")?;
    state.context("no rasterizer state for the repeat frame check")
}

fn create_query(gpu: &Gpu) -> Result<ID3D11Query> {
    let kind = D3D11_QUERY_DESC { Query: D3D11_QUERY_OCCLUSION_PREDICATE, MiscFlags: 0 };
    let mut query = None;
    // SAFETY: `kind` 在调用期间有效。
    unsafe { gpu.device.CreateQuery(&kind, Some(&mut query)) }.context("CreateQuery(repeat frame)")?;
    query.context("no query for the repeat frame check")
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::capture::bgra_texture;

    /// 宽高都不是 8 的倍数，最右和最下的一块不完整。
    const WIDTH: u32 = 1021;
    const HEIGHT: u32 = 763;
    const FRAME: Duration = Duration::from_millis(33);

    fn fill(gpu: &Gpu, texture: &ID3D11Texture2D, changed: Option<(u32, u32)>) {
        let mut pixels = vec![0xFF20_4060_u32; (WIDTH * HEIGHT) as usize];
        if let Some((x, y)) = changed {
            pixels[(y * WIDTH + x) as usize] ^= 1;
        }
        // SAFETY: 像素数量等于纹理大小，每行的字节数和传入的一致。
        unsafe { gpu.ctx.UpdateSubresource(texture, 0, None, pixels.as_ptr().cast(), WIDTH * 4, 0) };
    }

    fn prepare(gpu: &Gpu) -> Result<(Vec<ID3D11Texture2D>, RepeatCheck)> {
        let sources = vec![bgra_texture(gpu, WIDTH, HEIGHT, 0)?, bgra_texture(gpu, WIDTH, HEIGHT, 0)?];
        let check = RepeatCheck::new(gpu, &sources)?;
        Ok((sources, check))
    }

    #[test]
    fn same_picture_in_another_texture_is_a_repeat() -> Result<()> {
        let now = Instant::now();
        let gpu = Gpu::warp()?;
        let (sources, mut check) = prepare(&gpu)?;
        fill(&gpu, &sources[0], None);
        fill(&gpu, &sources[1], None);
        assert!(!check.is_repeat(&gpu, 0, now), "第一帧没有可比较的画面");
        assert!(check.is_repeat(&gpu, 1, now));
        assert!(check.is_repeat(&gpu, 0, now));
        Ok(())
    }

    #[test]
    fn one_changed_pixel_is_noticed_anywhere() -> Result<()> {
        let now = Instant::now();
        let gpu = Gpu::warp()?;
        let (sources, mut check) = prepare(&gpu)?;
        for at in [(0, 0), (WIDTH - 1, 0), (0, HEIGHT - 1), (WIDTH - 1, HEIGHT - 1), (517, 389)] {
            check.forget();
            fill(&gpu, &sources[0], None);
            check.is_repeat(&gpu, 0, now);
            assert!(check.is_repeat(&gpu, 0, now));
            fill(&gpu, &sources[1], Some(at));
            assert!(!check.is_repeat(&gpu, 1, now), "没有发现 {at:?} 的变化");
            assert!(check.is_repeat(&gpu, 1, now), "变化后的画面应该成为下一次比较的依据");
        }
        Ok(())
    }

    #[test]
    fn a_moving_picture_is_rarely_compared() -> Result<()> {
        let gpu = Gpu::warp()?;
        let (sources, mut check) = prepare(&gpu)?;
        let start = Instant::now();
        // 2 秒的画面，每秒 30 帧，每帧都有变化
        for frame in 0..60 {
            fill(&gpu, &sources[0], Some((frame, 0)));
            assert!(!check.is_repeat(&gpu, 0, start + FRAME * frame));
        }
        let compared = check.usage.compared;
        assert!(compared <= 8, "画面一直在动，60 帧里比较了 {compared} 次");
        let still_from = (60..90).find(|&frame| check.is_repeat(&gpu, 0, start + FRAME * frame));
        assert!(still_from.is_some_and(|frame| frame <= 60 + 17), "画面停下后没有及时恢复比较：{still_from:?}");
        assert!((90..110).all(|frame| check.is_repeat(&gpu, 0, start + FRAME * frame)));
        Ok(())
    }

    /// 遮罩在两次内容变化之间重画时，会夹进和上一帧相同的画面。
    #[test]
    fn a_repeat_between_moving_frames_does_not_restart_comparing() -> Result<()> {
        let gpu = Gpu::warp()?;
        let (sources, mut check) = prepare(&gpu)?;
        let start = Instant::now();
        for frame in 0..60 {
            fill(&gpu, &sources[0], Some((frame - u32::from(frame % 3 == 2), 0)));
            check.is_repeat(&gpu, 0, start + FRAME * frame);
        }
        let compared = check.usage.compared;
        assert!(compared <= 16, "画面一直在动，60 帧里比较了 {compared} 次");
        Ok(())
    }

    #[test]
    fn a_dropped_picture_is_sent_again() -> Result<()> {
        let now = Instant::now();
        let gpu = Gpu::warp()?;
        let (sources, mut check) = prepare(&gpu)?;
        fill(&gpu, &sources[0], None);
        assert!(!check.is_repeat(&gpu, 0, now));
        check.forget();
        assert!(!check.is_repeat(&gpu, 0, now));
        assert!(check.is_repeat(&gpu, 0, now));
        Ok(())
    }
}
