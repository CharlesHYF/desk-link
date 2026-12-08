<!--
串流中的文件传输面板：选择或拖入文件发送到对方，并显示传输进度、取消与结果
创建日期：2026-12-04
修改日期：2026-12-08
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

		<div
			class="transfer__drop"
			data-testid="transfer-drop"
			data-file-drop-target
		>
			<span
				class="transfer__drop-hint"
			>
				拖到这里发送到对方的 下载/DeskLink 文件夹
			</span>

			<div
				class="transfer__drop-actions"
			>
				<ChButton
					size="sm"
					variant="secondary"
					data-action="send-files"
					:disabled="isSendDisabled"
					@click="sendPicked(false)"
				>
					发送文件
				</ChButton>

				<ChButton
					size="sm"
					variant="secondary"
					data-action="send-folder"
					:disabled="isSendDisabled"
					@click="sendPicked(true)"
				>
					发送文件夹
				</ChButton>
			</div>
		</div>

		<span
			v-if="prototypeState.streamLinkMode === 'relay'"
			class="transfer__relay desk-faint"
			data-testid="transfer-relay-hint"
		>
			当前为中继连接，传输速度可能较慢
		</span>

		<div
			class="transfer__list-head"
		>
			<span
				class="desk-faint"
			>
				传输记录
			</span>
		</div>

		<TransitionGroup
			name="desk-row"
			tag="div"
			class="transfer__list"
		>
			<div
				v-for="group in batchGroups"
				:key="group.batch.transferId"
				class="transfer__batch"
				data-testid="transfer-batch"
			>
				<div
					class="transfer__batch-head"
				>
					<ChTag
						:type="BATCH_TAG_TYPE[group.batch.status]"
					>
						{{ BATCH_STATUS_TEXT[group.batch.status] }}
					</ChTag>

					<span
						class="desk-faint"
					>
						共 {{ group.batch.fileCount }} 个文件
					</span>

					<ChButton
						v-if="group.batch.status === 'running'"
						class="transfer__cancel"
						size="sm"
						variant="ghost"
						data-action="cancel-transfer"
						@click="cancelBatch(group.batch.transferId)"
					>
						取消
					</ChButton>
				</div>

				<span
					v-if="group.batch.message !== ''"
					class="transfer__message"
					data-testid="transfer-batch-message"
				>
					{{ group.batch.message }}
				</span>

				<div
					v-for="row in group.rows"
					:key="row.fileId"
					class="transfer__item"
					data-testid="transfer-item"
				>
					<div
						class="transfer__item-top"
					>
						<span
							class="transfer__name"
						>
							{{ row.name }}
						</span>

						<span
							class="desk-faint"
						>
							{{ formatBytes(row.sizeBytes) }}
						</span>

						<span
							class="transfer__status"
							:class="{
								'is-failed': row.status === 'failed',
							}"
						>
							{{ ROW_STATUS_TEXT[row.status] }}
						</span>
					</div>

					<ChProgress
						:value="row.percent"
						:status="ROW_PROGRESS_STATUS[row.status]"
					/>

					<div
						v-if="row.status === 'running'"
						class="transfer__item-meta desk-faint"
					>
						<span>
							{{ row.percent }}%
						</span>

						<span>
							{{ formatSpeed(row.bytesPerSecond) }}
						</span>

						<span>
							剩余 {{ formatRemainingTime(row.remainingSeconds) }}
						</span>
					</div>

					<span
						v-if="row.message !== ''"
						class="transfer__message"
					>
						{{ row.message }}
					</span>
				</div>

				<span
					v-if="group.hiddenCount > 0"
					class="transfer__more desk-faint"
				>
					另有 {{ group.hiddenCount }} 个文件未显示
				</span>
			</div>
		</TransitionGroup>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { toast } from "@/components";
import { TRANSFER_VISIBLE_FILE_LIMIT } from "@/constants";
import { cancelTransfer, deskData, deskTransferBatches, pickFilesToSend, prototypeState, sendFiles } from "@/store";
import { ICONS } from "@/utils/icons";
import { formatBytes, formatRemainingTime, formatSpeed } from "@/utils/transfer";

import type { TransferBatch, TransferBatchStatus, TransferItem, TransferStatus } from "@/types";

interface TransferGroup {
	batch: TransferBatch;
	rows: TransferItem[];
	hiddenCount: number;
}

const BATCH_STATUS_TEXT: Record<TransferBatchStatus, string> = {
	running: "传输中",
	done: "已完成",
	cancelled: "已取消",
	failed: "失败",
	rejected: "已拒绝",
};

const BATCH_TAG_TYPE: Record<TransferBatchStatus, "default" | "primary" | "success" | "warning" | "danger"> = {
	running: "primary",
	done: "success",
	cancelled: "warning",
	failed: "danger",
	rejected: "danger",
};

const ROW_STATUS_TEXT: Record<TransferStatus, string> = {
	queued: "等待中",
	running: "传输中",
	done: "已完成",
	failed: "失败",
	cancelled: "已取消",
};

const ROW_PROGRESS_STATUS: Record<TransferStatus, "" | "success" | "warning" | "danger"> = {
	queued: "",
	running: "",
	done: "success",
	failed: "danger",
	cancelled: "warning",
};

const props = defineProps<{
	deviceId: string;
}>();

const emit = defineEmits<{
	close: [];
}>();

const isPicking = ref(false);

const hasRunningBatch = computed(() => {
	for (const batch of deskTransferBatches) {
		if (batch.status === "running") {
			return true;
		}
	}

	return false;
});

const isSendDisabled = computed(() => isPicking.value || hasRunningBatch.value);

/**
 * 按进行中、失败或取消、排队、已完成的优先级挑选不超过显示上限的文件行，并按批内原始顺序输出
 * @param rows 同一批次的全部文件行
 */
function selectVisibleRows(rows: TransferItem[]): TransferItem[] {
	if (rows.length <= TRANSFER_VISIBLE_FILE_LIMIT) {
		return rows;
	}

	const runningIndexes: number[] = [];
	const abnormalIndexes: number[] = [];
	const queuedIndexes: number[] = [];
	const doneIndexes: number[] = [];

	for (let rowIndex = 0; rowIndex < rows.length; rowIndex++) {
		const status = rows[rowIndex].status;

		if (status === "running") {
			runningIndexes.push(rowIndex);
		} else if (status === "failed" || status === "cancelled") {
			abnormalIndexes.push(rowIndex);
		} else if (status === "queued") {
			queuedIndexes.push(rowIndex);
		} else {
			doneIndexes.push(rowIndex);
		}
	}

	const selectedIndexes: number[] = [];
	const priorityGroups = [
		runningIndexes,
		abnormalIndexes,
		queuedIndexes,
		doneIndexes,
	];

	for (const groupIndexes of priorityGroups) {
		for (const rowIndex of groupIndexes) {
			if (selectedIndexes.length >= TRANSFER_VISIBLE_FILE_LIMIT) {
				break;
			}

			selectedIndexes.push(rowIndex);
		}
	}

	selectedIndexes.sort((first, second) => first - second);

	const visibleRows: TransferItem[] = [];

	for (const rowIndex of selectedIndexes) {
		visibleRows.push(rows[rowIndex]);
	}

	return visibleRows;
}

const batchGroups = computed<TransferGroup[]>(() => {
	const rowsByTransferId = new Map<string, TransferItem[]>();

	for (const row of deskData.transfers) {
		const rows = rowsByTransferId.get(row.transferId);

		if (rows === undefined) {
			rowsByTransferId.set(row.transferId, [row]);
		} else {
			rows.push(row);
		}
	}

	const groups: TransferGroup[] = [];

	for (const batch of deskTransferBatches) {
		const rows = rowsByTransferId.get(batch.transferId) ?? [];
		const visibleRows = selectVisibleRows(rows);

		groups.push({
			batch,
			rows: visibleRows,
			hiddenCount: Math.max(0, rows.length - visibleRows.length),
		});
	}

	return groups;
});

/**
 * 取出错误的可读文案
 * @param error 捕获到的错误
 */
function getErrorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}

/**
 * 弹出系统对话框选择文件或文件夹并发送给当前设备，用户取消选择时不发送
 * @param isDirectory 为 true 时选择文件夹
 */
async function sendPicked(isDirectory: boolean): Promise<void> {
	if (isSendDisabled.value) {
		return;
	}

	isPicking.value = true;

	try {
		const paths = await pickFilesToSend(isDirectory);

		if (paths.length === 0) {
			return;
		}

		await sendFiles(props.deviceId, paths);
	} catch (error) {
		toast.error(`发送失败：${getErrorMessage(error)}`);
	} finally {
		isPicking.value = false;
	}
}

/**
 * 取消一整批传输，取消失败时提示原因
 * @param transferId 批次编号
 */
async function cancelBatch(transferId: string): Promise<void> {
	try {
		await cancelTransfer(transferId);
	} catch (error) {
		toast.error(`取消失败：${getErrorMessage(error)}`);
	}
}
</script>
