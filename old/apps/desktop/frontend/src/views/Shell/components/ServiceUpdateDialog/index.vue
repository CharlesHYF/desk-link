<!--
后台服务需要更新弹窗，一次管理员授权完成服务替换
创建日期：2026-12-04
修改日期：2026-12-13
-->
<template>
	<ChModal
		:model-value="setupState.isServiceUpdateOpen"
		title="后台服务需要更新"
		width="460px"
		:close-on-overlay="!setupState.isDeploying"
		:show-close="!setupState.isDeploying"
		@update:model-value="postpone"
	>
		<div
			class="service-update"
		>
			<p
				class="service-update__text"
			>
				{{ setupState.deployStatus.message }}。点"立即更新"后会弹出管理员授权框，一次授权即可完成两个后台服务的替换。
			</p>

			<p
				v-if="setupState.isDeploying"
				class="service-update__progress"
				data-testid="service-update-progress"
			>
				<ChSpinner
					:size="14"
				/>

				<span>
					正在更新后台服务，请在系统授权框中输入本机密码
				</span>
			</p>

			<ChAlert
				v-if="setupState.deployError !== ''"
				type="error"
				title="更新没有完成"
				data-testid="service-update-error"
			>
				{{ setupState.deployError }}
			</ChAlert>
		</div>

		<template
			#footer
		>
			<ChButton
				variant="ghost"
				:disabled="setupState.isDeploying"
				data-action="service-update-later"
				@click="postpone"
			>
				稍后
			</ChButton>

			<ChButton
				data-action="service-update"
				:loading="setupState.isDeploying"
				@click="updateService"
			>
				立即更新
			</ChButton>
		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { runDeploy, setupState } from "@/store";

/**
 * 触发管理员授权部署，部署完成后关闭弹窗
 */
async function updateService(): Promise<void> {
	await runDeploy();

	if (setupState.deployStatus.state === "ready" && setupState.deployError === "") {
		setupState.isServiceUpdateOpen = false;
	}
}

/**
 * 关闭弹窗，稍后再更新；部署进行中时不关闭
 */
function postpone(): void {
	if (setupState.isDeploying) {
		return;
	}

	setupState.isServiceUpdateOpen = false;
}
</script>

<style scoped>
.service-update {
	display: grid;
	gap: 12px;
}

.service-update__progress {
	display: flex;
	align-items: center;
	gap: 8px;
	margin: 0;
	color: var(--ch-text-2);
	font-size: 13px;
}

.service-update__text {
	margin: 0;
	color: var(--ch-text-2);
	line-height: 1.7;
}
</style>
