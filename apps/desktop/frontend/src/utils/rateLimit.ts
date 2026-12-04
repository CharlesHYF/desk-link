/**
 * 防抖与节流的限流执行器
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */
import type { RateLimitMode } from "@/types";

export interface RateLimiterOptions {
	getMode: () => RateLimitMode;
	getDelay: () => number;
	isTrailing?: boolean;
	onPendingChange?: (isPending: boolean) => void;
	now?: () => number;
}

export interface RateLimiter {
	run: (task: () => void) => void;
	cancel: () => void;
}

/**
 * 创建限流执行器，none 立即执行，debounce 在停止调用后执行一次，throttle 每个间隔最多执行一次
 * @param options 限流模式、间隔与等待状态回调
 */
export function createRateLimiter(options: RateLimiterOptions): RateLimiter {
	const readNow = options.now ?? Date.now;
	const isTrailing = options.isTrailing ?? true;
	let taskTimer: ReturnType<typeof setTimeout> | null = null;
	let cooldownTimer: ReturnType<typeof setTimeout> | null = null;
	let lastRunAt = Number.NEGATIVE_INFINITY;

	function notifyPending(isPending: boolean): void {
		if (options.onPendingChange) {
			options.onPendingChange(isPending);
		}
	}

	function clearTaskTimer(): void {
		if (taskTimer !== null) {
			clearTimeout(taskTimer);
			taskTimer = null;
		}
	}

	function startCooldown(delay: number): void {
		notifyPending(true);

		if (cooldownTimer !== null) {
			clearTimeout(cooldownTimer);
		}

		cooldownTimer = setTimeout(() => {
			cooldownTimer = null;
			notifyPending(false);
		}, delay);
	}

	function run(task: () => void): void {
		const mode = options.getMode();
		const delay = Math.max(0, Number(options.getDelay()) || 0);

		if (mode === "none" || delay === 0) {
			task();

			return;
		}

		if (mode === "debounce") {
			clearTaskTimer();
			notifyPending(true);
			taskTimer = setTimeout(() => {
				taskTimer = null;
				notifyPending(false);
				task();
			}, delay);

			return;
		}

		const remain = delay - (readNow() - lastRunAt);

		if (remain <= 0) {
			lastRunAt = readNow();
			task();
			startCooldown(delay);

			return;
		}

		if (!isTrailing) {
			return;
		}

		clearTaskTimer();
		taskTimer = setTimeout(() => {
			taskTimer = null;
			lastRunAt = readNow();
			task();
			startCooldown(delay);
		}, remain);
	}

	function cancel(): void {
		clearTaskTimer();

		if (cooldownTimer !== null) {
			clearTimeout(cooldownTimer);
			cooldownTimer = null;
		}

		notifyPending(false);
	}

	return {
		run,
		cancel,
	};
}
