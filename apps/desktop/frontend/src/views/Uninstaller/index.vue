<!--
Windows 卸载向导：确认并选择是否保留用户数据、执行卸载、完成
创建日期：2026-12-04
修改日期：2026-12-04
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
				将停止 desk-link 与 desk-link-sunshine 服务，删除程序文件和防火墙规则。本机会从同账号设备列表中移除。
			</p>

			<div
				class="desk-expand"
				:class="{
					'is-open': prototypeState.isBeingControlled,
				}"
			>
				<div
					class="desk-expand__inner"
				>
					<div
						class="desk-expand__content"
					>
						<ChAlert
							type="warning"
							title="本机正在被远程控制"
						>
							继续卸载会立即断开 {{ prototypeState.controllerName }} 的连接。
						</ChAlert>
					</div>
				</div>
			</div>

			<ChRadioGroup
				v-model="dataChoice"
				:options="DATA_OPTIONS"
			/>
		</template>

		<template
			v-else-if="step === 1"
		>
			<h2
				class="uninstaller__title"
			>
				正在卸载
			</h2>

			<TaskProgress
				:tasks="deskData.uninstallTasks"
				:run-key="0"
				@done="step = 2"
			/>
		</template>

		<template
			v-else
		>
			<h2
				class="uninstaller__title"
			>
				已卸载
			</h2>

			<p
				class="desk-muted uninstaller__text"
			>
				{{ dataChoice === "keep" ? "用户数据已保留在 %APPDATA%\\DeskLink，重新安装后会自动恢复设置。" : "DeskLink 的全部文件和设置都已删除。" }}
			</p>
		</template>

		<template
			#footer
		>
			<ChButton
				v-if="step === 0"
				variant="ghost"
				@click="router.push('/devices')"
			>
				取消
			</ChButton>

			<ChButton
				v-if="step === 0"
				variant="danger"
				data-action="uninstall-start"
				@click="startUninstall"
			>
				卸载
			</ChButton>

			<ChButton
				v-else-if="step === 1"
				disabled
			>
				卸载中…
			</ChButton>

			<ChButton
				v-else
				data-action="uninstall-finish"
				@click="restart"
			>
				关闭
			</ChButton>
		</template>
	</InstallerFrame>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { useRouter } from "vue-router";

import { toast } from "@/components";
import { UNINSTALLER_STEPS } from "@/constants";
import { deskData, prototypeState } from "@/store";
import InstallerFrame from "@/views/Installer/components/InstallerFrame/index.vue";
import TaskProgress from "@/views/Installer/components/TaskProgress/index.vue";

import type { OptionValue } from "@/types";

const DATA_OPTIONS = [
	{
		label: "保留用户数据",
		desc: "设置、固定密码和连接记录，重新安装后恢复",
		value: "keep",
	},

	{
		label: "全部删除",
		desc: "同时删除 %APPDATA%\\DeskLink",
		value: "remove",
	},
];

const router = useRouter();

const step = ref(0);

const dataChoice = ref<OptionValue>("keep");

/**
 * 开始卸载
 */
function startUninstall(): void {
	prototypeState.isBeingControlled = false;
	step.value = 1;
}

/**
 * 关闭卸载器，原型中回到第一步便于重复演示
 */
function restart(): void {
	toast.info("卸载程序已关闭");
	step.value = 0;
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
</style>
