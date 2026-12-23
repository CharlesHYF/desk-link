/**
 * 为同一批进入视口的卡片分配错开入场的序号
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

const REVEAL_BATCH_RESET_MS = 120;

let revealOrder = 0;

let resetTimer: ReturnType<typeof setTimeout> | null = null;

/**
 * 获取当前批次的入场序号，短时间内没有新卡片时序号归零
 */
export function takeRevealOrder(): number {
	const order = revealOrder;
	revealOrder++;

	if (resetTimer !== null) {
		clearTimeout(resetTimer);
	}

	resetTimer = setTimeout(() => {
		revealOrder = 0;
	}, REVEAL_BATCH_RESET_MS);

	return order;
}
