<!--
更新设置：检查更新、组件版本与串流中推迟安装
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="update-section"
	>
		<ChCard
			:reveal="false"
		>
			<div
				class="update-section__check"
			>
				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<div
						:key="checkPhase"
						class="update-section__status"
					>
						<b>
							{{ CHECK_TEXT[checkPhase].title }}
						</b>

						<span
							class="desk-faint"
						>
							{{ CHECK_TEXT[checkPhase].desc }}
						</span>
					</div>
				</Transition>

				<ChButton
					v-if="checkPhase === 'available'"
					data-action="open-update"
					@click="prototypeState.isUpdateDialogOpen = true"
				>
					查看更新
				</ChButton>

				<ChButton
					v-else
					variant="secondary"
					:loading="checkPhase === 'checking'"
					data-action="check-update"
					@click="checkUpdate"
				>
					检查更新
				</ChButton>
			</div>
		</ChCard>

		<ChCard
			title="组件版本"
			subtitle="均随安装包离线内置，一起更新"
			:reveal="false"
		>
			<div
				v-for="component in deskData.componentVersions"
				:key="component.name"
				class="update-section__row"
			>
				<span
					class="update-section__name"
				>
					{{ component.name }}
				</span>

				<span
					class="desk-mono desk-faint"
				>
					{{ component.current }}
				</span>

				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<ChTag
						:key="`${component.name}-${checkPhase}`"
						:type="hasUpdate(component.current, component.latest) ? 'primary' : 'success'"
					>
						{{ hasUpdate(component.current, component.latest) ? `可更新到 ${component.latest}` : "已是最新" }}
					</ChTag>
				</Transition>
			</div>
		</ChCard>

		<ChCard
			:reveal="false"
		>
			<SettingRow
				title="自动下载更新"
			>
				<ChSwitch
					v-model="isAutoDownload"
				/>
			</SettingRow>

			<SettingRow
				title="串流中推迟安装"
				desc="正在控制或被控制时不会重启服务，断开后再安装"
			>
				<ChSwitch
					v-model="isDeferDuringStream"
				/>
			</SettingRow>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import { ref } from "vue";

import { deskData, prototypeState } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

type CheckPhase = "idle" | "checking" | "available";

const CHECK_TEXT: Record<CheckPhase, { title: string; desc: string }> = {
	idle: {
		title: "DeskLink 1.0.0",
		desc: "上次检查：今天 08:30",
	},

	checking: {
		title: "正在检查更新…",
		desc: "连接更新服务器",
	},

	available: {
		title: "发现新版本 1.0.1",
		desc: "包含 Tailscale 组件更新，约 46 MB",
	},
};

const checkPhase = ref<CheckPhase>("idle");

const isAutoDownload = ref(true);

const isDeferDuringStream = ref(true);

/**
 * 判断组件是否有新版本，只有检查完成后才显示
 * @param current 当前版本
 * @param latest 最新版本
 */
function hasUpdate(current: string, latest: string): boolean {
	return checkPhase.value === "available" && current !== latest;
}

/**
 * 模拟检查更新
 */
function checkUpdate(): void {
	checkPhase.value = "checking";
	setTimeout(() => {
		checkPhase.value = "available";
	}, 1400);
}
</script>

<style scoped>
.update-section {
	display: grid;
	gap: var(--desk-space-4);
}

.update-section__check {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: var(--desk-space-4);
}

.update-section__status {
	display: grid;
	gap: var(--desk-space-1);
}

.update-section__row {
	display: grid;
	grid-template-columns: 1fr 120px 150px;
	align-items: center;
	padding: var(--desk-settings-row-pad) 0;
}

.update-section__row + .update-section__row {
	border-top: 1px solid var(--ch-border);
}

.update-section__row:first-child {
	padding-top: 0;
}

.update-section__row:last-child {
	padding-bottom: 0;
}

.update-section__name {
	font-weight: 500;
}
</style>
