/**
 * 主题初始化使用的存储键、默认主题与动效倍率
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import type { MotionMode, ThemeState } from "@/types";

export const THEME_STORAGE_KEY = "desk-link-theme";

export const DEFAULT_THEME: ThemeState = {
	theme: "light",
	radius: 12,
	motion: "normal",
	density: "comfortable",
	style: "solid",
};

export const MOTION_SPEEDS: Record<MotionMode, number> = {
	slow: 2,
	normal: 1,
	off: 0,
};
