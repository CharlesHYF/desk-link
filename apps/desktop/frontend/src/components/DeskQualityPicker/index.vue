<!--
画质选择器：渲染画质服务返回的三档预设与自定义选项，选择后保存并刷新
创建日期：2026-12-04
修改日期：2026-12-11
-->
<template>
	<div
		class="quality"
		:class="{
			'is-compact': compact,
		}"
	>
		<div
			v-if="deviceQuality.errorMessage !== ''"
			class="quality__error"
			data-testid="quality-error"
		>
			<ChAlert
				type="error"
				title="画质选项读取失败"
			>
				{{ deviceQuality.errorMessage }}
			</ChAlert>

			<ChButton
				size="sm"
				variant="secondary"
				data-testid="quality-retry"
				@click="retryLoad"
			>
				重试
			</ChButton>
		</div>

		<div
			v-if="!options && deviceQuality.errorMessage === ''"
			class="quality__loading desk-faint"
			data-testid="quality-loading"
		>
			<ChSpinner
				:size="18"
			/>

			正在读取画质选项
		</div>

		<template
			v-if="options"
		>
			<div
				class="quality__caps"
				data-testid="quality-caps"
			>
				<span>
					<b>
						目标
					</b>

					{{ targetText }}
				</span>

				<span>
					<b>
						本机
					</b>

					{{ options.controller.refreshHz }} Hz · 解码 {{ options.controller.decoderCodecs.join("/") }}
				</span>
			</div>

			<div
				class="desk-expand"
				:class="{
					'is-open': isRelayLocked || options.isVirtualDisplay,
				}"
			>
				<div
					class="desk-expand__inner"
				>
					<div
						class="desk-expand__content quality__notes"
					>
						<div
							class="desk-expand"
							:class="{
								'is-open': isRelayLocked,
							}"
							:aria-hidden="!isRelayLocked"
						>
							<div
								class="desk-expand__inner"
							>
								<div
									class="desk-expand__content"
								>
									<ChAlert
										type="warning"
										title="中继连接"
										data-testid="quality-relay"
									>
										{{ relayText }}
									</ChAlert>
								</div>
							</div>
						</div>

						<div
							class="desk-expand"
							:class="{
								'is-open': options.isVirtualDisplay,
							}"
							:aria-hidden="!options.isVirtualDisplay"
						>
							<div
								class="desk-expand__inner"
							>
								<div
									class="desk-expand__content"
								>
									<ChAlert
										type="info"
										:title="QUALITY_VIRTUAL_DISPLAY_TEXT"
										data-testid="quality-virtual"
									>
										Windows 防窥会串流一块与本机屏幕同分辨率的虚拟显示器，可选分辨率按本机屏幕计算。
									</ChAlert>
								</div>
							</div>
						</div>
					</div>
				</div>
			</div>

			<ChAlert
				v-if="deviceQuality.restorePreset !== ''"
				type="info"
				title="已恢复直连"
				data-testid="quality-direct-restored"
			>
				<ChButton
					size="sm"
					variant="secondary"
					data-testid="quality-restore"
					@click="restoreOriginalPreset"
				>
					恢复为 {{ restorePresetLabel }}
				</ChButton>
			</ChAlert>

			<ChSelect
				:key="`preset-${controlSyncKey}`"
				:model-value="options.selection.preset"
				:options="presetItems"
				data-testid="quality-presets"
				@change="applyPreset"
			/>

			<div
				class="desk-expand"
				:class="{
					'is-open': !compact || options.selection.preset === 'custom',
				}"
			>
				<div
					class="desk-expand__inner"
				>
					<div
						class="desk-expand__content quality__detail"
					>
						<div
							class="quality__row"
						>
							<span
								class="quality__label"
							>
								分辨率
							</span>

							<div
								class="quality__options"
							>
								<ChTooltip
									v-for="choice in options.resolutions"
									:key="`${choice.width}x${choice.height}`"
									:content="choice.reason"
									:disabled="!choice.isDisabled"
								>
									<ChButton
										size="sm"
										:variant="isResolutionSelected(choice) ? 'soft' : 'ghost'"
										:disabled="choice.isDisabled || isRelayLocked"
										:data-resolution="`${choice.width}x${choice.height}`"
										@click="pickResolution(choice)"
									>
										{{ choice.label }}
									</ChButton>
								</ChTooltip>
							</div>
						</div>

						<div
							class="quality__row"
						>
							<span
								class="quality__label"
							>
								帧率
							</span>

							<div
								class="quality__options"
							>
								<ChTooltip
									v-for="choice in options.frameRates"
									:key="choice.value"
									:content="choice.reason"
									:disabled="!choice.isDisabled"
								>
									<ChButton
										size="sm"
										:variant="choice.value === options.selection.fps ? 'soft' : 'ghost'"
										:disabled="choice.isDisabled || isRelayLocked"
										:data-fps="choice.value"
										@click="pickFrameRate(choice)"
									>
										{{ choice.label }}
									</ChButton>
								</ChTooltip>
							</div>
						</div>

						<div
							class="quality__row"
						>
							<span
								class="quality__label"
							>
								编码
							</span>

							<div
								class="quality__options"
							>
								<ChTooltip
									v-for="choice in options.codecs"
									:key="choice.value"
									:content="choice.reason"
									:disabled="!choice.isDisabled"
								>
									<ChButton
										size="sm"
										:variant="choice.value === options.selection.codec ? 'soft' : 'ghost'"
										:disabled="choice.isDisabled || isRelayLocked"
										:data-codec="choice.value"
										@click="pickCodec(choice)"
									>
										{{ choice.label }}
									</ChButton>
								</ChTooltip>
							</div>
						</div>

						<div
							class="quality__row"
						>
							<span
								class="quality__label"
							>
								HDR
							</span>

							<div
								class="quality__options"
							>
								<ChTooltip
									:content="options.hdr.reason"
									:disabled="!options.hdr.isDisabled"
								>
									<ChSwitch
										:key="`hdr-${controlSyncKey}`"
										:model-value="options.selection.isHdr"
										:disabled="options.hdr.isDisabled || isRelayLocked"
										data-testid="hdr-switch"
										@change="pickHdr"
									>
										{{ options.hdr.isDisabled ? `不可用：${options.hdr.reason}` : "开启 10-bit HDR" }}
									</ChSwitch>
								</ChTooltip>
							</div>
						</div>

						<div
							class="quality__row quality__row--slider"
						>
							<span
								class="quality__label"
							>
								码率
							</span>

							<ChSlider
								:key="`bitrate-${controlSyncKey}`"
								v-model="draftBitrateMbps"
								:min="options.bitrate.minMbps"
								:max="options.bitrate.maxMbps"
								:step="options.bitrate.stepMbps"
								:disabled="isRelayLocked"
								aria-label="码率"
								data-testid="bitrate-slider"
								@commit="commitBitrate"
							/>

							<span
								class="quality__bitrate desk-mono"
							>
								{{ draftBitrateMbps.toFixed(1) }} Mbps
							</span>
						</div>

						<span
							class="desk-faint"
						>
							当前设置推荐码率 {{ options.bitrate.recommendedMbps }} Mbps
						</span>

						<span
							v-if="options.bitrate.isHigh"
							class="quality__warn"
							data-testid="bitrate-high"
						>
							{{ QUALITY_BITRATE_HIGH_TEXT }}
						</span>
					</div>
				</div>
			</div>

			<div
				v-if="options.adjustments.length > 0"
				class="quality__adjustments"
			>
				<ChAlert
					v-for="adjustment in options.adjustments"
					:key="adjustment"
					type="warning"
					data-testid="quality-adjustment"
				>
					{{ adjustment }}
				</ChAlert>
			</div>
		</template>
	</div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";

import { QUALITY_BITRATE_HIGH_TEXT, QUALITY_PRESET_LABEL_MAP, QUALITY_RELAY_TEXT, QUALITY_VIRTUAL_DISPLAY_TEXT } from "@/constants";
import {
	acquireQualityDevice,
	getDeviceQuality,
	loadQualityOptions,
	restoreQualityPreset,
	saveQualitySelection,
	startQualityWatch,
} from "@/store";
import { formatDisplayDetail } from "@/utils/streamQuality";

import type {
	InstallerUnsubscribe,
	OptionItem,
	OptionValue,
	QualityCodecChoiceRespVO,
	QualityFrameRateChoiceRespVO,
	QualityPreset,
	QualityResolutionChoiceRespVO,
	QualitySelectionRespVO,
} from "@/types";

interface QualityPickerProps {
	deviceId: string;
	compact?: boolean;
}

const props = withDefaults(defineProps<QualityPickerProps>(), {
	compact: false,
});

const draftBitrateMbps = ref(0);

const controlSyncKey = ref(0);

let stopQualityWatch: InstallerUnsubscribe | null = null;

let releaseQualityDevice: InstallerUnsubscribe | null = null;

const deviceQuality = computed(() => getDeviceQuality(props.deviceId));

const options = computed(() => deviceQuality.value.options);

const isRelayLocked = computed(() => Boolean(options.value?.isRelay) || deviceQuality.value.isRelayLocked);

const relayText = computed(() => deviceQuality.value.relayMessage === "" ? QUALITY_RELAY_TEXT : deviceQuality.value.relayMessage);

const restorePresetLabel = computed(() => QUALITY_PRESET_LABEL_MAP[deviceQuality.value.restorePreset] ?? deviceQuality.value.restorePreset);

const targetText = computed(() => {
	if (!options.value) {
		return "";
	}

	if (options.value.isVirtualDisplay) {
		return QUALITY_VIRTUAL_DISPLAY_TEXT;
	}

	for (const display of options.value.host.displays) {
		if (display.id === options.value.selectedDisplayId) {
			return `${display.name} · ${formatDisplayDetail(display)}`;
		}
	}

	return options.value.host.deviceName;
});

const presetItems = computed(() => {
	const items: OptionItem[] = [];

	if (!options.value) {
		return items;
	}

	for (const preset of options.value.presets) {
		items.push({
			label: preset.label,
			value: preset.value,
			disabled: isRelayLocked.value && preset.value !== "smooth",
		});
	}

	items.push({
		label: "自定义",
		value: "custom",
		disabled: isRelayLocked.value,
	});

	return items;
});

watch(() => options.value?.selection.bitrateMbps, (value) => {
	if (value !== undefined) {
		draftBitrateMbps.value = value;
	}
}, {
	immediate: true,
});

watch(() => props.deviceId, () => {
	if (releaseQualityDevice !== null) {
		releaseQualityDevice();
	}

	releaseQualityDevice = acquireQualityDevice(props.deviceId);
	void loadQualityOptions(props.deviceId);
});

onMounted(() => {
	stopQualityWatch = startQualityWatch();
	releaseQualityDevice = acquireQualityDevice(props.deviceId);
	void loadQualityOptions(props.deviceId);
});

onUnmounted(() => {
	if (stopQualityWatch !== null) {
		stopQualityWatch();
	}

	if (releaseQualityDevice !== null) {
		releaseQualityDevice();
	}
});

/**
 * 判断分辨率选项是否为当前选择
 * @param choice 分辨率选项
 */
function isResolutionSelected(choice: QualityResolutionChoiceRespVO): boolean {
	if (!options.value) {
		return false;
	}

	return choice.width === options.value.selection.width && choice.height === options.value.selection.height;
}

/**
 * 以当前选择为基础应用修改并保存，保存失败时由状态记录错误并让控件回到实际生效的选择
 * @param changes 要修改的字段
 */
async function saveChange(changes: Partial<QualitySelectionRespVO>): Promise<void> {
	if (!options.value || isRelayLocked.value) {
		return;
	}

	await saveQualitySelection(props.deviceId, {
		...options.value.selection,
		...changes,
	});
	syncControls(changes);
}

/**
 * 保存结束后对比实际生效的选择，不一致时重建标签、开关与滑块，让它们回到实际值
 * @param changes 本次请求修改的字段
 */
function syncControls(changes: Partial<QualitySelectionRespVO>): void {
	if (!options.value) {
		return;
	}

	const currentSelection = options.value.selection;
	let isMismatch = false;

	for (const key of Object.keys(changes) as Array<keyof QualitySelectionRespVO>) {
		if (currentSelection[key] !== changes[key]) {
			isMismatch = true;
		}
	}

	if (draftBitrateMbps.value !== currentSelection.bitrateMbps) {
		draftBitrateMbps.value = currentSelection.bitrateMbps;
	}

	if (isMismatch) {
		controlSyncKey.value += 1;
	}
}

/**
 * 重新读取画质选项
 */
function retryLoad(): void {
	void loadQualityOptions(props.deviceId);
}

/**
 * 链路恢复直连后，按降档前的档位恢复画质
 */
function restoreOriginalPreset(): void {
	void restoreQualityPreset(props.deviceId);
}

/**
 * 切换预设档位，自定义只切换模式并沿用当前数值
 * @param value 预设取值
 */
function applyPreset(value: OptionValue | OptionValue[] | null): void {
	if (typeof value !== "string") {
		return;
	}

	void saveChange({
		preset: value as QualityPreset,
	});
}

/**
 * 选择分辨率并切换为自定义
 * @param choice 分辨率选项
 */
function pickResolution(choice: QualityResolutionChoiceRespVO): void {
	void saveChange({
		preset: "custom",
		width: choice.width,
		height: choice.height,
	});
}

/**
 * 选择帧率并切换为自定义
 * @param choice 帧率选项
 */
function pickFrameRate(choice: QualityFrameRateChoiceRespVO): void {
	void saveChange({
		preset: "custom",
		fps: choice.value,
	});
}

/**
 * 选择编码格式并切换为自定义
 * @param choice 编码选项
 */
function pickCodec(choice: QualityCodecChoiceRespVO): void {
	void saveChange({
		preset: "custom",
		codec: choice.value,
	});
}

/**
 * 开关 HDR 并切换为自定义
 * @param isHdr 是否开启
 */
function pickHdr(isHdr: boolean): void {
	void saveChange({
		preset: "custom",
		isHdr,
	});
}

/**
 * 松开码率滑块后保存并切换为自定义
 * @param bitrateMbps 码率
 */
function commitBitrate(bitrateMbps: number): void {
	void saveChange({
		preset: "custom",
		bitrateMbps,
	});
}
</script>

<style scoped>
.quality {
	display: grid;
	gap: 14px;
}

.quality.is-compact {
	gap: 10px;
}

.quality__error {
	display: grid;
	justify-items: start;
	gap: 8px;
}

.quality__loading {
	display: flex;
	align-items: center;
	gap: 8px;
	font-size: 13px;
}

.quality__caps {
	display: grid;
	gap: 2px;
	color: var(--ch-text-2);
	font-size: 12px;
}

.quality__caps b {
	margin-right: 6px;
	color: var(--ch-text);
}

.quality__notes {
	display: grid;
}

.quality__notes .desk-expand + .desk-expand .desk-expand__content {
	padding-top: 8px;
}

.quality__adjustments {
	display: grid;
	gap: 8px;
}

.quality__detail {
	display: grid;
	gap: 10px;
}

.quality__row {
	display: grid;
	grid-template-columns: 56px 1fr;
	align-items: center;
	gap: 8px;
}

.quality__row--slider {
	grid-template-columns: 56px 1fr 88px;
}

.quality__label {
	color: var(--ch-text-2);
	font-size: 13px;
}

.quality__options {
	display: flex;
	flex-wrap: wrap;
	gap: 4px;
}

.quality__options :deep(.ch-btn) {
	transition:
		background var(--desk-d) var(--desk-ease),
		color var(--desk-d) var(--desk-ease),
		opacity var(--desk-d) var(--desk-ease),
		transform var(--desk-d-slow) var(--desk-spring);
}

.quality__options :deep(.ch-btn:disabled) {
	pointer-events: none;
	text-decoration: line-through;
}

.quality__bitrate {
	text-align: right;
	font-size: 13px;
}

.quality__warn {
	color: var(--ch-warning);
	font-size: 12px;
}
</style>
