/**
 * 图示画布工具条使用的 SVG 图标源码
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

const ICON_ATTRIBUTES = "viewBox=\"0 0 16 16\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.6\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"";

export const DIAGRAM_ICONS = {
	zoomOut: `<svg ${ICON_ATTRIBUTES}><path d="M3.5 8h9"/></svg>`,
	zoomIn: `<svg ${ICON_ATTRIBUTES}><path d="M3.5 8h9M8 3.5v9"/></svg>`,
	fit: `<svg ${ICON_ATTRIBUTES}><path d="M2.5 6V3.5a1 1 0 0 1 1-1H6M10 2.5h2.5a1 1 0 0 1 1 1V6M13.5 10v2.5a1 1 0 0 1-1 1H10M6 13.5H3.5a1 1 0 0 1-1-1V10"/></svg>`,
	trash: `<svg ${ICON_ATTRIBUTES}><path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.6 8.5a1 1 0 0 0 1 .9h3.8a1 1 0 0 0 1-.9l.6-8.5"/></svg>`,
	reverse: `<svg ${ICON_ATTRIBUTES}><path d="M3 5.5h9.5M10 3l2.5 2.5L10 8M13 10.5H3.5M6 8l-2.5 2.5L6 13"/></svg>`,
	solid: `<svg ${ICON_ATTRIBUTES}><path d="M2.5 8h11"/></svg>`,
	dashed: `<svg ${ICON_ATTRIBUTES}><path d="M2.5 8h2.5M7 8h2M11 8h2.5"/></svg>`,
	arrow: `<svg ${ICON_ATTRIBUTES}><path d="M2.5 8h10M9.5 5l3 3-3 3"/></svg>`,
	line: `<svg ${ICON_ATTRIBUTES}><path d="M2.5 8h11"/><circle cx="2.5" cy="8" r=".6"/></svg>`,
};

const PANEL_ATTRIBUTES = "viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"";

export const DIAGRAM_PANEL_ICONS: Record<string, string> = {
	palette: `<svg ${PANEL_ATTRIBUTES}><path d="M10 2.5a7.5 7.5 0 1 0 0 15h1a2 2 0 0 0 1.4-3.4.9.9 0 0 1 .6-1.6h1.5A3 3 0 0 0 17.5 9 7.5 7.5 0 0 0 10 2.5Z"/><circle cx="6" cy="8" r=".8"/><circle cx="9" cy="5.5" r=".8"/><circle cx="13" cy="6.5" r=".8"/></svg>`,
	"fill-hachure": `<svg ${PANEL_ATTRIBUTES}><rect x="3" y="3" width="14" height="14" rx="2"/><path d="M3.5 11.5l8-8M3.5 16.5l13-13M8.5 16.5l8-8"/></svg>`,
	"fill-cross-hatch": `<svg ${PANEL_ATTRIBUTES}><rect x="3" y="3" width="14" height="14" rx="2"/><path d="M3.5 11.5l8-8M3.5 16.5l13-13M8.5 16.5l8-8M8.5 3.5l8 8M3.5 3.5l13 13M3.5 8.5l8 8"/></svg>`,
	"fill-solid": `<svg ${PANEL_ATTRIBUTES}><rect x="3" y="3" width="14" height="14" rx="2" fill="currentColor"/></svg>`,
	"width-thin": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14" stroke-width="1"/></svg>`,
	"width-regular": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14" stroke-width="2.2"/></svg>`,
	"width-bold": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14" stroke-width="4"/></svg>`,
	"dash-solid": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14"/></svg>`,
	"dash-dashed": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h3.5M8.5 10h3M14 10h3"/></svg>`,
	"dash-dotted": `<svg ${PANEL_ATTRIBUTES}><path d="M3.5 10h.01M7.3 10h.01M11.1 10h.01M14.9 10h.01" stroke-width="2.2"/></svg>`,
	"align-left": `<svg ${PANEL_ATTRIBUTES}><path d="M3 5h14M3 10h9M3 15h12"/></svg>`,
	"align-center": `<svg ${PANEL_ATTRIBUTES}><path d="M3 5h14M5.5 10h9M4 15h12"/></svg>`,
	"align-right": `<svg ${PANEL_ATTRIBUTES}><path d="M3 5h14M8 10h9M5 15h12"/></svg>`,
	"arrow-none": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14"/></svg>`,
	"arrow-arrow": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14M12.5 6l4.5 4-4.5 4"/></svg>`,
	"arrow-triangle": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h9"/><path d="M11.5 6l5.5 4-5.5 4z" fill="currentColor"/></svg>`,
	"arrow-dot": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h9"/><circle cx="14.5" cy="10" r="2.6" fill="currentColor"/></svg>`,
	"arrow-diamond": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h6"/><path d="M9 10l4-3 4 3-4 3z" fill="currentColor"/></svg>`,
	"arrow-bar": `<svg ${PANEL_ATTRIBUTES}><path d="M3 10h14M17 5.5v9"/></svg>`,
	"routing-orthogonal": `<svg ${PANEL_ATTRIBUTES}><path d="M3 15h6V5h8"/></svg>`,
	"routing-straight": `<svg ${PANEL_ATTRIBUTES}><path d="M3 16L17 4"/></svg>`,
	"routing-curved": `<svg ${PANEL_ATTRIBUTES}><path d="M3 16C3 8 17 12 17 4"/></svg>`,
	reverse: `<svg ${PANEL_ATTRIBUTES}><path d="M3 7h12M12 4l3 3-3 3M17 13H5M8 10l-3 3 3 3"/></svg>`,
	reset: `<svg ${PANEL_ATTRIBUTES}><path d="M4 10a6 6 0 1 0 1.8-4.3M4 3.5v3h3"/></svg>`,
};
