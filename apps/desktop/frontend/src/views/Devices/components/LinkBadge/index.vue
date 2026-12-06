<!--
设备链路状态徽标，按直连、中继、检测中与离线显示不同颜色与图标
创建日期：2026-12-04
修改日期：2026-12-06
-->
<template>
	<Transition
		name="desk-swap"
		mode="out-in"
	>
		<ChTag
			:key="displayText"
			:type="tagType"
			class="link-badge"
			data-testid="link-badge"
		>
			<span
				class="link-badge__icon"
				v-html="iconMarkup"
			>
			</span>

			<span>
				{{ displayText }}
			</span>
		</ChTag>
	</Transition>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { LINK_MODE_MAP } from "@/constants";
import { ICONS } from "@/utils/icons";

import type { LinkMode } from "@/types";

interface LinkBadgeProps {
	mode: LinkMode;
	latencyMs?: number;
	text?: string;
	isOnline?: boolean;
	isKnown?: boolean;
}

const props = withDefaults(defineProps<LinkBadgeProps>(), {
	latencyMs: 0,
	text: "",
	isOnline: true,
	isKnown: true,
});

const displayText = computed(() => {
	if (props.text !== "") {
		return props.text;
	}

	if (props.latencyMs > 0) {
		return `${LINK_MODE_MAP[props.mode]} ${props.latencyMs} ms`;
	}

	return LINK_MODE_MAP[props.mode];
});

const isPending = computed(() => !props.isOnline || !props.isKnown);

const tagType = computed(() => {
	if (isPending.value) {
		return "default";
	}

	return props.mode === "direct" ? "success" : "warning";
});

const iconMarkup = computed(() => {
	if (!props.isOnline) {
		return ICONS.power;
	}

	if (!props.isKnown) {
		return ICONS.wifi;
	}

	return props.mode === "direct" ? ICONS.zap : ICONS.relay;
});
</script>

<style scoped>
.link-badge {
	gap: 4px;
}

.link-badge__icon {
	display: inline-flex;
}

.link-badge__icon :deep(svg) {
	width: 12px;
	height: 12px;
}
</style>
