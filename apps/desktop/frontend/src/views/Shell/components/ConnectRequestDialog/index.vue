<!--
本机确认弹窗，用临时连接码连接时询问设备主人是否允许
创建日期：2026-12-07
修改日期：2026-12-07
-->
<template>
	<ChModal
		:model-value="isOpen"
		title="有人请求控制这台电脑"
		width="420px"
		:close-on-overlay="false"
		:show-close="false"
	>
		<div
			class="connect-request"
		>
			<p
				class="connect-request__text"
				data-testid="connect-request-text"
			>
				{{ requestText }}
			</p>

			<span
				class="desk-faint"
			>
				{{ remainingSeconds }} 秒内没有响应将按拒绝处理
			</span>
		</div>

		<template
			#footer
		>
			<ChButton
				variant="secondary"
				data-action="deny-request"
				@click="respond(false)"
			>
				拒绝
			</ChButton>

			<ChButton
				data-action="allow-request"
				@click="respond(true)"
			>
				允许
			</ChButton>
		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";

import { toast } from "@/components";
import { connectRequestState, respondConnectRequest } from "@/store";

const COUNTDOWN_INTERVAL_MS = 1000;

const remainingSeconds = ref(0);

let countdownTimer: ReturnType<typeof setInterval> | null = null;

const isOpen = computed(() => connectRequestState.pending !== null);

const requestText = computed(() => `${connectRequestState.pending?.sourceHost ?? ""} 正在请求控制这台电脑`);

watch(() => connectRequestState.pending, (request) => {
	stopCountdown();

	if (!request) {
		return;
	}

	updateRemaining(request.expiresAtMs);
	countdownTimer = setInterval(() => updateRemaining(request.expiresAtMs), COUNTDOWN_INTERVAL_MS);
}, { immediate: true });

onBeforeUnmount(stopCountdown);

/**
 * 按到期时间更新剩余秒数
 * @param expiresAtMs 请求到期的毫秒时间戳
 */
function updateRemaining(expiresAtMs: number): void {
	remainingSeconds.value = Math.max(0, Math.ceil((expiresAtMs - Date.now()) / COUNTDOWN_INTERVAL_MS));
}

/**
 * 停止倒计时
 */
function stopCountdown(): void {
	if (countdownTimer !== null) {
		clearInterval(countdownTimer);
		countdownTimer = null;
	}
}

/**
 * 提交允许或拒绝
 * @param isAllowed 是否允许
 */
async function respond(isAllowed: boolean): Promise<void> {
	try {
		await respondConnectRequest(isAllowed);
	} catch (error) {
		toast.error(error instanceof Error ? error.message : "提交失败，请重试");
	}
}
</script>

<style scoped>
.connect-request {
	display: grid;
	gap: var(--desk-space-3);
}

.connect-request__text {
	font-size: 15px;
	font-weight: 600;
}
</style>
