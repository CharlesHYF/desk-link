/**
 * 主题配置使用的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */

export type ThemeMode = "light" | "dark";

export type MotionMode = "slow" | "normal" | "off";

export type DensityMode = "comfortable" | "compact";

export type StyleMode = "solid" | "glass" | "gradient";

export interface ThemeState {
	theme: ThemeMode;
	radius: number;
	motion: MotionMode;
	density: DensityMode;
	style: StyleMode;
}
