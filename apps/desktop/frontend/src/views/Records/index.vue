<!--
连接记录页：按方向与结果筛选本机的连接记录，并支持清空
创建日期：2026-12-08
修改日期：2026-12-08
-->
<template>
	<div
		class="records"
	>
		<header
			class="records__head"
		>
			<div>
				<h2
					class="records__title"
				>
					连接记录
				</h2>

				<p
					class="desk-muted records__lead"
				>
					记录本机控制其他设备与被其他设备控制的每次连接申请，不含连接码与密码。
				</p>
			</div>

			<ChButton
				variant="secondary"
				:disabled="recordsState.records.length === 0"
				data-action="clear-records"
				@click="isClearOpen = true"
			>
				清空记录
			</ChButton>
		</header>

		<div
			class="records__filters"
		>
			<ChSelect
				v-model="directionFilter"
				class="records__select"
				:options="RECORD_DIRECTION_OPTIONS"
				data-testid="filter-direction"
			/>

			<ChSelect
				v-model="resultFilter"
				class="records__select"
				:options="RECORD_RESULT_OPTIONS"
				data-testid="filter-result"
			/>
		</div>

		<DeskStatePane
			:state="paneState"
			:skeleton-count="3"
			empty-title="暂无连接记录"
			empty-description="本机连接其他设备或被其他设备连接后会记录在这里"
			error-title="连接记录读取失败"
			:error-description="recordsState.errorMessage"
			@retry="loadRecords"
		>
			<div
				class="records__scroll"
			>
				<table
					class="records__table"
					data-testid="records-table"
				>
					<thead>
						<tr>
							<th>
								时间
							</th>

							<th>
								方向
							</th>

							<th>
								对端
							</th>

							<th>
								方式
							</th>

							<th>
								链路
							</th>

							<th>
								时长
							</th>

							<th>
								结果
							</th>

							<th>
								断开原因
							</th>
						</tr>
					</thead>

					<tbody>
						<tr
							v-for="record in recordsState.records"
							:key="record.recordId"
							data-testid="record-row"
						>
							<td
								class="desk-mono"
								data-field="startedAt"
							>
								{{ formatStartedAt(record.startedAt) }}
							</td>

							<td
								data-field="direction"
							>
								{{ CONNECTION_DIRECTION_TEXT[record.direction] }}
							</td>

							<td
								data-field="peerName"
							>
								{{ record.peerName }}
							</td>

							<td
								data-field="method"
							>
								{{ CONNECTION_METHOD_TEXT[record.method] }}
							</td>

							<td
								data-field="link"
							>
								{{ formatLink(record) }}
							</td>

							<td
								data-field="duration"
							>
								{{ formatDuration(record) }}
							</td>

							<td
								data-field="result"
							>
								<ChTag
									:type="record.result === 'success' ? 'success' : 'danger'"
								>
									{{ CONNECTION_RESULT_TEXT[record.result] }}
								</ChTag>
							</td>

							<td
								data-field="endReason"
							>
								{{ CONNECTION_END_REASON_TEXT[record.endReason] }}
							</td>
						</tr>
					</tbody>
				</table>
			</div>
		</DeskStatePane>

		<ChModal
			v-model="isClearOpen"
			title="清空连接记录"
			width="420px"
		>
			<p
				class="records__confirm"
			>
				将删除全部连接记录，此操作不能撤销。
			</p>

			<template
				#footer
			>
				<ChButton
					variant="secondary"
					data-action="cancel-clear-records"
					@click="isClearOpen = false"
				>
					取消
				</ChButton>

				<ChButton
					variant="danger"
					:loading="isClearing"
					data-action="confirm-clear-records"
					@click="clearRecords"
				>
					确认清空
				</ChButton>
			</template>
		</ChModal>
	</div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { toast } from "@/components";
import {
	CONNECTION_DIRECTION_TEXT,
	CONNECTION_END_REASON_TEXT,
	CONNECTION_LINK_TEXT,
	CONNECTION_METHOD_TEXT,
	CONNECTION_RESULT_TEXT,
	RECORD_DIRECTION_OPTIONS,
	RECORD_RESULT_OPTIONS,
} from "@/constants";
import { clearConnectionRecords, loadConnectionRecords, recordsState } from "@/store";
import { padNumber } from "@/utils/date";

import type { ConnectionDirection, ConnectionRecordRespVO, ConnectionResult, ViewState } from "@/types";

const MS_PER_SECOND = 1000;

const SECONDS_PER_MINUTE = 60;

const MINUTES_PER_HOUR = 60;

const directionFilter = ref<ConnectionDirection | "all">("all");

const resultFilter = ref<ConnectionResult | "all">("all");

const isClearOpen = ref(false);

const isClearing = ref(false);

const paneState = computed<ViewState>(() => {
	if (recordsState.errorMessage !== "" && recordsState.records.length === 0) {
		return "error";
	}

	if (recordsState.isLoading && recordsState.records.length === 0) {
		return "loading";
	}

	return recordsState.records.length === 0 ? "empty" : "success";
});

watch([directionFilter, resultFilter], () => {
	void loadRecords();
}, {
	immediate: true,
});

/**
 * 按当前方向与结果筛选重新读取连接记录
 */
async function loadRecords(): Promise<void> {
	await loadConnectionRecords({
		direction: directionFilter.value,
		result: resultFilter.value,
	});
}

/**
 * 把开始时间格式化为精确到秒的本地时间
 * @param startedAt 开始时间，Unix 毫秒
 */
function formatStartedAt(startedAt: number): string {
	const date = new Date(startedAt);
	const datePart = `${date.getFullYear()}-${padNumber(date.getMonth() + 1)}-${padNumber(date.getDate())}`;
	const timePart = `${padNumber(date.getHours())}:${padNumber(date.getMinutes())}:${padNumber(date.getSeconds())}`;

	return `${datePart} ${timePart}`;
}

/**
 * 格式化链路：中继带区域名，其余只显示链路类型
 * @param record 连接记录
 */
function formatLink(record: ConnectionRecordRespVO): string {
	const linkText = CONNECTION_LINK_TEXT[record.linkKind];

	if (record.linkKind === "relay" && record.regionName !== "") {
		return `${linkText} · ${record.regionName}`;
	}

	return linkText;
}

/**
 * 格式化时长：失败的记录为空，进行中显示"进行中"，其余按小时、分钟、秒显示
 * @param record 连接记录
 */
function formatDuration(record: ConnectionRecordRespVO): string {
	if (record.result !== "success") {
		return "";
	}

	if (record.isInProgress) {
		return "进行中";
	}

	const totalSeconds = Math.round(record.durationMs / MS_PER_SECOND);
	const totalMinutes = Math.floor(totalSeconds / SECONDS_PER_MINUTE);
	const hours = Math.floor(totalMinutes / MINUTES_PER_HOUR);
	const minutes = totalMinutes % MINUTES_PER_HOUR;

	if (hours > 0) {
		return `${hours} 小时 ${minutes} 分`;
	}

	if (totalMinutes > 0) {
		return `${totalMinutes} 分 ${totalSeconds % SECONDS_PER_MINUTE} 秒`;
	}

	return `${totalSeconds} 秒`;
}

/**
 * 二次确认后清空全部连接记录，失败时提示错误原文
 */
async function clearRecords(): Promise<void> {
	if (isClearing.value) {
		return;
	}

	isClearing.value = true;

	try {
		await clearConnectionRecords();
		isClearOpen.value = false;
		toast.success("已清空连接记录");
	} catch (error) {
		toast.error(error instanceof Error ? error.message : String(error));
	} finally {
		isClearing.value = false;
	}
}
</script>

<style scoped>
.records {
	display: grid;
	align-content: start;
	gap: var(--desk-space-4);
	padding: var(--desk-space-8) var(--desk-space-7) var(--desk-space-7);
}

.records__head {
	display: flex;
	align-items: flex-start;
	justify-content: space-between;
	gap: var(--desk-space-4);
}

.records__title {
	margin: 0 0 6px;
	font-size: 20px;
}

.records__lead {
	margin: 0;
	line-height: 1.6;
}

.records__filters {
	display: flex;
	gap: var(--desk-space-3);
}

.records__select {
	width: 180px;
}

.records__scroll {
	overflow-x: auto;
}

.records__table {
	width: 100%;
	border-collapse: collapse;
	font-size: 13px;
}

.records__table th,
.records__table td {
	padding: 10px 12px;
	border-bottom: 1px solid var(--ch-border);
	text-align: left;
	white-space: nowrap;
}

.records__table th {
	color: var(--ch-text-2);
	font-weight: 500;
}

.records__confirm {
	margin: 0;
	line-height: 1.6;
}
</style>
