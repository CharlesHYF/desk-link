<!--
逐项展示屏幕录制与辅助功能权限状态，缺失时提供去授权按钮与系统设置勾选提示
创建日期：2026-12-08
修改日期：2026-12-08
-->
<template>
	<div
		class="perm-list"
	>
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
						v-if="permission.state === 'missing'"
						class="desk-faint"
						:data-testid="`entry-hint-${permission.key}`"
					>
						在系统设置的列表中勾选"{{ setupState.permissionStatus.settingsEntryName }}"
					</span>
				</div>

				<ChTag
					:type="permission.state === 'missing' ? 'warning' : 'success'"
					:data-testid="`status-${permission.key}`"
				>
					{{ PERMISSION_STATUS_TEXT[permission.state] }}
				</ChTag>

				<ChButton
					size="sm"
					variant="secondary"
					:disabled="permission.state !== 'missing'"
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
import { computed } from "vue";

import { openPermissionSettings, setupState } from "@/store";
import { ICONS } from "@/utils/icons";

import type { PermissionKind, PermissionState } from "@/types";

interface PermissionItem {
	key: string;
	kind: PermissionKind;
	title: string;
	desc: string;
	icon: string;
	state: PermissionState;
}

const PERMISSION_STATUS_TEXT: Record<PermissionState, string> = {
	missing: "未授权",
	granted: "已授权",
	"not-required": "无需授权",
};

const permissionItems = computed<PermissionItem[]>(() => [
	{
		key: "screen",
		kind: "screen-recording",
		title: "屏幕录制",
		desc: "让远端看到本机画面",
		icon: ICONS.monitor,
		state: setupState.permissionStatus.screenRecording,
	},

	{
		key: "accessibility",
		kind: "accessibility",
		title: "辅助功能",
		desc: "让远端的键盘和鼠标操作生效",
		icon: ICONS.sliders,
		state: setupState.permissionStatus.accessibility,
	},
]);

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
