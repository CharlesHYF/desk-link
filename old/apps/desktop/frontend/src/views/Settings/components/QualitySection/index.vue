<!--
画质设置：选择目标设备与显示器，设置默认档位并调整该设备的画质
创建日期：2026-12-04
修改日期：2026-12-12
-->
<template>
	<div
		class="quality-section"
	>
		<ChCard
			:reveal="false"
		>
			<SettingRow
				title="默认档位"
				desc="新设备和没有单独设置的设备使用该档位，只保存档位名"
			>
				<ChTabs
					:key="`preset-${presetSyncKey}`"
					:model-value="qualityState.defaultPreset"
					:items="DEFAULT_PRESET_ITEMS"
					variant="pill"
					data-testid="quality-default-preset"
					@change="changePreset"
				/>
			</SettingRow>

			<span
				v-if="qualityState.defaultPresetError !== ''"
				class="quality-section__error"
				data-testid="quality-default-error"
			>
				{{ qualityState.defaultPresetError }}
			</span>
		</ChCard>

		<ChCard
			v-if="!host"
			:reveal="false"
		>
			<span
				class="desk-faint"
				data-testid="quality-empty"
			>
				暂无可设置画质的设备，登录或用设备 ID 连接后可设置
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
						'is-open': displays.length > 1,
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
									:key="`display-${displaySyncKey}`"
									:model-value="selectedDisplayId"
									:items="displayItems"
									variant="pill"
									data-testid="quality-displays"
									@change="changeDisplay"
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
					:device-id="host.id"
				/>
			</ChCard>
		</template>
	</div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import { QUALITY_PRESET_LABEL_MAP } from "@/constants";
import { changeDefaultPreset, deskData, getDeviceQuality, loadDefaultPreset, prototypeState, qualityState, switchQualityDisplay } from "@/store";
import { DEFAULT_DISPLAY } from "@/utils/streamQuality";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

import type { DefaultQualityPreset, DeskDevice, OptionItem, OptionValue, QualityHostDisplayRespVO } from "@/types";

const DEFAULT_PRESET_VALUES: DefaultQualityPreset[] = [
	"smooth",
	"balanced",
	"hd",
];

const DEFAULT_PRESET_ITEMS: OptionItem[] = [];

for (const value of DEFAULT_PRESET_VALUES) {
	DEFAULT_PRESET_ITEMS.push({
		label: QUALITY_PRESET_LABEL_MAP[value],
		value,
	});
}

const presetSyncKey = ref(0);

const displaySyncKey = ref(0);

const hostOptions = computed(() => {
	const options = [];

	for (const device of deskData.devices) {
		options.push({
			label: device.name,
			desc: device.kindText,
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
	get: () => host.value?.id ?? prototypeState.qualityHostId,
	set: (value) => {
		prototypeState.qualityHostId = String(value);
	},
});

const displays = computed<QualityHostDisplayRespVO[]>(() => {
	if (!host.value) {
		return [];
	}

	return getDeviceQuality(host.value.id).options?.host.displays ?? [];
});

const selectedDisplayId = computed(() => {
	if (!host.value) {
		return "";
	}

	return getDeviceQuality(host.value.id).options?.selectedDisplayId ?? DEFAULT_DISPLAY.id;
});

const displayItems = computed(() => {
	const items = [];

	for (const display of displays.value) {
		items.push({
			label: display.name,
			value: display.id,
		});
	}

	if (items.length === 0) {
		items.push({
			label: DEFAULT_DISPLAY.label,
			value: DEFAULT_DISPLAY.id,
		});
	}

	return items;
});

onMounted(() => {
	void loadDefaultPreset();
});

/**
 * 保存默认档位
 * @param value 档位名
 */
async function changePreset(value: OptionValue): Promise<void> {
	await changeDefaultPreset(value as DefaultQualityPreset);

	if (qualityState.defaultPreset !== value) {
		presetSyncKey.value += 1;
	}
}

/**
 * 切换目标设备要使用的显示器
 * @param value 显示器编号
 */
async function changeDisplay(value: OptionValue): Promise<void> {
	if (!host.value) {
		return;
	}

	const hostDeviceId = host.value.id;

	await switchQualityDisplay(hostDeviceId, String(value));

	if (getDeviceQuality(hostDeviceId).options?.selectedDisplayId !== String(value)) {
		displaySyncKey.value += 1;
	}
}
</script>

<style scoped>
.quality-section {
	display: grid;
	gap: var(--desk-space-4);
}

.quality-section__select {
	width: 220px;
}

.quality-section__error {
	color: var(--ch-danger);
	font-size: 12px;
}
</style>
