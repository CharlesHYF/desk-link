/**
 * 选项归一化、关键字匹配与高亮拆分
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import type { HighlightPart, OptionItem, OptionSource } from "@/types";

/**
 * 将字符串或数字选项转换为标准选项对象
 * @param source 原始选项
 */
export function normalizeOption(source: OptionSource): OptionItem {
	if (typeof source === "object" && source !== null) {
		return source;
	}

	return {
		label: String(source),
		value: source,
	};
}

/**
 * 批量归一化选项
 * @param sources 原始选项列表
 */
export function normalizeOptions(sources: readonly OptionSource[]): OptionItem[] {
	const options: OptionItem[] = [];

	for (const source of sources) {
		options.push(normalizeOption(source));
	}

	return options;
}

/**
 * 判断选项的标签或描述是否包含关键字，不区分大小写
 * @param option 选项
 * @param query 关键字
 */
export function matchesOption(option: OptionItem, query: string): boolean {
	const keyword = (query || "").trim().toLowerCase();

	if (!keyword) {
		return true;
	}

	if (String(option.label).toLowerCase().includes(keyword)) {
		return true;
	}

	return Boolean(option.desc && option.desc.toLowerCase().includes(keyword));
}

/**
 * 按关键字拆分文本，标记出命中的片段用于高亮
 * @param label 原始文本
 * @param query 关键字
 */
export function splitHighlight(label: string, query: string): HighlightPart[] {
	const text = String(label);
	const keyword = (query || "").trim();

	if (!keyword) {
		return [
			{
				text,
				isMatch: false,
			},
		];
	}

	const matchIndex = text.toLowerCase().indexOf(keyword.toLowerCase());

	if (matchIndex < 0) {
		return [
			{
				text,
				isMatch: false,
			},
		];
	}

	const candidates: HighlightPart[] = [
		{
			text: text.slice(0, matchIndex),
			isMatch: false,
		},

		{
			text: text.slice(matchIndex, matchIndex + keyword.length),
			isMatch: true,
		},

		{
			text: text.slice(matchIndex + keyword.length),
			isMatch: false,
		},
	];
	const parts: HighlightPart[] = [];

	for (const part of candidates) {
		if (part.text) {
			parts.push(part);
		}
	}

	return parts;
}
