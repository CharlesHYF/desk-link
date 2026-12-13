<!--
展示 Sunshine 录屏与键鼠控制权限及可用操作
创建日期：2026-12-08
修改日期：2026-12-13
-->
<template>
	<div
		class="perm-list"
	>
		<ChAlert
			v-if="checkMessage"
			type="warning"
			:title="checkMessage"
		/>

		<ChButton
			v-if="isStartAvailable"
			variant="secondary"
			:disabled="setupState.isPermissionActionPending"
			data-action="start-permission-check"
			@click="updatePermissionCheck('start')"
		>
			开始权限检查
		</ChButton>

		<ChButton
			v-if="setupState.permissionStatus.isRestartRequired || hasMissingPermission"
			variant="secondary"
			:disabled="setupState.isPermissionActionPending"
			data-action="restart-for-permissions"
			@click="recheckPermissions"
		>
			{{ restartText }}
		</ChButton>

		<ChAlert
			v-if="isStaleGrantHintVisible"
			type="info"
			title="系统设置里已打开仍显示未授权"
			data-testid="stale-grant-hint"
		>
			Sunshine 更新后系统会保留旧的授权条目，但它已失效。请在系统设置的列表中选中"Sunshine"，点"-"删除后，再点"去授权"重新添加。
		</ChAlert>

		<ChCard
			v-for="permission in permissionItems"
			:key="permission.key"
			:reveal="false"
		>
			<div
				class="perm-list__item"
			>
				<span
					class="perm-list__icon"
					v-html="permission.icon"
				>
				</span>

				<div
					class="perm-list__text"
				>
					<b>
						{{ permission.title }}
					</b>

					<span
						class="desk-faint"
					>
						{{ permission.desc }}
					</span>

					<span
						v-if="permission.canRequest"
						class="desk-faint"
						:data-testid="`entry-hint-${permission.key}`"
					>
						在系统设置中勾选"{{ permission.settingsEntryName }}"
					</span>
				</div>

				<ChTag
					:type="permission.tagType"
					:data-testid="`status-${permission.key}`"
				>
					{{ PERMISSION_STATUS_TEXT[permission.state] }}
				</ChTag>

				<ChButton
					size="sm"
					variant="secondary"
					:disabled="!permission.canRequest || setupState.isPermissionActionPending"
					:data-action="`grant-${permission.key}`"
					@click="grantPermission(permission.kind)"
				>
					去授权
				</ChButton>
			</div>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { hasMissingPermission, openPermissionSettings, setupState, updatePermissionCheck } from "@/store";
import { ICONS } from "@/utils/icons";

import type { PermissionCheckState, PermissionItemRespVO, PermissionKind, PermissionState } from "@/types";

interface PermissionItem {
	key: string;
	kind: PermissionKind;
	title: string;
	desc: string;
	icon: string;
	state: PermissionState;
	settingsEntryName: string;
	canRequest: boolean;
	tagType: "warning" | "success" | "info";
}

const PERMISSION_STATUS_TEXT: Record<PermissionState, string> = {
	missing: "未授权",
	granted: "已授权",
	"not-required": "无需授权",
	"not-determined": "尚未申请",
	unknown: "未确认",
};

const CHECK_MESSAGES: Partial<Record<PermissionCheckState, string>> = {
	"not-installed": "需要安装包含 Sunshine 的 DeskLink。",
	"no-gui-session": "请登录部署时登记的 macOS 用户后再检查。",
	idle: "被控已关闭。可临时启动 Sunshine 检查权限。",
	expired: "临时权限检查已结束。可重新开始检查。",
	"unsupported-api": "现有服务无法读取 Sunshine 权限，请更新 DeskLink 和内置 Sunshine。",
	unavailable: "暂时无法确认 Sunshine 权限。",
};

// 运行中的 Sunshine 读不到之后授予的权限，已在系统设置授权时需重启后复查
const restartText = computed(() => (setupState.permissionStatus.isRestartRequired ? "重启 Sunshine 并复查" : "已在系统设置授权，重新检查"));

// 用户点过重新检查但仍未授权时才提示，避免首次进入就提示删除条目
const isRecheckedStillMissing = ref(false);
const isStaleGrantHintVisible = computed(() => isRecheckedStillMissing.value && hasMissingPermission.value);

const checkMessage = computed(() => CHECK_MESSAGES[setupState.permissionStatus.checkStatus]);
const isStartAvailable = computed(() => ["idle", "expired", "unavailable"].includes(setupState.permissionStatus.checkStatus));

const permissionItems = computed<PermissionItem[]>(() => [
	{
		...buildPermissionItem(setupState.permissionStatus.screenRecording),
		key: "screen",
		kind: "screen-recording",
		title: "屏幕录制",
		desc: "让远端看到本机画面",
		icon: ICONS.monitor,
	},

	{
		...buildPermissionItem(setupState.permissionStatus.input),
		key: "input",
		kind: "input",
		title: "键鼠控制",
		desc: "让远端的键盘和鼠标操作生效",
		icon: ICONS.sliders,
	},
]);

function buildPermissionItem(item: PermissionItemRespVO): Pick<PermissionItem, "state" | "settingsEntryName" | "canRequest" | "tagType"> {
	const isMissing = item.status === "missing" || item.status === "not-determined";
	let tagType: PermissionItem["tagType"] = "info";

	if (isMissing) {
		tagType = "warning";
	} else if (item.status === "granted") {
		tagType = "success";
	}

	return {
		state: item.status,
		settingsEntryName: item.settingsEntryName,
		canRequest: item.isRequired && item.isVerifiable && item.isRequestable && isMissing,
		tagType,
	};
}

/**
 * 重启 Sunshine 复查权限，复查完成后记录是否仍有未授权项
 */
async function recheckPermissions(): Promise<void> {
	await updatePermissionCheck("restart");
	isRecheckedStillMissing.value = hasMissingPermission.value && setupState.permissionError === "";
}

/**
 * 打开系统设置中对应权限的页面，失败原因由 setupState.permissionError 呈现
 * @param kind 权限类型
 */
function grantPermission(kind: PermissionKind): void {
	void openPermissionSettings(kind);
}
</script>

<style scoped>
.perm-list {
	display: grid;
	gap: 12px;
}

.perm-list__item {
	display: flex;
	align-items: center;
	gap: 12px;
}

.perm-list__icon {
	display: flex;
	color: var(--ch-primary);
}

.perm-list__icon :deep(svg) {
	width: 22px;
	height: 22px;
}

.perm-list__text {
	flex: 1;
	display: grid;
	gap: 2px;
}
</style>
