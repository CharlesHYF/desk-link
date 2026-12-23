/**
 * 为渲染出的代码块复制按钮绑定复制行为
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { onBeforeUnmount, onMounted } from "vue";

import { copyText } from "@/utils/dom";

import type { Ref } from "vue";

const COPIED_RESET_MS = 1600;

/**
 * 通过事件委托处理容器内 data-ch-copy 按钮的点击
 * @param root 容器元素
 */
export function useCopyButtons(root: Ref<HTMLElement | null>): void {
	const handleClick = (event: MouseEvent): void => {
		const target = event.target as HTMLElement | null;
		const button = target ? target.closest<HTMLElement>("[data-ch-copy]") : null;

		if (!button || !root.value || !root.value.contains(button)) {
			return;
		}

		const codeBox = button.closest(".ch-code");
		const pre = codeBox ? codeBox.querySelector("pre") : null;

		if (!pre) {
			return;
		}

		void copyText(pre.textContent || "").then(() => {
			const label = button.lastElementChild;
			button.classList.add("is-done");

			if (label) {
				label.textContent = "已复制";
			}

			setTimeout(() => {
				button.classList.remove("is-done");

				if (label) {
					label.textContent = "复制";
				}
			}, COPIED_RESET_MS);
		});
	};

	onMounted(() => {
		if (root.value) {
			root.value.addEventListener("click", handleClick);
		}
	});

	onBeforeUnmount(() => {
		if (root.value) {
			root.value.removeEventListener("click", handleClick);
		}
	});
}
