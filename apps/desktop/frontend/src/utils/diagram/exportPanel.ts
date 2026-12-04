/**
 * 管理图示导出按钮、背景倍率选择、预览与图片保存
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { exportDiagramPng, hasDiagramExportContent } from "./export";

import type { DiagramExportHandle, DiagramExportOptions } from "./export";

export interface DiagramExportUi {
	mountPanel: (content: HTMLElement, onClose: () => void) => () => void;
	mountSegments: (
		host: HTMLElement,
		label: string,
		values: string[],
		labels: string[],
		selected: string,
		onSelect: (value: string) => void,
	) => () => void;
}

export interface DiagramExportControl extends DiagramExportHandle {
	destroy: () => void;
}

const EXPORT_PANEL_WIDTH = 320;
const EXPORT_PANEL_GAP = 8;
const EXPORT_DOWNLOAD_ICON =
	'<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M10 3v9m-3-3 3 3 3-3M4 13v4h12v-4"></path></svg>';
const EXPORT_TOP_TOOLBAR_NAMES = new Set([
	"甘特图",

	"漏斗图",

	"桑基图",

	"象限图",

	"韦恩图",

	"金字塔图",

	"旅程图",
]);

/**
 * 生成按分钟命名的 PNG 文件名
 */
export function getDiagramExportFilename(name: string, date = new Date()): string {
	const pad = (value: number): string => String(value).padStart(2, "0");

	return `${name}-${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}-${pad(date.getHours())}${pad(date.getMinutes())}.png`;
}

/**
 * 创建带统一无障碍提示的面板按钮
 */
function createExportButton(
	document: Document,
	label: string,
	className: string,
): HTMLButtonElement {
	const button = document.createElement("button");

	button.type = "button";
	button.className = className;
	button.title = label;
	button.setAttribute("aria-label", label);
	button.textContent = label;

	return button;
}

/**
 * 挂载共用导出面板，数据更新后同步空态并在销毁时释放预览资源
 */
export function createDiagramExport(
	root: HTMLElement,
	name: string,
	ui?: DiagramExportUi,
): DiagramExportControl {
	const document = root.ownerDocument;
	const button = createExportButton(
		document,
		"导出 PNG",
		"ch-diagram__tool ch-diagram__export-trigger",
	);
	const tools = document.createElement("div");
	let panel: HTMLDivElement | null = null;
	let previewUrl = "";
	let previewVersion = 0;
	let options: DiagramExportOptions = {};
	let destroyPanel: (() => void) | null = null;
	const segmentCleanups: Array<() => void> = [];

	button.innerHTML = EXPORT_DOWNLOAD_ICON;
	button.removeAttribute("title");
	button.setAttribute("data-ch-tooltip", "");
	button.setAttribute("data-diagram-ui", "");
	button.setAttribute("data-diagram-export-exclude", "");
	button.setAttribute("aria-haspopup", "dialog");
	button.setAttribute("aria-expanded", "false");
	tools.className = "ch-diagram__export-tools";
	tools.setAttribute("data-diagram-ui", "");
	tools.setAttribute("data-diagram-export-exclude", "");

	const updateButton = (): void => {
		button.disabled = !hasDiagramExportContent(root);

		if (root.contains(button)) {
			return;
		}

		const zoom = EXPORT_TOP_TOOLBAR_NAMES.has(name)
			? null
			: root.querySelector(".ch-diagram__zoom");

		if (zoom) {
			zoom.appendChild(button);
		} else {
			tools.appendChild(button);
			root.appendChild(tools);
		}
	};

	const closePanel = (): void => {
		if (!panel) {
			return;
		}

		previewVersion++;
		panel.remove();
		panel = null;

		for (const cleanup of segmentCleanups) {
			cleanup();
		}

		segmentCleanups.length = 0;
		destroyPanel?.();
		destroyPanel = null;
		button.setAttribute("aria-expanded", "false");
		document.removeEventListener("pointerdown", closeOutside, true);
		document.removeEventListener("keydown", closeEscape, true);

		if (previewUrl) {
			URL.revokeObjectURL(previewUrl);
			previewUrl = "";
		}

		button.focus({
			preventScroll: true,
		});
	};

	const closeOutside = (event: PointerEvent): void => {
		if (!panel?.contains(event.target as Node) && !button.contains(event.target as Node)) {
			closePanel();
		}
	};

	const closeEscape = (event: KeyboardEvent): void => {
		if (event.key === "Escape") {
			event.stopPropagation();
			closePanel();
		}
	};

	const openPanel = (): void => {
		if (panel) {
			closePanel();

			return;
		}

		options = {
			background: document.documentElement.dataset.chTheme === "dark" ? "dark" : "white",
			scale: 2,
		};
		panel = document.createElement("div");
		panel.className = "ch-menu ch-diagram__export-panel";
		panel.setAttribute("role", "dialog");
		panel.setAttribute("aria-label", `${name}导出 PNG`);
		panel.setAttribute("data-diagram-export-exclude", "");
		const heading = document.createElement("strong");
		const preview = document.createElement("img");
		const status = document.createElement("p");
		const download = createExportButton(document, "下载", "ch-btn ch-btn--primary");
		const copy = createExportButton(document, "复制", "ch-btn");
		const close = createExportButton(document, "关闭导出面板", "ch-btn");

		heading.textContent = `${name}导出 PNG`;
		preview.alt = "导出效果预览";
		preview.className = "ch-diagram__export-preview";
		status.setAttribute("role", "status");
		status.setAttribute("aria-live", "polite");
		copy.hidden =
			!document.defaultView?.navigator.clipboard?.write || typeof ClipboardItem === "undefined";
		const refreshPreview = async (): Promise<void> => {
			const version = ++previewVersion;

			download.disabled = true;
			copy.disabled = true;
			status.textContent = "正在生成预览";

			try {
				const result = await exportDiagramPng(root, options);

				if (!panel || version !== previewVersion) {
					return;
				}

				if (previewUrl) {
					URL.revokeObjectURL(previewUrl);
				}

				previewUrl = URL.createObjectURL(result.blob);
				preview.src = previewUrl;
				status.textContent = result.message;
				download.disabled = false;
				copy.disabled = false;
			} catch {
				if (panel && version === previewVersion) {
					status.textContent = "导出失败，请降低倍率";
				}
			}
		};

		const addSegments = (
			label: string,
			values: string[],
			labels: string[],
			selected: string,
			onSelect: (value: string) => void,
		): void => {
			const field = document.createElement("div");
			const caption = document.createElement("span");
			const group = document.createElement("div");

			field.className = "ch-diagram__export-field";
			caption.textContent = label;
			group.className = "ch-tabs ch-tabs--pill ch-diagram__export-segments";
			group.setAttribute("role", "group");
			group.setAttribute("aria-label", label);

			if (ui) {
				group.className = "ch-diagram__export-segments-host";
				field.append(caption, group);
				panel?.appendChild(field);
				segmentCleanups.push(
					ui.mountSegments(group, label, values, labels, selected, (value) => {
						onSelect(value);
						void refreshPreview();
					}),
				);

				return;
			}

			for (let index = 0; index < values.length; index++) {
				const value = values[index];
				const choice = createExportButton(document, `${label}：${labels[index]}`, "ch-tab");

				choice.textContent = labels[index];
				choice.classList.toggle("is-active", value === selected);
				choice.setAttribute("aria-pressed", String(value === selected));
				choice.addEventListener("click", () => {
					for (const sibling of group.children) {
						sibling.classList.toggle("is-active", sibling === choice);
						sibling.setAttribute("aria-pressed", String(sibling === choice));
					}

					onSelect(value);
					void refreshPreview();
				});
				group.appendChild(choice);
			}

			field.append(caption, group);
			panel?.appendChild(field);
		};

		panel.append(heading, close);
		addSegments(
			"背景",
			[
				"white",

				"dark",
			],
			[
				"白色",

				"深色",
			],
			options.background || "white",
			(value) => {
				options.background = value as "white" | "dark";
			},
		);
		addSegments("倍率", [
			"1",

			"2",

			"3",
		], [
			"1x",

			"2x",

			"3x",
		], "2", (value) => {
			options.scale = Number(value);
		});
		panel.append(preview, status, download, copy);
		document.body.appendChild(panel);
		if (ui) {
			panel.classList.add("is-modal");
			panel.setAttribute("role", "document");
			destroyPanel = ui.mountPanel(panel, closePanel);
		}

		const anchor = button.getBoundingClientRect();
		const panelHeight = panel.getBoundingClientRect().height;

		panel.style.left = `${Math.max(EXPORT_PANEL_GAP, Math.min(anchor.right - EXPORT_PANEL_WIDTH, document.documentElement.clientWidth - EXPORT_PANEL_WIDTH - EXPORT_PANEL_GAP))}px`;
		panel.style.top = `${Math.max(EXPORT_PANEL_GAP, Math.min(anchor.bottom + EXPORT_PANEL_GAP, (document.defaultView?.innerHeight || 800) - panelHeight - EXPORT_PANEL_GAP))}px`;
		button.setAttribute("aria-expanded", "true");
		close.addEventListener("click", closePanel);
		download.addEventListener("click", () => {
			const link = document.createElement("a");

			link.download = getDiagramExportFilename(name);
			link.href = previewUrl;
			link.click();
		});
		copy.addEventListener("click", () => {
			const version = previewVersion;
			const pending = exportDiagramPng(root, options).then((result) => result.blob);

			void navigator.clipboard.write([
				new ClipboardItem({
				"image/png": pending,
			}),
			]).then(
				() => {
					if (version === previewVersion) {
						status.textContent = "已复制图片";
					}
				},
				() => {
					if (version === previewVersion) {
						status.textContent = "复制失败，请下载图片";
					}
				},
			);
		});
		document.addEventListener("pointerdown", closeOutside, true);
		document.addEventListener("keydown", closeEscape, true);
		close.focus({
			preventScroll: true,
		});
		void refreshPreview();
	};

	button.addEventListener("click", openPanel);
	const observer = new MutationObserver(updateButton);

	observer.observe(root, {
		childList: true,
		subtree: true,
		attributes: true,
		attributeFilter: [
			"hidden",
		],
	});
	updateButton();

	return {
		exportPng: async (settings = {}) => (await exportDiagramPng(root, settings)).blob,
		destroy: () => {
			observer.disconnect();
			closePanel();
			button.removeEventListener("click", openPanel);
			button.remove();
			tools.remove();
		},
	};
}
