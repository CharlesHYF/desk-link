<!--
更新后需要重新授权弹窗，说明先移除旧条目再重新勾选的步骤
创建日期：2026-12-04
修改日期：2026-12-04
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
				DeskLink 更新后，系统会让之前的屏幕录制授权失效。请按下面的步骤重新授权：
			</p>

			<ol
				class="reauth__steps"
			>
				<li>
					在系统设置中选中旧的 {{ setupState.permissionStatus.settingsEntryName }} 条目，点"-"移除。
				</li>

				<li>
					再重新添加并勾选 {{ setupState.permissionStatus.settingsEntryName }}。
				</li>
			</ol>

			<ChAlert
				type="warning"
				title="旧条目不移除时勾选无效"
			>
				旧条目仍属于更新前的程序，只勾选它不会让新版本获得权限。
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

			<ChButton
				data-action="reauth-go"
				@click="openSettings"
			>
				去授权
			</ChButton>
		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue";

import { acknowledgeReauth, openPermissionSettings, refreshPermissionStatus, setupState } from "@/store";

onMounted(() => {
	window.addEventListener("focus", handleWindowFocus);
});

onBeforeUnmount(() => {
	window.removeEventListener("focus", handleWindowFocus);
});

/**
 * 弹窗打开期间窗口重新获得焦点时重新检测权限，授权恢复后关闭弹窗
 */
async function handleWindowFocus(): Promise<void> {
	if (!setupState.isReauthOpen) {
		return;
	}

	await refreshPermissionStatus();

	if (!setupState.permissionStatus.isReauthRequired) {
		setupState.isReauthOpen = false;
	}
}

/**
 * 打开系统设置的屏幕录制页面
 */
function openSettings(): void {
	openPermissionSettings("screen-recording");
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

.reauth__steps {
	display: grid;
	gap: 6px;
	margin: 0;
	padding-left: 18px;
	line-height: 1.7;
}
</style>
