<!--
唤醒设置：按设备开启网络唤醒与转发设备
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="wake"
	>
		<ChAlert
			type="info"
			title="网络唤醒（WOL）"
		>
			唤醒包只能在局域网内发送。不在同一网络时，DeskLink 会让对方局域网里另一台在线的设备代为转发。
		</ChAlert>

		<ChCard
			:reveal="false"
		>
			<SettingRow
				v-for="device in wakeDevices"
				:key="device.id"
				:title="device.name"
				:desc="wakeDesc(device)"
			>
				<ChSwitch
					v-model="device.canWake"
				/>
			</SettingRow>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import { reactive, toRaw } from "vue";

import { deskData } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

import type { DeskDevice } from "@/types";

const wakeDevices = reactive(structuredClone(toRaw(deskData.devices)));

/**
 * 唤醒方式说明
 * @param device 设备
 */
function wakeDesc(device: DeskDevice): string {
	if (!device.canWake) {
		return "对方网卡未开启 WOL";
	}

	if (device.wakeRelayName) {
		return `经 ${device.wakeRelayName} 转发`;
	}

	return "同一局域网直接发送";
}
</script>

<style scoped>
.wake {
	display: grid;
	gap: var(--desk-space-4);
}
</style>
