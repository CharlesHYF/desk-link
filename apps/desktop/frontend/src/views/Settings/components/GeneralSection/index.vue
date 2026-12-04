<!--
通用设置：开机启动、托盘、语言、外观与关闭行为
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<ChCard
		:reveal="false"
	>
		<SettingRow
			title="开机时启动 DeskLink"
			desc="关闭后，重启电脑前本机无法被远程控制"
		>
			<ChSwitch
				v-model="isAutoStart"
			/>
		</SettingRow>

		<SettingRow
			title="启动时最小化到菜单栏"
		>
			<ChSwitch
				v-model="isStartMinimized"
			/>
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
				v-model="language"
				class="general__select"
				:options="LANGUAGE_OPTIONS"
			/>
		</SettingRow>

		<SettingRow
			title="关闭窗口时"
		>
			<ChRadioGroup
				v-model="closeAction"
				:options="CLOSE_OPTIONS"
				direction="horizontal"
			/>
		</SettingRow>
	</ChCard>
</template>

<script setup lang="ts">
import { ref } from "vue";

import { useTheme } from "@/composables/useTheme";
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

	{
		label: "English",
		value: "en",
	},
];

const CLOSE_OPTIONS = [
	{
		label: "最小化到菜单栏",
		value: "tray",
	},

	{
		label: "退出",
		value: "quit",
	},
];

const theme = useTheme();

const isAutoStart = ref(true);

const isStartMinimized = ref(false);

const language = ref<OptionValue>("zh-CN");

const closeAction = ref<OptionValue>("tray");

/**
 * 切换浅色或深色外观
 * @param value 外观取值
 */
function changeAppearance(value: OptionValue): void {
	theme.setTheme({
		theme: value === "dark" ? "dark" : "light",
	});
}
</script>

<style scoped>
.general__select {
	width: 160px;
}
</style>
