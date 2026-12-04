<!--
诊断导出：选择内容后打包日志
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<ChCard
		:reveal="false"
	>
		<p
			class="desk-muted diag__lead"
		>
			导出的压缩包只保存在本机，不会自动上传。反馈问题时可以把它发给支持人员。
		</p>

		<div
			class="diag__options"
		>
			<ChCheckbox
				v-for="item in items"
				:key="item.key"
				v-model="item.isChecked"
			>
				{{ item.label }}
			</ChCheckbox>
		</div>

		<div
			class="desk-expand"
			:class="{
				'is-open': phase !== 'idle',
			}"
		>
			<div
				class="desk-expand__inner"
			>
				<div
					class="desk-expand__content diag__progress"
				>
					<ChProgress
						:value="percent"
						:status="phase === 'done' ? 'success' : ''"
					/>

					<Transition
						name="desk-swap"
						mode="out-in"
					>
						<span
							:key="phase"
							class="desk-faint desk-mono"
						>
							{{ phase === "done" ? "~/Desktop/desklink-diagnostics-20261204.zip" : "正在收集日志…" }}
						</span>
					</Transition>
				</div>
			</div>
		</div>

		<div
			class="diag__actions"
		>
			<ChButton
				v-if="phase === 'done'"
				variant="secondary"
				@click="phase = 'idle'"
			>
				完成
			</ChButton>

			<ChButton
				:loading="phase === 'running'"
				:success="phase === 'done'"
				data-action="export-diagnostics"
				@click="startExport"
			>
				导出诊断包
			</ChButton>
		</div>
	</ChCard>
</template>

<script setup lang="ts">
import { reactive, ref } from "vue";

import { toast } from "@/components";

const items = reactive([
	{
		key: "app",
		label: "DeskLink 日志",
		isChecked: true,
	},

	{
		key: "tailscale",
		label: "Tailscale 网络状态",
		isChecked: true,
	},

	{
		key: "sunshine",
		label: "Sunshine 与 Moonlight 日志",
		isChecked: true,
	},

	{
		key: "system",
		label: "系统与显卡信息",
		isChecked: false,
	},
]);

const phase = ref<"idle" | "running" | "done">("idle");

const percent = ref(0);

/**
 * 模拟打包诊断文件
 */
function startExport(): void {
	if (phase.value === "running") {
		return;
	}

	phase.value = "running";
	percent.value = 0;
	const timer = setInterval(() => {
		percent.value = Math.min(100, percent.value + 14);

		if (percent.value >= 100) {
			clearInterval(timer);
			phase.value = "done";
			toast.success("诊断包已导出到桌面");
		}
	}, 160);
}
</script>

<style scoped>
.diag__lead {
	margin: 0 0 var(--desk-settings-row-pad);
	line-height: 1.6;
}

.diag__options {
	display: grid;
	gap: var(--desk-space-2);
}

.diag__progress {
	display: grid;
	gap: var(--desk-space-2);
	padding-top: var(--desk-settings-row-pad);
}

.diag__actions {
	display: flex;
	justify-content: flex-end;
	gap: var(--desk-space-2);
	margin-top: var(--desk-space-4);
}
</style>
