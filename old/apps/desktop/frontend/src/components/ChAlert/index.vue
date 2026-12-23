<!--
警告提示，支持多种语义类型，关闭时高度平滑收起
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		v-if="!isGone"
		ref="alertRef"
		class="ch-alert"
		:class="[
			`ch-alert--${type}`,
			{
				'is-closing': isClosing,
			},
		]"
		role="alert"
	>
		<div
			class="ch-alert__in"
		>
			<div
				class="ch-alert__box"
			>
				<span
					class="ch-alert__icon"
					v-html="iconMarkup"
				>
				</span>

				<div
					class="ch-alert__main"
				>
					<div
						v-if="title"
						class="ch-alert__title"
					>
						{{ title }}
					</div>

					<div
						class="ch-alert__desc"
						:class="{
							'is-plain': !title,
						}"
					>
						<slot>
						</slot>
					</div>
				</div>

				<button
					v-if="closable"
					type="button"
					class="ch-icon-btn"
					aria-label="关闭"
					@click="closeAlert"
					v-html="ICONS.x"
				>
				</button>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { getTransitionDuration } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

interface AlertProps {
	type?: "info" | "success" | "warning" | "danger";
	title?: string;
	closable?: boolean;
}

const CLOSE_EXTRA_MS = 30;

const props = withDefaults(defineProps<AlertProps>(), {
	type: "info",
	title: "",
});

const emit = defineEmits<{
	close: [];
}>();

const alertRef = ref<HTMLElement | null>(null);
const isClosing = ref(false);
const isGone = ref(false);

const iconMarkup = computed(() => {
	if (props.type === "danger") {
		return ICONS.error;
	}

	return ICONS[props.type];
});

/**
 * 播放收起动画后移除提示
 */
function closeAlert(): void {
	isClosing.value = true;
	const duration = getTransitionDuration(alertRef.value);
	setTimeout(() => {
		isGone.value = true;
		emit("close");
	}, duration + CLOSE_EXTRA_MS);
}
</script>
