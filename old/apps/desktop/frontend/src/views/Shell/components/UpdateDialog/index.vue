<!--
新版本提示弹窗，展示更新说明、下载进度、会话中推迟安装与失败提示
创建日期：2026-12-04
修改日期：2026-12-07
-->
<template>
	<ChModal
		v-model="prototypeState.isUpdateDialogOpen"
		:title="`发现新版本 DeskLink ${updateState.status.latestVersion}`"
		width="480px"
	>
		<div
			class="update"
		>
			<ul
				v-if="noteLines.length > 0"
				class="update__notes"
			>
				<li
					v-for="note in noteLines"
					:key="note"
				>
					{{ note }}
				</li>
			</ul>

			<ChAlert
				v-if="stage === 'waiting-session'"
				type="info"
				title="正在会话中"
				data-test="update-waiting"
			>
				会话结束后将自动安装更新
			</ChAlert>

			<ChAlert
				v-if="stage === 'failed'"
				type="danger"
				title="更新失败"
				data-test="update-failed"
			>
				{{ updateState.status.message }}
			</ChAlert>

			<ChAlert
				v-if="updateState.actionError !== ''"
				type="danger"
				title="操作失败"
				data-test="update-action-error"
			>
				{{ updateState.actionError }}
			</ChAlert>

			<div
				v-if="isProgressVisible"
				class="update__progress"
			>
				<ChProgress
					:value="isInstallPhase ? 100 : updateDownloadPercent"
					:status="isInstallPhase ? 'success' : ''"
				/>

				<span
					class="desk-faint"
				>
					{{ progressText }}
				</span>
			</div>
		</div>

		<template
			#footer
		>
			<ChButton
				variant="ghost"
				data-action="postpone-update"
				@click="postpone"
			>
				{{ stage === "available" ? "稍后" : "关闭" }}
			</ChButton>

			<ChButton
				v-if="isStartVisible"
				:loading="stage === 'downloading'"
				data-action="start-update"
				@click="startUpdateInstall"
			>
				{{ stage === "failed" ? "重试" : "下载并安装" }}
			</ChButton>
		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { prototypeState, startUpdateInstall, updateDownloadPercent, updateState } from "@/store";

const stage = computed(() => updateState.status.state);

const isStartVisible = computed(() => stage.value === "available" || stage.value === "failed");

const isInstallPhase = computed(() => stage.value === "waiting-session" || stage.value === "installing");

const isProgressVisible = computed(() => stage.value === "downloading" || isInstallPhase.value);

const progressText = computed(() => {
	if (stage.value === "downloading") {
		return `正在下载更新包 ${updateDownloadPercent.value}%`;
	}

	if (stage.value === "installing") {
		return "正在安装更新，完成后 DeskLink 会自动重启";
	}

	return "更新包已下载并通过校验";
});

/**
 * 把更新说明按行拆开，去掉空行与列表符号
 */
const noteLines = computed(() => {
	const lines: string[] = [];

	for (const rawLine of updateState.status.releaseNotes.split("\n")) {
		const line = rawLine.trim().replace(/^[-*]\s+/, "");

		if (line === "") {
			continue;
		}

		lines.push(line);
	}

	return lines;
});

/**
 * 关闭弹窗，下载与等待会话结束的流程在后台继续
 */
function postpone(): void {
	prototypeState.isUpdateDialogOpen = false;
}
</script>

<style scoped>
.update {
	display: grid;
	gap: 14px;
}

.update__notes {
	display: grid;
	gap: 6px;
	margin: 0;
	padding-left: 18px;
	color: var(--ch-text-2);
	line-height: 1.6;
}

.update__progress {
	display: grid;
	gap: 6px;
}
</style>
