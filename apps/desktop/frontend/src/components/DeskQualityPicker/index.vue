<!--
画质选择器：按目标设备显示器、编码器与本机能力的交集给出预设和自定义选项
创建日期：2026-12-04
修改日期：2026-12-06
-->
<template>
	<div
		class="quality"
		:class="{
			'is-compact': compact,
		}"
	>
		<Transition
			name="desk-swap"
			mode="out-in"
		>
			<div
				:key="capabilityKey"
				class="quality__caps"
			>
				<span>
					<b>
						目标
					</b>

					{{ display.label }} · {{ RESOLUTION_LABEL_MAP[display.nativeResolution] }} {{ display.maxRefreshHz }} Hz{{ display.hasHdr ? " · HDR" : "" }} · {{ device.encoder.name }}
				</span>

				<span>
					<b>
						本机
					</b>

					{{ deskData.controller.refreshHz }} Hz · 解码 {{ deskData.controller.decoderCodecs.join("/") }}
				</span>
			</div>
		</Transition>

		<div
			class="desk-expand"
			:class="{
				'is-open': relayLimited || options.isVirtualDisplay,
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
							'is-open': relayLimited,
						}"
						:aria-hidden="!relayLimited"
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
								>
									已锁定为流畅，码率不超过 {{ RELAY_MAX_BITRATE_MBPS }} Mbps。恢复直连后可重新选择。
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
									title="防窥虚拟显示器"
								>
									Windows 防窥会改为串流一块与本机屏幕同分辨率的虚拟显示器，可选分辨率按本机屏幕计算。
								</ChAlert>
							</div>
						</div>
					</div>
				</div>
			</div>
		</div>

		<Transition
			name="desk-swap"
			mode="out-in"
		>
			<ChTabs
				:key="presetKey"
				:model-value="prototypeState.qualityPreset"
				:items="presetItems"
				variant="pill"
				block
				data-testid="quality-presets"
				@change="applyPreset"
			/>
		</Transition>

		<div
			class="desk-expand"
			:class="{
				'is-open': !compact || prototypeState.qualityPreset === 'custom',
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
								:key="choice.value"
								:content="choice.reason"
								:disabled="!choice.isDisabled"
							>
								<ChButton
									size="sm"
									:variant="choice.value === prototypeState.resolution ? 'soft' : 'ghost'"
									:disabled="choice.isDisabled"
									:data-resolution="choice.value"
									@click="pickResolution(choice.value)"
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
									:variant="choice.value === prototypeState.frameRate ? 'soft' : 'ghost'"
									:disabled="choice.isDisabled"
									:data-fps="choice.value"
									@click="pickFrameRate(choice.value)"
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
									:variant="choice.value === prototypeState.codec ? 'soft' : 'ghost'"
									:disabled="choice.isDisabled"
									:data-codec="choice.value"
									@click="prototypeState.codec = choice.value"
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
								:content="options.hdrReason"
								:disabled="!options.hdrReason"
							>
								<ChSwitch
									v-model="prototypeState.isHdrOn"
									:disabled="Boolean(options.hdrReason)"
									data-testid="hdr-switch"
								>
									{{ options.hdrReason ? `不可用：${options.hdrReason}` : "开启 10-bit HDR" }}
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
							v-model="prototypeState.bitrateMbps"
							:min="BITRATE_MIN_MBPS"
							:max="relayLimited ? RELAY_MAX_BITRATE_MBPS : BITRATE_MAX_MBPS"
							:step="BITRATE_STEP_MBPS"
							aria-label="码率"
							@change="markCustom"
						/>

						<span
							class="quality__bitrate desk-mono"
						>
							{{ prototypeState.bitrateMbps.toFixed(1) }} Mbps
						</span>
					</div>

					<Transition
						name="desk-swap"
						mode="out-in"
					>
						<span
							:key="suggestedBitrate"
							class="desk-faint"
						>
							{{ formatQuality(prototypeState.resolution, prototypeState.frameRate) }} 默认 {{ suggestedBitrate }} Mbps；中继连接时强制流畅且不超过 {{ RELAY_MAX_BITRATE_MBPS }} Mbps
						</span>
					</Transition>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, watch } from "vue";

import { toast } from "@/components";
import { BITRATE_MAX_MBPS, BITRATE_MIN_MBPS, BITRATE_STEP_MBPS, RELAY_MAX_BITRATE_MBPS, RESOLUTION_LABEL_MAP } from "@/constants";
import { deskData, prototypeState } from "@/store";
import { computeQualityOptions, findDisplay, formatQuality, suggestBitrate } from "@/utils/streamQuality";

import type { DeskDevice, OptionValue, QualityChoice, QualityPreset, ResolutionKey } from "@/types";

interface QualityPickerProps {
	device: DeskDevice;
	compact?: boolean;
	relayLimited?: boolean;
}

const props = withDefaults(defineProps<QualityPickerProps>(), {
	compact: false,
	relayLimited: false,
});

const display = computed(() => findDisplay(props.device, prototypeState.qualityMonitorId));

const options = computed(() => computeQualityOptions(props.device, display.value, deskData.controller, prototypeState.isPrivacyOn));

const capabilityKey = computed(() => `${props.device.id}-${display.value.id}`);

const presetItems = computed(() => {
	const items = [];

	for (const preset of options.value.presets) {
		items.push({
			label: preset.label,
			value: preset.value,
			disabled: props.relayLimited && preset.value !== "smooth",
		});
	}

	items.push({
		label: "自定义",
		value: "custom",
		disabled: props.relayLimited,
	});

	return items;
});

const presetKey = computed(() => {
	let key = "";

	for (const preset of options.value.presets) {
		key += preset.label;
	}

	return key;
});

const suggestedBitrate = computed(() => suggestBitrate(prototypeState.resolution, prototypeState.frameRate));

watch([options, () => props.relayLimited], () => {
	if (props.relayLimited) {
		applyPreset("smooth");
		prototypeState.bitrateMbps = Math.min(prototypeState.bitrateMbps, RELAY_MAX_BITRATE_MBPS);

		return;
	}

	if (prototypeState.qualityPreset !== "custom") {
		applyPreset(prototypeState.qualityPreset);

		return;
	}

	clampCustomChoice(true);
}, {
	immediate: true,
});

watch(() => options.value.hdrReason, (reason) => {
	if (reason) {
		prototypeState.isHdrOn = false;
	}
}, {
	immediate: true,
});

/**
 * 判断某个选项在当前能力下是否可用
 * @param choices 选项列表
 * @param value 当前取值
 */
function isAvailable<T>(choices: QualityChoice<T>[], value: T): boolean {
	for (const choice of choices) {
		if (choice.value === value) {
			return !choice.isDisabled;
		}
	}

	return false;
}

/**
 * 取选项列表里最后一个可用值，即能力上限
 * @param choices 选项列表
 */
function lastAvailable<T>(choices: QualityChoice<T>[]): T {
	let result = choices[0].value;

	for (const choice of choices) {
		if (!choice.isDisabled) {
			result = choice.value;
		}
	}

	return result;
}

/**
 * 把超出能力的选择收回到最接近的可用值，需要时提示用户
 * @param shouldNotify 是否弹出提示
 */
function clampCustomChoice(shouldNotify = false): void {
	const changes: string[] = [];

	if (!isAvailable(options.value.resolutions, prototypeState.resolution)) {
		prototypeState.resolution = lastAvailable(options.value.resolutions);
		changes.push(`分辨率 ${RESOLUTION_LABEL_MAP[prototypeState.resolution]}`);
	}

	if (!isAvailable(options.value.frameRates, prototypeState.frameRate)) {
		prototypeState.frameRate = lastAvailable(options.value.frameRates);
		changes.push(`${prototypeState.frameRate} 帧`);
	}

	if (!isAvailable(options.value.codecs, prototypeState.codec)) {
		prototypeState.codec = "auto";
		changes.push("编码自动");
	}

	if (shouldNotify && changes.length > 0) {
		toast.warning(`当前显示器不支持原来的设置，已调整为 ${changes.join("、")}`);
	}
}

/**
 * 应用预设，自定义只切换模式不改数值
 * @param value 预设取值
 */
function applyPreset(value: OptionValue): void {
	prototypeState.qualityPreset = value as QualityPreset;

	for (const preset of options.value.presets) {
		if (preset.value === value) {
			prototypeState.resolution = preset.resolution;
			prototypeState.frameRate = preset.frameRate;
			prototypeState.bitrateMbps = preset.bitrateMbps;
		}
	}

	clampCustomChoice();
}

/**
 * 手动调整后切换为自定义
 */
function markCustom(): void {
	prototypeState.qualityPreset = "custom";
}

/**
 * 选择分辨率，并把码率移到建议值
 * @param value 分辨率
 */
function pickResolution(value: ResolutionKey): void {
	prototypeState.resolution = value;
	prototypeState.bitrateMbps = suggestBitrate(value, prototypeState.frameRate);
	markCustom();
}

/**
 * 选择帧率，并把码率移到建议值
 * @param value 帧率
 */
function pickFrameRate(value: number): void {
	prototypeState.frameRate = value;
	prototypeState.bitrateMbps = suggestBitrate(prototypeState.resolution, value);
	markCustom();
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
</style>
