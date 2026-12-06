<!--
画质设置：按目标设备与显示器计算可选画质
创建日期：2026-12-04
修改日期：2026-12-07
-->
<template>
	<div
		class="quality-section"
	>
		<ChCard
			v-if="!host"
			:reveal="false"
		>
			<span
				class="desk-faint"
				data-testid="quality-empty"
			>
				暂无可设置画质的设备，登录或用连接码连接后可设置
			</span>
		</ChCard>

		<template
			v-else
		>
			<ChCard
				:reveal="false"
			>
				<SettingRow
					title="目标设备"
					desc="不同电脑的显示器和编码器不同，可选画质按双方能力的交集计算"
				>
					<ChSelect
						v-model="hostId"
						class="quality-section__select"
						:options="hostOptions"
						data-testid="quality-host"
					/>
				</SettingRow>

				<div
					class="desk-expand"
					:class="{
						'is-open': host.displays.length > 1,
					}"
				>
					<div
						class="desk-expand__inner"
					>
						<div
							class="desk-expand__content"
						>
							<SettingRow
								title="显示器"
							>
								<ChTabs
									v-model="prototypeState.qualityMonitorId"
									:items="displayItems"
									variant="pill"
								/>
							</SettingRow>
						</div>
					</div>
				</div>
			</ChCard>

			<ChCard
				:reveal="false"
			>
				<DeskQualityPicker
					:device="host"
				/>
			</ChCard>
		</template>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { deskData, prototypeState } from "@/store";
import { findDisplay, summarizeHost } from "@/utils/streamQuality";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

import type { DeskDevice, OptionValue } from "@/types";

const hostOptions = computed(() => {
	const options = [];

	for (const device of deskData.devices) {
		options.push({
			label: device.name,
			desc: summarizeHost(device),
			value: device.id,
		});
	}

	return options;
});

const host = computed<DeskDevice | null>(() => {
	if (deskData.devices.length === 0) {
		return null;
	}

	for (const device of deskData.devices) {
		if (device.id === prototypeState.qualityHostId) {
			return device;
		}
	}

	return deskData.devices[0];
});

const hostId = computed<OptionValue>({
	get: () => prototypeState.qualityHostId,
	set: (value) => {
		prototypeState.qualityHostId = String(value);

		if (host.value) {
			prototypeState.qualityMonitorId = findDisplay(host.value, "").id;
		}
	},
});

const displayItems = computed(() => {
	if (!host.value) {
		return [];
	}

	const items = [];

	for (const display of host.value.displays) {
		items.push({
			label: display.label,
			value: display.id,
		});
	}

	return items;
});
</script>

<style scoped>
.quality-section {
	display: grid;
	gap: var(--desk-space-4);
}

.quality-section__select {
	width: 220px;
}
</style>
