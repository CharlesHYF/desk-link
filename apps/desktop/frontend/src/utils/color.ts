/**
 * 根据文本稳定地计算头像等元素的配色
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

const AVATAR_PALETTE = ["#3d63f5", "#0f9d7a", "#e8590c", "#d6336c", "#7048e8", "#1c7ed6", "#b45309"];

const HASH_MULTIPLIER = 31;

/**
 * 根据文本哈希从调色板中选取颜色
 * @param seed 文本
 */
export function hashColor(seed: string | null | undefined): string {
	let hash = 0;

	for (const char of String(seed || "")) {
		hash = (hash * HASH_MULTIPLIER + (char.codePointAt(0) || 0)) >>> 0;
	}

	return AVATAR_PALETTE[hash % AVATAR_PALETTE.length];
}
