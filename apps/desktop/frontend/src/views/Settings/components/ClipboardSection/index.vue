<!--
剪贴板与文件设置：同步开关与接收位置
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<ChCard
		:reveal="false"
	>
		<SettingRow
			title="同步剪贴板"
			desc="串流时双向同步复制的文字"
		>
			<ChSwitch
				v-model="prototypeState.isClipboardSync"
			/>
		</SettingRow>

		<div
			class="desk-expand"
			:class="{
				'is-open': prototypeState.isClipboardSync,
			}"
		>
			<div
				class="desk-expand__inner"
			>
				<div
					class="desk-expand__content"
				>
					<SettingRow
						title="同时同步图片"
						desc="单张不超过 20 MB"
					>
						<ChSwitch
							v-model="isImageSync"
						/>
					</SettingRow>
				</div>
			</div>
		</div>

		<SettingRow
			title="收到的文件保存到"
			:desc="saveFolder"
		>
			<ChButton
				size="sm"
				variant="secondary"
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
import { ref } from "vue";

import { prototypeState } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

const isImageSync = ref(true);

const isRevealAfterReceive = ref(false);

const saveFolder = ref("~/Downloads/DeskLink 收到的文件");

/**
 * 模拟选择新的保存位置
 */
function changeFolder(): void {
	saveFolder.value = saveFolder.value.startsWith("~/Downloads") ? "~/Desktop/DeskLink" : "~/Downloads/DeskLink 收到的文件";
}
</script>
