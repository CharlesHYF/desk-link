/**
 * 多个倒计时共享的单一计时器，没有订阅者时自动停止
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

const TICK_INTERVAL_MS = 250;

const subscribers = new Set<() => void>();

let timerId: ReturnType<typeof setInterval> | null = null;

/**
 * 通知全部订阅者
 */
function notifySubscribers(): void {
	for (const subscriber of subscribers) {
		subscriber();
	}
}

/**
 * 订阅共享计时器，返回取消订阅函数
 * @param subscriber 每次计时回调
 */
export function subscribeTicker(subscriber: () => void): () => void {
	subscribers.add(subscriber);

	if (timerId === null) {
		timerId = setInterval(notifySubscribers, TICK_INTERVAL_MS);
	}

	return () => {
		subscribers.delete(subscriber);

		if (!subscribers.size && timerId !== null) {
			clearInterval(timerId);
			timerId = null;
		}
	};
}

/**
 * 读取当前订阅者数量
 */
export function getTickerSubscriberCount(): number {
	return subscribers.size;
}

/**
 * 判断共享计时器是否在运行
 */
export function isTickerRunning(): boolean {
	return timerId !== null;
}
