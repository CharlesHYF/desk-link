/**
 * 生成页面内唯一的标识
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

const RADIX_BASE36 = 36;

let sequence = 0;

/**
 * 生成带前缀的唯一标识
 * @param prefix 标识前缀
 */
export function createUid(prefix: string = "ch"): string {
	sequence++;

	return `${prefix}-${Date.now().toString(RADIX_BASE36)}-${sequence}`;
}
