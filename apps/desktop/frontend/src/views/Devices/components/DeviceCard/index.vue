<!--
同账号设备卡片，展示在线状态、链路文案与连接操作
创建日期：2026-12-04
修改日期：2026-12-06
-->
<template>
	<ChCard
		class="device"
		:class="{
			'is-offline': !device.isOnline,
			'is-relay': isRelay,
		}"
		:reveal="false"
		hoverable
	>
		<div
			class="device__top"
		>
			<span
				class="device__os"
				:data-os="device.os"
				v-html="osIcon"
			>
			</span>

			<div
				class="device__status"
			>
				<span
					class="desk-pulse-dot"
					:class="{
						'is-off': !device.isOnline,
						'is-warn': isRelay,
					}"
				>
				</span>

				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<span
						:key="statusText"
						class="desk-faint"
						data-testid="device-status"
					>
						{{ statusText }}
					</span>
				</Transition>
			</div>
		</div>

		<div
			class="device__name"
		>
			{{ device.name }}
		</div>

		<div
			v-if="metaText !== ''"
			class="device__meta desk-faint"
			data-testid="device-meta"
		>
			{{ metaText }}
		</div>

		<div
			v-if="device.displays.length > 0"
			class="device__caps"
		>
			<span
				class="device__caps-icon"
				v-html="ICONS.monitor"
			>
			</span>

			{{ device.kindText }} · {{ capabilityText }}
		</div>

		<div
			class="device__foot"
		>
			<div
				class="device__badge"
			>
				<ChTooltip
					v-if="isRelay"
					:content="RELAY_TIP_TEXT"
					data-testid="relay-tip"
				>
					<LinkBadge
						:mode="device.linkMode"
						:text="linkText"
						:is-online="device.isOnline"
						:is-known="device.isLinkKnown"
					/>
				</ChTooltip>

				<LinkBadge
					v-else
					:mode="device.linkMode"
					:text="linkText"
					:is-online="device.isOnline"
					:is-known="device.isLinkKnown"
				/>
			</div>

			<ChButton
				v-if="device.isOnline"
				size="sm"
				data-action="connect"
				@click="startConnect"
			>
				连接
			</ChButton>
		</div>
	</ChCard>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { OS_MAP } from "@/constants";
import { connectDevice } from "@/store";
import { buildLinkText } from "@/utils/deskDevice";
import { ICONS } from "@/utils/icons";
import { summarizeHost } from "@/utils/streamQuality";
import LinkBadge from "@/views/Devices/components/LinkBadge/index.vue";

import type { DeskDevice } from "@/types";

interface DeviceCardProps {
	device: DeskDevice;
}

const RELAY_TIP_TEXT = "无法直连，正在通过 Tailscale 中继服务器转发，延迟较高，画质会自动降到流畅档";

const props = defineProps<DeviceCardProps>();

const emit = defineEmits<{
	connect: [device: DeskDevice];
}>();

const isRelay = computed(() => props.device.isOnline && props.device.isLinkKnown && props.device.linkMode === "relay");

const linkText = computed(() => buildLinkText(props.device));

const osIcon = computed(() => {
	if (props.device.os === "windows") {
		return ICONS.windows;
	}

	if (props.device.os === "macos") {
		return ICONS.apple;
	}

	return ICONS.monitor;
});

const statusText = computed(() => {
	if (props.device.isOnline) {
		return "在线";
	}

	const lastSeen = props.device.lastSeen;

	if (lastSeen === "" || lastSeen === "离线" || lastSeen === "在线") {
		return "离线";
	}

	return `离线 · ${lastSeen}`;
});

const metaText = computed(() => {
	const parts: string[] = [];

	if (props.device.os !== "unknown") {
		parts.push(`${OS_MAP[props.device.os]} ${props.device.osVersion}`.trim());
	}

	if (props.device.tailnetIp !== "") {
		parts.push(props.device.tailnetIp);
	}

	return parts.join(" · ");
});

const capabilityText = computed(() => summarizeHost(props.device));

/**
 * 发起连接并通知页面打开连接进度
 */
function startConnect(): void {
	void connectDevice(props.device.id);
	emit("connect", props.device);
}
</script>

<style scoped>
.device {
	transition:
		opacity var(--desk-d) var(--desk-ease),
		transform var(--desk-d) var(--desk-ease),
		box-shadow var(--desk-d) var(--desk-ease);
}

.device.is-relay {
	border-color: var(--ch-warning);
}

.device.is-offline .device__os,
.device.is-offline .device__name {
	opacity: 0.6;
}

.device__top {
	display: flex;
	align-items: center;
	justify-content: space-between;
	margin-bottom: 14px;
}

.device__os {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 40px;
	height: 40px;
	border-radius: 10px;
	background: var(--ch-surface-2);
	color: var(--ch-text);
	transition: opacity var(--desk-d) var(--desk-ease);
}

.device__os :deep(svg) {
	width: 20px;
	height: 20px;
}

.device__status {
	display: flex;
	align-items: center;
	gap: 6px;
}

.device__name {
	font-size: 15px;
	font-weight: 600;
	transition: opacity var(--desk-d) var(--desk-ease);
}

.device__meta {
	margin-top: 4px;
}

.device__caps {
	display: flex;
	align-items: center;
	gap: 6px;
	margin-top: 10px;
	color: var(--ch-text-2);
	font-size: 12px;
}

.device__caps-icon {
	display: flex;
	color: var(--ch-text-3);
}

.device__caps-icon :deep(svg) {
	width: 13px;
	height: 13px;
}

.device__foot {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	margin-top: 18px;
	min-height: 32px;
}

.device__badge {
	min-width: 0;
}
</style>
