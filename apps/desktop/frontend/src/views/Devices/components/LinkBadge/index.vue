<!--
直连或中继状态徽标，模式和延迟变化时带过渡
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<Transition
		name="desk-swap"
		mode="out-in"
	>
		<ChTag
			:key="`${mode}-${latencyMs}`"
			:type="mode === 'direct' ? 'success' : 'warning'"
			class="link-badge"
		>
			<span
				class="link-badge__icon"
				v-html="mode === 'direct' ? ICONS.zap : ICONS.relay"
			>
			</span>

			<span>
				{{ LINK_MODE_MAP[mode] }}
			</span>

			<span
				v-if="latencyMs > 0"
				class="desk-mono"
			>
				{{ latencyMs }} ms
			</span>
		</ChTag>
	</Transition>
</template>

<script setup lang="ts">
import { LINK_MODE_MAP } from "@/constants";
import { ICONS } from "@/utils/icons";

import type { LinkMode } from "@/types";

interface LinkBadgeProps {
	mode: LinkMode;
	latencyMs?: number;
}

withDefaults(defineProps<LinkBadgeProps>(), {
	latencyMs: 0,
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
