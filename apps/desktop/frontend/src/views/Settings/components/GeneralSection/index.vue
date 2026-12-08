<!--
通用设置：开机打开窗口、关闭窗口行为、本机设备名、外观与语言
创建日期：2026-12-04
修改日期：2026-12-08
-->
<template>
	<ChCard
		:reveal="false"
	>
		<SettingRow
			title="开机时打开 DeskLink 窗口"
			desc="关闭时开机后只在后台运行，本机仍可被远程控制"
		>
			<ChSwitch
				:model-value="settingsState.settings.isOpenWindowAtLogin"
				data-testid="open-window-at-login"
				@change="changeOpenWindowAtLogin"
			/>
		</SettingRow>

		<SettingRow
			title="关闭窗口时"
		>
			<ChRadioGroup
				:model-value="closeAction"
				:options="closeOptions"
				direction="horizontal"
				data-testid="close-action"
				@change="changeCloseAction"
			/>
		</SettingRow>

		<SettingRow
			title="本机设备名"
			desc="来自系统主机名，在其他设备上显示为这个名字"
		>
			<span
				class="desk-mono"
				data-testid="local-device-name"
			>
				{{ deskData.localMachine.name }}
			</span>
		</SettingRow>

		<SettingRow
			title="外观"
		>
			<ChTabs
				:model-value="theme.state.theme"
				:items="APPEARANCE_ITEMS"
				variant="pill"
				@change="changeAppearance"
			/>
		</SettingRow>

		<SettingRow
			title="语言"
		>
			<ChSelect
				:model-value="settingsState.settings.language"
				class="general__select"
				:options="LANGUAGE_OPTIONS"
				data-testid="language"
				@change="changeLanguage"
			/>
		</SettingRow>
	</ChCard>
</template>

<script setup lang="ts">
import { computed, onMounted } from "vue";

import { useTheme } from "@/composables/useTheme";
import { deskData, loadSettings, saveSettings, settingsState } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

import type { OptionValue } from "@/types";

const APPEARANCE_ITEMS = [
	{
		label: "浅色",
		value: "light",
	},

	{
		label: "深色",
		value: "dark",
	},
];

const LANGUAGE_OPTIONS = [
	{
		label: "简体中文",
		value: "zh-CN",
	},
];

const theme = useTheme();

const closeOptions = computed(() => [
	{
		label: deskData.localMachine.os === "macos" ? "最小化到菜单栏" : "最小化到托盘",
		value: "tray",
	},

	{
		label: "退出",
		value: "quit",
	},
]);

const closeAction = computed(() => (settingsState.settings.isCloseToTray ? "tray" : "quit"));

onMounted(() => {
	void loadSettings();
});

/**
 * 切换浅色或深色外观
 * @param value 外观取值
 */
function changeAppearance(value: OptionValue): void {
	theme.setTheme({
		theme: value === "dark" ? "dark" : "light",
	});
}

/**
 * 保存开机时是否打开窗口
 * @param isEnabled 是否打开
 */
async function changeOpenWindowAtLogin(isEnabled: boolean): Promise<void> {
	await saveSettings({
		isOpenWindowAtLogin: isEnabled,
	});
}

/**
 * 保存关闭窗口时是最小化到托盘还是退出
 * @param value 选项取值，tray 为最小化
 */
async function changeCloseAction(value: OptionValue): Promise<void> {
	await saveSettings({
		isCloseToTray: value === "tray",
	});
}

/**
 * 保存界面语言，当前只有简体中文
 * @param value 语言取值
 */
async function changeLanguage(value: OptionValue | OptionValue[] | null): Promise<void> {
	if (value !== "zh-CN") {
		return;
	}

	await saveSettings({
		language: value,
	});
}
</script>

<style scoped>
.general__select {
	width: 160px;
}
</style>
