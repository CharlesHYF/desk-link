<!--
串流中页面：远端画面与可收起的控制条，含画质、统计、防窥、多显示器、剪贴板与文件传输
创建日期：2026-12-04
修改日期：2026-12-08
-->
<template>
	<div
		v-if="device"
		class="stream"
	>
		<RemoteDesktop
			:os="device.os"
			:monitor-id="prototypeState.qualityMonitorId"
		/>

		<Transition
			name="desk-fade"
		>
			<div
				v-if="overlayKind"
				class="stream__overlay"
				data-testid="stream-overlay"
			>
				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<div
						:key="overlayKind"
						class="stream__overlay-box"
					>
						<ChSpinner
							v-if="overlayKind !== 'empty'"
							:size="28"
						/>

						<b>
							{{ OVERLAY_TEXT[overlayKind].title }}
						</b>

						<span
							class="stream__overlay-desc"
						>
							{{ OVERLAY_TEXT[overlayKind].desc }}
						</span>

						<ChButton
							v-if="overlayKind === 'reconnecting'"
							size="sm"
							variant="secondary"
							@click="disconnect"
						>
							放弃并断开
						</ChButton>
					</div>
				</Transition>
			</div>
		</Transition>

		<div
			class="stream__top"
		>
			<Transition
				name="desk-pop"
				mode="out-in"
			>
				<div
					v-if="isToolbarOpen"
					key="bar"
					class="stream__bar"
					data-testid="stream-toolbar"
				>
					<div
						class="stream__device"
					>
						<b>
							{{ device.name }}
						</b>

						<LinkBadge
							:mode="prototypeState.streamLinkMode"
						/>
					</div>

					<div
						class="stream__stats desk-mono"
					>
						<span>
							{{ latencyMs }} ms
						</span>

						<span>
							{{ bitrateNow.toFixed(1) }} Mbps
						</span>

						<ChSparkline
							:data="bitrateHistory"
							:width="64"
							:height="20"
							area
						/>

						<Transition
							name="desk-swap"
							mode="out-in"
						>
							<span
								:key="qualityText"
								class="stream__quality"
							>
								{{ qualityText }}
							</span>
						</Transition>
					</div>

					<span
						class="stream__divider"
					>
					</span>

					<ChTooltip
						v-for="tool in TOOLS"
						:key="tool.key"
						:content="tool.label"
						placement="bottom"
					>
						<ChButton
							icon
							size="sm"
							:variant="openPanel === tool.key ? 'soft' : 'ghost'"
							:aria-label="tool.label"
							:data-tool="tool.key"
							@click="togglePanel(tool.key)"
						>
							<span
								class="stream__icon"
								v-html="tool.icon"
							>
							</span>
						</ChButton>
					</ChTooltip>

					<ChTooltip
						:content="prototypeState.isClipboardSync ? '剪贴板同步中' : '剪贴板同步已关闭'"
						placement="bottom"
					>
						<span
							class="stream__clip"
							data-testid="stream-clipboard-icon"
							:class="{
								'is-flash': isClipFlash,
								'is-off': !prototypeState.isClipboardSync,
							}"
							v-html="ICONS.clipboard"
						>
						</span>
					</ChTooltip>

					<ChSwitch
						:model-value="prototypeState.isClipboardSync"
						:disabled="!deskClipboard.isSupported"
						aria-label="剪贴板同步"
						data-testid="stream-clipboard-switch"
						@update:model-value="changeClipboardSync"
					/>

					<ChButton
						size="sm"
						variant="danger"
						data-action="disconnect"
						@click="disconnect"
					>
						断开
					</ChButton>

					<ChButton
						icon
						size="sm"
						variant="ghost"
						aria-label="收起控制条"
						data-action="collapse-toolbar"
						@click="collapseToolbar"
					>
						<span
							class="stream__icon stream__icon--up"
							v-html="ICONS.chev"
						>
						</span>
					</ChButton>
				</div>

				<button
					v-else
					key="handle"
					type="button"
					class="stream__handle"
					aria-label="展开控制条"
					data-action="expand-toolbar"
					@click="isToolbarOpen = true"
				>
					<span
						class="stream__handle-dot"
						:class="{
							'is-relay': prototypeState.streamLinkMode === 'relay',
						}"
					>
					</span>

					<span
						class="stream__icon"
						v-html="ICONS.chev"
					>
					</span>
				</button>
			</Transition>

			<Transition
				name="desk-pop"
				mode="out-in"
			>
				<div
					v-if="isToolbarOpen && openPanel && openPanel !== 'files'"
					:key="openPanel"
					class="stream__panel"
				>
					<template
						v-if="openPanel === 'quality'"
					>
						<b>
							画质
						</b>

						<DeskQualityPicker
							:device="device"
							:relay-limited="prototypeState.streamLinkMode === 'relay'"
							compact
						/>

						<ChButton
							size="sm"
							variant="ghost"
							@click="router.push('/settings/quality')"
						>
							更多画质设置
						</ChButton>
					</template>

					<template
						v-else-if="openPanel === 'monitor'"
					>
						<b>
							选择显示器
						</b>

						<ChRadioGroup
							v-model="prototypeState.qualityMonitorId"
							:options="monitorOptions"
						/>

						<span
							class="desk-faint"
						>
							切换显示器后，可选画质会按该显示器重新计算。
						</span>
					</template>

					<template
						v-else
					>
						<b>
							防窥模式
						</b>

						<ChSwitch
							v-model="prototypeState.isPrivacyOn"
							data-testid="privacy-switch"
						>
							熄灭对方显示器并屏蔽本地输入
						</ChSwitch>

						<span
							class="desk-faint"
						>
							对方屏幕会显示"正在被远程维护"，断开后自动恢复。
						</span>
					</template>
				</div>
			</Transition>
		</div>

		<Transition
			name="desk-pop"
		>
			<div
				v-if="prototypeState.isPrivacyOn"
				class="stream__privacy"
			>
				<span
					class="stream__icon"
					v-html="ICONS.eyeOff"
				>
				</span>

				防窥已开启 · 对方显示器已熄灭
			</div>
		</Transition>

		<Transition
			name="stream-side"
		>
			<aside
				v-if="openPanel === 'files'"
				class="stream__side"
			>
				<TransferPanel
					:device-id="device.id"
					@close="openPanel = null"
				/>
			</aside>
		</Transition>
	</div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import { toast } from "@/components";
import { CLIPBOARD_FLASH_MS, RELAY_MAX_BITRATE_MBPS, RESOLUTION_LABEL_MAP } from "@/constants";
import { deskClipboard, deskData, deskStatus, deskTransferNotice, endConnection, prototypeState, setClipboardSyncEnabled } from "@/store";
import { ICONS } from "@/utils/icons";
import { DEFAULT_DISPLAY, findDisplay, formatQuality } from "@/utils/streamQuality";
import LinkBadge from "@/views/Devices/components/LinkBadge/index.vue";
import RemoteDesktop from "@/views/Stream/components/RemoteDesktop/index.vue";
import TransferPanel from "@/views/Stream/components/TransferPanel/index.vue";

import type { DeskDevice } from "@/types";

type PanelKey = "quality" | "monitor" | "privacy" | "files";

type OverlayKind = "waiting" | "reconnecting" | "empty";

const TOOLS: Array<{ key: PanelKey; label: string; icon: string }> = [
	{
		key: "quality",
		label: "画质",
		icon: ICONS.sliders,
	},

	{
		key: "monitor",
		label: "显示器",
		icon: ICONS.monitor,
	},

	{
		key: "privacy",
		label: "防窥",
		icon: ICONS.eyeOff,
	},

	{
		key: "files",
		label: "文件传输",
		icon: ICONS.folder,
	},
];

const OVERLAY_TEXT: Record<OverlayKind, { title: string; desc: string }> = {
	waiting: {
		title: "正在等待首帧画面",
		desc: "对方正在启动串流服务",
	},

	reconnecting: {
		title: "连接中断，正在重连",
		desc: "可以等待恢复，也可以放弃并断开",
	},

	empty: {
		title: "对方没有画面输出",
		desc: "对方显示器可能已休眠，移动鼠标即可唤醒",
	},
};

const STATS_TICK_MS = 1000;

const HISTORY_LENGTH = 20;

const route = useRoute();

const router = useRouter();

const isToolbarOpen = ref(true);

const openPanel = ref<PanelKey | null>(null);

const bitrateHistory = ref<number[]>([]);

const bitrateNow = ref(0);

const jitterMs = ref(0);

const isClipFlash = ref(false);

const isEndingByUser = ref(false);

let statsTimer: ReturnType<typeof setInterval> | null = null;

let clipFlashTimer: ReturnType<typeof setTimeout> | null = null;

const device = computed<DeskDevice | null>(() => {
	for (const item of deskData.devices) {
		if (item.id === route.params.deviceId) {
			return item;
		}
	}

	return null;
});

const latencyMs = computed(() => (prototypeState.streamLinkMode === "direct" ? 6 : 46) + jitterMs.value);

const qualityText = computed(() => {
	const codecText = prototypeState.codec === "auto" ? "自动编码" : prototypeState.codec;
	const hdrText = prototypeState.isHdrOn ? " · HDR" : "";

	return `${formatQuality(prototypeState.resolution, prototypeState.frameRate)} · ${codecText}${hdrText}`;
});

const monitorOptions = computed(() => {
	if (!device.value) {
		return [];
	}

	const options = [];
	const displays = device.value.displays.length > 0 ? device.value.displays : [DEFAULT_DISPLAY];

	for (const display of displays) {
		options.push({
			label: `${display.label}${display.isPrimary ? "（主屏）" : ""}`,
			desc: `${RESOLUTION_LABEL_MAP[display.nativeResolution]} · ${display.maxRefreshHz} Hz${display.hasHdr ? " · HDR" : ""}`,
			value: display.id,
		});
	}

	return options;
});

const overlayKind = computed<OverlayKind | null>(() => {
	if (prototypeState.viewState === "error") {
		return "reconnecting";
	}

	if (prototypeState.viewState === "loading") {
		return "waiting";
	}

	if (prototypeState.viewState === "empty") {
		return "empty";
	}

	return null;
});

watch(() => deskStatus.sessionEnded.nonce, () => {
	if (isEndingByUser.value || !device.value || deskStatus.sessionEnded.deviceId !== device.value.id) {
		return;
	}

	const endedMessage = deskStatus.sessionEnded.message;

	if (endedMessage === "") {
		toast.info(`与 ${device.value.name} 的连接已断开`);
	} else {
		toast.error(`与 ${device.value.name} 的连接已断开：${endedMessage}`);
	}

	prototypeState.isPrivacyOn = false;
	router.push("/devices");
});

watch(() => deskClipboard.syncedNonce, flashClipboard);

watch(() => deskClipboard.skippedNonce, () => {
	toast.warning(deskClipboard.lastNotice);
});

watch(() => deskTransferNotice.nonce, () => {
	if (deskTransferNotice.status === "done") {
		toast.success(`已发送 ${deskTransferNotice.fileCount} 个文件`);
	} else if (deskTransferNotice.status === "cancelled") {
		toast.info(deskTransferNotice.message);
	} else {
		toast.error(deskTransferNotice.message === "" ? "文件发送失败" : deskTransferNotice.message);
	}
});

watch(device, (value) => {
	if (value === null) {
		router.replace("/devices");
	}
}, {
	immediate: true,
});

watch(() => prototypeState.qualityMonitorId, (value) => {
	if (!device.value) {
		return;
	}

	toast.info(`已切换到 ${findDisplay(device.value, value).label}，画质选项已更新`);
});

onMounted(() => {
	if (!device.value) {
		return;
	}

	prototypeState.qualityHostId = device.value.id;
	prototypeState.qualityMonitorId = findDisplay(device.value, "").id;

	for (let index = 0; index < HISTORY_LENGTH; index++) {
		bitrateHistory.value.push(nextBitrate());
	}

	statsTimer = setInterval(tickStats, STATS_TICK_MS);
});

onUnmounted(() => {
	if (statsTimer) {
		clearInterval(statsTimer);
	}

	if (clipFlashTimer) {
		clearTimeout(clipFlashTimer);
	}
});

/**
 * 生成一个围绕目标码率波动的模拟值
 */
function nextBitrate(): number {
	const target = prototypeState.streamLinkMode === "relay" ? Math.min(prototypeState.bitrateMbps, RELAY_MAX_BITRATE_MBPS) : prototypeState.bitrateMbps;

	return Math.max(1, target * (0.85 + Math.random() * 0.3));
}

/**
 * 每秒刷新延迟与码率统计
 */
function tickStats(): void {
	const value = nextBitrate();
	bitrateNow.value = value;
	jitterMs.value = Math.round(Math.random() * 4);
	const history = bitrateHistory.value.slice(1);
	history.push(value);
	bitrateHistory.value = history;
}

/**
 * 收到剪贴板同步完成事件后让图标闪烁一次，连续同步时重新计时
 */
function flashClipboard(): void {
	if (clipFlashTimer) {
		clearTimeout(clipFlashTimer);
	}

	isClipFlash.value = true;
	clipFlashTimer = setTimeout(() => {
		isClipFlash.value = false;
		clipFlashTimer = null;
	}, CLIPBOARD_FLASH_MS);
}

/**
 * 取出错误的可读文案
 * @param error 捕获到的错误
 */
function getErrorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

/**
 * 切换剪贴板同步开关，失败时由数据层回滚开关并提示原因
 * @param isEnabled 是否开启同步
 */
async function changeClipboardSync(isEnabled: boolean): Promise<void> {
	try {
		await setClipboardSyncEnabled(isEnabled);
	} catch (error) {
		toast.error(`设置失败：${getErrorMessage(error)}`);

		return;
	}

	if (isEnabled) {
		toast.success("已开启剪贴板同步");
	} else {
		toast.info("已关闭剪贴板同步");
	}
}

/**
 * 打开或关闭某个工具面板
 * @param key 面板标识
 */
function togglePanel(key: PanelKey): void {
	openPanel.value = openPanel.value === key ? null : key;
}

/**
 * 收起控制条并关闭面板
 */
function collapseToolbar(): void {
	isToolbarOpen.value = false;

	if (openPanel.value !== "files") {
		openPanel.value = null;
	}
}

/**
 * 结束远程会话并回到设备列表，结束失败时提示原因并留在串流页
 */
async function disconnect(): Promise<void> {
	if (isEndingByUser.value) {
		return;
	}

	isEndingByUser.value = true;

	try {
		await endConnection();
	} catch (error) {
		isEndingByUser.value = false;
		toast.error(`断开失败：${error instanceof Error ? error.message : String(error)}`);

		return;
	}

	prototypeState.isPrivacyOn = false;

	if (device.value) {
		toast.info(`已断开与 ${device.value.name} 的连接`);
	}

	router.push("/devices");
}
</script>

<style scoped>
.stream {
	position: relative;
	height: 100%;
	overflow: hidden;
}

.stream__top {
	position: absolute;
	top: 12px;
	left: 50%;
	z-index: 5;
	display: grid;
	justify-items: center;
	gap: 8px;
	transform: translateX(-50%);
}

.stream__bar {
	display: flex;
	align-items: center;
	gap: 6px;
	padding: 6px 8px 6px 14px;
	border: 1px solid var(--ch-border);
	border-radius: 14px;
	background: color-mix(in oklch, var(--ch-surface) 92%, transparent);
	box-shadow: var(--ch-shadow-lg);
	backdrop-filter: blur(14px);
	white-space: nowrap;
}

.stream__device {
	display: flex;
	align-items: center;
	gap: 8px;
}

.stream__stats {
	display: flex;
	align-items: center;
	gap: 10px;
	margin-left: 6px;
	color: var(--ch-text-2);
	font-size: 12px;
}

.stream__quality {
	padding: 2px 6px;
	border-radius: 6px;
	background: var(--ch-surface-2);
	color: var(--ch-text);
}

.stream__divider {
	width: 1px;
	height: 20px;
	margin: 0 4px;
	background: var(--ch-border);
}

.stream__icon {
	display: flex;
}

.stream__icon :deep(svg) {
	width: 16px;
	height: 16px;
}

.stream__icon--up {
	transform: rotate(180deg);
}

.stream__clip {
	display: flex;
	padding: 6px;
	border-radius: 8px;
	color: var(--ch-success);
	transition:
		background var(--desk-d) var(--desk-ease),
		transform var(--desk-d-slow) var(--desk-spring),
		color var(--desk-d) var(--desk-ease);
}

.stream__clip :deep(svg) {
	width: 16px;
	height: 16px;
}

.stream__clip.is-flash {
	background: var(--ch-success-soft);
	transform: scale(1.15);
}

.stream__clip.is-off {
	color: var(--ch-text-3);
}

.stream__handle {
	display: flex;
	align-items: center;
	gap: 6px;
	padding: 4px 12px;
	border: 1px solid var(--ch-border);
	border-radius: 999px;
	background: var(--ch-surface);
	color: var(--ch-text-2);
	box-shadow: var(--ch-shadow-md);
	cursor: pointer;
	transition: transform var(--desk-d) var(--desk-spring);
}

.stream__handle:hover {
	transform: translateY(2px);
}

.stream__handle-dot {
	width: 8px;
	height: 8px;
	border-radius: 50%;
	background: var(--ch-success);
	transition: background var(--desk-d) var(--desk-ease);
}

.stream__handle-dot.is-relay {
	background: var(--ch-warning);
}

.stream__panel {
	display: grid;
	gap: 10px;
	width: 460px;
	padding: 14px;
	border: 1px solid var(--ch-border);
	border-radius: var(--ch-radius);
	background: var(--ch-surface);
	box-shadow: var(--ch-shadow-lg);
	transform-origin: top center;
}

.stream__privacy {
	position: absolute;
	left: 16px;
	bottom: 16px;
	z-index: 4;
	display: flex;
	align-items: center;
	gap: 8px;
	padding: 8px 12px;
	border-radius: 10px;
	background: var(--desk-glass);
	color: var(--desk-on-glass);
	font-size: 13px;
}

.stream__overlay {
	position: absolute;
	inset: 0;
	z-index: 3;
	display: flex;
	align-items: center;
	justify-content: center;
	background: var(--ch-overlay);
	backdrop-filter: blur(8px);
}

.stream__overlay-box {
	display: grid;
	justify-items: center;
	gap: 8px;
	padding: 24px 32px;
	border-radius: var(--ch-radius-lg);
	background: var(--ch-surface);
	box-shadow: var(--ch-shadow-lg);
}

.stream__overlay-desc {
	color: var(--ch-text-2);
	font-size: 13px;
}

.stream__side {
	position: absolute;
	top: 0;
	right: 0;
	bottom: 0;
	z-index: 6;
	width: 340px;
	border-left: 1px solid var(--ch-border);
	background: var(--ch-bg);
	box-shadow: var(--ch-shadow-lg);
}

.stream-side-enter-active {
	transition: transform var(--desk-d-slow) var(--desk-ease);
}

.stream-side-leave-active {
	transition: transform var(--desk-d) var(--desk-ease-in);
}

.stream-side-enter-from,
.stream-side-leave-to {
	transform: translateX(100%);
}
</style>
