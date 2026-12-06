<!--
网络设置：Tailscale 账号与直连、中继说明
创建日期：2026-12-04
修改日期：2026-12-06
-->
<template>
	<div
		class="network"
	>
		<ChCard
			title="账号"
			:reveal="false"
		>
			<Transition
				name="desk-swap"
				mode="out-in"
			>
				<div
					v-if="deskStatus.nodeState === 'running'"
					key="in"
					class="network__account"
				>
					<ChAvatar
						:name="deskData.account.email"
						:size="40"
					/>

					<div
						class="network__account-text"
					>
						<b>
							{{ deskData.account.email }}
						</b>

						<span
							class="desk-faint"
						>
							网络 {{ deskData.account.tailnetName }} · 本机 {{ deskData.localMachine.tailnetIp }}
						</span>
					</div>

					<ChButton
						variant="secondary"
						size="sm"
						data-action="sign-out"
						@click="isSignOutOpen = true"
					>
						退出登录
					</ChButton>
				</div>

				<div
					v-else
					key="out"
					class="network__account"
				>
					<div
						class="network__account-text"
					>
						<b>
							未登录
						</b>

						<span
							class="desk-faint"
						>
							只能用"IP + 连接码"连接局域网或公网可达的电脑
						</span>
					</div>

					<ChButton
						size="sm"
						data-action="sign-in"
						:disabled="!deskStatus.isServiceAvailable"
						@click="signIn"
					>
						登录 Tailscale
					</ChButton>
				</div>
			</Transition>
		</ChCard>

		<ChCard
			title="连接方式"
			:reveal="false"
		>
			<SettingRow
				title="优先使用局域网直连"
				desc="两台电脑在同一网络时不经过 Tailscale"
			>
				<ChSwitch
					v-model="isLanFirst"
				/>
			</SettingRow>

			<ChCollapse
				class="network__collapse"
			>
				<ChCollapseItem
					name="direct"
					title="什么是直连？"
				>
					两台电脑之间直接建立加密通道，延迟最低，通常在 1 到 20 ms。DeskLink 会自动尝试打洞，大多数家庭和办公网络都能直连。
				</ChCollapseItem>

				<ChCollapseItem
					name="relay"
					title="为什么会变成中继？"
				>
					双方都在严格的防火墙或运营商 NAT 后面时，无法直接连通，流量会经过 Tailscale 的 DERP 中继服务器。中继下画面仍然加密，但延迟会升高到 30 到 100 ms，DeskLink 会强制使用流畅画质，码率不超过 10 Mbps。
				</ChCollapseItem>

				<ChCollapseItem
					name="improve"
					title="怎样提高直连成功率？"
				>
					在路由器上开启 UPnP，或让其中一台电脑使用有公网 IP 的网络。公司网络限制 UDP 时只能使用中继。
				</ChCollapseItem>
			</ChCollapse>
		</ChCard>

		<ChModal
			v-model="isSignOutOpen"
			title="退出 Tailscale 登录？"
			width="400px"
		>
			<p
				class="desk-muted network__tip"
			>
				退出后同账号设备将无法免码连接本机，正在进行的会话会断开
			</p>

			<template
				#footer
			>
				<ChButton
					variant="secondary"
					@click="isSignOutOpen = false"
				>
					取消
				</ChButton>

				<ChButton
					variant="danger"
					data-action="confirm-sign-out"
					:loading="isSigningOut"
					@click="signOut"
				>
					退出登录
				</ChButton>
			</template>
		</ChModal>
	</div>
</template>

<script setup lang="ts">
import { ref } from "vue";

import { toast } from "@/components";
import { deskData, deskStatus, logout, startLogin } from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

const isLanFirst = ref(true);

const isSignOutOpen = ref(false);

const isSigningOut = ref(false);

/**
 * 获取错误的可读文案
 * @param error 捕获到的错误
 */
function getErrorText(error: unknown): string {
	if (error instanceof Error) {
		return error.message;
	}

	return String(error);
}

/**
 * 发起 Tailscale 登录，失败时提示原因
 */
async function signIn(): Promise<void> {
	toast.info("请在浏览器中完成登录");

	try {
		await startLogin();
	} catch (error) {
		toast.error(`登录失败：${getErrorText(error)}`);

		return;
	}

	if (deskStatus.loginError !== "") {
		toast.error(`登录失败：${deskStatus.loginError}`);
	}
}

/**
 * 退出登录，失败时保留确认框并提示原因
 */
async function signOut(): Promise<void> {
	isSigningOut.value = true;

	try {
		await logout();
	} catch (error) {
		toast.error(`退出登录失败：${getErrorText(error)}`);

		return;
	} finally {
		isSigningOut.value = false;
	}

	isSignOutOpen.value = false;
	toast.info("已退出 Tailscale 登录");
}
</script>

<style scoped>
.network {
	display: grid;
	gap: var(--desk-space-4);
}

.network__account {
	display: flex;
	align-items: center;
	gap: var(--desk-space-3);
}

.network__account-text {
	flex: 1;
	display: grid;
	gap: var(--desk-space-1);
}

.network__collapse {
	margin-top: var(--desk-space-2);
}

.network__tip {
	margin: 0;
	line-height: 1.6;
}
</style>
