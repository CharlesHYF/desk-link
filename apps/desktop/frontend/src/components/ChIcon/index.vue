<!--
图标组件，同构图标之间切换时逐点补间变形，其余名称显示静态 SVG
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<span
		v-if="isMorph"
		class="ch-icon"
		:class="{
			'is-pop': isPopping,
		}"
		role="img"
		:aria-label="name"
	>
		<svg
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			:stroke-width="stroke"
			stroke-linecap="round"
			stroke-linejoin="round"
		>
			<path
				:d="currentPath"
			>
			</path>
		</svg>
	</span>

	<span
		v-else
		class="ch-icon"
		:class="{
			'is-pop': isPopping,
		}"
		role="img"
		:aria-label="name"
		v-html="staticIcon"
	>
	</span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";

import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";
import { interpolatePath, isMorphIcon, MORPH_PATHS } from "@/utils/morph";

interface IconProps {
	name?: string;
	stroke?: number;
}

const MORPH_DURATION_MS = 420;

const props = withDefaults(defineProps<IconProps>(), {
	name: "menu",
	stroke: 1.8,
});

const currentPath = ref(MORPH_PATHS[props.name] ?? "");
const isPopping = ref(false);
let frameId = 0;

const isMorph = computed(() => isMorphIcon(props.name));

const staticIcon = computed(() => {
	const icons: Record<string, string> = ICONS;

	return icons[props.name] ?? "";
});

watch(() => props.name, (nextName, previousName) => {
	cancelAnimationFrame(frameId);

	if (!isMorphIcon(nextName) || !isMorphIcon(previousName)) {
		currentPath.value = MORPH_PATHS[nextName] ?? "";
		playPop();

		return;
	}

	animatePath(currentPath.value, MORPH_PATHS[nextName]);
});

onBeforeUnmount(() => {
	cancelAnimationFrame(frameId);
});

/**
 * 重新触发图标的弹跳动画
 */
function playPop(): void {
	isPopping.value = false;
	requestAnimationFrame(() => {
		isPopping.value = true;
	});
}

/**
 * 在两条同构路径之间逐帧补间
 * @param fromPath 起始路径
 * @param toPath 目标路径
 */
function animatePath(fromPath: string, toPath: string): void {
	const duration = MORPH_DURATION_MS * getMotionSpeed();

	if (!duration) {
		currentPath.value = toPath;

		return;
	}

	const startTime = performance.now();

	const step = (time: number): void => {
		const progress = Math.min(1, (time - startTime) / duration);
		currentPath.value = interpolatePath(fromPath, toPath, progress);

		if (progress < 1) {
			frameId = requestAnimationFrame(step);
		}
	};

	frameId = requestAnimationFrame(step);
}
</script>
