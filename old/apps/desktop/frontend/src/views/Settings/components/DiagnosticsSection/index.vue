<!--
诊断导出：导出固定内容的诊断压缩包并显示保存路径
创建日期：2026-12-04
修改日期：2026-12-08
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
						:value="phase === 'done' ? 100 : 0"
						:indeterminate="phase === 'running'"
						:status="phase === 'done' ? 'success' : ''"
						:show-text="false"
					/>

					<Transition
						name="desk-swap"
						mode="out-in"
					>
						<span
							:key="phase"
							class="desk-faint desk-mono"
							data-testid="diagnostics-status"
						>
							{{ phase === "done" ? exportedPath : "正在导出诊断包…" }}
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
				data-action="finish-diagnostics"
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
import { ref } from "vue";

import { toast } from "@/components";
import { exportDiagnostics } from "@/store";

const phase = ref<"idle" | "running" | "done">("idle");

const exportedPath = ref("");

/**
 * 导出诊断包：成功时显示实际保存路径，用户取消时回到空闲且不提示，失败时提示错误原文
 */
async function startExport(): Promise<void> {
	if (phase.value === "running") {
		return;
	}

	phase.value = "running";

	try {
		const result = await exportDiagnostics();

		if (result.isCancelled) {
			phase.value = "idle";

			return;
		}

		exportedPath.value = result.filePath;
		phase.value = "done";
		toast.success("诊断包已导出");
	} catch (error) {
		phase.value = "idle";
		toast.error(error instanceof Error ? error.message : String(error));
	}
}
</script>

<style scoped>
.diag__lead {
	margin: 0 0 var(--desk-settings-row-pad);
	line-height: 1.6;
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
