/**
 * 弹层通用行为：Esc 关闭与页面滚动锁定
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { onBeforeUnmount, onMounted, watch } from "vue";

let lockCount = 0;

/**
 * 在弹层可见时监听 Esc 键并执行关闭
 * @param isActive 读取弹层是否可见
 * @param onEscape 关闭回调
 */
export function useEscape(isActive: () => boolean, onEscape: () => void): void {
	const handleKeydown = (event: KeyboardEvent): void => {
		if (event.key === "Escape" && isActive()) {
			onEscape();
		}
	};

	onMounted(() => {
		window.addEventListener("keydown", handleKeydown);
	});

	onBeforeUnmount(() => {
		window.removeEventListener("keydown", handleKeydown);
	});
}

/**
 * 在弹层可见时锁定页面滚动，多个弹层叠加时按计数释放
 * @param isActive 读取弹层是否可见
 */
export function useScrollLock(isActive: () => boolean): void {
	let isLocked = false;

	const applyLock = (shouldLock: boolean): void => {
		if (shouldLock === isLocked || typeof document === "undefined") {
			return;
		}

		isLocked = shouldLock;
		lockCount += shouldLock ? 1 : -1;
		document.body.style.overflow = lockCount > 0 ? "hidden" : "";
	};

	watch(isActive, applyLock, {
		immediate: true,
	});

	onBeforeUnmount(() => {
		applyLock(false);
	});
}
