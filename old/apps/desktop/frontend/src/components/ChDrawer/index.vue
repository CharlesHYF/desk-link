<!--
抽屉，支持左右与底部方向，底部模式可下拉关闭
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<Teleport
		to="body"
	>
		<Transition
			name="ch-drawer"
		>
			<div
				v-if="modelValue"
				class="ch-drawer"
				:class="`ch-drawer--${placement}`"
				role="dialog"
				aria-modal="true"
			>
				<div
					class="ch-drawer__overlay"
					@click="closeByOverlay"
				>
				</div>

				<div
					class="ch-drawer__panel"
					:style="panelStyle"
				>
					<div
						v-if="placement === 'bottom'"
						class="ch-drawer__grip"
						@pointerdown="startDrag"
						@pointermove="moveDrag"
						@pointerup="endDrag"
						@pointercancel="endDrag"
					>
						<span>
						</span>
					</div>

					<header
						v-if="title || $slots.header"
						class="ch-drawer__head"
						@pointerdown="startDrag"
						@pointermove="moveDrag"
						@pointerup="endDrag"
						@pointercancel="endDrag"
					>
						<h3
							class="ch-drawer__title"
						>
							<slot
								name="header"
							>
								{{ title }}
							</slot>
						</h3>

						<button
							type="button"
							class="ch-icon-btn"
							aria-label="关闭"
							@click="closeDrawer"
							v-html="ICONS.x"
						>
						</button>
					</header>

					<div
						class="ch-drawer__body"
					>
						<slot>
						</slot>
					</div>

					<footer
						v-if="$slots.footer"
						class="ch-drawer__foot"
					>
						<slot
							name="footer"
							:close="closeDrawer"
						>
						</slot>
					</footer>
				</div>
			</div>
		</Transition>
	</Teleport>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { useEscape, useScrollLock } from "@/composables/useOverlay";
import { ICONS } from "@/utils/icons";

interface DrawerProps {
	modelValue?: boolean;
	title?: string;
	placement?: "left" | "right" | "bottom";
	size?: string;
	closeOnOverlay?: boolean;
}

const CLOSE_DRAG_DISTANCE = 110;

const props = withDefaults(defineProps<DrawerProps>(), {
	title: "",
	placement: "right",
	size: "380px",
	closeOnOverlay: true,
});

const emit = defineEmits<{
	"update:modelValue": [value: boolean];
	close: [];
}>();

const dragOffset = ref(0);
const isDragging = ref(false);
let dragStartY = 0;

const panelStyle = computed(() => {
	const style: Record<string, string> = {
		"--size": props.size,
	};

	if (dragOffset.value) {
		style.transform = `translateY(${dragOffset.value}px)`;
	}

	if (isDragging.value) {
		style.transition = "none";
	}

	return style;
});

useEscape(() => props.modelValue, closeDrawer);

useScrollLock(() => props.modelValue);

/**
 * 关闭抽屉
 */
function closeDrawer(): void {
	emit("update:modelValue", false);
	emit("close");
}

/**
 * 点击遮罩时按配置关闭
 */
function closeByOverlay(): void {
	if (props.closeOnOverlay) {
		closeDrawer();
	}
}

/**
 * 底部抽屉开始拖动把手
 * @param event 指针事件
 */
function startDrag(event: PointerEvent): void {
	const target = event.target as HTMLElement;

	if (props.placement !== "bottom" || target.closest("button")) {
		return;
	}

	dragStartY = event.clientY;
	isDragging.value = true;
	(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

/**
 * 跟随指针向下移动面板
 * @param event 指针事件
 */
function moveDrag(event: PointerEvent): void {
	if (isDragging.value) {
		dragOffset.value = Math.max(0, event.clientY - dragStartY);
	}
}

/**
 * 松手时下拉距离足够则关闭，否则回弹
 */
function endDrag(): void {
	if (!isDragging.value) {
		return;
	}

	isDragging.value = false;
	const shouldClose = dragOffset.value > CLOSE_DRAG_DISTANCE;
	dragOffset.value = 0;

	if (shouldClose) {
		closeDrawer();
	}
}
</script>
