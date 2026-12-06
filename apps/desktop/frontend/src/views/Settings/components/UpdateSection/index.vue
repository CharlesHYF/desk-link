<!--
更新设置：检查更新、组件版本、自动检查开关与串流中推迟安装
创建日期：2026-12-04
修改日期：2026-12-07
-->
<template>
	<div
		class="update-section"
	>
		<ChCard
			:reveal="false"
		>
			<div
				class="update-section__check"
			>
				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<div
						:key="statusText.title"
						class="update-section__status"
					>
						<b
							data-test="update-title"
						>
							{{ statusText.title }}
						</b>

						<span
							class="desk-faint"
							data-test="update-desc"
						>
							{{ statusText.desc }}
						</span>
					</div>
				</Transition>

				<ChButton
					v-if="hasNewVersion"
					data-action="open-update"
					@click="prototypeState.isUpdateDialogOpen = true"
				>
					查看更新
				</ChButton>

				<ChButton
					v-else
					variant="secondary"
					:loading="isCheckRunning"
					data-action="check-update"
					@click="checkUpdateNow"
				>
					立即检查
				</ChButton>
			</div>
		</ChCard>

		<ChCard
			title="组件版本"
			subtitle="均随安装包离线内置，一起更新"
			:reveal="false"
		>
			<div
				v-for="component in deskData.componentVersions"
				:key="component.name"
				class="update-section__row"
			>
				<span
					class="update-section__name"
				>
					{{ component.name }}
				</span>

				<span
					class="desk-mono desk-faint"
				>
					{{ component.current }}
				</span>

				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<ChTag
						:key="`${component.name}-${hasNewVersion}`"
						:type="hasNewVersion ? 'primary' : 'success'"
					>
						{{ hasNewVersion ? `随 DeskLink ${updateState.status.latestVersion} 更新` : "已是最新" }}
					</ChTag>
				</Transition>
			</div>
		</ChCard>

		<ChCard
			:reveal="false"
		>
			<SettingRow
				title="自动检查更新"
				desc="启动时与每 24 小时检查一次 GitHub Releases"
			>
				<ChSwitch
					:model-value="updateState.status.isAutoCheckEnabled"
					data-action="toggle-auto-check"
					@update:model-value="changeAutoCheck"
				/>
			</SettingRow>

			<SettingRow
				title="会话中推迟安装"
				desc="正在控制或被控制时只下载，会话结束后再安装"
			>
				<ChTag
					type="success"
				>
					始终开启
				</ChTag>
			</SettingRow>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { changeAutoCheck, checkUpdateNow, deskData, hasNewVersion, prototypeState, updateDownloadPercent, updateState } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

interface StatusText {
	title: string;
	desc: string;
}

const MIN_VALID_YEAR = 2000;

const isCheckRunning = computed(() => updateState.isChecking || updateState.status.state === "checking");

/**
 * 把后端的检查时间转换为月-日 时:分，零值或无法解析时视为没有检查过
 * @param checkedAt 后端返回的检查时间
 */
function formatCheckedAt(checkedAt: string): string {
	const checkedDate = new Date(checkedAt);

	if (Number.isNaN(checkedDate.getTime()) || checkedDate.getFullYear() < MIN_VALID_YEAR) {
		return "尚未检查";
	}

	const month = String(checkedDate.getMonth() + 1).padStart(2, "0");
	const day = String(checkedDate.getDate()).padStart(2, "0");
	const hour = String(checkedDate.getHours()).padStart(2, "0");
	const minute = String(checkedDate.getMinutes()).padStart(2, "0");

	return `上次检查：${month}-${day} ${hour}:${minute}`;
}

/**
 * 按更新阶段生成顶部状态的标题与说明
 */
const statusText = computed<StatusText>(() => {
	const { state, currentVersion, latestVersion, message, errorMessage, installResultMessage, lastCheckedAt } = updateState.status;

	if (isCheckRunning.value) {
		return {
			title: "正在检查更新…",
			desc: "连接 GitHub Releases",
		};
	}

	if (state === "available") {
		return {
			title: `有新版本 ${latestVersion}`,
			desc: `当前 ${currentVersion}，DeskLink 与内置组件一起升级`,
		};
	}

	if (state === "downloading") {
		return {
			title: `正在下载 ${latestVersion}`,
			desc: `已完成 ${updateDownloadPercent.value}%，下载后会校验 SHA-256`,
		};
	}

	if (state === "waiting-session") {
		return {
			title: `${latestVersion} 已下载`,
			desc: message,
		};
	}

	if (state === "installing") {
		return {
			title: `正在安装 ${latestVersion}`,
			desc: message,
		};
	}

	if (state === "failed") {
		return {
			title: "更新失败",
			desc: message,
		};
	}

	let failureText = errorMessage;
	if (updateState.actionError !== "") {
		failureText = updateState.actionError;
	}

	if (failureText === "") {
		failureText = installResultMessage;
	}

	return {
		title: `DeskLink ${currentVersion}`,
		desc: failureText !== "" ? failureText : formatCheckedAt(lastCheckedAt),
	};
});
</script>

<style scoped>
.update-section {
	display: grid;
	gap: var(--desk-space-4);
}

.update-section__check {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: var(--desk-space-4);
}

.update-section__status {
	display: grid;
	gap: var(--desk-space-1);
}

.update-section__row {
	display: grid;
	grid-template-columns: 1fr 120px 150px;
	align-items: center;
	padding: var(--desk-settings-row-pad) 0;
}

.update-section__row + .update-section__row {
	border-top: 1px solid var(--ch-border);
}

.update-section__row:first-child {
	padding-top: 0;
}

.update-section__row:last-child {
	padding-bottom: 0;
}

.update-section__name {
	font-weight: 500;
}
</style>
