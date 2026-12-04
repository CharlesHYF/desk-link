<!--
带实时过滤与键盘选择的命令搜索，可内联显示或作为居中弹层使用
创建日期：2026-10-14
修改日期：2026-12-04
-->
<template>
	<CommandPanel
		v-if="!isOverlay"
		ref="panelRef"
		v-bind="$attrs"
		:items="items"
		:placeholder="placeholder"
		:empty-text="emptyText"
		@select="selectItem"
	/>

	<Teleport
		v-else
		to="body"
	>
		<Transition
			v-if="!isMotionOff"
			name="ch-command-layer"
		>
			<div
				v-if="isOpen"
				class="ch-command-layer"
			>
				<div
					class="ch-command-layer__mask"
					@click="close"
				>
				</div>

				<div
					class="ch-command-layer__panel"
					role="dialog"
					aria-modal="true"
					aria-label="命令搜索"
				>
					<CommandPanel
						ref="panelRef"
						v-bind="$attrs"
						:items="items"
						:placeholder="placeholder"
						:empty-text="emptyText"
						is-floating
						@select="selectItem"
					/>
				</div>
			</div>
		</Transition>

		<div
			v-else-if="isOpen"
			class="ch-command-layer"
		>
			<div
				class="ch-command-layer__mask"
				@click="close"
			>
			</div>

			<div
				class="ch-command-layer__panel"
				role="dialog"
				aria-modal="true"
				aria-label="命令搜索"
			>
				<CommandPanel
					ref="panelRef"
					v-bind="$attrs"
					:items="items"
					:placeholder="placeholder"
					:empty-text="emptyText"
					is-floating
					@select="selectItem"
				/>
			</div>
		</div>
	</Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import CommandPanel from "@/components/ChCommand/CommandPanel/index.vue";
import { useEscape, useScrollLock } from "@/composables/useOverlay";
import { getMotionSpeed } from "@/utils/dom";

import type { CommandItem } from "@/types";

interface CommandProps {
	items?: CommandItem[];
	placeholder?: string;
	emptyText?: string;
	open?: boolean;
	hotkey?: boolean;
}

defineOptions({
	name: "ChCommand",
	inheritAttrs: false,
});

const HOTKEY = "k";

const props = withDefaults(defineProps<CommandProps>(), {
	items: () => [],
	placeholder: "搜索…",
	emptyText: "没有找到相关结果",
	open: undefined,
	hotkey: false,
});

const emit = defineEmits<{
	select: [item: CommandItem];
	"update:open": [open: boolean];
	"open-change": [open: boolean];
}>();

const panelRef = ref<InstanceType<typeof CommandPanel> | null>(null);
let restoreFocusElement: HTMLElement | null = null;
let focusFrame = 0;
let motionObserver: MutationObserver | null = null;
const isMotionOff = ref(getMotionSpeed() === 0);

const isOverlay = computed(() => props.open !== undefined);

const isOpen = computed(() => isOverlay.value && Boolean(props.open));

/**
 * 派发弹层打开状态变化
 * @param open 目标状态
 */
function requestOpen(open: boolean): void {
	emit("update:open", open);
	emit("open-change", open);
}

/**
 * 请求关闭弹层
 */
function close(): void {
	requestOpen(false);
}

/**
 * 执行命令，弹层模式下随后关闭
 * @param item 命令
 */
function selectItem(item: CommandItem): void {
	emit("select", item);

	if (isOverlay.value) {
		requestOpen(false);
	}
}

/**
 * 按下 Ctrl/⌘ + K 时切换弹层，内联模式下聚焦搜索框
 * @param event 键盘事件
 */
function handleHotkey(event: KeyboardEvent): void {
	if (!props.hotkey || !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== HOTKEY) {
		return;
	}

	event.preventDefault();

	if (isOverlay.value) {
		requestOpen(!isOpen.value);

		return;
	}

	panelRef.value?.focusInput();
}

useEscape(() => isOpen.value, close);

useScrollLock(() => isOpen.value);

watch(isOpen, (open) => {
	cancelAnimationFrame(focusFrame);

	if (!open) {
		const previous = restoreFocusElement;
		restoreFocusElement = null;
		previous?.focus({
			preventScroll: true,
		});

		return;
	}

	restoreFocusElement = document.activeElement instanceof HTMLElement ? document.activeElement : null;
	focusFrame = requestAnimationFrame(() => {
		panelRef.value?.focusInput();
	});
}, {
	flush: "post",
	immediate: true,
});

onMounted(() => {
	window.addEventListener("keydown", handleHotkey);
	motionObserver = new MutationObserver(() => {
		isMotionOff.value = getMotionSpeed() === 0;
	});
	motionObserver.observe(document.documentElement, {
		attributes: true,
		attributeFilter: ["data-ch-motion", "style"],
	});
});

onBeforeUnmount(() => {
	cancelAnimationFrame(focusFrame);
	window.removeEventListener("keydown", handleHotkey);
	motionObserver?.disconnect();
	motionObserver = null;
});
</script>
