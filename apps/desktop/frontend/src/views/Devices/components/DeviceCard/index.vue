<!--
同账号设备卡片，展示在线状态、连接方式与连接或唤醒操作
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<ChCard
		class="device"
		:class="{
			'is-offline': !device.isOnline,
		}"
		:reveal="false"
		hoverable
	>
		<div
			class="device__top"
		>
			<span
				class="device__os"
				v-html="device.os === 'windows' ? ICONS.windows : ICONS.apple"
			>
			</span>

			<div
				class="device__status"
			>
				<span
					class="desk-pulse-dot"
					:class="{
						'is-off': !device.isOnline,
						'is-warn': isWaking,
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
			class="device__meta desk-faint"
		>
			{{ device.osVersion }} · {{ device.tailnetIp }}
		</div>

		<div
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
				<LinkBadge
					v-if="device.isOnline"
					:mode="device.linkMode"
					:latency-ms="device.latencyMs"
				/>

				<span
					v-else
					class="desk-faint"
				>
					{{ device.canWake ? wakeHint : "不支持网络唤醒" }}
				</span>
			</div>

			<Transition
				name="desk-swap"
				mode="out-in"
			>
				<ChButton
					v-if="device.isOnline"
					key="connect"
					size="sm"
					data-action="connect"
					@click="emit('connect', device)"
				>
					连接
				</ChButton>

				<ChButton
					v-else-if="device.canWake"
					key="wake"
					size="sm"
					variant="secondary"
					:loading="isWaking"
					data-action="wake"
					@click="emit('wake', device)"
				>
					{{ isWaking ? "唤醒中" : "唤醒" }}
				</ChButton>

				<ChButton
					v-else
					key="disabled"
					size="sm"
					variant="ghost"
					disabled
				>
					离线
				</ChButton>
			</Transition>
		</div>
	</ChCard>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { ICONS } from "@/utils/icons";
import { summarizeHost } from "@/utils/streamQuality";
import LinkBadge from "@/views/Devices/components/LinkBadge/index.vue";

import type { DeskDevice } from "@/types";

interface DeviceCardProps {
	device: DeskDevice;
	isWaking?: boolean;
}

const props = withDefaults(defineProps<DeviceCardProps>(), {
	isWaking: false,
});

const emit = defineEmits<{
	connect: [device: DeskDevice];
	wake: [device: DeskDevice];
}>();

const statusText = computed(() => {
	if (props.isWaking) {
		return "正在唤醒…";
	}

	return props.device.isOnline ? "在线" : `离线 · ${props.device.lastSeen}`;
});

const capabilityText = computed(() => summarizeHost(props.device));

const wakeHint = computed(() => {
	if (props.device.wakeRelayName) {
		return `可经 ${props.device.wakeRelayName} 唤醒`;
	}

	return "可网络唤醒";
});
</script>

<style scoped>
.device {
	transition:
		opacity var(--desk-d) var(--desk-ease),
		transform var(--desk-d) var(--desk-ease),
		box-shadow var(--desk-d) var(--desk-ease);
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
