<!--
新版本提示弹窗，展示组件版本与更新内容，串流中推迟安装
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<ChModal
		v-model="prototypeState.isUpdateDialogOpen"
		title="发现新版本 DeskLink 1.0.1"
		width="480px"
	>
		<div
			class="update"
		>
			<ul
				class="update__notes"
			>
				<li
					v-for="note in deskData.releaseNotes"
					:key="note"
				>
					{{ note }}
				</li>
			</ul>

			<ChAlert
				v-if="isStreaming"
				type="warning"
				title="正在串流"
			>
				安装更新需要重启串流服务，可以选择断开后再安装。
			</ChAlert>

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
						class="desk-expand__content update__progress"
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
								class="desk-faint"
							>
								{{ phase === "done" ? "下载完成，重启 DeskLink 后生效" : "正在下载更新包…" }}
							</span>
						</Transition>
					</div>
				</div>
			</div>
		</div>

		<template
			#footer
		>
			<ChButton
				variant="ghost"
				@click="postpone"
			>
				{{ isStreaming ? "断开后安装" : "稍后" }}
			</ChButton>

			<ChButton
				:loading="phase === 'downloading'"
				:success="phase === 'done'"
				@click="startUpdate"
			>
				{{ phase === "done" ? "重启并安装" : "立即更新" }}
			</ChButton>
		</template>
	</ChModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute } from "vue-router";

import { toast } from "@/components";
import { deskData, prototypeState } from "@/store";

const route = useRoute();

const phase = ref<"idle" | "downloading" | "done">("idle");

const percent = ref(0);

let timer: ReturnType<typeof setInterval> | null = null;

const isStreaming = computed(() => route.name === "stream");

watch(() => prototypeState.isUpdateDialogOpen, (isOpen) => {
	if (isOpen) {
		return;
	}

	stopTimer();
	phase.value = "idle";
	percent.value = 0;
});

/**
 * 停止模拟下载计时器
 */
function stopTimer(): void {
	if (timer) {
		clearInterval(timer);
		timer = null;
	}
}

/**
 * 推迟安装
 */
function postpone(): void {
	prototypeState.isUpdateDialogOpen = false;
	toast.info(isStreaming.value ? "将在串流结束后安装更新" : "已推迟，可在 设置 > 更新 中随时安装");
}

/**
 * 开始模拟下载，完成后变为重启按钮
 */
function startUpdate(): void {
	if (phase.value === "done") {
		prototypeState.isUpdateDialogOpen = false;
		toast.success("DeskLink 已更新到 1.0.1");

		return;
	}

	if (phase.value === "downloading") {
		return;
	}

	phase.value = "downloading";
	percent.value = 0;
	timer = setInterval(() => {
		percent.value = Math.min(100, percent.value + 9);

		if (percent.value >= 100) {
			stopTimer();
			phase.value = "done";
		}
	}, 160);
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
