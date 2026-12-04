/**
 * 为交互组件提供防抖或节流的对外事件限流
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { onBeforeUnmount, ref, watch } from "vue";

import { createRateLimiter } from "@/utils/rateLimit";

import type { Ref } from "vue";
import type { RateLimitMode } from "@/types";

export interface RateLimitProps {
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

export interface RateLimitState {
	run: (task: () => void) => void;
	cancel: () => void;
	isPending: Ref<boolean>;
	pendingKey: Ref<number>;
}

const DEFAULT_RATE_MS = 300;

/**
 * 创建与组件生命周期绑定的限流执行器
 * @param props 含 rateLimit 与 rateMs 的组件属性
 * @param isTrailing 节流时是否在间隔结束后补发最后一次
 */
export function useRateLimit(props: RateLimitProps, isTrailing: boolean = true): RateLimitState {
	const isPending = ref(false);
	const pendingKey = ref(0);
	const limiter = createRateLimiter({
		getMode: () => props.rateLimit ?? "none",
		getDelay: () => props.rateMs ?? DEFAULT_RATE_MS,
		isTrailing,
		onPendingChange: (pending: boolean) => {
			isPending.value = pending;

			if (pending) {
				pendingKey.value++;
			}
		},
	});

	watch(() => [props.rateLimit, props.rateMs], () => {
		limiter.cancel();
	});

	onBeforeUnmount(() => {
		limiter.cancel();
	});

	return {
		run: limiter.run,
		cancel: limiter.cancel,
		isPending,
		pendingKey,
	};
}

/**
 * 维护组件内部值，等待限流提交期间不被外部旧值覆盖
 * @param getModelValue 读取外部绑定值
 * @param fallback 外部值为空时的默认值
 * @param isPending 是否处于限流等待中
 */
export function useInnerValue<TValue>(getModelValue: () => TValue | null | undefined, fallback: TValue, isPending: Ref<boolean>): Ref<TValue> {
	const initial = getModelValue();
	const inner = ref(initial ?? fallback) as Ref<TValue>;

	watch(getModelValue, (value) => {
		if (isPending.value || value === undefined) {
			return;
		}

		inner.value = value ?? fallback;
	});

	return inner;
}
