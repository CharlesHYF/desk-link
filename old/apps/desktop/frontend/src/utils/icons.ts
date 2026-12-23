/**
 * 组件库使用的 SVG 图标字符串集合
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */

const SMALL_VIEWBOX = 16;

const LARGE_VIEWBOX = 24;

const DEFAULT_STROKE_WIDTH = 1.8;

/**
 * 组装描边风格的 SVG 字符串
 * @param pathMarkup SVG 内部图形标记
 * @param viewBoxSize 视口边长
 * @param strokeWidth 描边宽度
 */
export function buildStrokeIcon(pathMarkup: string, viewBoxSize: number = SMALL_VIEWBOX, strokeWidth: number = DEFAULT_STROKE_WIDTH): string {
	return `<svg viewBox="0 0 ${viewBoxSize} ${viewBoxSize}" fill="none" stroke="currentColor" stroke-width="${strokeWidth}" stroke-linecap="round" stroke-linejoin="round">${pathMarkup}</svg>`;
}

export const ICONS = {
	x: buildStrokeIcon("<path d=\"M4 4l8 8M12 4l-8 8\"/>"),
	search: buildStrokeIcon("<circle cx=\"7\" cy=\"7\" r=\"4.5\"/><path d=\"M10.5 10.5L14 14\"/>"),
	dleft: buildStrokeIcon("<path d=\"M8 3.5L3.5 8 8 12.5M12.5 3.5L8 8l4.5 4.5\"/>"),
	dright: buildStrokeIcon("<path d=\"M8 3.5l4.5 4.5L8 12.5M3.5 3.5L8 8l-4.5 4.5\"/>"),
	alert: buildStrokeIcon("<circle cx=\"12\" cy=\"12\" r=\"8.5\"/><path d=\"M12 7.5v5M12 16v.01\"/>", LARGE_VIEWBOX, 1.6),
	home: buildStrokeIcon("<path d=\"M4 10.5L12 4l8 6.5V19a1 1 0 01-1 1h-4.5v-5.5h-5V20H5a1 1 0 01-1-1z\"/>", LARGE_VIEWBOX, 1.7),
	grid: buildStrokeIcon("<rect x=\"4\" y=\"4\" width=\"6.5\" height=\"6.5\" rx=\"1.5\"/><rect x=\"13.5\" y=\"4\" width=\"6.5\" height=\"6.5\" rx=\"1.5\"/><rect x=\"4\" y=\"13.5\" width=\"6.5\" height=\"6.5\" rx=\"1.5\"/><rect x=\"13.5\" y=\"13.5\" width=\"6.5\" height=\"6.5\" rx=\"1.5\"/>", LARGE_VIEWBOX, 1.7),
	users: buildStrokeIcon("<circle cx=\"9\" cy=\"8.5\" r=\"3.5\"/><path d=\"M3 19.5c.6-3 3-5 6-5s5.4 2 6 5M15.5 5.3a3.5 3.5 0 010 6.4M17.5 14.8c1.8.7 3 2.4 3.5 4.7\"/>", LARGE_VIEWBOX, 1.7),
	folder: buildStrokeIcon("<path d=\"M3.5 7.5A1.5 1.5 0 015 6h4.2l2 2H19a1.5 1.5 0 011.5 1.5v8A1.5 1.5 0 0119 19H5a1.5 1.5 0 01-1.5-1.5z\"/>", LARGE_VIEWBOX, 1.7),
	settings: buildStrokeIcon("<circle cx=\"12\" cy=\"12\" r=\"3\"/><path d=\"M12 3.5v2M12 18.5v2M3.5 12h2M18.5 12h2M6 6l1.4 1.4M16.6 16.6L18 18M6 18l1.4-1.4M16.6 7.4L18 6\"/>", LARGE_VIEWBOX, 1.7),
	bell: buildStrokeIcon("<path d=\"M6 16.5V11a6 6 0 0112 0v5.5l1.5 2h-15zM10 20.5a2 2 0 004 0\"/>", LARGE_VIEWBOX, 1.7),
	chart: buildStrokeIcon("<path d=\"M4 20h16M7 16v-5M12 16V7M17 16v-8\"/>", LARGE_VIEWBOX, 1.8),
	layers: buildStrokeIcon("<path d=\"M12 4l8.5 4.5L12 13 3.5 8.5z\"/><path d=\"M3.5 12.5L12 17l8.5-4.5M3.5 16.5L12 21l8.5-4.5\"/>", LARGE_VIEWBOX, 1.7),
	help: buildStrokeIcon("<circle cx=\"12\" cy=\"12\" r=\"8.5\"/><path d=\"M9.6 9.5a2.5 2.5 0 014.8.9c0 1.7-2.4 2.1-2.4 3.6M12 17v.01\"/>", LARGE_VIEWBOX, 1.7),
	fold: buildStrokeIcon("<rect x=\"3.5\" y=\"4.5\" width=\"17\" height=\"15\" rx=\"2\"/><path d=\"M9 4.5v15M15.5 10l-2 2 2 2\"/>", LARGE_VIEWBOX, 1.7),
	user: buildStrokeIcon("<circle cx=\"12\" cy=\"8.5\" r=\"4\"/><path d=\"M4.5 20c.8-3.5 3.8-6 7.5-6s6.7 2.5 7.5 6\"/>", LARGE_VIEWBOX, 1.7),
	compass: buildStrokeIcon("<circle cx=\"12\" cy=\"12\" r=\"8.5\"/><path d=\"M15.5 8.5l-2 5-5 2 2-5z\"/>", LARGE_VIEWBOX, 1.7),
	copy: buildStrokeIcon("<rect x=\"5.5\" y=\"5.5\" width=\"8\" height=\"8\" rx=\"1.5\"/><path d=\"M10.5 5.5V3.8A1.3 1.3 0 009.2 2.5H3.8A1.3 1.3 0 002.5 3.8v5.4a1.3 1.3 0 001.3 1.3h1.7\"/>", SMALL_VIEWBOX, 1.5),
	send: buildStrokeIcon("<path d=\"M8 13V3M3.5 7.5L8 3l4.5 4.5\"/>", SMALL_VIEWBOX, 2),
	clip: buildStrokeIcon("<path d=\"M13.5 7.5l-5.6 5.6a3.3 3.3 0 01-4.7-4.7l5.8-5.8a2.2 2.2 0 013.1 3.1L6.4 11.4a1.1 1.1 0 01-1.6-1.6l5.2-5.2\"/>", SMALL_VIEWBOX, 1.5),
	spark: buildStrokeIcon("<path d=\"M8 1.8l1.5 4.2 4.2 1.5-4.2 1.5L8 13.2 6.5 9 2.3 7.5 6.5 6z\"/>", SMALL_VIEWBOX, 1.4),
	brain: buildStrokeIcon("<path d=\"M8 3a2.2 2.2 0 00-4.2.8A2.3 2.3 0 002.5 8a2.3 2.3 0 001.3 3.9A2.2 2.2 0 008 13M8 3a2.2 2.2 0 014.2.8A2.3 2.3 0 0113.5 8a2.3 2.3 0 01-1.3 3.9A2.2 2.2 0 018 13M8 3v10\"/>", SMALL_VIEWBOX, 1.3),
	tool: buildStrokeIcon("<path d=\"M10.2 2.8a3.5 3.5 0 00-4.6 4.4L2.5 10.3a1.4 1.4 0 002 2l3.1-3.1a3.5 3.5 0 004.4-4.6L10 6.6 9 6.4l-.3-1z\"/>", SMALL_VIEWBOX, 1.4),
	up: buildStrokeIcon("<path d=\"M5 7l2.5-4.5c.9 0 1.6.7 1.6 1.6V6h3.3a1.4 1.4 0 011.4 1.6l-.7 4.6a1.4 1.4 0 01-1.4 1.2H5M5 7H3v6.4h2\"/>", SMALL_VIEWBOX, 1.4),
	down: buildStrokeIcon("<path d=\"M11 9l-2.5 4.5c-.9 0-1.6-.7-1.6-1.6V10H3.6A1.4 1.4 0 012.2 8.4l.7-4.6A1.4 1.4 0 014.3 2.6H11M11 9h2V2.6h-2\"/>", SMALL_VIEWBOX, 1.4),
	globe: buildStrokeIcon("<circle cx=\"8\" cy=\"8\" r=\"6\"/><path d=\"M2 8h12M8 2c1.7 1.8 2.5 3.8 2.5 6S9.7 12.2 8 14C6.3 12.2 5.5 10.2 5.5 8S6.3 3.8 8 2z\"/>", SMALL_VIEWBOX, 1.3),
	bold: buildStrokeIcon("<path d=\"M4.5 3h4a2.5 2.5 0 010 5h-4zM4.5 8h4.8a2.5 2.5 0 010 5H4.5z\"/>", SMALL_VIEWBOX, 1.7),
	italic: buildStrokeIcon("<path d=\"M10 3H6.5M9.5 13H6M9 3L7 13\"/>", SMALL_VIEWBOX, 1.6),
	code: buildStrokeIcon("<path d=\"M5.5 4.5L2 8l3.5 3.5M10.5 4.5L14 8l-3.5 3.5\"/>", SMALL_VIEWBOX, 1.6),
	link: buildStrokeIcon("<path d=\"M7 9a3 3 0 004.2.2l2-2a3 3 0 00-4.2-4.2l-.8.8M9 7a3 3 0 00-4.2-.2l-2 2A3 3 0 007 13l.8-.8\"/>", SMALL_VIEWBOX, 1.5),
	list: buildStrokeIcon("<path d=\"M6 4h7.5M6 8h7.5M6 12h7.5M2.5 4h.01M2.5 8h.01M2.5 12h.01\"/>", SMALL_VIEWBOX, 1.7),
	quote: buildStrokeIcon("<path d=\"M3 4h4v4H4.5L3 11zM9 4h4v4h-2.5L9 11z\"/>", SMALL_VIEWBOX, 1.4),
	heading: buildStrokeIcon("<path d=\"M3.5 3v10M11.5 3v10M3.5 8h8\"/>", SMALL_VIEWBOX, 1.7),
	eyeOff: buildStrokeIcon("<path d=\"M2 2l12 12M6.6 3.7A6.6 6.6 0 018 3.5C12.1 3.5 14.5 8 14.5 8a11 11 0 01-2 2.6M4.3 5.1A11 11 0 001.5 8S3.9 12.5 8 12.5a6.4 6.4 0 002.9-.7M6.6 6.6a2 2 0 002.8 2.8\"/>", SMALL_VIEWBOX, 1.5),
	arrowUp: buildStrokeIcon("<path d=\"M8 13V3.5M4 7.5L8 3.5l4 4\"/>", SMALL_VIEWBOX, 1.8),
	arrowDown: buildStrokeIcon("<path d=\"M8 3v9.5M4 8.5l4 4 4-4\"/>", SMALL_VIEWBOX, 1.8),
	back: buildStrokeIcon("<path d=\"M15 5l-7 7 7 7\"/>", LARGE_VIEWBOX, 2),
	share: buildStrokeIcon("<path d=\"M8 10V2.5M5 5.5l3-3 3 3M3.5 8v4.5a1 1 0 001 1h7a1 1 0 001-1V8\"/>", SMALL_VIEWBOX, 1.6),
	plus: buildStrokeIcon("<path d=\"M8 3.5v9M3.5 8h9\"/>"),
	minus: buildStrokeIcon("<path d=\"M3.5 8h9\"/>"),
	chev: buildStrokeIcon("<path d=\"M4 6l4 4 4-4\"/>"),
	check: buildStrokeIcon("<path d=\"M3.5 8.5l3 3 6-7\"/>", SMALL_VIEWBOX, 2),
	left: buildStrokeIcon("<path d=\"M10 3.5L5.5 8l4.5 4.5\"/>"),
	right: buildStrokeIcon("<path d=\"M6 3.5L10.5 8 6 12.5\"/>"),
	sort: buildStrokeIcon("<path d=\"M8 3v10M4.5 9.5L8 13l3.5-3.5\"/>", SMALL_VIEWBOX, 1.7),
	upload: buildStrokeIcon("<path d=\"M12 15V4M7.5 8.5L12 4l4.5 4.5M4 15v3.5A1.5 1.5 0 005.5 20h13a1.5 1.5 0 001.5-1.5V15\"/>", LARGE_VIEWBOX, 1.7),
	trash: buildStrokeIcon("<path d=\"M2.5 4.5h11M6.5 4.5V2.8h3v1.7M4 4.5l.7 8.7h6.6l.7-8.7\"/>", SMALL_VIEWBOX, 1.6),
	eye: buildStrokeIcon("<path d=\"M1.5 8S3.9 3.5 8 3.5 14.5 8 14.5 8 12.1 12.5 8 12.5 1.5 8 1.5 8z\"/><circle cx=\"8\" cy=\"8\" r=\"2\"/>", SMALL_VIEWBOX, 1.6),
	retry: buildStrokeIcon("<path d=\"M13.2 8A5.2 5.2 0 1111.6 4.3M13.2 2.3v2.9h-2.9\"/>", SMALL_VIEWBOX, 1.6),
	download: buildStrokeIcon("<path d=\"M8 2.5v8M4.5 7.5L8 11l3.5-3.5M3 13.5h10\"/>", SMALL_VIEWBOX, 1.6),
	zoomIn: buildStrokeIcon("<circle cx=\"11\" cy=\"11\" r=\"6.5\"/><path d=\"M16 16l4 4M11 8.2v5.6M8.2 11h5.6\"/>", LARGE_VIEWBOX, 1.7),
	zoomOut: buildStrokeIcon("<circle cx=\"11\" cy=\"11\" r=\"6.5\"/><path d=\"M16 16l4 4M8.2 11h5.6\"/>", LARGE_VIEWBOX, 1.7),
	rotate: buildStrokeIcon("<path d=\"M4.5 12a7.5 7.5 0 107.5-7.5c-2.2 0-4.1.9-5.5 2.4L4.5 9M4.5 4.5V9H9\"/>", LARGE_VIEWBOX, 1.7),
	prev: buildStrokeIcon("<path d=\"M15 5l-7 7 7 7\"/>", LARGE_VIEWBOX, 1.8),
	next: buildStrokeIcon("<path d=\"M9 5l7 7-7 7\"/>", LARGE_VIEWBOX, 1.8),
	empty: buildStrokeIcon("<path d=\"M3 13l2.6-7.2A1.5 1.5 0 017 4.8h10a1.5 1.5 0 011.4 1L21 13M3 13v5.5A1.5 1.5 0 004.5 20h15a1.5 1.5 0 001.5-1.5V13M3 13h5l1.5 2.5h5L16 13h5\"/>", LARGE_VIEWBOX, 1.5),
	calendar: buildStrokeIcon("<rect x=\"3.5\" y=\"5\" width=\"17\" height=\"15.5\" rx=\"2.5\"/><path d=\"M3.5 10h17M8.5 3v4M15.5 3v4\"/>", LARGE_VIEWBOX, 1.7),
	clock: buildStrokeIcon("<circle cx=\"12\" cy=\"12\" r=\"8.5\"/><path d=\"M12 7.5V12l3 2\"/>", LARGE_VIEWBOX, 1.7),
	file: buildStrokeIcon("<path d=\"M4 1.8h5l3 3v9.4H4z\"/><path d=\"M9 1.8v3h3\"/>", SMALL_VIEWBOX, 1.4),
	heart: buildStrokeIcon("<path d=\"M8 13.5s-5.5-3.2-5.5-7A3 3 0 018 4.6a3 3 0 015.5 1.9c0 3.8-5.5 7-5.5 7z\"/>", SMALL_VIEWBOX, 1.5),
	message: buildStrokeIcon("<path d=\"M2.5 3.5h11v7.5H6L3 13.5V11H2.5z\"/>", SMALL_VIEWBOX, 1.5),
	more: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><circle cx=\"3.5\" cy=\"8\" r=\"1.3\"/><circle cx=\"8\" cy=\"8\" r=\"1.3\"/><circle cx=\"12.5\" cy=\"8\" r=\"1.3\"/></svg>",
	stop: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><rect x=\"4\" y=\"4\" width=\"8\" height=\"8\" rx=\"1.5\"/></svg>",
	grip: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><circle cx=\"6\" cy=\"4\" r=\"1.2\"/><circle cx=\"10\" cy=\"4\" r=\"1.2\"/><circle cx=\"6\" cy=\"8\" r=\"1.2\"/><circle cx=\"10\" cy=\"8\" r=\"1.2\"/><circle cx=\"6\" cy=\"12\" r=\"1.2\"/><circle cx=\"10\" cy=\"12\" r=\"1.2\"/></svg>",
	success: "<svg viewBox=\"0 0 20 20\" fill=\"currentColor\"><path fill-rule=\"evenodd\" d=\"M10 18a8 8 0 100-16 8 8 0 000 16zm3.7-9.3a1 1 0 00-1.4-1.4L9 10.6 7.7 9.3a1 1 0 00-1.4 1.4l2 2a1 1 0 001.4 0l4-4z\" clip-rule=\"evenodd\"/></svg>",
	error: "<svg viewBox=\"0 0 20 20\" fill=\"currentColor\"><path fill-rule=\"evenodd\" d=\"M10 18a8 8 0 100-16 8 8 0 000 16zM8.7 7.3a1 1 0 00-1.4 1.4L8.6 10l-1.3 1.3a1 1 0 101.4 1.4L10 11.4l1.3 1.3a1 1 0 001.4-1.4L11.4 10l1.3-1.3a1 1 0 00-1.4-1.4L10 8.6 8.7 7.3z\" clip-rule=\"evenodd\"/></svg>",
	info: "<svg viewBox=\"0 0 20 20\" fill=\"currentColor\"><path fill-rule=\"evenodd\" d=\"M18 10a8 8 0 11-16 0 8 8 0 0116 0zm-7-4a1 1 0 11-2 0 1 1 0 012 0zM9 9a1 1 0 000 2v3a1 1 0 001 1h1a1 1 0 100-2v-3a1 1 0 00-1-1H9z\" clip-rule=\"evenodd\"/></svg>",
	warning: "<svg viewBox=\"0 0 20 20\" fill=\"currentColor\"><path fill-rule=\"evenodd\" d=\"M8.26 3.1c.77-1.36 2.72-1.36 3.48 0l5.58 9.92c.75 1.34-.21 2.98-1.74 2.98H4.42c-1.53 0-2.49-1.64-1.74-2.98L8.26 3.1zM11 13a1 1 0 11-2 0 1 1 0 012 0zm-1-8a1 1 0 00-1 1v3a1 1 0 002 0V6a1 1 0 00-1-1z\" clip-rule=\"evenodd\"/></svg>",
	confirm: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"2.4\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M5 12.5l4.5 4.5L19 7.5\"/></svg>",
	folderFill: "<svg viewBox=\"0 0 24 24\"><path d=\"M3 7.5A2 2 0 015 5.5h4.4l2 2H19a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z\"/></svg>",
	handle: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><circle cx=\"6\" cy=\"4\" r=\"1.2\"/><circle cx=\"10\" cy=\"4\" r=\"1.2\"/><circle cx=\"6\" cy=\"8\" r=\"1.2\"/><circle cx=\"10\" cy=\"8\" r=\"1.2\"/><circle cx=\"6\" cy=\"12\" r=\"1.2\"/><circle cx=\"10\" cy=\"12\" r=\"1.2\"/></svg>",
	star: "<svg viewBox=\"0 0 24 24\"><path d=\"M12 2.8l2.8 5.8 6.3.9-4.6 4.4 1.1 6.3L12 17.2l-5.6 3 1.1-6.3L2.9 9.5l6.3-.9z\"/></svg>",
	monitor: buildStrokeIcon("<rect x=\"2\" y=\"2.5\" width=\"12\" height=\"8.5\" rx=\"1.2\"/><path d=\"M6 13.5h4M8 11v2.5\"/>", SMALL_VIEWBOX, 1.4),
	laptop: buildStrokeIcon("<rect x=\"3\" y=\"3\" width=\"10\" height=\"7\" rx=\"1\"/><path d=\"M1.5 12.5h13\"/>", SMALL_VIEWBOX, 1.4),
	apple: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><path d=\"M11.2 8.5c0-1.6 1.3-2.3 1.4-2.4-.8-1.1-2-1.3-2.4-1.3-1-.1-2 .6-2.5.6s-1.3-.6-2.2-.6C4.4 4.8 3.3 5.5 2.7 6.6c-1.2 2.1-.3 5.2.9 6.9.6.8 1.2 1.7 2.1 1.7.8 0 1.2-.5 2.2-.5s1.3.5 2.2.5c.9 0 1.5-.8 2-1.7.6-.9.9-1.8.9-1.9 0 0-1.8-.7-1.8-3.1zM9.6 3.6c.5-.6.8-1.3.7-2.1-.7 0-1.5.5-2 1.1-.4.5-.8 1.3-.7 2 .8.1 1.5-.4 2-1z\"/></svg>",
	windows: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><path d=\"M1.5 3l5.2-.7v5.1H1.5zM7.5 2.2l7-1v6.2h-7zM1.5 8.3h5.2v5.1l-5.2-.7zM7.5 8.3h7v6.2l-7-1z\"/></svg>",
	power: buildStrokeIcon("<path d=\"M8 1.8v6\"/><path d=\"M4.6 4a5.2 5.2 0 106.8 0\"/>", SMALL_VIEWBOX, 1.6),
	shield: buildStrokeIcon("<path d=\"M8 1.8l5 2v4c0 3-2.2 5.3-5 6.4-2.8-1.1-5-3.4-5-6.4v-4z\"/>", SMALL_VIEWBOX, 1.4),
	lock: buildStrokeIcon("<rect x=\"3\" y=\"7\" width=\"10\" height=\"7\" rx=\"1.4\"/><path d=\"M5.5 7V5a2.5 2.5 0 015 0v2\"/>", SMALL_VIEWBOX, 1.4),
	key: buildStrokeIcon("<circle cx=\"5\" cy=\"10.5\" r=\"2.8\"/><path d=\"M7 8.5l6-6M11 4.5l1.8 1.8M9.5 6l1.2 1.2\"/>", SMALL_VIEWBOX, 1.4),
	plug: buildStrokeIcon("<path d=\"M5.5 1.8v3M10.5 1.8v3M3.5 4.8h9v2.5a4.5 4.5 0 01-9 0zM8 11.8v2.4\"/>", SMALL_VIEWBOX, 1.4),
	zap: buildStrokeIcon("<path d=\"M9 1.5L3 9h4.5L7 14.5 13 7H8.5z\"/>", SMALL_VIEWBOX, 1.4),
	sliders: buildStrokeIcon("<path d=\"M2.5 4.5h6M11.5 4.5h2M2.5 11.5h2M7.5 11.5h6\"/><circle cx=\"10\" cy=\"4.5\" r=\"1.5\"/><circle cx=\"6\" cy=\"11.5\" r=\"1.5\"/>", SMALL_VIEWBOX, 1.4),
	clipboard: buildStrokeIcon("<rect x=\"3.5\" y=\"2.8\" width=\"9\" height=\"11.4\" rx=\"1.3\"/><path d=\"M6 2.8h4v2H6z\"/>", SMALL_VIEWBOX, 1.4),
	wifi: buildStrokeIcon("<path d=\"M1.8 6a9 9 0 0112.4 0M4 8.4a6 6 0 018 0M6.2 10.8a3 3 0 013.6 0\"/><circle cx=\"8\" cy=\"13\" r=\".6\"/>", SMALL_VIEWBOX, 1.4),
	relay: buildStrokeIcon("<circle cx=\"3\" cy=\"8\" r=\"1.6\"/><circle cx=\"13\" cy=\"8\" r=\"1.6\"/><circle cx=\"8\" cy=\"3.5\" r=\"1.6\"/><path d=\"M4.3 7l2.4-2.4M11.7 7L9.3 4.6\"/>", SMALL_VIEWBOX, 1.4),
	expand: buildStrokeIcon("<path d=\"M2.5 6V2.5H6M10 2.5h3.5V6M13.5 10v3.5H10M6 13.5H2.5V10\"/>", SMALL_VIEWBOX, 1.5),
} as const;

/**
 * 获取图标库对外展示的图标名称，按名称排序
 */
export function getStaticIconNames(): IconName[] {
	const names: IconName[] = [];

	for (const name of Object.keys(ICONS) as IconName[]) {
		if (name === "handle" || name === "grip") {
			continue;
		}

		names.push(name);
	}

	return names.sort();
}

export type IconName = keyof typeof ICONS;
