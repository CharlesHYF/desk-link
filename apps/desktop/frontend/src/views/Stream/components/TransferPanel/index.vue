<!--
串流中的文件传输面板：拖入文件发送，并显示传输进度列表
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="transfer"
	>
		<header
			class="transfer__head"
		>
			<b>
				文件传输
			</b>

			<ChButton
				icon
				size="sm"
				variant="ghost"
				aria-label="关闭文件传输"
				data-action="close-transfer"
				@click="emit('close')"
			>
				<span
					class="transfer__close"
					v-html="ICONS.x"
				>
				</span>
			</ChButton>
		</header>

		<ChUpload
			v-model="uploadFiles"
			type="drag"
			hint="拖到这里发送到对方桌面的'DeskLink 收到的文件'文件夹"
			:request="simulateSend"
		/>

		<div
			class="transfer__list-head"
		>
			<span
				class="desk-faint"
			>
				传输记录
			</span>

			<ChButton
				size="sm"
				variant="ghost"
				data-action="receive-file"
				@click="receiveFile"
			>
				模拟收到文件
			</ChButton>
		</div>

		<TransitionGroup
			name="desk-row"
			tag="div"
			class="transfer__list"
		>
			<div
				v-for="item in transfers"
				:key="item.id"
				class="transfer__item"
			>
				<div
					class="transfer__item-top"
				>
					<span
						class="transfer__dir"
						v-html="item.direction === 'upload' ? ICONS.up : ICONS.down"
					>
					</span>

					<span
						class="transfer__name"
					>
						{{ item.name }}
					</span>

					<span
						class="desk-faint"
					>
						{{ item.sizeText }}
					</span>

					<ChButton
						icon
						size="sm"
						variant="ghost"
						aria-label="移除"
						@click="removeTransfer(item.id)"
					>
						<span
							class="transfer__close"
							v-html="ICONS.x"
						>
						</span>
					</ChButton>
				</div>

				<ChProgress
					:value="item.percent"
					:status="STATUS_TO_PROGRESS[item.status]"
				/>
			</div>
		</TransitionGroup>
	</div>
</template>

<script setup lang="ts">
import { onUnmounted, reactive, ref, toRaw } from "vue";

import { deskData } from "@/store";
import { ICONS } from "@/utils/icons";

import type { TransferItem, UploadFile } from "@/types";

const STATUS_TO_PROGRESS: Record<TransferItem["status"], "" | "success" | "danger"> = {
	running: "",
	done: "success",
	failed: "danger",
};

const PROGRESS_TICK_MS = 180;

const emit = defineEmits<{
	close: [];
}>();

const uploadFiles = ref<UploadFile[]>([]);

const transfers = reactive<TransferItem[]>(structuredClone(toRaw(deskData.transfers)));

let receiveCount = 0;

const progressTimer = setInterval(() => {
	for (const item of transfers) {
		if (item.status !== "running") {
			continue;
		}

		item.percent = Math.min(100, item.percent + 3);

		if (item.percent >= 100) {
			item.status = "done";
		}
	}
}, PROGRESS_TICK_MS);

onUnmounted(() => {
	clearInterval(progressTimer);
});

/**
 * 模拟发送文件，逐步回报进度
 * @param _file 待发送文件
 * @param onProgress 进度回调
 */
function simulateSend(_file: File, onProgress: (percent: number) => void): Promise<void> {
	return new Promise((resolve) => {
		let percent = 0;
		const timer = setInterval(() => {
			percent = Math.min(100, percent + 12);
			onProgress(percent);

			if (percent >= 100) {
				clearInterval(timer);
				resolve();
			}
		}, PROGRESS_TICK_MS);
	});
}

/**
 * 模拟从对方收到一个文件，插入列表顶部
 */
function receiveFile(): void {
	const name = deskData.incomingFileNames[receiveCount % deskData.incomingFileNames.length];
	receiveCount++;
	transfers.unshift({
		id: `recv-${receiveCount}`,
		name,
		sizeText: `${(receiveCount * 3.4).toFixed(1)} MB`,
		percent: 0,
		direction: "download",
		status: "running",
	});
}

/**
 * 从列表移除一条传输
 * @param id 传输编号
 */
function removeTransfer(id: string): void {
	for (const [index, item] of transfers.entries()) {
		if (item.id === id) {
			transfers.splice(index, 1);

			return;
		}
	}
}
</script>

<style scoped>
.transfer {
	display: flex;
	flex-direction: column;
	gap: 12px;
	height: 100%;
	padding: 16px;
	box-sizing: border-box;
	overflow-y: auto;
}

.transfer__head,
.transfer__list-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
}

.transfer__close,
.transfer__dir {
	display: flex;
}

.transfer__close :deep(svg),
.transfer__dir :deep(svg) {
	width: 14px;
	height: 14px;
}

.transfer__dir {
	color: var(--ch-primary);
}

.transfer__list {
	position: relative;
	display: grid;
	gap: 10px;
}

.transfer__item {
	display: grid;
	gap: 6px;
	padding: 10px 12px;
	border: 1px solid var(--ch-border);
	border-radius: var(--ch-radius-sm);
	background: var(--ch-surface);
}

.transfer__item-top {
	display: flex;
	align-items: center;
	gap: 8px;
}

.transfer__name {
	flex: 1;
	min-width: 0;
	overflow: hidden;
	white-space: nowrap;
	text-overflow: ellipsis;
}
</style>
