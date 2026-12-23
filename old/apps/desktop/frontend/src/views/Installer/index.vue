<!--
Windows 安装向导：欢迎与许可、安装位置、安装进度、完成
创建日期：2026-12-04
修改日期：2026-12-13
-->
<template>
	<InstallerFrame
		:steps="INSTALLER_STEPS"
		:current="step"
		:direction="direction"
		:version="productVersion"
	>
		<template
			v-if="step === 0"
		>
			<h2
				class="installer__title"
			>
				欢迎安装 DeskLink
			</h2>

			<ChAlert
				v-if="loadError"
				type="danger"
				data-testid="load-error"
			>
				{{ loadError }}
			</ChAlert>

			<div
				class="installer__license"
				data-testid="license-text"
			>
				{{ licenseText }}
			</div>

			<ul
				class="installer__components"
				data-testid="component-list"
			>
				<li
					v-for="component in components"
					:key="component.id"
					class="installer__component"
				>
					<span>
						{{ component.name }} {{ component.version }}
					</span>

					<span
						class="desk-faint"
					>
						{{ component.license }}
					</span>
				</li>
			</ul>

			<ChCheckbox
				v-model="isLicenseAccepted"
				data-testid="accept-license"
			>
				我已阅读并同意许可协议（GPL-3.0 与上述组件的许可）
			</ChCheckbox>
		</template>

		<template
			v-else-if="step === 1"
		>
			<h2
				class="installer__title"
			>
				选择安装位置
			</h2>

			<div
				class="installer__path"
			>
				<ChInput
					v-model="installPath"
					label="安装到"
					:readonly="isUpgrade"
					data-testid="install-path"
				/>

				<ChButton
					variant="secondary"
					:disabled="isUpgrade"
					data-action="installer-browse"
					@click="browseDir"
				>
					浏览
				</ChButton>
			</div>

			<ChAlert
				v-if="isUpgrade"
				type="info"
				data-testid="upgrade-notice"
			>
				检测到已安装 DeskLink {{ previousVersion }}，将在原位置覆盖安装，用户数据会保留。
			</ChAlert>

			<ChAlert
				v-if="validation && validation.errorMessage"
				type="danger"
				data-testid="path-error"
			>
				{{ validation.errorMessage }}
			</ChAlert>

			<ChDescriptions
				:items="spaceItems"
				:columns="2"
			/>

			<ChAlert
				v-if="validation && !validation.errorMessage && !validation.isEnough"
				type="warning"
				data-testid="space-warning"
			>
				所选位置的可用空间不足，请释放空间或更换安装位置。
			</ChAlert>

			<ChCheckbox
				v-model="isDesktopShortcut"
				data-testid="desktop-shortcut"
			>
				创建桌面快捷方式
			</ChCheckbox>
		</template>

		<template
			v-else-if="step === 2"
		>
			<h2
				class="installer__title"
			>
				{{ progressTitle }}
			</h2>

			<ChProgress
				:value="overallPercent"
				:status="failure ? 'danger' : ''"
			/>

			<ol
				class="installer__steps"
				data-testid="progress-steps"
			>
				<li
					v-for="row in stepRows"
					:key="row.stepId"
					class="installer__step"
					:class="`is-${row.state}`"
					:data-state="row.state"
				>
					<span
						class="installer__mark"
					>
						<ChSpinner
							v-if="row.state === 'running'"
							:size="14"
						/>

						<span
							v-else
							class="installer__icon"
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
				v-if="!failure"
				class="desk-muted installer__caption"
				data-testid="progress-caption"
			>
				<ChSpinner
					:size="14"
				/>

				<span>
					{{ progressCaption }}
				</span>
			</p>

			<ChAlert
				v-if="failure"
				type="danger"
				:title="failure.reason"
				data-testid="install-failure"
			>
				已回滚本次更改，可以重试。诊断日志：{{ failure.logPath }}
			</ChAlert>
		</template>

		<template
			v-else
		>
			<span
				class="installer__ok"
				v-html="ICONS.check"
			>
			</span>

			<h2
				class="installer__title"
			>
				安装完成
			</h2>

			<p
				class="desk-muted installer__text"
			>
				DeskLink 已安装，后台服务已启动，防火墙规则已添加。
			</p>

			<ChCheckbox
				v-model="isLaunchAfter"
				data-testid="launch-after"
			>
				立即启动 DeskLink
			</ChCheckbox>

			<ChAlert
				v-if="launchError"
				type="danger"
				data-testid="launch-error"
			>
				{{ launchError }}
			</ChAlert>
		</template>

		<template
			#footer
		>
			<ChButton
				v-if="step === 1"
				variant="ghost"
				data-action="installer-prev"
				@click="goPrev"
			>
				上一步
			</ChButton>

			<ChButton
				v-if="step < 2"
				:disabled="!canGoNext"
				data-action="installer-next"
				@click="goNext"
			>
				{{ step === 1 ? "安装" : "下一步" }}
			</ChButton>

			<template
				v-else-if="step === 2"
			>
				<ChButton
					v-if="failure"
					variant="ghost"
					data-action="installer-quit"
					@click="quit"
				>
					退出
				</ChButton>

				<ChButton
					:disabled="!failure"
					data-action="installer-retry"
					@click="startInstallation"
				>
					{{ failure ? "重试" : "安装中…" }}
				</ChButton>
			</template>

			<ChButton
				v-else
				data-action="installer-finish"
				:disabled="isFinishing"
				@click="finish"
			>
				完成
			</ChButton>
		</template>
	</InstallerFrame>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";

import { INSTALLER_STEPS } from "@/constants";
import {
	browseInstallDir,
	getInstallInfo,
	getLicenseText,
	launchDesktop,
	quitInstaller,
	startInstall,
	subscribeInstallFinished,
	subscribeInstallProgress,
	validateInstallDir,
} from "@/store";
import { ICONS } from "@/utils/icons";
import InstallerFrame from "@/views/Installer/components/InstallerFrame/index.vue";

import type {
	InstallComponentRespVO,
	InstallerUnsubscribe,
	InstallFinishedRespVO,
	InstallProgressRespVO,
	InstallStepState,
	ValidateInstallDirRespVO,
} from "@/types";

const PRODUCT_LICENSE_ID = "product";

const BYTES_PER_UNIT = 1024;

const BYTE_UNITS = ["B", "KB", "MB", "GB", "TB"];

const FINISHED_STEP = 3;

const STATE_ICONS: Record<InstallStepState, string> = {
	running: "",
	done: ICONS.check,
	failed: ICONS.x,
	skipped: "",
	"rolled-back": ICONS.x,
};

const step = ref(0);

const direction = ref<"next" | "prev">("next");

const loadError = ref("");

const licenseText = ref("");

const components = ref<InstallComponentRespVO[]>([]);

const productVersion = ref("");

const requiredBytes = ref(0);

const isUpgrade = ref(false);

const previousVersion = ref("");

const isLicenseAccepted = ref(false);

const installPath = ref("");

const validation = ref<ValidateInstallDirRespVO | null>(null);

const isValidating = ref(false);

const isDesktopShortcut = ref(true);

const isLaunchAfter = ref(true);

const launchError = ref("");

// 完成操作进行中时禁用按钮，防止连点启动多个 DeskLink
const isFinishing = ref(false);

const stepRows = ref<InstallProgressRespVO[]>([]);

const overallPercent = ref(0);

const failure = ref<InstallFinishedRespVO | null>(null);

const unsubscribeHandlers: InstallerUnsubscribe[] = [];

let validationSequence = 0;

const spaceItems = computed(() => [
	{
		label: "所需空间",
		value: formatBytes(requiredBytes.value),
	},

	{
		label: "可用空间",
		value: validation.value && !validation.value.errorMessage ? formatBytes(validation.value.freeBytes) : "--",
	},
]);

const progressTitle = computed(() => {
	if (failure.value) {
		return "安装没有完成";
	}

	return isUpgrade.value ? "正在覆盖安装" : "正在安装";
});

const progressCaption = computed(() => {
	const runningRow = stepRows.value.find((row) => row.state === "running");

	if (runningRow) {
		return `正在${runningRow.title}`;
	}

	return stepRows.value.length === 0 ? "正在准备安装…" : "正在安装…";
});

const canGoNext = computed(() => {
	if (step.value === 0) {
		return isLicenseAccepted.value && loadError.value === "";
	}

	if (step.value === 1) {
		return validation.value !== null && validation.value.isEnough && validation.value.errorMessage === "" && !isValidating.value;
	}

	return false;
});

watch(installPath, () => {
	void validatePath();
});

onMounted(() => {
	unsubscribeHandlers.push(subscribeInstallProgress(applyProgress));
	unsubscribeHandlers.push(subscribeInstallFinished(applyFinished));
	void loadInstallerInfo();
});

onUnmounted(() => {
	for (const unsubscribe of unsubscribeHandlers) {
		unsubscribe();
	}
});

/**
 * 把字节数换算为带单位的文字
 * @param bytes 字节数
 */
function formatBytes(bytes: number): string {
	let value = bytes;
	let unitIndex = 0;

	while (value >= BYTES_PER_UNIT && unitIndex < BYTE_UNITS.length - 1) {
		value /= BYTES_PER_UNIT;
		unitIndex++;
	}

	const text = unitIndex === 0 ? String(value) : value.toFixed(1);

	return `${text} ${BYTE_UNITS[unitIndex]}`;
}

/**
 * 把未知错误转换为可显示的文字
 * @param error 捕获到的错误
 */
function describeError(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

/**
 * 读取安装信息与产品许可全文，失败时在欢迎页显示原因
 */
async function loadInstallerInfo(): Promise<void> {
	try {
		const info = await getInstallInfo();

		productVersion.value = info.productVersion;
		components.value = info.components;
		requiredBytes.value = info.requiredBytes;
		isUpgrade.value = info.isUpgrade;
		previousVersion.value = info.previousVersion;
		installPath.value = info.defaultInstallDir;
		licenseText.value = await getLicenseText(PRODUCT_LICENSE_ID);
	} catch (error) {
		loadError.value = `读取安装信息失败：${describeError(error)}`;
	}
}

/**
 * 校验当前输入的安装目录，丢弃已被后续输入取代的结果
 */
async function validatePath(): Promise<void> {
	validationSequence++;

	const currentSequence = validationSequence;

	isValidating.value = true;

	try {
		const response = await validateInstallDir({
			path: installPath.value,
		});

		if (currentSequence === validationSequence) {
			validation.value = response;
		}
	} catch (error) {
		if (currentSequence === validationSequence) {
			validation.value = {
				normalizedPath: "",
				freeBytes: 0,
				isEnough: false,
				errorMessage: `校验安装目录失败：${describeError(error)}`,
			};
		}
	} finally {
		if (currentSequence === validationSequence) {
			isValidating.value = false;
		}
	}
}

/**
 * 打开目录选择对话框，选中目录后写入安装位置
 */
async function browseDir(): Promise<void> {
	try {
		const chosenDir = await browseInstallDir();

		if (chosenDir !== "") {
			installPath.value = chosenDir;
		}
	} catch (error) {
		loadError.value = `打开目录选择对话框失败：${describeError(error)}`;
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
 * 处理安装结束事件：成功进入完成页，失败留在进度页显示原因与日志路径
 * @param event 安装结束事件
 */
function applyFinished(event: InstallFinishedRespVO): void {
	if (event.isSuccess) {
		failure.value = null;
		direction.value = "next";
		step.value = FINISHED_STEP;

		return;
	}

	failure.value = event;
}

/**
 * 后退一步
 */
function goPrev(): void {
	direction.value = "prev";
	step.value--;
}

/**
 * 前进一步，安装位置页前进时开始安装
 */
function goNext(): void {
	if (step.value === 1) {
		void startInstallation();

		return;
	}

	direction.value = "next";
	step.value++;
}

/**
 * 清空上一次的进度并请求后台开始安装
 */
async function startInstallation(): Promise<void> {
	failure.value = null;
	stepRows.value = [];
	overallPercent.value = 0;
	direction.value = "next";
	step.value = 2;

	try {
		await startInstall({
			installDir: validation.value?.normalizedPath ?? installPath.value,
			createDesktopShortcut: isDesktopShortcut.value,
		});
	} catch (error) {
		failure.value = {
			isSuccess: false,
			reason: `无法开始安装：${describeError(error)}`,
			failedStepId: "",
			logPath: "",
		};
	}
}

/**
 * 退出安装器
 */
async function quit(): Promise<void> {
	await quitInstaller();
}

/**
 * 点完成：按选择以普通权限启动 DeskLink，然后退出安装器
 */
async function finish(): Promise<void> {
	if (isFinishing.value) {
		return;
	}

	isFinishing.value = true;
	launchError.value = "";

	if (isLaunchAfter.value) {
		try {
			await launchDesktop();
		} catch (error) {
			launchError.value = `启动 DeskLink 失败：${describeError(error)}。可取消勾选后直接完成。`;
			isFinishing.value = false;

			return;
		}
	}

	await quitInstaller();
}
</script>

<style scoped>
.installer__title {
	margin: 0;
	font-size: 18px;
}

.installer__text {
	margin: 0;
	line-height: 1.6;
}

.installer__license {
	max-height: 140px;
	padding: 10px 12px;
	overflow-y: auto;
	border: 1px solid var(--ch-border);
	border-radius: 8px;
	background: var(--ch-surface-2);
	font-size: 12px;
	line-height: 1.5;
	white-space: pre-wrap;
}

.installer__components {
	display: grid;
	gap: 2px;
	margin: 0;
	padding: 0;
	list-style: none;
	font-size: 13px;
}

.installer__component {
	display: flex;
	align-items: center;
	justify-content: space-between;
}

.installer__path {
	display: flex;
	align-items: flex-end;
	gap: 8px;
}

.installer__path > :first-child {
	flex: 1;
}

.installer__caption {
	display: flex;
	align-items: center;
	gap: 8px;
	margin: 0;
	font-size: 13px;
}

.installer__steps {
	display: grid;
	gap: 8px;
	margin: 0;
	padding: 0;
	list-style: none;
}

.installer__step {
	display: flex;
	align-items: center;
	gap: 10px;
	font-size: 13px;
}

.installer__step.is-failed {
	color: var(--ch-danger);
}

.installer__mark {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 16px;
	height: 16px;
}

.installer__icon {
	display: inline-flex;
	width: 14px;
	height: 14px;
}

.installer__ok {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 48px;
	height: 48px;
	border-radius: 50%;
	background: var(--ch-success);
	color: var(--ch-on-primary);
}

.installer__ok :deep(svg) {
	width: 24px;
	height: 24px;
}
</style>
