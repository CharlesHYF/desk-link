<!--
图片组件，进入视口后加载并模糊渐显，支持填充模式、失败状态与点击大图
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-image"
		:class="{
			'is-loaded': isLoaded,
			'is-error': isError,
			'is-clickable': preview && isLoaded,
		}"
		:style="{
			aspectRatio: ratio || undefined,
			'--fit': fit,
		}"
		@click="openPreview"
	>
		<Transition
			name="ch-fade"
		>
			<span
				v-if="!isLoaded && !isError"
				class="ch-sk ch-image__ph"
			>
			</span>
		</Transition>

		<img
			v-if="isVisible && src"
			:src="src"
			:alt="alt"
			draggable="false"
			@load="isLoaded = true"
			@error="isError = true"
		/>

		<span
			v-if="isError"
			class="ch-image__err"
		>
			加载失败
		</span>

		<span
			v-if="preview && isLoaded"
			class="ch-image__mask"
			v-html="ICONS.zoomIn"
		>
		</span>

		<span
			v-if="caption && isLoaded"
			class="ch-image__cap"
		>
			{{ caption }}
		</span>

		<ChImagePreview
			v-if="preview"
			v-model="isPreviewOpen"
			:images="previewImages"
			:index="initialIndex"
		/>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import ChImagePreview from "@/components/ChImagePreview/index.vue";
import { ICONS } from "@/utils/icons";

import type { PreviewImage } from "@/types";

interface ImageProps {
	src?: string;
	alt?: string;
	caption?: string;
	fit?: "cover" | "contain" | "fill" | "none" | "scale-down";
	ratio?: string;
	preview?: boolean;
	previewList?: PreviewImage[];
	initialIndex?: number;
	lazy?: boolean;
}

const LAZY_ROOT_MARGIN = "200px";

const props = withDefaults(defineProps<ImageProps>(), {
	src: "",
	alt: "",
	caption: "",
	fit: "cover",
	ratio: "",
	previewList: () => [],
	initialIndex: 0,
	lazy: true,
});

const rootRef = ref<HTMLElement | null>(null);
const isVisible = ref(!props.lazy);
const isLoaded = ref(false);
const isError = ref(false);
const isPreviewOpen = ref(false);
let observer: IntersectionObserver | null = null;

const previewImages = computed<PreviewImage[]>(() => {
	if (props.previewList.length) {
		return props.previewList;
	}

	return [
		{
			src: props.src,
			title: props.alt,
		},
	];
});

watch(() => props.src, () => {
	isLoaded.value = false;
	isError.value = false;
});

onMounted(() => {
	if (isVisible.value) {
		return;
	}

	if (typeof IntersectionObserver === "undefined" || !rootRef.value) {
		isVisible.value = true;

		return;
	}

	observer = new IntersectionObserver((entries) => {
		for (const entry of entries) {
			if (entry.isIntersecting) {
				isVisible.value = true;

				if (observer) {
					observer.disconnect();
				}
			}
		}
	}, {
		rootMargin: LAZY_ROOT_MARGIN,
	});
	observer.observe(rootRef.value);
});

onBeforeUnmount(() => {
	if (observer) {
		observer.disconnect();
	}
});

/**
 * 图片加载完成且开启预览时打开大图
 */
function openPreview(): void {
	if (props.preview && isLoaded.value) {
		isPreviewOpen.value = true;
	}
}
</script>
