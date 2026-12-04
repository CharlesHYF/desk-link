/**
 * 可变形图标的同构路径与逐点插值计算
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

const NUMBER_PATTERN = /-?\d*\.?\d+/g;

const COORDINATE_PRECISION = 2;

const BACK_EASE_STRENGTH = 1.7;

const EASE_POWER = 3;

export const MORPH_PATHS: Record<string, string> = {
	menu: "M4 7L12 7L20 7M4 12L12 12L20 12M4 17L12 17L20 17",
	x: "M6 6L12 12L18 18M12 12L12 12L12 12M6 18L12 12L18 6",
	plus: "M12 5L12 12L12 19M5 12L12 12L19 12M12 12L12 12L12 12",
	minus: "M12 12L12 12L12 12M5 12L12 12L19 12M12 12L12 12L12 12",
	check: "M20 6L9 17L4 12M20 6L20 6M20 6L20 6M20 6L20 6",
	up: "M12 19L12 5M5 12L12 5L19 12",
	down: "M12 5L12 19M5 12L12 19L19 12",
	left: "M19 12L5 12M12 5L5 12L12 19",
	right: "M5 12L19 12M12 5L19 12L12 19",
	play: "M8 5L8 12L8 19M8 19L13.5 15.5L19 12M19 12L13.5 8.5L8 5",
	pause: "M9 5L9 12L9 19M15 19L15 12L15 5M15 5L15 5L15 5",
	search: "M10 4a6 6 0 1 0 0 12a6 6 0 1 0 0-12M21 21l-4.35-4.35",
	arrow: "M7 17L17 7M7 7H17V17M17 7L17 7M17 7L17 7M17 7L17 7",
};

/**
 * 判断图标名称是否支持变形
 * @param name 图标名称
 */
export function isMorphIcon(name: string): boolean {
	return Object.prototype.hasOwnProperty.call(MORPH_PATHS, name);
}

/**
 * 提取路径中的全部数字
 * @param path SVG 路径
 */
export function parsePathNumbers(path: string): number[] {
	const numbers: number[] = [];

	for (const match of path.matchAll(NUMBER_PATTERN)) {
		numbers.push(Number(match[0]));
	}

	return numbers;
}

/**
 * 用新的数字替换模板路径中的数字
 * @param template 模板路径
 * @param numbers 新数字
 */
export function buildPathFromNumbers(template: string, numbers: number[]): string {
	let index = 0;

	return template.replace(NUMBER_PATTERN, () => {
		const value = numbers[index] ?? 0;
		index++;

		return String(Number(value.toFixed(COORDINATE_PRECISION)));
	});
}

/**
 * 带轻微回弹的缓出曲线
 * @param progress 0-1 进度
 */
export function easeMorph(progress: number): number {
	if (progress >= 1) {
		return 1;
	}

	return 1 - Math.pow(1 - progress, EASE_POWER) * (1 - BACK_EASE_STRENGTH * progress * (1 - progress));
}

/**
 * 计算两条同构路径在指定进度下的中间路径
 * @param fromPath 起始路径
 * @param toPath 目标路径
 * @param progress 0-1 进度
 */
export function interpolatePath(fromPath: string, toPath: string, progress: number): string {
	const fromNumbers = parsePathNumbers(fromPath);
	const toNumbers = parsePathNumbers(toPath);
	const eased = easeMorph(progress);
	const frame: number[] = [];

	for (const [index, target] of toNumbers.entries()) {
		const origin = fromNumbers[index] ?? target;
		frame.push(origin + (target - origin) * eased);
	}

	return buildPathFromNumbers(toPath, frame);
}
