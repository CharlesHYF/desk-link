<!--
被控提示条页面：独立置顶小窗里显示正在控制本机的控制端名称并提供断开
创建日期：2026-12-08
修改日期：2026-12-08
-->
<template>
	<div
		class="banner"
		data-testid="control-banner"
	>
		<span
			class="desk-pulse-dot is-danger"
		>
		</span>

		<span
			class="banner__text"
			data-testid="banner-text"
		>
			正在被 {{ deskStatus.activeClientName }} 远程控制
		</span>

		<span
			class="banner__dot"
		>
			·
		</span>

		<button
			type="button"
			class="banner__disconnect"
			:disabled="isDisconnecting"
			data-action="disconnect-banner"
			@click="disconnect"
		>
			断开
		</button>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from "vue";

import { toast } from "@/components";
import { deskStatus, endActiveSession, startActiveSessionWatch } from "@/store";

const isDisconnecting = ref(false);

const stopActiveSessionWatch = startActiveSessionWatch();

onBeforeUnmount(() => {
	stopActiveSessionWatch();
});

/**
 * 结束正在控制本机的会话，失败时提示错误原文，提示条是否消失以后台推送的会话状态为准
 */
async function disconnect(): Promise<void> {
	if (isDisconnecting.value) {
		return;
	}

	isDisconnecting.value = true;

	try {
		await endActiveSession();
	} catch (error) {
		toast.error(error instanceof Error ? error.message : String(error));
	} finally {
		isDisconnecting.value = false;
	}
}
</script>

<style scoped>
.banner {
	--wails-draggable: drag;
	display: flex;
	align-items: center;
	gap: 10px;
	box-sizing: border-box;
	width: 100%;
	height: 100%;
	padding: 0 16px;
	background: var(--ch-danger-soft);
	color: var(--ch-text);
	font-size: 13px;
	user-select: none;
}

.banner__dot {
	color: var(--ch-text-2);
}

.banner__disconnect {
	--wails-draggable: no-drag;
	padding: 4px 12px;
	border: 1px solid var(--ch-danger);
	border-radius: var(--ch-radius-full);
	background: transparent;
	color: var(--ch-danger);
	font: inherit;
	cursor: pointer;
}

.banner__disconnect:focus-visible {
	outline: 2px solid var(--ch-primary);
	outline-offset: 2px;
}

.banner__disconnect:disabled {
	opacity: 0.6;
	cursor: default;
}
</style>
