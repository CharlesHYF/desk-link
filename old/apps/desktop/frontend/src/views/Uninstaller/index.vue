<!--
Windows 卸载向导：确认并选择是否保留用户数据、执行卸载、完成
创建日期：2026-12-04
修改日期：2026-12-13
-->
<template>
	<InstallerFrame
		:steps="UNINSTALLER_STEPS"
		:current="step"
		direction="next"
	>
		<template
			v-if="step === 0"
		>
			<h2
				class="uninstaller__title"
			>
				卸载 DeskLink
			</h2>

			<p
				class="desk-muted uninstaller__text"
			>
				将停止并删除 desk-link 与 desk-link-sunshine 服务、防火墙规则和程序文件。
			</p>

			<ChAlert
				v-if="hasActiveSession"
				type="warning"
				data-testid="session-warning"
			>
				有一个远程会话正在进行，卸载会立即断开它
			</ChAlert>

			<ChCheckbox
				v-if="hasActiveSession"
				v-model="isSessionConfirmed"
				data-testid="confirm-session"
			>
				我知道会断开正在进行的远程会话，继续卸载
			</ChCheckbox>

			<ChCheckbox
				v-model="isKeepData"
				data-testid="keep-data"
			>
				保留我的数据（设置、连接记录、配对信息）
			</ChCheckbox>

			<ChAlert
				v-if="loadError"
				type="danger"
				data-testid="load-error"
			>
				{{ loadError }}
			</ChAlert>
		</template>

		<template
			v-else-if="step === 1"
		>
			<h2
				class="uninstaller__title"
			>
				正在卸载
			</h2>

			<ChProgress
				:value="overallPercent"
			/>

			<ol
				class="uninstaller__steps"
				data-testid="progress-steps"
			>
				<li
					v-for="row in stepRows"
					:key="row.stepId"
					class="uninstaller__step"
					:data-state="row.state"
				>
					<span
						class="uninstaller__mark"
					>
						<ChSpinner
							v-if="row.state === 'running'"
							:size="14"
						/>

						<span
							v-else
							class="uninstaller__icon"
							v-html="STATE_ICONS[row.state]"
						>
						</span>
					</span>

					<span>
						{{ row.title }}
					</span>
				</li>
			</ol>

			<p
				class="desk-muted uninstaller__caption"
				data-testid="progress-caption"
			>
				<ChSpinner
					:size="14"
				/>

				<span>
					{{ progressCaption }}
				</span>
			</p>
		</template>

		<template
			v-else
		>
			<h2
				class="uninstaller__title"
			>
				{{ finished && finished.isSuccess ? "已卸载" : "卸载没有完成" }}
			</h2>

			<ChAlert
				v-if="finished && !finished.isSuccess"
				type="danger"
				:title="finished.reason"
				data-testid="uninstall-failure"
			>
				没有删除任何内容。诊断日志：{{ finished.logPath }}
			</ChAlert>

			<p
				v-else-if="finished && finished.leftovers.length === 0"
				class="desk-muted uninstaller__text"
			>
				DeskLink 已从这台电脑上移除。
			</p>

			<ChAlert
				v-if="finished && finished.rebootRequired"
				type="warning"
				data-testid="reboot-required"
			>
				部分文件正在使用，需要重启电脑后才能完成清理。
			</ChAlert>

			<p
				v-if="finished && finished.keptDataDirs.length > 0"
				class="desk-muted uninstaller__text"
				data-testid="kept-data"
			>
				已保留的数据目录：{{ finished.keptDataDirs.join("、") }}
			</p>

			<ul
				v-if="finished && finished.leftovers.length > 0"
				class="uninstaller__leftovers"
				data-testid="leftover-list"
			>
				<li
					v-for="leftover in finished.leftovers"
					:key="leftover.item"
					class="uninstaller__leftover"
				>
					<b>
						{{ leftover.item }}
					</b>

					<span
						class="desk-muted"
					>
						原因：{{ leftover.reason }}
					</span>

					<span
						class="desk-muted"
					>
						手动处理：{{ leftover.manualAction }}
					</span>
				</li>
			</ul>
		</template>

		<template
			#footer
		>
			<ChButton
				v-if="step === 0"
				variant="ghost"
				data-action="uninstall-cancel"
				@click="quit"
			>
				取消
			</ChButton>

			<ChButton
				v-if="step === 0"
				variant="danger"
				:disabled="!canStartUninstall"
				data-action="uninstall-start"
				@click="startUninstallation"
			>
				卸载
			</ChButton>

			<ChButton
				v-else-if="step === 1"
				disabled
				data-action="uninstall-busy"
			>
				卸载中…
			</ChButton>

			<ChButton
				v-else
				data-action="uninstall-finish"
				@click="quit"
			>
				关闭
			</ChButton>
		</template>
	</InstallerFrame>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";

import { UNINSTALLER_STEPS } from "@/constants";
import {
	getUninstallInfo,
	quitInstaller,
	startUninstall,
	subscribeUninstallFinished,
	subscribeUninstallProgress,
} from "@/store";
import { ICONS } from "@/utils/icons";
import InstallerFrame from "@/views/Installer/components/InstallerFrame/index.vue";

import type {
	InstallerUnsubscribe,
	InstallProgressRespVO,
	InstallStepState,
	UninstallFinishedRespVO,
} from "@/types";

const FINISHED_STEP = 2;

const STATE_ICONS: Record<InstallStepState, string> = {
	running: "",
	done: ICONS.check,
	failed: ICONS.x,
	skipped: "",
	"rolled-back": ICONS.x,
};

const step = ref(0);

const isKeepData = ref(false);

const hasActiveSession = ref(false);

const isSessionConfirmed = ref(false);

const loadError = ref("");

const stepRows = ref<InstallProgressRespVO[]>([]);

const overallPercent = ref(0);

const finished = ref<UninstallFinishedRespVO | null>(null);

const unsubscribeHandlers: InstallerUnsubscribe[] = [];

const canStartUninstall = computed(() => !hasActiveSession.value || isSessionConfirmed.value);

const progressCaption = computed(() => {
	const runningRow = stepRows.value.find((row) => row.state === "running");

	if (runningRow) {
		return `正在${runningRow.title}`;
	}

	return stepRows.value.length === 0 ? "正在准备卸载…" : "正在卸载…";
});

onMounted(() => {
	unsubscribeHandlers.push(subscribeUninstallProgress(applyProgress));
	unsubscribeHandlers.push(subscribeUninstallFinished(applyFinished));
	void loadUninstallInfo();
});

onUnmounted(() => {
	for (const unsubscribe of unsubscribeHandlers) {
		unsubscribe();
	}
});

/**
 * 把未知错误转换为可显示的文字
 * @param error 捕获到的错误
 */
function describeError(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

/**
 * 读取是否有正在进行的远程会话，读取失败时在确认页显示原因
 */
async function loadUninstallInfo(): Promise<void> {
	try {
		const info = await getUninstallInfo();

		hasActiveSession.value = info.hasActiveSession;
	} catch (error) {
		loadError.value = `读取卸载信息失败：${describeError(error)}`;
	}
}

/**
 * 把后台推送的步骤进度合并到步骤列表，同一步骤只保留最新状态
 * @param event 步骤进度事件
 */
function applyProgress(event: InstallProgressRespVO): void {
	overallPercent.value = event.percent;

	for (const [index, row] of stepRows.value.entries()) {
		if (row.stepId === event.stepId) {
			stepRows.value[index] = event;

			return;
		}
	}

	stepRows.value.push(event);
}

/**
 * 处理卸载结束事件，进入完成页并显示残留项
 * @param event 卸载结束事件
 */
function applyFinished(event: UninstallFinishedRespVO): void {
	finished.value = event;
	step.value = FINISHED_STEP;
}

/**
 * 请求后台开始卸载，请求失败时直接进入失败的完成页
 */
async function startUninstallation(): Promise<void> {
	stepRows.value = [];
	overallPercent.value = 0;
	step.value = 1;

	try {
		await startUninstall({
			keepData: isKeepData.value,
		});
	} catch (error) {
		applyFinished({
			isSuccess: false,
			reason: `无法开始卸载：${describeError(error)}`,
			leftovers: [],
			keptDataDirs: [],
			rebootRequired: false,
			logPath: "",
		});
	}
}

/**
 * 退出卸载器
 */
async function quit(): Promise<void> {
	await quitInstaller();
}
</script>

<style scoped>
.uninstaller__title {
	margin: 0;
	font-size: 18px;
}

.uninstaller__text {
	margin: 0;
	line-height: 1.6;
}

.uninstaller__steps {
	display: grid;
	gap: 8px;
	margin: 0;
	padding: 0;
	list-style: none;
}

.uninstaller__step {
	display: flex;
	align-items: center;
	gap: 10px;
	font-size: 13px;
}

.uninstaller__mark {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 16px;
	height: 16px;
}

.uninstaller__icon {
	display: inline-flex;
	width: 14px;
	height: 14px;
}

.uninstaller__caption {
	display: flex;
	align-items: center;
	gap: 8px;
	margin: 0;
	font-size: 13px;
}

.uninstaller__leftovers {
	display: grid;
	gap: 10px;
	margin: 0;
	padding: 0;
	list-style: none;
	font-size: 13px;
}

.uninstaller__leftover {
	display: grid;
	gap: 2px;
	padding: 8px 10px;
	border: 1px solid var(--ch-border);
	border-radius: 8px;
	background: var(--ch-surface-2);
}
</style>
