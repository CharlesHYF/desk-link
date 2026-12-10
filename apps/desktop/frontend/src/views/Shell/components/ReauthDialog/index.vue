<!--
提示更新后 Sunshine 的权限变化并提供分项检查
创建日期：2026-12-04
修改日期：2026-12-10
-->
<template>
	<ChModal
		v-model="setupState.isReauthOpen"
		title="更新后需要重新授权"
		width="480px"
	>
		<div
			class="reauth"
		>
			<p
				class="reauth__text"
			>
				更新后的 Sunshine 正在使用新的签名身份。请重新授权标记为未授权的项目。
			</p>

			<DeskPermissionList />

			<ChAlert
				v-if="setupState.permissionError"
				type="warning"
				title="权限操作失败"
			>
				{{ setupState.permissionError }}
			</ChAlert>
		</div>

		<template
			#footer
		>
			<ChButton
				variant="ghost"
				data-action="reauth-later"
				@click="postpone"
			>
				稍后
			</ChButton>

		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, watch } from "vue";

import { acknowledgeReauth, recheckPermissionsAfterSettings, refreshPermissionStatus, setupState, updatePermissionCheck } from "@/store";

watch(() => setupState.isReauthOpen, (isOpen, wasOpen) => {
	if (wasOpen && !isOpen) {
		void updatePermissionCheck("cancel");
	}
});

onMounted(() => {
	window.addEventListener("focus", handleWindowFocus);
});

onBeforeUnmount(() => {
	window.removeEventListener("focus", handleWindowFocus);
});

/**
 * 弹窗打开期间窗口重新获得焦点时重新检测权限，去过系统设置则先重启 Sunshine 复查，授权恢复后关闭弹窗
 */
async function handleWindowFocus(): Promise<void> {
	if (!setupState.isReauthOpen) {
		return;
	}

	await recheckPermissionsAfterSettings();
	await refreshPermissionStatus();

	if (setupState.permissionStatus.isHostReady) {
		setupState.isReauthOpen = false;
	}
}

/**
 * 记录已知晓并关闭弹窗，之后不再重复提示
 */
async function postpone(): Promise<void> {
	await acknowledgeReauth();
	setupState.isReauthOpen = false;
}
</script>

<style scoped>
.reauth {
	display: grid;
	gap: 12px;
}

.reauth__text {
	margin: 0;
	color: var(--ch-text-2);
	line-height: 1.7;
}

</style>
