<!--
Windows 安装向导：欢迎、安装位置、组件、安装进度、完成
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<InstallerFrame
		:steps="INSTALLER_STEPS"
		:current="step"
		:direction="direction"
	>
		<template
			v-if="step === 0"
		>
			<h2
				class="installer__title"
			>
				欢迎安装 DeskLink
			</h2>

			<p
				class="desk-muted installer__text"
			>
				DeskLink 让你在自己的电脑之间远程控制。安装包已内置 Tailscale、Sunshine 和 Moonlight，全程无需联网。
			</p>

			<ChCheckbox
				v-model="isLicenseAccepted"
				data-testid="accept-license"
			>
				我已阅读并同意许可协议（含 GPL-3.0 开源组件声明）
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
				/>

				<ChButton
					variant="secondary"
					@click="installPath = 'D:\\Apps\\DeskLink'"
				>
					浏览
				</ChButton>
			</div>

			<ChDescriptions
				:items="SPACE_ITEMS"
				:columns="2"
			/>

			<ChAlert
				type="info"
			>
				用户配置保存在 %APPDATA%\DeskLink，与安装位置无关。
			</ChAlert>
		</template>

		<template
			v-else-if="step === 2"
		>
			<h2
				class="installer__title"
			>
				组件
			</h2>

			<p
				class="desk-muted installer__text"
			>
				以下组件随安装包离线内置，必须一起安装。
			</p>

			<div
				class="installer__components"
			>
				<div
					v-for="component in BUNDLED_COMPONENTS"
					:key="component.name"
					class="installer__component"
				>
					<ChCheckbox
						:model-value="true"
						disabled
					>
						{{ component.name }}
					</ChCheckbox>

					<span
						class="desk-faint"
					>
						{{ component.desc }}
					</span>
				</div>
			</div>

			<ChCheckbox
				v-model="isDesktopShortcut"
			>
				创建桌面快捷方式
			</ChCheckbox>
		</template>

		<template
			v-else-if="step === 3"
		>
			<h2
				class="installer__title"
			>
				{{ installFailedTask ? "安装没有完成" : "正在安装" }}
			</h2>

			<TaskProgress
				:tasks="deskData.installTasks"
				:run-key="runKey"
				:fail-task-id="failTaskId"
				@done="finishInstall"
				@failed="installFailedTask = $event.title"
			/>

			<div
				class="desk-expand"
				:class="{
					'is-open': Boolean(installFailedTask),
				}"
			>
				<div
					class="desk-expand__inner"
				>
					<div
						class="desk-expand__content"
					>
						<ChAlert
							type="danger"
							:title="`${installFailedTask}失败`"
						>
							服务 desk-link-sunshine 无法启动，可能被安全软件拦截。已回滚本次更改，可以重试或查看安装日志。
						</ChAlert>
					</div>
				</div>
			</div>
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
				服务 desk-link 与 desk-link-sunshine 已启动，防火墙规则已添加。
			</p>

			<ChCheckbox
				v-model="isLaunchAfter"
			>
				立即启动 DeskLink
			</ChCheckbox>
		</template>

		<template
			#footer
		>
			<ChButton
				v-if="step > 0 && step < 3"
				variant="ghost"
				@click="goPrev"
			>
				上一步
			</ChButton>

			<ChButton
				v-if="step < 3"
				:disabled="step === 0 && !isLicenseAccepted"
				data-action="installer-next"
				@click="goNext"
			>
				{{ step === 2 ? "安装" : "下一步" }}
			</ChButton>

			<template
				v-else-if="step === 3"
			>
				<ChButton
					v-if="installFailedTask"
					variant="ghost"
					@click="toast.info('已打开 install.log')"
				>
					查看日志
				</ChButton>

				<ChButton
					:disabled="!installFailedTask"
					data-action="installer-retry"
					@click="retryInstall"
				>
					{{ installFailedTask ? "重试" : "安装中…" }}
				</ChButton>
			</template>

			<ChButton
				v-else
				data-action="installer-finish"
				@click="finish"
			>
				完成
			</ChButton>
		</template>
	</InstallerFrame>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";

import { toast } from "@/components";
import { INSTALLER_STEPS } from "@/constants";
import { deskData, prototypeState } from "@/store";
import { ICONS } from "@/utils/icons";
import InstallerFrame from "@/views/Installer/components/InstallerFrame/index.vue";
import TaskProgress from "@/views/Installer/components/TaskProgress/index.vue";

const SPACE_ITEMS = [
	{
		label: "所需空间",
		value: "312 MB",
	},

	{
		label: "可用空间",
		value: "86.4 GB",
	},
];

const BUNDLED_COMPONENTS = [
	{
		name: "DeskLink 主程序",
		desc: "界面、配对与服务管理",
	},

	{
		name: "Tailscale（内置）",
		desc: "组网，不会单独出现在系统托盘",
	},

	{
		name: "Sunshine",
		desc: "被控端串流服务",
	},

	{
		name: "Moonlight",
		desc: "控制端串流客户端",
	},
];

const router = useRouter();

const step = ref(0);

const direction = ref<"next" | "prev">("next");

const isLicenseAccepted = ref(false);

const installPath = ref("C:\\Program Files\\DeskLink");

const isDesktopShortcut = ref(true);

const isLaunchAfter = ref(true);

const runKey = ref(0);

const installFailedTask = ref("");

const failTaskId = computed(() => (prototypeState.viewState === "error" ? "service-sunshine" : ""));

/**
 * 前进一步
 */
function goNext(): void {
	direction.value = "next";
	step.value++;
}

/**
 * 后退一步
 */
function goPrev(): void {
	direction.value = "prev";
	step.value--;
}

/**
 * 安装完成后进入最后一步
 */
function finishInstall(): void {
	setTimeout(goNext, 400);
}

/**
 * 重试安装，重试时不再模拟失败
 */
function retryInstall(): void {
	installFailedTask.value = "";
	prototypeState.viewState = "success";
	runKey.value++;
}

/**
 * 关闭安装器，按选择打开应用
 */
function finish(): void {
	if (isLaunchAfter.value) {
		router.push("/onboarding");

		return;
	}

	toast.success("DeskLink 已安装");
	step.value = 0;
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

.installer__path {
	display: flex;
	align-items: flex-end;
	gap: 8px;
}

.installer__path > :first-child {
	flex: 1;
}

.installer__components {
	display: grid;
	gap: 4px;
}

.installer__component {
	display: flex;
	align-items: center;
	justify-content: space-between;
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
