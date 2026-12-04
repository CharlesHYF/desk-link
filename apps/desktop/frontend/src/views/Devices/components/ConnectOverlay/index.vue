<!--
连接进度遮罩，依次展示组网、自动配对、启动串流三个阶段及失败状态
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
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
							v-html="device.os === 'windows' ? ICONS.windows : ICONS.apple"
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
								{{ device.tailnetIp }} · {{ summarizeHost(device) }}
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
									{{ failedIndex >= 0 ? CONNECT_STAGES[failedIndex].failText : "" }}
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
							@click="cancel"
						>
							{{ failedIndex >= 0 ? "关闭" : "取消" }}
						</ChButton>

						<Transition
							name="desk-swap"
						>
							<ChButton
								v-if="failedIndex >= 0"
								data-action="retry-connect"
								@click="start"
							>
								重试
							</ChButton>
						</Transition>
					</div>
				</div>
			</Transition>
		</div>
	</Transition>
</template>

<script setup lang="ts">
import { onUnmounted, ref, watch } from "vue";

import { CONNECT_STAGE_DELAY_MS, CONNECT_STAGES } from "@/constants";
import { prototypeState } from "@/store";
import { ICONS } from "@/utils/icons";
import { summarizeHost } from "@/utils/streamQuality";

import type { DeskDevice } from "@/types";

type StageStatus = "pending" | "active" | "done" | "failed";

interface ConnectOverlayProps {
	device: DeskDevice | null;
}

const props = defineProps<ConnectOverlayProps>();

const emit = defineEmits<{
	close: [];
	connected: [device: DeskDevice];
}>();

const activeIndex = ref(0);

const failedIndex = ref(-1);

const failRotation = ref(0);

let stageTimer: ReturnType<typeof setTimeout> | null = null;

watch(() => props.device, (device) => {
	if (device) {
		start();
	} else {
		stopTimer();
	}
});

onUnmounted(stopTimer);

/**
 * 清除阶段推进计时器
 */
function stopTimer(): void {
	if (stageTimer) {
		clearTimeout(stageTimer);
		stageTimer = null;
	}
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
 * 阶段说明文案，网络阶段按直连或中继给出不同提示
 * @param index 阶段下标
 */
function stageDesc(index: number): string {
	const stage = CONNECT_STAGES[index];
	const status = stageStatus(index);

	if (stage.key === "network" && status === "done" && props.device) {
		return props.device.linkMode === "direct" ? `已直连 · ${props.device.latencyMs} ms` : `直连失败，已改用中继 · ${props.device.latencyMs} ms`;
	}

	if (status === "failed") {
		return "失败";
	}

	return stage.desc;
}

/**
 * 从第一个阶段开始推进；原型处于错误状态时，在当前阶段失败，每次重试换一个阶段
 */
function start(): void {
	stopTimer();
	activeIndex.value = 0;
	failedIndex.value = -1;
	const failAt = failRotation.value % CONNECT_STAGES.length;

	const advance = (): void => {
		if (prototypeState.viewState === "error" && activeIndex.value >= failAt) {
			failedIndex.value = activeIndex.value;
			failRotation.value++;

			return;
		}

		activeIndex.value++;

		if (activeIndex.value >= CONNECT_STAGES.length) {
			stageTimer = setTimeout(() => {
				if (props.device) {
					emit("connected", props.device);
				}
			}, CONNECT_STAGE_DELAY_MS / 2);

			return;
		}

		stageTimer = setTimeout(advance, CONNECT_STAGE_DELAY_MS);
	};

	stageTimer = setTimeout(advance, CONNECT_STAGE_DELAY_MS);
}

/**
 * 取消或关闭连接遮罩
 */
function cancel(): void {
	stopTimer();
	emit("close");
}
</script>

<style scoped>
.connect {
	position: absolute;
	inset: 0;
	z-index: 20;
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
