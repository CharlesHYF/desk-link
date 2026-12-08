<!--
剪贴板与文件设置：同步开关与接收位置
创建日期：2026-12-04
修改日期：2026-12-08
-->
<template>
	<ChCard
		:reveal="false"
	>
		<SettingRow
			title="同步剪贴板"
			:desc="clipboardDesc"
		>
			<ChSwitch
				:model-value="prototypeState.isClipboardSync"
				:disabled="!deskClipboard.isSupported"
				data-testid="clipboard-sync-switch"
				@update:model-value="changeClipboardSync"
			/>
		</SettingRow>

		<SettingRow
			title="收到的文件保存到"
			:desc="saveFolder === '' ? '尚未设置' : saveFolder"
		>
			<ChButton
				size="sm"
				variant="secondary"
				data-action="change-receive-directory"
				@click="changeFolder"
			>
				更改
			</ChButton>
		</SettingRow>

		<SettingRow
			title="收到文件后打开所在文件夹"
		>
			<ChSwitch
				v-model="isRevealAfterReceive"
			/>
		</SettingRow>
	</ChCard>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import { toast } from "@/components";
import { deskClipboard, getReceiveDirectory, pickReceiveDirectory, prototypeState, setClipboardSyncEnabled } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

const CLIPBOARD_DESC = "串流时双向同步复制的文字与 PNG 图片";

const CLIPBOARD_UNSUPPORTED_DESC = "当前系统不支持剪贴板同步";

const isRevealAfterReceive = ref(false);

const saveFolder = ref("");

const clipboardDesc = computed(() => deskClipboard.isSupported ? CLIPBOARD_DESC : CLIPBOARD_UNSUPPORTED_DESC);

onMounted(async () => {
	try {
		saveFolder.value = await getReceiveDirectory();
	} catch (error) {
		toast.error(`读取接收目录失败：${getErrorMessage(error)}`);
	}
});

/**
 * 取出错误的可读文案
 * @param error 捕获到的错误
 */
function getErrorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

/**
 * 切换剪贴板同步开关，失败时由数据层回滚开关并提示原因
 * @param isEnabled 是否开启同步
 */
async function changeClipboardSync(isEnabled: boolean): Promise<void> {
	try {
		await setClipboardSyncEnabled(isEnabled);
	} catch (error) {
		toast.error(`设置失败：${getErrorMessage(error)}`);

		return;
	}

	if (isEnabled) {
		toast.success("已开启剪贴板同步");
	} else {
		toast.info("已关闭剪贴板同步");
	}
}

/**
 * 弹出系统对话框选择新的接收目录，选择后重新读取目录并刷新显示，读取失败时显示选择结果
 */
async function changeFolder(): Promise<void> {
	try {
		const pickedDirectory = await pickReceiveDirectory();

		try {
			saveFolder.value = await getReceiveDirectory();
		} catch {
			saveFolder.value = pickedDirectory;
		}
	} catch (error) {
		toast.error(`更改接收目录失败：${getErrorMessage(error)}`);
	}
}
</script>
