<!--
以静止卡片展示智能体屏幕画面，点击后在全屏查看器中放大查看并录制教学任务
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-agent-screen"
		:class="{
			'is-loading': loading,
			'is-recording': isRecording,
		}"
	>
		<div
			class="ch-agent-screen__frame"
			:aria-busy="loading"
			@click="openViewer"
		>
			<AgentScreenMedia
				:src="src"
			/>

			<svg
				class="ch-agent-screen__cursor"
				viewBox="0 0 24 24"
				aria-hidden="true"
			>
				<path
					:d="POINTER_PATH"
				/>
			</svg>

			<div
				v-if="!loading"
				class="ch-agent-screen__shade"
			>
				<ChButton
					class="ch-agent-screen__open"
					size="sm"
					:aria-label="`打开${displayName}的屏幕`"
				>
					<svg
						class="ch-agent-screen__icon"
						viewBox="0 0 24 24"
						aria-hidden="true"
					>
						<path
							:d="EXPAND_PATH"
						/>
					</svg>

					打开
				</ChButton>
			</div>

			<span
				v-if="isRecording"
				class="ch-agent-screen__rec"
			>
				<span
					class="ch-agent-screen__rec-dot"
				>
				</span>

				REC
			</span>

			<div
				v-if="loading"
				class="ch-agent-screen__loading"
				role="status"
			>
				<span
					class="ch-spinner"
				>
				</span>

				<span
					class="ch-agent-screen__loading-text"
				>
					正在连接智能体的屏幕
				</span>
			</div>
		</div>

		<div
			class="ch-agent-screen__caption"
		>
			{{ `${displayName}的屏幕` }}
		</div>

		<Teleport
			to="body"
		>
			<Transition
				name="ch-agent-screen-viewer"
			>
				<div
					v-if="isOpen"
					class="ch-agent-screen-viewer"
					role="dialog"
					aria-modal="true"
					:aria-label="`${displayName}的屏幕`"
				>
					<div
						class="ch-agent-screen-viewer__overlay"
						@click="closeViewer"
					>
					</div>

					<div
						class="ch-agent-screen-viewer__panel"
					>
						<header
							class="ch-agent-screen-viewer__head"
						>
							<div
								class="ch-agent-screen-viewer__title"
							>
								<span
									class="ch-agent-screen-viewer__name"
								>
									{{ displayName }}
								</span>

								<span
									v-if="isRecording"
									class="ch-agent-screen-viewer__timer"
								>
									<span
										class="ch-agent-screen__rec-dot"
									>
									</span>

									<span
										class="ch-agent-screen-viewer__time"
									>
										{{ recordTime }}
									</span>
								</span>
							</div>

							<div
								class="ch-agent-screen-viewer__actions"
							>
								<ChButton
									v-if="isRecording"
									class="ch-agent-screen-viewer__stop"
									variant="danger"
									size="sm"
									@click="stopRecording"
								>
									<span
										class="ch-agent-screen-viewer__stop-icon"
									>
									</span>

									结束
								</ChButton>

								<ChButton
									v-else
									class="ch-agent-screen-viewer__record"
									variant="secondary"
									size="sm"
									@click="startRecording"
								>
									<span
										class="ch-agent-screen-viewer__record-icon"
									>
									</span>

									教它做任务
								</ChButton>

								<button
									type="button"
									class="ch-icon-btn ch-agent-screen-viewer__collapse"
									aria-label="收起"
									@click="closeViewer"
								>
									<svg
										class="ch-agent-screen__icon"
										viewBox="0 0 24 24"
										aria-hidden="true"
									>
										<path
											:d="COLLAPSE_PATH"
										/>
									</svg>
								</button>
							</div>
						</header>

						<div
							class="ch-agent-screen-viewer__stage"
							:class="{
								'is-pointing': isPointing,
							}"
							@mousemove="moveFollowPointer"
							@mouseleave="hideFollowPointer"
						>
							<AgentScreenMedia
								:src="src"
							/>

							<div
								ref="pointerRef"
								class="ch-agent-screen-viewer__pointer"
								aria-hidden="true"
							>
								<svg
									class="ch-agent-screen-viewer__pointer-shape"
									viewBox="0 0 24 24"
									aria-hidden="true"
								>
									<path
										:d="POINTER_PATH"
									/>
								</svg>
							</div>
						</div>
					</div>
				</div>
			</Transition>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";

import AgentScreenMedia from "@/components/ChAgentScreen/AgentScreenMedia/index.vue";
import ChButton from "@/components/ChButton/index.vue";
import { useEscape, useScrollLock } from "@/composables/useOverlay";

interface AgentScreenProps {
	name?: string;
	src?: string;
	loading?: boolean;
}

const DEFAULT_NAME = "智能体";

const SECOND_MS = 1000;

const SECONDS_PER_MINUTE = 60;

const TIME_DIGITS = 2;

const POINTER_PATH = "M5.5 2.8v16.6l3.9-3.8 2.7 6.2 3-1.3-2.7-6.1h5.6z";

const EXPAND_PATH = "M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7";

const COLLAPSE_PATH = "M4 14h6v6M20 10h-6V4M14 10l7-7M3 21l7-7";

const props = withDefaults(defineProps<AgentScreenProps>(), {
	name: DEFAULT_NAME,
	src: "",
	loading: false,
});

const emit = defineEmits<{
	openChange: [open: boolean];
	recordChange: [recording: boolean];
}>();

const isOpen = ref(false);
const isRecording = ref(false);
const recordSeconds = ref(0);
const isPointing = ref(false);
const pointerRef = ref<HTMLElement | null>(null);
let recordTimer: ReturnType<typeof setInterval> | undefined;

const displayName = computed(() => props.name || DEFAULT_NAME);

// 把录制秒数转换为 mm:ss
const recordTime = computed(() => {
	const minutes = Math.floor(recordSeconds.value / SECONDS_PER_MINUTE);
	const seconds = recordSeconds.value % SECONDS_PER_MINUTE;

	return `${String(minutes).padStart(TIME_DIGITS, "0")}:${String(seconds).padStart(TIME_DIGITS, "0")}`;
});

useEscape(() => isOpen.value, closeViewer);

useScrollLock(() => isOpen.value);

watch(isRecording, (recording) => {
	clearInterval(recordTimer);

	if (!recording) {
		return;
	}

	recordTimer = setInterval(() => {
		recordSeconds.value += 1;
	}, SECOND_MS);
});

onBeforeUnmount(() => {
	clearInterval(recordTimer);
});

/**
 * 打开查看器，加载状态下不打开
 */
function openViewer(): void {
	if (props.loading || isOpen.value) {
		return;
	}

	isOpen.value = true;
	emit("openChange", true);
}

/**
 * 收起查看器，录制继续
 */
function closeViewer(): void {
	if (!isOpen.value) {
		return;
	}

	isOpen.value = false;
	isPointing.value = false;
	emit("openChange", false);
}

/**
 * 开始录制并从 0 计时
 */
function startRecording(): void {
	recordSeconds.value = 0;
	isRecording.value = true;
	emit("recordChange", true);
}

/**
 * 结束录制并清零计时
 */
function stopRecording(): void {
	isRecording.value = false;
	recordSeconds.value = 0;
	emit("recordChange", false);
}

/**
 * 跟随光标直接写位移，避免每次移动都触发渲染
 * @param event 鼠标事件
 */
function moveFollowPointer(event: MouseEvent): void {
	const pointer = pointerRef.value;
	const stage = event.currentTarget as HTMLElement;

	if (!pointer) {
		return;
	}

	const rect = stage.getBoundingClientRect();
	pointer.style.transform = `translate3d(${event.clientX - rect.left}px, ${event.clientY - rect.top}px, 0)`;
	isPointing.value = true;
}

/**
 * 鼠标移出画面时隐藏跟随光标
 */
function hideFollowPointer(): void {
	isPointing.value = false;
}
</script>
