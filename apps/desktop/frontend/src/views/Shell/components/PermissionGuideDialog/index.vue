<!--
被控权限引导弹窗，列出缺少的系统权限并在授权完成后自动允许被控
创建日期：2026-12-08
修改日期：2026-12-08
-->
<template>
	<ChModal
		:model-value="permissionGuideState.isOpen"
		title="需要先授权才能被远程控制"
		width="520px"
		@update:model-value="closeByModal"
	>
		<div
			class="guide"
			data-testid="permission-guide"
		>
			<p
				class="guide__text"
			>
				被远程控制时需要读取屏幕画面并接收键鼠输入。在系统设置中授权后回到 DeskLink，{{ doneText }}
			</p>

			<DeskPermissionList
			/>

			<ChAlert
				v-if="setupState.permissionError !== ''"
				type="error"
				title="系统设置没有打开或权限检测失败"
				data-testid="permission-guide-error"
			>
				{{ setupState.permissionError }}
			</ChAlert>
		</div>

		<template
			#footer
		>
			<ChButton
				variant="ghost"
				data-action="dismiss-permission-guide"
				@click="closePermissionGuide"
			>
				暂不授权
			</ChButton>
		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { computed } from "vue";

import DeskPermissionList from "@/components/DeskPermissionList/index.vue";
import { closePermissionGuide, permissionGuideState, setupState } from "@/store";

const doneText = computed(() => (permissionGuideState.pendingAllow ? "会自动开启被控。" : "即可开启被控。"));

/**
 * 弹窗被关闭按钮、遮罩或 Esc 关闭时按暂不授权处理
 * @param isOpen 弹窗的目标显示状态
 */
function closeByModal(isOpen: boolean): void {
	if (!isOpen) {
		closePermissionGuide();
	}
}
</script>

<style scoped>
.guide {
	display: grid;
	gap: 12px;
}

.guide__text {
	margin: 0;
	color: var(--ch-text-2);
	font-size: 13px;
}
</style>
