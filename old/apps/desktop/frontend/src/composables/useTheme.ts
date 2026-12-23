/**
 * 应用主题状态，读写本地存储并同步到根元素的 CSS 变量与风格属性
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */
import { reactive } from "vue";

import { DEFAULT_THEME, MOTION_SPEEDS, THEME_STORAGE_KEY } from "@/constants";
import { ensureLiquidGlassFilter } from "@/utils/dom";

import type { ThemeState } from "@/types";

export interface ThemeController {
	state: ThemeState;
	setTheme: (patch: Partial<ThemeState>) => void;
	resetTheme: () => void;
	buildThemeCss: () => string;
}

/**
 * 读取本地保存的主题，存储不可用或内容损坏时返回空
 */
function readSavedTheme(): Partial<ThemeState> | null {
	try {
		const raw = window.localStorage.getItem(THEME_STORAGE_KEY);

		if (!raw) {
			return null;
		}

		const parsed: unknown = JSON.parse(raw);

		if (parsed && typeof parsed === "object") {
			return parsed as Partial<ThemeState>;
		}

		return null;
	} catch {
		return null;
	}
}

/**
 * 保存主题到本地存储，失败时跳过
 * @param theme 主题状态
 */
function saveTheme(theme: ThemeState): void {
	try {
		window.localStorage.setItem(THEME_STORAGE_KEY, JSON.stringify(theme));
	} catch {
		// 隐私模式等场景下存储不可用，主题仅在本次会话生效
	}
}

/**
 * 删除本地保存的主题，失败时跳过
 */
function removeSavedTheme(): void {
	try {
		window.localStorage.removeItem(THEME_STORAGE_KEY);
	} catch {
		// 存储不可用时无需清理
	}
}

const themeState = reactive<ThemeState>({
	...DEFAULT_THEME,
	...readSavedTheme(),
});

/**
 * 将主题写入根元素的 data 属性与 CSS 变量
 */
function applyTheme(): void {
	const root = document.documentElement;
	root.dataset.chTheme = themeState.theme;
	root.dataset.chMotion = themeState.motion;
	root.dataset.chDensity = themeState.density;

	// 纯色是默认风格，不写属性以保持与未启用风格时一致
	if (themeState.style === "glass" || themeState.style === "gradient") {
		root.dataset.chStyle = themeState.style;
	} else {
		root.removeAttribute("data-ch-style");
	}

	// 玻璃风格需要文档中存在折射滤镜，不支持的浏览器自动降级为模糊效果
	if (themeState.style === "glass") {
		ensureLiquidGlassFilter();
	} else {
		root.removeAttribute("data-ch-refraction");
	}

	root.style.setProperty("--ch-radius", `${themeState.radius}px`);
	root.style.setProperty("--ch-speed", String(MOTION_SPEEDS[themeState.motion] ?? 1));
}

applyTheme();

/**
 * 获取全局唯一的主题控制器
 */
export function useTheme(): ThemeController {
	return {
		state: themeState,
		setTheme(patch: Partial<ThemeState>): void {
			Object.assign(themeState, patch);
			applyTheme();
			saveTheme({
				...themeState,
			});
		},
		resetTheme(): void {
			removeSavedTheme();
			Object.assign(themeState, DEFAULT_THEME);
			applyTheme();
		},
		buildThemeCss(): string {
			const speed = MOTION_SPEEDS[themeState.motion];
			const isStyled = themeState.style === "glass" || themeState.style === "gradient";
			const styleAttribute = isStyled ? ` data-ch-style="${themeState.style}"` : "";

			return `:root {\n  --ch-radius: ${themeState.radius}px;\n  --ch-speed: ${speed};\n}\n/* <html data-ch-theme="${themeState.theme}" data-ch-density="${themeState.density}"${styleAttribute}> */`;
		},
	};
}
