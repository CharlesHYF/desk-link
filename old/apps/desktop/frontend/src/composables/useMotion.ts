/**
 * 数值补间与进入视口触发等动效相关的组合函数
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

import { tweenValues } from "@/utils/chart";
import { getMotionSpeed } from "@/utils/dom";

import type { Ref } from "vue";

const DEFAULT_TWEEN_MS = 650;

const IN_VIEW_FALLBACK_MS = 3000;

/**
 * 跟随数据源平滑过渡的数值
 * @param getSource 读取目标数值
 * @param duration 过渡时长（毫秒）
 */
export function useTweenNumber(getSource: () => number, duration: number = DEFAULT_TWEEN_MS): Ref<number> {
	const current = ref(getSource());
	let cancel: () => void = () => undefined;

	watch(getSource, (target) => {
		cancel();
		cancel = tweenValues([current.value], [target], duration * getMotionSpeed(), (values) => {
			current.value = values[0];
		});
	});

	onBeforeUnmount(() => {
		cancel();
	});

	return current;
}

/**
 * 元素首次进入视口时执行回调，不支持观察器或超时后直接执行
 * @param target 目标元素
 * @param onEnter 进入回调
 * @param rootMargin 视口边距
 */
export function useInView(target: Ref<HTMLElement | null>, onEnter: () => void, rootMargin: string = "0px 0px -40px 0px"): void {
	let observer: IntersectionObserver | null = null;
	let fallbackTimer: ReturnType<typeof setTimeout> | null = null;
	let hasEntered = false;

	const enter = (): void => {
		if (hasEntered) {
			return;
		}

		hasEntered = true;

		if (observer) {
			observer.disconnect();
		}

		onEnter();
	};

	onMounted(() => {
		if (typeof IntersectionObserver === "undefined" || !target.value) {
			enter();

			return;
		}

		observer = new IntersectionObserver((entries) => {
			for (const entry of entries) {
				if (entry.isIntersecting) {
					enter();
				}
			}
		}, {
			rootMargin,
		});
		observer.observe(target.value);
		fallbackTimer = setTimeout(enter, IN_VIEW_FALLBACK_MS);
	});

	onBeforeUnmount(() => {
		if (observer) {
			observer.disconnect();
		}

		if (fallbackTimer !== null) {
			clearTimeout(fallbackTimer);
		}
	});
}
