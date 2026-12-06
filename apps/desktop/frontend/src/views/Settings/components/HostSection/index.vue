<!--
被控设置：允许控制、确认方式、固定密码与连接记录
创建日期：2026-12-04
修改日期：2026-12-07
-->
<template>
	<div
		class="host"
	>
		<ChCard
			:reveal="false"
		>
			<SettingRow
				title="允许本机被远程控制"
				desc="关闭后同账号设备和连接码都无法连接本机"
			>
				<ChSwitch
					:model-value="prototypeState.isAllowRemote"
					data-testid="host-allow-remote"
					@update:model-value="changeAllowRemote"
				/>
			</SettingRow>

			<div
				class="desk-expand"
				:class="{
					'is-open': prototypeState.isAllowRemote,
				}"
			>
				<div
					class="desk-expand__inner"
				>
					<div
						class="desk-expand__content"
					>
						<SettingRow
							title="同账号设备连接时"
						>
							<ChRadioGroup
								v-model="sameAccountMode"
								:options="SAME_ACCOUNT_OPTIONS"
								direction="horizontal"
							/>
						</SettingRow>

						<SettingRow
							title="固定密码"
							:desc="prototypeState.hasFixedPassword ? '已设置，其他人可用 IP + 固定密码长期连接' : '未设置，请在首页本机卡片中设置'"
						>
							<ChButton
								v-if="prototypeState.hasFixedPassword"
								size="sm"
								variant="secondary"
								data-action="clear-password"
								@click="clearPassword"
							>
								清除
							</ChButton>
						</SettingRow>

						<SettingRow
							title="临时连接码连接需要本机确认"
							desc="开启后，有人用临时连接码连接时需要在本机点击允许，30 秒无响应按拒绝处理；固定密码连接不弹确认"
						>
							<ChSwitch
								:model-value="prototypeState.isConfirmRequired"
								data-testid="confirm-required"
								@change="changeConfirmRequired"
							/>
						</SettingRow>
					</div>
				</div>
			</div>
		</ChCard>

		<ChCard
			title="连接记录"
			:reveal="false"
		>
			<template
				#extra
			>
				<ChButton
					v-if="records.length > 0"
					size="sm"
					variant="ghost"
					data-action="clear-records"
					@click="records.splice(0, records.length)"
				>
					清空
				</ChButton>
			</template>

			<DeskStatePane
				empty-title="暂无连接记录"
				empty-description="其他设备连接本机后会记录在这里"
				:skeleton-count="2"
			>
				<TransitionGroup
					v-if="records.length > 0"
					name="desk-row"
					tag="div"
					class="host__records"
				>
					<div
						v-for="record in records"
						:key="record.id"
						class="host__record"
					>
						<span
							class="desk-pulse-dot is-off"
							:class="{
								'is-danger': !record.isSuccess,
							}"
						>
						</span>

						<div
							class="host__record-text"
						>
							<b>
								{{ record.peerName }}
							</b>

							<span
								class="desk-faint"
							>
								{{ record.peerIp }} · {{ record.method }}
							</span>
						</div>

						<span
							class="desk-faint"
						>
							{{ record.startedAt }}
						</span>

						<ChTag
							:type="record.isSuccess ? 'default' : 'danger'"
						>
							{{ record.isSuccess ? record.durationText : "已拒绝" }}
						</ChTag>

						<ChButton
							icon
							size="sm"
							variant="ghost"
							aria-label="删除记录"
							@click="removeRecord(record.id)"
						>
							<span
								class="host__remove"
								v-html="ICONS.x"
							>
							</span>
						</ChButton>
					</div>
				</TransitionGroup>

				<ChEmpty
					v-else
					title="记录已清空"
				/>
			</DeskStatePane>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import { reactive, ref, toRaw } from "vue";

import { toast } from "@/components";
import { clearFixedPassword, deskData, prototypeState, saveConfirmRequired, setRemoteControlAllowed } from "@/store";
import { ICONS } from "@/utils/icons";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

import type { ConnectionRecord, OptionValue } from "@/types";

const SAME_ACCOUNT_OPTIONS = [
	{
		label: "直接连接",
		value: "direct",
	},

	{
		label: "需要本机确认",
		value: "confirm",
	},
];

const sameAccountMode = ref<OptionValue>("direct");

const records = reactive<ConnectionRecord[]>(structuredClone(toRaw(deskData.connectionRecords)));

/**
 * 保存允许被控开关，失败时由 store 回滚开关并在此提示原因
 * @param isAllowed 是否允许
 */
async function changeAllowRemote(isAllowed: boolean): Promise<void> {
	try {
		await setRemoteControlAllowed(isAllowed);
	} catch (error) {
		const reason = error instanceof Error ? error.message : String(error);

		toast.error(`设置失败：${reason}`);

		return;
	}

	if (isAllowed) {
		toast.success("已允许本机被远程控制");
	} else {
		toast.info("已关闭被控，其他设备将无法连接本机");
	}
}

/**
 * 清除固定密码
 */
async function clearPassword(): Promise<void> {
	try {
		await clearFixedPassword();
		toast.success("固定密码已清除");
	} catch (error) {
		toast.error(error instanceof Error ? error.message : "清除固定密码失败");
	}
}

/**
 * 保存临时连接码连接是否需要本机确认
 * @param isRequired 是否需要确认
 */
async function changeConfirmRequired(isRequired: boolean): Promise<void> {
	try {
		await saveConfirmRequired(isRequired);
	} catch (error) {
		toast.error(error instanceof Error ? error.message : "保存设置失败");
	}
}

/**
 * 删除一条连接记录
 * @param id 记录编号
 */
function removeRecord(id: string): void {
	for (const [index, record] of records.entries()) {
		if (record.id === id) {
			records.splice(index, 1);

			return;
		}
	}
}
</script>

<style scoped>
.host {
	display: grid;
	gap: var(--desk-space-4);
}

.host__records {
	position: relative;
	display: grid;
}

.host__record {
	display: flex;
	align-items: center;
	gap: var(--desk-space-3);
	padding: var(--desk-settings-row-pad) 0;
	border-top: 1px solid var(--ch-border);
	background: var(--ch-surface);
}

.host__record:first-child {
	padding-top: 0;
	border-top: 0;
}

.host__record:last-child {
	padding-bottom: 0;
}

.host__record-text {
	flex: 1;
	display: grid;
	gap: var(--desk-space-1);
}

.host__remove {
	display: flex;
}

.host__remove :deep(svg) {
	width: 12px;
	height: 12px;
}
</style>
