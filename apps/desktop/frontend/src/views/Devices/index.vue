<!--
设备列表首页：本机被控信息、同账号设备、搜索筛选与连接进度
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="devices"
	>
		<div
			class="devices__scroll"
		>
			<LocalMachineCard />

			<div
				class="desk-expand"
				:class="{
					'is-open': !prototypeState.isSignedIn,
				}"
			>
				<div
					class="desk-expand__inner"
				>
					<div
						class="desk-expand__content devices__signin"
					>
						<ChAlert
							type="info"
							title="未登录 Tailscale"
						>
							登录后可以看到同账号下的所有设备并一键连接；未登录时只能用"IP + 连接码"连接。
						</ChAlert>

						<ChButton
							size="sm"
							@click="router.push('/onboarding')"
						>
							去登录
						</ChButton>
					</div>
				</div>
			</div>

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
						class="desk-faint"
					>
						同一账号 {{ deskData.account.email }} 下的电脑
					</div>
				</div>

				<div
					class="devices__tools"
				>
					<ChInput
						v-model="keyword"
						class="devices__search"
						placeholder="搜索设备名或 IP"
						clearable
					/>

					<ChTabs
						v-model="filter"
						:items="filterItems"
						variant="pill"
					/>
				</div>
			</header>

			<DeskStatePane
				:skeleton-count="2"
				error-title="无法获取设备列表"
				error-description="内置 Tailscale 服务未响应，DeskLink 会自动重启它。也可以在 设置 > 诊断导出 中导出日志。"
			>
				<template
					#loading
				>
					<div
						class="devices__grid"
					>
						<ChCard
							v-for="index in 6"
							:key="index"
							:reveal="false"
						>
							<ChSkeleton
								:rows="2"
								avatar
							/>
						</ChCard>
					</div>
				</template>

				<template
					#empty
				>
					<ChEmpty
						title="还没有其他设备"
						description="在另一台电脑上安装 DeskLink，并登录同一个 Tailscale 账号，它就会自动出现在这里。"
						:icon="ICONS.monitor"
					>
						<div
							class="devices__empty-actions"
						>
							<ChButton
								variant="secondary"
								@click="copyDownloadLink"
							>
								复制下载链接
							</ChButton>

							<ChButton
								variant="ghost"
								@click="router.push('/connect-code')"
							>
								改用连接码连接
							</ChButton>
						</div>
					</ChEmpty>
				</template>

				<TransitionGroup
					v-if="visibleDevices.length > 0"
					name="desk-list"
					tag="div"
					class="devices__grid"
				>
					<DeviceCard
						v-for="device in visibleDevices"
						:key="device.id"
						:device="device"
						:is-waking="wakingIds.has(device.id)"
						@connect="openConnect"
						@wake="wakeDevice"
					/>
				</TransitionGroup>

				<ChEmpty
					v-else
					title="没有匹配的设备"
					description="换个关键词，或切换到'全部'"
				/>
			</DeskStatePane>
		</div>

		<ConnectOverlay
			:device="connectingDevice"
			@close="connectingDevice = null"
			@connected="enterStream"
		/>
	</div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, toRaw } from "vue";
import { useRouter } from "vue-router";

import { toast } from "@/components";
import { DEVICE_FILTER_OPTIONS } from "@/constants";
import { deskData, prototypeState } from "@/store";
import { ICONS } from "@/utils/icons";
import ConnectOverlay from "@/views/Devices/components/ConnectOverlay/index.vue";
import DeviceCard from "@/views/Devices/components/DeviceCard/index.vue";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";

import type { DeskDevice } from "@/types";

const WAKE_DURATION_MS = 2600;

const router = useRouter();

const devices = reactive<DeskDevice[]>(structuredClone(toRaw(deskData.devices)));

const keyword = ref("");

const filter = ref<string | number | boolean>("all");

const filterItems = [...DEVICE_FILTER_OPTIONS];

const wakingIds = reactive(new Set<string>());

const connectingDevice = ref<DeskDevice | null>(null);

const visibleDevices = computed(() => {
	const query = keyword.value.trim().toLowerCase();
	const result: DeskDevice[] = [];

	for (const device of devices) {
		if (filter.value === "online" && !device.isOnline) {
			continue;
		}

		if (filter.value === "offline" && device.isOnline) {
			continue;
		}

		if (query && !device.name.toLowerCase().includes(query) && !device.tailnetIp.includes(query)) {
			continue;
		}

		result.push(device);
	}

	return result;
});

/**
 * 复制安装包下载链接
 */
function copyDownloadLink(): void {
	navigator.clipboard?.writeText("https://desklink.example.com/download").catch(() => undefined);
	toast.success("已复制下载链接");
}

/**
 * 通过 WOL 唤醒离线设备，完成后变为在线
 * @param device 目标设备
 */
function wakeDevice(device: DeskDevice): void {
	wakingIds.add(device.id);
	const via = device.wakeRelayName ? `，经 ${device.wakeRelayName} 转发唤醒包` : "";
	toast.info(`正在唤醒 ${device.name}${via}`);
	setTimeout(() => {
		wakingIds.delete(device.id);
		device.isOnline = true;
		device.lastSeen = "在线";
		device.latencyMs = 9;
		toast.success(`${device.name} 已上线`);
	}, WAKE_DURATION_MS);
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
	router.push(`/stream/${device.id}`);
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

.devices__signin {
	display: flex;
	align-items: center;
	gap: 12px;
}

.devices__signin > :first-child {
	flex: 1;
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

.devices__search {
	width: 220px;
}

.devices__grid {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 16px;
}

.devices__empty-actions {
	display: flex;
	gap: 8px;
	margin-top: 8px;
}
</style>
