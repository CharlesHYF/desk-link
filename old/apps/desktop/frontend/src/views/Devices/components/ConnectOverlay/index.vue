<!--
连接进度遮罩，按后台推送的阶段展示检查网络、验证身份、配对、启动画面四步与失败原因
创建日期：2026-12-04
修改日期：2026-12-11
-->
<template>
	<Teleport
		to="body"
	>
		<Transition
			name="desk-fade"
		>
			<div
				v-if="device"
				class="connect"
				role="dialog"
				aria-modal="true"
				data-testid="connect-overlay"
			>
				<Transition
					name="desk-pop"
					appear
				>
					<div
						class="connect__panel"
					>
						<div
							class="connect__head"
						>
							<span
								class="connect__os"
								v-html="osIcon"
							>
							</span>

							<div>
								<div
									class="connect__title"
								>
									正在连接 {{ device.name }}
								</div>

								<div
									class="desk-faint"
								>
									{{ deviceSubtitle }}
								</div>
							</div>
						</div>

						<ol
							class="connect__stages"
						>
							<li
								v-for="(stage, index) in CONNECT_STAGES"
								:key="stage.key"
								class="connect__stage"
								:class="`is-${stageStatus(index)}`"
								:data-stage="stage.key"
							>
								<span
									class="connect__marker"
								>
									<Transition
										name="desk-swap"
										mode="out-in"
									>
										<span
											:key="stageStatus(index)"
											class="connect__marker-icon"
											:class="{
												'desk-spin': stageStatus(index) === 'active',
											}"
											v-html="markerIcon(index)"
										>
										</span>
									</Transition>
								</span>

								<span
									class="connect__line"
								>
									<span
										class="connect__line-fill"
									>
									</span>
								</span>

								<div
									class="connect__stage-text"
								>
									<div
										class="connect__stage-title"
									>
										{{ stage.title }}
									</div>

									<Transition
										name="desk-swap"
										mode="out-in"
									>
										<div
											:key="stageStatus(index)"
											class="desk-faint"
										>
											{{ stageDesc(index) }}
										</div>
									</Transition>
								</div>
							</li>
						</ol>

						<div
							class="desk-expand"
							:class="{
								'is-open': failedIndex >= 0,
							}"
							data-testid="connect-failure"
						>
							<div
								class="desk-expand__inner"
							>
								<div
									class="desk-expand__content"
								>
									<ChAlert
										type="danger"
										title="连接失败"
									>
										{{ failureMessage }}
									</ChAlert>
								</div>
							</div>
						</div>

						<div
							class="connect__actions"
						>
							<ChButton
								variant="ghost"
								data-action="cancel-connect"
								@click="closeOrCancel"
							>
								{{ failedIndex >= 0 ? "关闭" : "取消" }}
							</ChButton>

							<Transition
								name="desk-swap"
							>
								<ChButton
									v-if="failedIndex >= 0"
									data-action="retry-connect"
									@click="retry"
								>
									重试
								</ChButton>
							</Transition>
						</div>
					</div>
				</Transition>
			</div>
		</Transition>
	</Teleport>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { CONNECT_STAGES } from "@/constants";
import { cancelConnect, deskStatus, retryConnect } from "@/store";
import { buildLinkText } from "@/utils/deskDevice";
import { ICONS } from "@/utils/icons";

import type { DeskDevice } from "@/types";

type StageStatus = "pending" | "active" | "done" | "failed";

interface ConnectOverlayProps {
	device: DeskDevice | null;
}

const CANCELLED_REASON = "cancelled";

const props = defineProps<ConnectOverlayProps>();

const emit = defineEmits<{
	close: [];
	connected: [device: DeskDevice];
}>();

const failureMessage = ref("");

const activeIndex = computed(() => {
	if (deskStatus.connect.status === "success") {
		return CONNECT_STAGES.length;
	}

	for (const [stageIndex, stage] of CONNECT_STAGES.entries()) {
		if (stage.key === deskStatus.connect.stage) {
			return stageIndex;
		}
	}

	return 0;
});

const failedIndex = computed(() => deskStatus.connect.status === "failed" ? activeIndex.value : -1);

const osIcon = computed(() => {
	if (props.device?.os === "windows") {
		return ICONS.windows;
	}

	if (props.device?.os === "macos") {
		return ICONS.apple;
	}

	return ICONS.monitor;
});

const deviceSubtitle = computed(() => {
	if (!props.device) {
		return "";
	}

	const parts: string[] = [];

	if (props.device.tailnetIp !== "") {
		parts.push(props.device.tailnetIp);
	}

	parts.push(buildLinkText(props.device));

	return parts.join(" · ");
});

watch(() => deskStatus.connect.status, (status) => {
	if (!props.device) {
		return;
	}

	if (status === "failed") {
		failureMessage.value = getFailureMessage();

		return;
	}

	if (status === "success") {
		emit("connected", props.device);

		return;
	}

	if (status === "idle" && deskStatus.connect.reason === CANCELLED_REASON) {
		emit("close");
	}
}, {
	flush: "sync",
});

watch(() => deskStatus.connect.message, () => {
	if (deskStatus.connect.status === "failed") {
		failureMessage.value = getFailureMessage();
	}
}, {
	flush: "sync",
});

/**
 * 获取失败提示，后台没有给出原因时使用失败步骤的默认文案
 */
function getFailureMessage(): string {
	if (deskStatus.connect.message !== "") {
		return deskStatus.connect.message;
	}

	return CONNECT_STAGES[activeIndex.value]?.failText ?? "";
}

/**
 * 计算某个阶段当前的状态
 * @param index 阶段下标
 */
function stageStatus(index: number): StageStatus {
	if (index === failedIndex.value) {
		return "failed";
	}

	if (index < activeIndex.value) {
		return "done";
	}

	if (index === activeIndex.value && failedIndex.value < 0) {
		return "active";
	}

	return "pending";
}

/**
 * 阶段标记使用的图标
 * @param index 阶段下标
 */
function markerIcon(index: number): string {
	const status = stageStatus(index);

	if (status === "done") {
		return ICONS.check;
	}

	if (status === "failed") {
		return ICONS.x;
	}

	if (status === "active") {
		return ICONS.rotate;
	}

	return "";
}

/**
 * 阶段说明文案，网络阶段完成后显示直连或中继与延迟
 * @param index 阶段下标
 */
function stageDesc(index: number): string {
	const stage = CONNECT_STAGES[index];
	const status = stageStatus(index);

	if (stage.key === "network" && status === "done" && props.device) {
		return buildLinkText(props.device);
	}

	if (status === "failed") {
		return "失败";
	}

	return stage.desc;
}

/**
 * 重试上一次连接
 */
function retry(): void {
	void retryConnect();
}

/**
 * 失败时直接关闭遮罩，进行中先取消连接再关闭
 */
async function closeOrCancel(): Promise<void> {
	if (deskStatus.connect.status === "running") {
		try {
			await cancelConnect();
		} catch {
			// 取消请求失败时仍关闭遮罩，后台连接结束后状态会被下一次连接重置
		}
	}

	emit("close");
}
</script>

<style scoped>
.connect {
	position: fixed;
	inset: 0;
	z-index: 1000;
	display: flex;
	align-items: center;
	justify-content: center;
	background: var(--ch-overlay);
	backdrop-filter: blur(6px);
}

.connect__panel {
	display: grid;
	gap: 18px;
	width: 440px;
	padding: 24px;
	border: 1px solid var(--ch-border);
	border-radius: var(--ch-radius-lg);
	background: var(--ch-surface);
	box-shadow: var(--ch-shadow-lg);
}

.connect__head {
	display: flex;
	align-items: center;
	gap: 12px;
}

.connect__os {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 40px;
	height: 40px;
	border-radius: 10px;
	background: var(--ch-surface-2);
}

.connect__os :deep(svg) {
	width: 20px;
	height: 20px;
}

.connect__title {
	font-size: 16px;
	font-weight: 600;
}

.connect__stages {
	display: grid;
	margin: 0;
	padding: 0;
	list-style: none;
}

.connect__stage {
	position: relative;
	display: grid;
	grid-template-columns: 28px 1fr;
	column-gap: 12px;
	min-height: 56px;
}

.connect__marker {
	position: relative;
	z-index: 1;
	display: flex;
	align-items: center;
	justify-content: center;
	width: 28px;
	height: 28px;
	border: 2px solid var(--ch-border-strong);
	border-radius: 50%;
	background: var(--ch-surface);
	color: var(--ch-text-3);
	transition:
		border-color var(--desk-d) var(--desk-ease),
		background var(--desk-d) var(--desk-ease),
		color var(--desk-d) var(--desk-ease),
		transform var(--desk-d-slow) var(--desk-spring);
}

.connect__marker-icon {
	display: flex;
}

.connect__marker-icon :deep(svg) {
	width: 14px;
	height: 14px;
}

.connect__stage.is-active .connect__marker {
	border-color: var(--ch-primary);
	color: var(--ch-primary);
	transform: scale(1.08);
}

.connect__stage.is-done .connect__marker {
	border-color: var(--ch-success);
	background: var(--ch-success);
	color: var(--ch-on-primary);
}

.connect__stage.is-failed .connect__marker {
	border-color: var(--ch-danger);
	background: var(--ch-danger);
	color: var(--ch-on-primary);
}

.connect__line {
	position: absolute;
	top: 30px;
	bottom: 2px;
	left: 13px;
	width: 2px;
	overflow: hidden;
	background: var(--ch-border);
}

.connect__stage:last-child .connect__line {
	display: none;
}

.connect__line-fill {
	display: block;
	height: 100%;
	background: var(--ch-success);
	transform: scaleY(0);
	transform-origin: top center;
	transition: transform var(--desk-d-slow) var(--desk-ease);
}

.connect__stage.is-done .connect__line-fill {
	transform: scaleY(1);
}

.connect__stage-title {
	font-weight: 600;
	line-height: 28px;
}

.connect__actions {
	display: flex;
	justify-content: flex-end;
	gap: 8px;
}
</style>
