<!--
桌面窗口外壳，按路由布局切换主界面、全屏页和安装器窗口
创建日期：2026-12-04
修改日期：2026-12-12
-->
<template>
	<div
		class="shell"
	>
		<Transition
			name="desk-window"
			mode="out-in"
		>
			<section
				:key="windowKind"
				class="shell__window"
				:class="`shell__window--${windowKind}`"
			>
				<div
					v-if="windowKind !== 'banner'"
					class="desk-expand shell__banner-wrap"
					:class="{
						'is-open': isBannerVisible,
					}"
				>
					<div
						class="desk-expand__inner"
					>
						<div
							class="desk-expand__content shell__banner"
							role="status"
						>
							<span
								class="desk-pulse-dot is-danger"
							>
							</span>

							<span>
								{{ prototypeState.controllerName }} 正在远程控制本机
							</span>

							<ChButton
								size="sm"
								variant="danger"
								:disabled="isDisconnecting"
								@click="disconnectController"
							>
								断开
							</ChButton>
						</div>
					</div>
				</div>

				<ChAlert
					v-if="windowKind !== 'installer' && windowKind !== 'banner' && setupState.runtimeRecoveryMessage"
					type="warning"
					title="无法恢复后台服务"
				>
					{{ setupState.runtimeRecoveryMessage }}
				</ChAlert>

				<div
					class="shell__stage"
				>
					<ChButton
						v-if="windowKind !== 'installer' && windowKind !== 'banner' && hasNewVersion"
						class="shell__update"
						size="sm"
						data-action="open-update-badge"
						@click="openUpdateDialog"
					>
						有新版本 {{ updateState.status.latestVersion }}
					</ChButton>

					<div
						v-if="windowKind === 'main'"
						class="shell__body"
					>
						<ChSidebar
							class="shell__nav"
							:model-value="activeNav"
							:items="MAIN_NAV_GROUPS"
							width="180px"
							collapsed-width="60px"
							toggle-text="收起"
							@select="openNav"
						>
							<template
								#header="{ collapsed }"
							>
								<div
									class="shell__brand"
								>
									<Transition
										name="desk-swap"
										mode="out-in"
									>
										<img
											v-if="collapsed"
											key="mark"
											class="shell__mark"
											:src="markUrl"
											alt="DeskLink"
											draggable="false"
										/>

										<DeskBrandLogo
											v-else
											key="logo"
										/>
									</Transition>
								</div>
							</template>

							<template
								#footer="{ collapsed }"
							>
								<ChTooltip
									class="shell__account-tip"
									:content="accountText"
									placement="right"
								>
									<div
										class="shell__account"
										:class="{
											'is-collapsed': collapsed,
										}"
									>
										<ChAvatar
											:name="prototypeState.isSignedIn ? deskData.account.email : '未登录'"
											:size="28"
										/>

										<div
											class="shell__account-text"
											:aria-hidden="collapsed"
										>
											<Transition
												name="desk-swap"
												mode="out-in"
											>
												<span
													:key="String(prototypeState.isSignedIn)"
													class="shell__account-name"
												>
													{{ accountText }}
												</span>
											</Transition>
										</div>
									</div>
								</ChTooltip>
							</template>
						</ChSidebar>

						<main
							class="shell__content"
						>
							<RouterView
								v-slot="{ Component, route: currentRoute }"
							>
								<Transition
									name="desk-route"
									mode="out-in"
								>
									<component
										:is="Component"
										:key="currentRoute.name"
									/>
								</Transition>
							</RouterView>
						</main>
					</div>

					<div
						v-else
						class="shell__body shell__body--bare"
					>
						<RouterView
							v-slot="{ Component, route: currentRoute }"
						>
							<Transition
								name="desk-route"
								mode="out-in"
							>
								<component
									:is="Component"
									:key="currentRoute.fullPath"
								/>
							</Transition>
						</RouterView>
					</div>
				</div>
			</section>
		</Transition>

		<template
			v-if="windowKind !== 'banner'"
		>
			<UpdateDialog />

			<ServiceUpdateDialog />

			<ReauthDialog />

			<ConnectRequestDialog />

			<PermissionGuideDialog />
		</template>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import { toast } from "@/components";
import { MAIN_NAV_GROUPS } from "@/constants";
import markUrl from "@/assets/brand/desklink-mark.svg";
import {
	deskData,
	endActiveSession,
	hasNewVersion,
	loadDeployStatus,
	prototypeState,
	refreshPermissionStatus,
	setupState,
	startLocalStatusPolling,
	startRuntimeRecoveryWatch,
	startUpdateWatch,
	startWatchConnectRequests,
	stopLocalStatusPolling,
	updateState,
} from "@/store";
import ConnectRequestDialog from "@/views/Shell/components/ConnectRequestDialog/index.vue";
import PermissionGuideDialog from "@/views/Shell/components/PermissionGuideDialog/index.vue";
import ReauthDialog from "@/views/Shell/components/ReauthDialog/index.vue";
import ServiceUpdateDialog from "@/views/Shell/components/ServiceUpdateDialog/index.vue";
import UpdateDialog from "@/views/Shell/components/UpdateDialog/index.vue";

import type { NavItem } from "@/types";

const route = useRoute();

let stopWatchRequests: (() => void) | null = null;
let stopRuntimeRecoveryWatch: (() => void) | null = null;

const router = useRouter();

const windowKind = computed(() => route.meta.layout ?? "main");

const activeNav = computed(() => String(route.name ?? ""));

const accountText = computed(() => (prototypeState.isSignedIn ? deskData.account.email : "未登录，仅可用设备 ID 连接"));

onMounted(() => {
	if (windowKind.value === "banner" || windowKind.value === "installer") {
		return;
	}

	stopWatchRequests = startWatchConnectRequests();
});

onBeforeUnmount(() => {
	stopWatchRequests?.();
});

const isBannerVisible = computed(() => prototypeState.isBeingControlled && windowKind.value !== "installer");

const isDisconnecting = ref(false);

const stopUpdateWatch = windowKind.value === "banner" || windowKind.value === "installer" ? () => undefined : startUpdateWatch();

watch(windowKind, (kind) => {
	if (kind === "installer") {
		stopLocalStatusPolling();

		return;
	}

	startLocalStatusPolling();
}, {
	immediate: true,
});

onUnmounted(() => {
	stopLocalStatusPolling();
	stopRuntimeRecoveryWatch?.();
});

onMounted(() => {
	if (windowKind.value === "installer" || windowKind.value === "banner") {
		return;
	}

	stopRuntimeRecoveryWatch = startRuntimeRecoveryWatch();
	void runStartupCheck();
});

onBeforeUnmount(() => {
	stopUpdateWatch();
});

/**
 * 启动检查：并行查询部署状态与权限，需要更新或重新授权时弹窗
 * 未部署或应用不在应用程序目录时跳转到引导的部署步骤
 */
async function runStartupCheck(): Promise<void> {
	await Promise.all([
		loadDeployStatus(),
		refreshPermissionStatus(),
	]);

	const deployState = setupState.deployStatus.state;

	if (deployState === "unsupported") {
		return;
	}

	const isDeployStepRequired = deployState === "not-deployed" || deployState === "bundle-not-installed";

	if (isDeployStepRequired && route.name !== "onboarding") {
		await router.replace({
			name: "onboarding",
			query: {
				step: "deploy",
			},
		});
	}

	if (deployState === "outdated" || (deployState === "stopped" && !setupState.deployStatus.isServiceLoaded)) {
		setupState.isServiceUpdateOpen = true;
	}

	if (setupState.permissionStatus.isReauthRequired) {
		setupState.isReauthOpen = true;
	}
}

/**
 * 侧边导航跳转
 * @param item 被点击的导航项
 */
function openNav(item: NavItem): void {
	router.push({
		name: item.value,
	});
}

/**
 * 打开新版本弹窗，展示更新说明与下载安装入口
 */
function openUpdateDialog(): void {
	prototypeState.isUpdateDialogOpen = true;
}

/**
 * 经后台结束正在控制本机的会话，横幅是否消失以刷新后的后台状态为准
 */
async function disconnectController(): Promise<void> {
	if (isDisconnecting.value) {
		return;
	}

	const controllerName = prototypeState.controllerName;

	isDisconnecting.value = true;

	try {
		await endActiveSession();
	} catch (error) {
		const reason = error instanceof Error ? error.message : String(error);

		toast.error(`断开失败：${reason}`);

		return;
	} finally {
		isDisconnecting.value = false;
	}

	toast.success(`已断开 ${controllerName} 的远程控制`);
}
</script>

<style scoped>
.shell {
	height: 100%;
}

.shell__window {
	position: relative;
	display: flex;
	flex-direction: column;
	width: 100%;
	height: 100%;
	overflow: hidden;
	background: var(--ch-bg);
}

.shell__stage {
	position: relative;
	flex: 1;
	display: flex;
	flex-direction: column;
	min-height: 0;
}

.shell__update {
	position: absolute;
	top: 12px;
	right: 16px;
	z-index: 3;
}

.shell__banner-wrap {
	position: relative;
	z-index: 2;
	flex: none;
}

.shell__banner {
	display: flex;
	align-items: center;
	gap: 10px;
	padding: 8px 16px;
	background: var(--ch-danger-soft);
	color: var(--ch-text);
	font-size: 13px;
}

.shell__banner > span:nth-child(2) {
	flex: 1;
}

.shell__body {
	flex: 1;
	display: flex;
	min-height: 0;
}

.shell__body--bare {
	display: block;
	overflow: hidden;
}

.shell__body--bare > * {
	height: 100%;
}

.shell__nav :deep(.ch-sidebar__head) {
	padding: 0 16px;
}

.shell__nav :deep(.ch-sidebar__nav) {
	padding: 4px 8px 8px;
}

.shell__nav :deep(.ch-sidebar__foot) {
	padding: 8px;
}

.shell__nav :deep(.ch-sidebar__item) {
	gap: 10px;
	height: 38px;
	padding: 0 10px;
}

.shell__nav.is-collapsed :deep(.ch-sidebar__nav),
.shell__nav.is-collapsed :deep(.ch-sidebar__foot) {
	padding-left: 0;
	padding-right: 0;
}

.shell__nav.is-collapsed :deep(.ch-sidebar__item) {
	padding: 0;
}

.shell__brand {
	display: flex;
	align-items: center;
	height: 28px;
}

.shell__brand :deep(.brand-logo) {
	height: 24px;
}

.shell__mark {
	width: 28px;
	height: 28px;
	user-select: none;
}

.shell__account-tip {
	display: flex;
	width: 100%;
	min-width: 0;
}

.shell__account {
	display: flex;
	flex: 1;
	align-items: center;
	gap: 8px;
	padding: 8px 4px;
	min-width: 0;
	max-width: 100%;
	box-sizing: border-box;
	transition:
		gap var(--desk-d-slow) var(--desk-ease),
		padding var(--desk-d-slow) var(--desk-ease);
}

.shell__account.is-collapsed {
	justify-content: center;
	gap: 0;
	padding: 8px 0;
}

.shell__account-text {
	flex: 1;
	min-width: 0;
	max-width: 140px;
	overflow: hidden;
	transition:
		max-width var(--desk-d-slow) var(--desk-ease),
		opacity var(--desk-d) var(--desk-ease);
}

.shell__account.is-collapsed .shell__account-text {
	max-width: 0;
	opacity: 0;
}

.shell__account-name {
	display: block;
	overflow: hidden;
	color: var(--ch-text-2);
	font-size: 12px;
	white-space: nowrap;
	text-overflow: ellipsis;
}

.shell__content {
	flex: 1;
	min-width: 0;
	overflow-y: auto;
	overflow-x: hidden;
	scrollbar-width: none;
}

.shell__content::-webkit-scrollbar {
	display: none;
}
</style>
