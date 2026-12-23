/**
 * 校验输入文本是否为合法的 IPv4 或 IPv6 地址
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */

const IPV4_PATTERN = /^((25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(25[0-5]|2[0-4]\d|1?\d?\d)$/;

const IPV6_GROUP_PATTERN = /^[0-9a-fA-F]{1,4}$/;

const IPV6_GROUP_COUNT = 8;

const IPV4_GROUP_COUNT_IN_IPV6 = 2;

/**
 * 统计 IPv6 一侧的组数，非法返回 -1；嵌入的 IPv4 只允许出现在整个地址末尾并按两组计
 * @param side "::" 一侧的文本
 * @param isLastSide 该侧是否位于整个地址末尾
 */
function countIpv6Groups(side: string, isLastSide: boolean): number {
	if (side === "") {
		return 0;
	}

	const groups = side.split(":");
	let count = 0;

	for (let index = 0; index < groups.length; index++) {
		const group = groups[index];

		if (isLastSide && index === groups.length - 1 && group.includes(".")) {
			if (!IPV4_PATTERN.test(group)) {
				return -1;
			}

			count += IPV4_GROUP_COUNT_IN_IPV6;
			continue;
		}

		if (!IPV6_GROUP_PATTERN.test(group)) {
			return -1;
		}

		count++;
	}

	return count;
}

/**
 * 校验文本是否为 IPv6 地址，支持 "::" 压缩与末尾嵌入 IPv4，不支持区域标识
 * @param text 待校验文本
 */
function isIpv6Address(text: string): boolean {
	if (!text.includes(":")) {
		return false;
	}

	const sides = text.split("::");

	if (sides.length > 2) {
		return false;
	}

	if (sides.length === 1) {
		return countIpv6Groups(sides[0], true) === IPV6_GROUP_COUNT;
	}

	const headCount = countIpv6Groups(sides[0], false);
	const tailCount = countIpv6Groups(sides[1], true);

	if (headCount < 0 || tailCount < 0) {
		return false;
	}

	return headCount + tailCount < IPV6_GROUP_COUNT;
}

/**
 * 校验文本是否为 IPv4 或 IPv6 地址
 * @param text 待校验文本，首尾空白会先去除
 */
export function isValidIpAddress(text: string): boolean {
	const trimmed = text.trim();

	return IPV4_PATTERN.test(trimmed) || isIpv6Address(trimmed);
}
