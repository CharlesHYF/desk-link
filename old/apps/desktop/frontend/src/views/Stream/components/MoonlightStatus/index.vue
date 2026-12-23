<!--
串流中页面的 Moonlight 状态说明，画面由 Moonlight 窗口显示
创建日期：2026-12-10
修改日期：2026-12-10
-->
<template>
	<div
		class="moonlight-status"
		data-testid="stream-moonlight-status"
	>
		<div
			class="moonlight-status__content"
		>
			<span
				class="moonlight-status__icon"
				v-html="ICONS.monitor"
			>
			</span>

			<b>
				画面在 Moonlight 窗口中显示
			</b>

			<span
				class="moonlight-status__desc"
			>
				正在串流 {{ deviceName }} 的{{ displayName }}
			</span>

			<span
				class="desk-faint"
			>
				关闭 Moonlight 窗口或点击断开都会结束本次连接
			</span>
		</div>
	</div>
</template>

<script setup lang="ts">
import { ICONS } from "@/utils/icons";

interface MoonlightStatusProps {
	deviceName: string;
	displayName: string;
}

defineProps<MoonlightStatusProps>();
</script>

<style scoped>
.moonlight-status {
	position: absolute;
	inset: 0;
	display: flex;
	align-items: center;
	justify-content: center;
	background: var(--ch-bg);
}

.moonlight-status__content {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 8px;
	max-width: 360px;
	text-align: center;
	color: var(--ch-text);
}

.moonlight-status__icon {
	display: inline-flex;
	width: 32px;
	height: 32px;
	color: var(--ch-primary);
}

.moonlight-status__icon :deep(svg) {
	width: 100%;
	height: 100%;
}

.moonlight-status__desc {
	font-size: 13px;
}
</style>
