/**
 * 订阅媒体查询结果的响应式状态
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { onBeforeUnmount, onMounted, ref } from "vue";

import type { Ref } from "vue";

/**
 * 返回媒体查询是否命中，窗口尺寸变化时自动更新
 * @param query 媒体查询语句
 */
export function useMediaQuery(query: string): Ref<boolean> {
	const hasMatchMedia = typeof window !== "undefined" && typeof window.matchMedia === "function";
	const mediaList = hasMatchMedia ? window.matchMedia(query) : null;
	const isMatched = ref(mediaList ? mediaList.matches : false);

	const handleChange = (event: MediaQueryListEvent): void => {
		isMatched.value = event.matches;
	};

	onMounted(() => {
		if (mediaList) {
			mediaList.addEventListener("change", handleChange);
		}
	});

	onBeforeUnmount(() => {
		if (mediaList) {
			mediaList.removeEventListener("change", handleChange);
		}
	});

	return isMatched;
}
