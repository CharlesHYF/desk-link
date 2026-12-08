<!--
防窥设置：被控时自动开启与屏幕提示文字
创建日期：2026-12-04
修改日期：2026-12-08
-->
<template>
	<ChCard
		:reveal="false"
	>
		<SettingRow
			title="被控时自动开启防窥"
			desc="本机显示器熄灭，本地键鼠输入被屏蔽，断开后恢复"
		>
			<ChSwitch
				:model-value="settingsState.settings.isPrivacyAutoOn"
				data-testid="privacy-auto-on"
				@change="changePrivacyAutoOn"
			/>
		</SettingRow>

		<SettingRow
			title="对方屏幕提示文字"
		>
			<ChInput
				v-model="privacyText"
				class="privacy__input"
			/>
		</SettingRow>

		<ChAlert
			type="info"
			title="不同系统的实现"
		>
			Windows：串流一块与本机屏幕同分辨率的虚拟显示器，物理屏幕保持熄灭，因此可选分辨率可能高于对方显示器。macOS：熄灭物理屏幕并显示提示，画质仍按对方显示器计算。
		</ChAlert>
	</ChCard>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";

import { loadSettings, saveSettings, settingsState } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

const privacyText = ref("这台电脑正在被远程维护");

onMounted(() => {
	void loadSettings();
});

/**
 * 保存被控时是否自动开启防窥
 * @param isEnabled 是否开启
 */
async function changePrivacyAutoOn(isEnabled: boolean): Promise<void> {
	await saveSettings({
		isPrivacyAutoOn: isEnabled,
	});
}
</script>

<style scoped>
.privacy__input {
	width: 240px;
}
</style>
