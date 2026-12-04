/**
 * 图示手绘外观使用的带种子伪随机数，同一种子每次生成相同序列
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

const FNV_OFFSET = 2166136261;

const FNV_PRIME = 16777619;

const MULBERRY_STEP = 0x6d2b79f5;

const MULBERRY_SHIFT_A = 15;

const MULBERRY_SHIFT_B = 7;

const MULBERRY_SHIFT_C = 14;

const MULBERRY_OR = 61;

const UINT32_RANGE = 4294967296;

/**
 * 组合组件种子与元素 id，得到该元素专属的 32 位种子
 */
export function hashSeed(seed: number, key: string): number {
	let hash = (FNV_OFFSET ^ (Math.floor(seed) >>> 0)) >>> 0;

	for (let index = 0; index < key.length; index++) {
		hash ^= key.charCodeAt(index);
		hash = Math.imul(hash, FNV_PRIME) >>> 0;
	}

	return hash >>> 0;
}

/**
 * 创建 mulberry32 伪随机数生成器，返回 [0, 1) 的数
 */
export function createRandom(seed: number): () => number {
	let state = seed >>> 0;

	return () => {
		state = (state + MULBERRY_STEP) >>> 0;
		let value = state;
		value = Math.imul(value ^ (value >>> MULBERRY_SHIFT_A), value | 1);
		value ^= value + Math.imul(value ^ (value >>> MULBERRY_SHIFT_B), value | MULBERRY_OR);

		return ((value ^ (value >>> MULBERRY_SHIFT_C)) >>> 0) / UINT32_RANGE;
	};
}
