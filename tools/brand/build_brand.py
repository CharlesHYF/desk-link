"""
生成 DeskLink 品牌矢量稿并导出各尺寸位图、ico 与 icns
创建日期：2026-12-04
修改日期：2026-12-04
"""

import io
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import uharfbuzz
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from PIL import Image

TOOL_DIR = Path(__file__).resolve().parent
FRONTEND_DIR = TOOL_DIR.parent.parent / "apps" / "desktop" / "frontend"
BRAND_DIR = FRONTEND_DIR / "src" / "assets" / "brand"
EXPORT_DIR = BRAND_DIR / "export"
PUBLIC_DIR = FRONTEND_DIR / "public"
FONT_PATH = TOOL_DIR / "source" / "Outfit-Bold.ttf"

# 品牌色取自方案 A 原图的像素众数
BLUE = "#0168EF"
TEAL = "#00BFB6"
NAVY = "#113156"
ON_DARK = "#F4F7FB"
WHITE = "#FFFFFF"

# 标志按 1024 网格绘制，线宽与转角半径全局统一
STROKE = 72
STROKE_RADIUS = STROKE // 2
GAP = 24
MARK_BOX = (40, 184, 872, 600)

# 字标与标志的比例取自原图：大写高度约为标志高度的 0.52
WORDMARK_TEXT = "DeskLink"
WORDMARK_SPLIT = 4
CAP_HEIGHT = 312
WORDMARK_GAP = 136
LOGO_PAD = 24

# 应用图标遵循 Apple 图标网格：1024 画布、四边 100 安全边距
ICON_SIZE = 1024
ICON_INSET = 100
ICON_RADIUS = 184
ICON_MARK_SCALE = 0.70

APP_ICON_PNG_SIZES = [16, 32, 64, 128, 256, 512, 1024]
WINDOWS_ICO_SIZES = [16, 24, 32, 48, 64, 128, 256]
FAVICON_SIZES = [16, 32, 48]
ICNS_SPECS = [
    ("icon_16x16.png", 16),
    ("icon_16x16@2x.png", 32),
    ("icon_32x32.png", 32),
    ("icon_32x32@2x.png", 64),
    ("icon_128x128.png", 128),
    ("icon_128x128@2x.png", 256),
    ("icon_256x256.png", 256),
    ("icon_256x256@2x.png", 512),
    ("icon_512x512.png", 512),
    ("icon_512x512@2x.png", 1024),
]

# 蓝屏外框与 S 形连线是同一笔，右侧上段平头收尾，下段经两个等半径弯进入横线
LINK_PATH = (
    "M604 344V292A72 72 0 0 0 532 220H148A72 72 0 0 0 76 292V476"
    "A72 72 0 0 0 148 548H300A72 72 0 0 0 372 476A72 72 0 0 1 444 404H604"
)
LINK_GAP_PATH = "M260 548H300A72 72 0 0 0 372 476A72 72 0 0 1 444 404H604"
SPARKLE_PATH = "M720 480Q734 542 796 556Q734 570 720 632Q706 570 644 556Q706 542 720 480Z"
SPARK_RAYS_PATH = "M764 460V428M801 475L823 453M816 512H848"


def build_mark_body(prefix: str) -> str:
    """
    拼出标志图形的 SVG 片段，坐标位于 1024 网格
    :param prefix: 遮罩 id 前缀，避免同页多次内联时冲突
    :return: SVG 片段
    """
    mask_id = f"{prefix}-gap"
    lines = [
        "<defs>",
        f"<mask id=\"{mask_id}\" maskUnits=\"userSpaceOnUse\" x=\"0\" y=\"0\" width=\"1024\" height=\"1024\">",
        "<rect width=\"1024\" height=\"1024\" fill=\"#FFFFFF\"/>",
        f"<path d=\"{LINK_GAP_PATH}\" fill=\"none\" stroke=\"#000000\" stroke-width=\"{STROKE + GAP * 2}\" stroke-linecap=\"round\"/>",
        "</mask>",
        "</defs>",
        f"<g mask=\"url(#{mask_id})\">",
        f"<rect x=\"384\" y=\"368\" width=\"528\" height=\"336\" rx=\"72\" fill=\"{TEAL}\"/>",
        "</g>",
        f"<rect x=\"624\" y=\"700\" width=\"48\" height=\"44\" fill=\"{TEAL}\"/>",
        f"<rect x=\"536\" y=\"740\" width=\"224\" height=\"44\" rx=\"22\" fill=\"{TEAL}\"/>",
        f"<path d=\"{LINK_PATH}\" fill=\"none\" stroke=\"{BLUE}\" stroke-width=\"{STROKE}\" stroke-linejoin=\"round\"/>",
        f"<circle cx=\"604\" cy=\"404\" r=\"{STROKE_RADIUS}\" fill=\"{BLUE}\"/>",
        f"<rect x=\"236\" y=\"580\" width=\"40\" height=\"44\" fill=\"{BLUE}\"/>",
        f"<rect x=\"168\" y=\"620\" width=\"176\" height=\"40\" rx=\"20\" fill=\"{BLUE}\"/>",
        f"<path d=\"{SPARKLE_PATH}\" fill=\"{WHITE}\" stroke=\"{WHITE}\" stroke-width=\"12\" stroke-linejoin=\"round\"/>",
        f"<path d=\"{SPARK_RAYS_PATH}\" fill=\"none\" stroke=\"{WHITE}\" stroke-width=\"16\" stroke-linecap=\"round\"/>",
    ]
    return "\n".join(lines)


def wrap_svg(view_box: str, width: int, height: int, title: str, body: str) -> str:
    """
    包装成独立 SVG 文件
    :param view_box: viewBox 取值
    :param width: 默认宽度
    :param height: 默认高度
    :param title: 无障碍标题
    :param body: 图形片段
    :return: 完整 SVG 文本
    """
    head = (
        f"<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"{view_box}\" width=\"{width}\" height=\"{height}\" "
        f"role=\"img\" aria-label=\"{title}\">"
    )
    return f"{head}\n<title>{title}</title>\n{body}\n</svg>\n"


def shape_wordmark(font_path: Path) -> list[tuple[str, float]]:
    """
    用 HarfBuzz 排版字标并把每个字形转成路径，保留字体自带的字偶距
    :param font_path: 字体文件
    :return: 每个字形的路径与其横向起点，单位为字体单位
    """
    font_bytes = font_path.read_bytes()
    hb_font = uharfbuzz.Font(uharfbuzz.Face(font_bytes))
    buffer = uharfbuzz.Buffer()
    buffer.add_str(WORDMARK_TEXT)
    buffer.guess_segment_properties()
    uharfbuzz.shape(hb_font, buffer, {"kern": True, "liga": False})
    tt_font = TTFont(io.BytesIO(font_bytes))
    glyph_order = tt_font.getGlyphOrder()
    glyphs: list[tuple[str, float]] = []
    pen_x = 0.0
    for info, position in zip(buffer.glyph_infos, buffer.glyph_positions):
        glyph_name = glyph_order[info.codepoint]
        glyphs.append((glyph_name, pen_x + position.x_offset))
        pen_x += position.x_advance
    return glyphs


def build_wordmark(font_path: Path, origin_x: float, baseline: float, first_color: str, second_color: str) -> tuple[str, float]:
    """
    生成字标路径，前半段与后半段分别着色
    :param font_path: 字体文件
    :param origin_x: 字标左端横坐标
    :param baseline: 基线纵坐标
    :param first_color: "Desk" 的颜色
    :param second_color: "Link" 的颜色
    :return: SVG 片段与字标右端横坐标
    """
    tt_font = TTFont(str(font_path))
    glyph_set = tt_font.getGlyphSet()
    cap_height = tt_font["OS/2"].sCapHeight
    scale = CAP_HEIGHT / cap_height
    glyphs = shape_wordmark(font_path)
    parts = [[], []]
    right_edge = origin_x
    index = 0
    for glyph_name, glyph_x in glyphs:
        svg_pen = SVGPathPen(glyph_set, ntos=lambda value: f"{value:.1f}".rstrip("0").rstrip("."))
        offset_x = origin_x + glyph_x * scale
        transform_pen = TransformPen(svg_pen, (scale, 0, 0, -scale, offset_x, baseline))
        glyph_set[glyph_name].draw(transform_pen)
        parts[0 if index < WORDMARK_SPLIT else 1].append(svg_pen.getCommands())
        bounds = glyph_set[glyph_name]
        advance_right = offset_x + bounds.width * scale
        if advance_right > right_edge:
            right_edge = advance_right
        index += 1
    body = "\n".join([
        f"<path fill=\"{first_color}\" d=\"{''.join(parts[0])}\"/>",
        f"<path fill=\"{second_color}\" d=\"{''.join(parts[1])}\"/>",
    ])
    return body, right_edge


def build_logo(font_path: Path, desk_color: str, prefix: str, title: str) -> str:
    """
    生成横版标志：左侧图形，右侧字标，大写高度居中对齐图形
    :param font_path: 字体文件
    :param desk_color: "Desk" 的颜色，深浅底各用一套
    :param prefix: 遮罩 id 前缀
    :param title: 无障碍标题
    :return: 完整 SVG 文本
    """
    mark_x, mark_y, mark_w, mark_h = MARK_BOX
    word_x = mark_w + WORDMARK_GAP
    baseline = mark_h / 2 + CAP_HEIGHT / 2
    word_body, word_right = build_wordmark(font_path, word_x, baseline, desk_color, BLUE)
    total_w = int(round(word_right)) + LOGO_PAD * 2
    total_h = mark_h + LOGO_PAD * 2
    body = "\n".join([
        f"<g transform=\"translate({LOGO_PAD - mark_x} {LOGO_PAD - mark_y})\">",
        build_mark_body(prefix),
        "</g>",
        f"<g transform=\"translate({LOGO_PAD} {LOGO_PAD})\">",
        word_body,
        "</g>",
    ])
    return wrap_svg(f"0 0 {total_w} {total_h}", total_w // 4, total_h // 4, title, body)


def squircle_path(left: float, top: float, size: float, radius: float) -> str:
    """
    生成连续曲率圆角矩形，系数取自 iOS 连续圆角的贝塞尔近似
    :param left: 左上角横坐标
    :param top: 左上角纵坐标
    :param size: 边长
    :param radius: 名义圆角半径
    :return: path 的 d 属性
    """
    right = left + size
    bottom = top + size
    r = radius

    def fmt(value: float) -> str:
        """
        坐标保留一位小数
        :param value: 坐标
        :return: 文本
        """
        return f"{value:.1f}".rstrip("0").rstrip(".")

    def pt(x: float, y: float) -> str:
        """
        拼出坐标对
        :param x: 横坐标
        :param y: 纵坐标
        :return: 文本
        """
        return f"{fmt(x)} {fmt(y)}"

    segments = [
        f"M{pt(left + 1.52866483 * r, top)}",
        f"H{fmt(right - 1.52866483 * r)}",
        f"C{pt(right - 1.08849323 * r, top)} {pt(right - 0.86840701 * r, top + 0.02221656 * r)} {pt(right - 0.63149399 * r, top + 0.07491100 * r)}",
        f"C{pt(right - 0.37282392 * r, top + 0.16905899 * r)} {pt(right - 0.16905899 * r, top + 0.37282392 * r)} {pt(right - 0.07491100 * r, top + 0.63149399 * r)}",
        f"C{pt(right - 0.02221656 * r, top + 0.86840701 * r)} {pt(right, top + 1.08849323 * r)} {pt(right, top + 1.52866483 * r)}",
        f"V{fmt(bottom - 1.52866483 * r)}",
        f"C{pt(right, bottom - 1.08849323 * r)} {pt(right - 0.02221656 * r, bottom - 0.86840701 * r)} {pt(right - 0.07491100 * r, bottom - 0.63149399 * r)}",
        f"C{pt(right - 0.16905899 * r, bottom - 0.37282392 * r)} {pt(right - 0.37282392 * r, bottom - 0.16905899 * r)} {pt(right - 0.63149399 * r, bottom - 0.07491100 * r)}",
        f"C{pt(right - 0.86840701 * r, bottom - 0.02221656 * r)} {pt(right - 1.08849323 * r, bottom)} {pt(right - 1.52866483 * r, bottom)}",
        f"H{fmt(left + 1.52866483 * r)}",
        f"C{pt(left + 1.08849323 * r, bottom)} {pt(left + 0.86840701 * r, bottom - 0.02221656 * r)} {pt(left + 0.63149399 * r, bottom - 0.07491100 * r)}",
        f"C{pt(left + 0.37282392 * r, bottom - 0.16905899 * r)} {pt(left + 0.16905899 * r, bottom - 0.37282392 * r)} {pt(left + 0.07491100 * r, bottom - 0.63149399 * r)}",
        f"C{pt(left + 0.02221656 * r, bottom - 0.86840701 * r)} {pt(left, bottom - 1.08849323 * r)} {pt(left, bottom - 1.52866483 * r)}",
        f"V{fmt(top + 1.52866483 * r)}",
        f"C{pt(left, top + 1.08849323 * r)} {pt(left + 0.02221656 * r, top + 0.86840701 * r)} {pt(left + 0.07491100 * r, top + 0.63149399 * r)}",
        f"C{pt(left + 0.16905899 * r, top + 0.37282392 * r)} {pt(left + 0.37282392 * r, top + 0.16905899 * r)} {pt(left + 0.63149399 * r, top + 0.07491100 * r)}",
        f"C{pt(left + 0.86840701 * r, top + 0.02221656 * r)} {pt(left + 1.08849323 * r, top)} {pt(left + 1.52866483 * r, top)}",
        "Z",
    ]
    return "".join(segments)


def build_app_icon(inset: int, radius: int) -> str:
    """
    生成应用图标：深海军蓝底、两团柔光、标志居中
    :param inset: 图标主体到画布边缘的距离，导出小尺寸 ico 时取 0 让主体铺满
    :param radius: 名义圆角半径
    :return: 完整 SVG 文本
    """
    body_size = ICON_SIZE - inset * 2
    scale = ICON_MARK_SCALE * body_size / (ICON_SIZE - ICON_INSET * 2)
    mark_x, mark_y, mark_w, mark_h = MARK_BOX
    mark_cx = mark_x + mark_w / 2
    mark_cy = mark_y + mark_h / 2
    tile = squircle_path(inset, inset, body_size, radius)
    body = "\n".join([
        "<defs>",
        "<linearGradient id=\"icon-bg\" x1=\"0\" y1=\"0\" x2=\"0\" y2=\"1\">",
        "<stop offset=\"0\" stop-color=\"#10264A\"/>",
        "<stop offset=\"1\" stop-color=\"#060D1C\"/>",
        "</linearGradient>",
        "<radialGradient id=\"icon-glow-blue\" cx=\"0.38\" cy=\"0.44\" r=\"0.42\">",
        f"<stop offset=\"0\" stop-color=\"{BLUE}\" stop-opacity=\"0.42\"/>",
        f"<stop offset=\"1\" stop-color=\"{BLUE}\" stop-opacity=\"0\"/>",
        "</radialGradient>",
        "<radialGradient id=\"icon-glow-teal\" cx=\"0.62\" cy=\"0.58\" r=\"0.40\">",
        f"<stop offset=\"0\" stop-color=\"{TEAL}\" stop-opacity=\"0.34\"/>",
        f"<stop offset=\"1\" stop-color=\"{TEAL}\" stop-opacity=\"0\"/>",
        "</radialGradient>",
        "<linearGradient id=\"icon-rim\" x1=\"0\" y1=\"0\" x2=\"0\" y2=\"1\">",
        "<stop offset=\"0\" stop-color=\"#FFFFFF\" stop-opacity=\"0.18\"/>",
        "<stop offset=\"0.5\" stop-color=\"#FFFFFF\" stop-opacity=\"0.04\"/>",
        "<stop offset=\"1\" stop-color=\"#FFFFFF\" stop-opacity=\"0.08\"/>",
        "</linearGradient>",
        "<clipPath id=\"icon-clip\">",
        f"<path d=\"{tile}\"/>",
        "</clipPath>",
        "</defs>",
        f"<path d=\"{tile}\" fill=\"url(#icon-bg)\"/>",
        "<g clip-path=\"url(#icon-clip)\">",
        f"<rect x=\"{inset}\" y=\"{inset}\" width=\"{body_size}\" height=\"{body_size}\" fill=\"url(#icon-glow-blue)\"/>",
        f"<rect x=\"{inset}\" y=\"{inset}\" width=\"{body_size}\" height=\"{body_size}\" fill=\"url(#icon-glow-teal)\"/>",
        "</g>",
        f"<path d=\"{tile}\" fill=\"none\" stroke=\"url(#icon-rim)\" stroke-width=\"4\"/>",
        f"<g transform=\"translate(512 512) scale({scale:.4f}) translate({-mark_cx:g} {-mark_cy:g})\">",
        build_mark_body("icon"),
        "</g>",
    ])
    return wrap_svg(f"0 0 {ICON_SIZE} {ICON_SIZE}", ICON_SIZE, ICON_SIZE, "DeskLink", body)


def render_png(svg_text: str, size: int, target: Path) -> None:
    """
    用 rsvg-convert 把 SVG 栅格化为指定边长的 PNG
    :param svg_text: SVG 文本
    :param size: 输出边长
    :param target: 输出路径
    """
    subprocess.run(
        ["rsvg-convert", "--width", str(size), "--height", str(size), "--keep-aspect-ratio", "--output", str(target)],
        input=svg_text.encode("utf-8"),
        check=True,
    )


def write_ico(svg_text: str, sizes: list[int], target: Path, work_dir: Path) -> None:
    """
    每个尺寸单独栅格化后合成多尺寸 ico，避免由大图缩小导致发虚
    :param svg_text: SVG 文本
    :param sizes: 尺寸列表
    :param target: 输出路径
    :param work_dir: 临时目录
    """
    frames: list[Image.Image] = []
    for size in sizes:
        frame_path = work_dir / f"ico-{target.stem}-{size}.png"
        render_png(svg_text, size, frame_path)
        frames.append(Image.open(frame_path).convert("RGBA"))
    largest = frames[-1]
    pairs: list[tuple[int, int]] = []
    for size in sizes:
        pairs.append((size, size))
    largest.save(target, format="ICO", sizes=pairs, append_images=frames[:-1])


def main() -> int:
    """
    生成全部品牌文件
    :return: 进程退出码
    """
    if shutil.which("rsvg-convert") is None or shutil.which("iconutil") is None:
        print("缺少 rsvg-convert 或 iconutil，无法导出位图", file=sys.stderr)
        return 1
    EXPORT_DIR.mkdir(parents=True, exist_ok=True)
    PUBLIC_DIR.mkdir(parents=True, exist_ok=True)

    mark_x, mark_y, mark_w, mark_h = MARK_BOX
    offset_x = (ICON_SIZE - mark_w) // 2 - mark_x
    offset_y = (ICON_SIZE - mark_h) // 2 - mark_y
    mark_body = f"<g transform=\"translate({offset_x} {offset_y})\">\n{build_mark_body('mark')}\n</g>"
    files = {
        "desklink-mark.svg": wrap_svg("0 0 1024 1024", 64, 64, "DeskLink", mark_body),
        "desklink-logo.svg": build_logo(FONT_PATH, NAVY, "logo", "DeskLink"),
        "desklink-logo-dark.svg": build_logo(FONT_PATH, ON_DARK, "logo-dark", "DeskLink"),
        "desklink-app-icon.svg": build_app_icon(ICON_INSET, ICON_RADIUS),
    }
    for name, text in files.items():
        (BRAND_DIR / name).write_text(text, encoding="utf-8")
        print(f"写入 {BRAND_DIR / name}")

    app_icon = files["desklink-app-icon.svg"]
    full_bleed_icon = build_app_icon(0, int(ICON_RADIUS * ICON_SIZE / (ICON_SIZE - ICON_INSET * 2)))
    for size in APP_ICON_PNG_SIZES:
        render_png(app_icon, size, EXPORT_DIR / f"desklink-app-icon-{size}.png")
    print(f"导出 PNG {APP_ICON_PNG_SIZES}")

    with tempfile.TemporaryDirectory() as temp_name:
        work_dir = Path(temp_name)
        iconset = work_dir / "DeskLink.iconset"
        iconset.mkdir()
        for file_name, size in ICNS_SPECS:
            render_png(app_icon, size, iconset / file_name)
        subprocess.run(["iconutil", "--convert", "icns", "--output", str(EXPORT_DIR / "desklink.icns"), str(iconset)], check=True)
        write_ico(full_bleed_icon, WINDOWS_ICO_SIZES, EXPORT_DIR / "desklink.ico", work_dir)
        write_ico(full_bleed_icon, FAVICON_SIZES, PUBLIC_DIR / "favicon.ico", work_dir)
    (PUBLIC_DIR / "favicon.svg").write_text(full_bleed_icon, encoding="utf-8")
    print("导出 desklink.icns、desklink.ico、favicon.ico、favicon.svg")
    return 0


if __name__ == "__main__":
    sys.exit(main())
