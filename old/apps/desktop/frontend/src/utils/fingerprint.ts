/**
 * 把证书指纹整理为便于人工逐段核对的格式
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */

const FINGERPRINT_GROUP_SIZE = 4;

/**
 * 去掉分隔符与空白并转为大写，用于比较两个指纹是否相同
 * @param fingerprint 原始指纹文本
 */
export function normalizeFingerprint(fingerprint: string): string {
	return fingerprint.replace(/[\s:-]/g, "").toUpperCase();
}

/**
 * 按每 4 位一组用空格分隔，方便对照读出
 * @param fingerprint 原始指纹文本
 */
export function formatFingerprint(fingerprint: string): string {
	const normalized = normalizeFingerprint(fingerprint);
	const groups: string[] = [];

	for (let index = 0; index < normalized.length; index += FINGERPRINT_GROUP_SIZE) {
		groups.push(normalized.slice(index, index + FINGERPRINT_GROUP_SIZE));
	}

	return groups.join(" ");
}
