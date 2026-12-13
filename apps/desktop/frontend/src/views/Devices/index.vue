<!--
设备列表首页：本机卡片、同账号设备、搜索筛选、未登录引导与连接进度
创建日期：2026-12-04
修改日期：2026-12-12
-->
<template>
	<div
		class="devices"
	>
		<div
			class="devices__scroll"
		>
			<LocalMachineCard />

			<ChAlert
				v-if="!deskStatus.isServiceAvailable"
				class="devices__service"
				type="warning"
				title="本机服务不可用"
			>
				{{ serviceText }}
			</ChAlert>

			<ChAlert
				v-if="!prototypeState.isSignedIn"
				class="devices__signin"
				type="info"
				title="未登录 Tailscale"
			>
				登录后可以看到同账号下的所有设备并一键连接；未登录时只能用"设备 ID + 验证码"连接。

				<div
					class="devices__signin-actions"
				>
					<ChButton
						size="sm"
						data-action="go-login"
						@click="router.push('/onboarding')"
					>
						去登录
					</ChButton>

					<ChButton
						size="sm"
						variant="secondary"
						data-action="go-connect-code"
						@click="router.push('/connect-code')"
					>
						用设备 ID 连接
					</ChButton>
				</div>
			</ChAlert>

			<template
				v-else
			>
				<header
					class="devices__head"
				>
					<div>
						<h2
							class="devices__title"
						>
							我的设备
						</h2>

						<div
							v-if="deskData.account.email !== ''"
							class="desk-faint"
						>
							同一账号 {{ deskData.account.email }} 下的电脑
						</div>
					</div>

					<div
						class="devices__tools"
					>
						<span
							v-if="isRefreshing"
							class="devices__refresh-status desk-faint"
							data-testid="refresh-status"
						>
							刷新中
						</span>

						<ChTooltip
							content="刷新"
						>
							<ChButton
								icon
								size="sm"
								variant="ghost"
								aria-label="刷新设备列表"
								data-action="refresh-devices"
								:disabled="isRefreshing"
								:aria-busy="isRefreshing"
								@click="refreshDeviceList"
							>
								<span
									class="devices__refresh-icon"
									:class="{
										'desk-spin': isRefreshing,
									}"
									data-testid="refresh-icon"
									v-html="ICONS.rotate"
								>
								</span>
							</ChButton>
						</ChTooltip>

						<ChInput
							v-model="keyword"
							class="devices__search"
							placeholder="搜索设备名"
							clearable
						/>

						<ChTabs
							v-model="filter"
							:items="filterItems"
							variant="pill"
						/>
					</div>
				</header>

				<ChAlert
					v-if="deskStatus.devicesError !== ''"
					class="devices__warning"
					type="warning"
					title="无法连接 Tailscale 服务器，设备列表可能不是最新的"
				>
					{{ deskStatus.devicesError }}
				</ChAlert>

				<div
					v-if="!deskStatus.isDevicesLoaded"
					class="devices__loading"
				>
					<ChSpinner
						:size="16"
					/>

					<span>
						正在加载设备
					</span>
				</div>

				<div
					v-else-if="deskData.devices.length === 0 && deskStatus.devicesError === ''"
					class="devices__empty"
				>
					<ChEmpty
						title=""
						:description="EMPTY_LIST_TEXT"
						:icon="ICONS.monitor"
					/>
				</div>

				<TransitionGroup
					v-else-if="visibleDevices.length > 0"
					name="desk-list"
					tag="div"
					class="devices__grid"
				>
					<DeviceCard
						v-for="device in visibleDevices"
						:key="device.id"
						:device="device"
						@connect="openConnect"
					/>
				</TransitionGroup>

				<ChEmpty
					v-else-if="deskData.devices.length > 0"
					title="没有匹配的设备"
					description="换个关键词，或切换到'全部'"
				/>
			</template>
		</div>

		<ConnectOverlay
			:device="connectingDevice"
			@close="connectingDevice = null"
			@connected="enterStream"
		/>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useRouter } from "vue-router";

import { toast } from "@/components";
import { DEVICE_FILTER_OPTIONS } from "@/constants";
import { deskData, deskStatus, prototypeState, refreshDevices, startDevicePolling, stopDevicePolling } from "@/store";
import { filterDeskDevices } from "@/utils/deskDevice";
import { ICONS } from "@/utils/icons";
import ConnectOverlay from "@/views/Devices/components/ConnectOverlay/index.vue";
import DeviceCard from "@/views/Devices/components/DeviceCard/index.vue";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";

import type { DeskDevice } from "@/types";

const EMPTY_LIST_TEXT = "同一账号下还没有其他设备。在另一台电脑上安装 DeskLink 并登录同一个 Tailscale 账号，它会自动出现在这里。";

const SERVICE_FALLBACK_TEXT = "桌面服务没有响应，DeskLink 会自动重试";

const REFRESH_FAILED_TEXT = "刷新失败，请稍后重试";

// 手动刷新时图标的最短旋转时长，读取过快时避免动画一闪而过
const MIN_REFRESH_SPIN_MS = 500;

const router = useRouter();

const keyword = ref("");

const filter = ref<string | number | boolean>("all");

const filterItems = [...DEVICE_FILTER_OPTIONS];

const connectingDevice = ref<DeskDevice | null>(null);

const isRefreshing = ref(false);

const serviceText = computed(() => deskStatus.serviceMessage === "" ? SERVICE_FALLBACK_TEXT : deskStatus.serviceMessage);

const visibleDevices = computed(() => {
	const matchedDevices = filterDeskDevices(deskData.devices, keyword.value);
	const result: DeskDevice[] = [];

	for (const device of matchedDevices) {
		if (filter.value === "online" && !device.isOnline) {
			continue;
		}

		if (filter.value === "offline" && device.isOnline) {
			continue;
		}

		result.push(device);
	}

	return result;
});

onMounted(() => {
	startDevicePolling();
});

onBeforeUnmount(() => {
	stopDevicePolling();
});

/**
 * 等待指定毫秒数
 * @param durationMs 等待时长
 */
function waitMs(durationMs: number): Promise<void> {
	return new Promise((resolve) => {
		setTimeout(resolve, durationMs);
	});
}

/**
 * 手动刷新设备列表与在线状态，刷新中跳过重复点击，失败时保留原列表并提示
 */
async function refreshDeviceList(): Promise<void> {
	if (isRefreshing.value) {
		return;
	}

	isRefreshing.value = true;

	try {
		await Promise.all([
			refreshDevices(),

			waitMs(MIN_REFRESH_SPIN_MS),
		]);
	} finally {
		isRefreshing.value = false;
	}

	if (deskStatus.devicesError !== "") {
		toast.error(REFRESH_FAILED_TEXT);
	}
}

/**
 * 打开连接进度遮罩
 * @param device 目标设备
 */
function openConnect(device: DeskDevice): void {
	connectingDevice.value = device;
}

/**
 * 连接成功后进入串流页
 * @param device 已连接的设备
 */
function enterStream(device: DeskDevice): void {
	prototypeState.streamLinkMode = device.linkMode;
	void router.push(`/stream/${device.id}`);
}
</script>

<style scoped>
.devices {
	position: relative;
	height: 100%;
}

.devices__scroll {
	display: grid;
	align-content: start;
	gap: var(--desk-space-5);
	height: 100%;
	padding: var(--desk-space-6) var(--desk-space-7) var(--desk-space-7);
	overflow-y: auto;
	box-sizing: border-box;
}

.devices__signin-actions {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	margin-top: 12px;
}

.devices__head {
	display: flex;
	align-items: flex-end;
	justify-content: space-between;
	gap: 16px;
}

.devices__title {
	margin: 0 0 2px;
	font-size: 18px;
}

.devices__tools {
	display: flex;
	align-items: center;
	gap: 10px;
}

.devices__refresh-status {
	display: none;
	font-size: 13px;
}

.devices__refresh-icon {
	display: flex;
}

.devices__refresh-icon :deep(svg) {
	width: 16px;
	height: 16px;
}

.devices__search {
	width: 220px;
}

@media (prefers-reduced-motion: reduce) {
	.devices__refresh-status {
		display: inline;
	}
}

.devices__grid {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 16px;
}

.devices__loading {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 8px;
	min-height: 280px;
	color: var(--ch-text-3);
}

.devices__empty {
	display: flex;
	align-items: center;
	justify-content: center;
	min-height: 280px;
}
</style>
