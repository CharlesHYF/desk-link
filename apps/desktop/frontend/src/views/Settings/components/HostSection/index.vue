<!--
被控设置：允许被控、固定密码、临时码确认、文件接收目录、局域网连接与防窥模式
创建日期：2026-12-04
修改日期：2026-12-12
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
				desc="关闭后同账号设备和设备 ID 都无法连接本机"
			>
				<ChSwitch
					:key="permissionGuideState.resetNonce"
					:model-value="prototypeState.isAllowRemote"
					data-testid="host-allow-remote"
					@update:model-value="requestRemoteControlAllowed"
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
							title="固定密码"
							:desc="prototypeState.hasFixedPassword ? '已设置，其他人可用设备 ID + 固定密码长期连接' : '未设置，只能使用临时验证码连接'"
						>
							<div
								class="host__password-actions"
							>
								<ChButton
									size="sm"
									variant="secondary"
									data-action="set-password"
									@click="openPasswordDialog"
								>
									{{ prototypeState.hasFixedPassword ? "重置" : "设置" }}
								</ChButton>

								<ChButton
									v-if="prototypeState.hasFixedPassword"
									size="sm"
									variant="secondary"
									data-action="clear-password"
									@click="clearPassword"
								>
									清除
								</ChButton>
							</div>
						</SettingRow>

						<SettingRow
							title="临时验证码连接需要本机确认"
							desc="开启后，有人用临时验证码连接时需要在本机点击允许，30 秒无响应按拒绝处理；固定密码连接不弹确认"
						>
							<ChSwitch
								:model-value="prototypeState.isConfirmRequired"
								data-testid="confirm-required"
								@change="changeConfirmRequired"
							/>
						</SettingRow>

						<SettingRow
							title="文件接收目录"
							desc="对方传来的文件保存在这个目录"
						>
							<div
								class="host__dir"
							>
								<span
									class="desk-mono host__dir-path"
									data-testid="file-receive-dir"
								>
									{{ settingsState.settings.fileReceiveDir }}
								</span>

								<ChButton
									size="sm"
									variant="secondary"
									data-action="choose-receive-dir"
									@click="chooseFileReceiveDir"
								>
									更改
								</ChButton>
							</div>
						</SettingRow>

						<SettingRow
							title="允许局域网验证码连接"
							desc="关闭后本机不再监听局域网，只能经 Tailscale 连接"
						>
							<ChSwitch
								:model-value="deskStatus.isLanConnectAllowed"
								data-testid="lan-connect-allowed"
								@change="changeLanConnectAllowed"
							/>
						</SettingRow>

						<SettingRow
							title="防窥模式"
							desc="被控时本机屏幕显示黑屏，远程画面不受影响"
						>
							<ChSwitch
								:model-value="deskStatus.isPrivacyModeEnabled"
								data-testid="host-privacy-mode"
								@change="changePrivacyModeEnabled"
							/>
						</SettingRow>
					</div>
				</div>
			</div>
		</ChCard>

		<ChModal
			v-model="isPasswordOpen"
			:title="prototypeState.hasFixedPassword ? '重置固定密码' : '设置固定密码'"
			width="420px"
		>
			<div
				class="host__form"
			>
				<ChInput
					v-model="passwordInput"
					label="新密码"
					type="password"
					show-password
					placeholder="8 到 64 位，包含字母和数字"
					:error="passwordError"
				/>

				<ChInput
					v-model="passwordConfirm"
					label="再次输入"
					type="password"
					show-password
					:error="confirmError"
				/>
			</div>

			<template
				#footer
			>
				<ChButton
					variant="secondary"
					@click="isPasswordOpen = false"
				>
					取消
				</ChButton>

				<ChButton
					data-action="save-password"
					@click="savePassword"
				>
					保存
				</ChButton>
			</template>
		</ChModal>
	</div>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";

import { toast } from "@/components";
import {
	chooseFileReceiveDir,
	clearFixedPassword,
	deskStatus,
	loadConnectCodeInfo,
	loadSettings,
	permissionGuideState,
	prototypeState,
	requestRemoteControlAllowed,
	saveConfirmRequired,
	saveFixedPassword,
	saveLanConnectAllowed,
	savePrivacyModeEnabled,
	settingsState,
} from "@/store";
import SettingRow from "@/views/Settings/components/SettingRow/index.vue";

const PASSWORD_PATTERN = /^(?=.*[A-Za-z])(?=.*\d).{8,64}$/;

const isPasswordOpen = ref(false);

const passwordInput = ref("");

const passwordConfirm = ref("");

const passwordError = ref("");

const confirmError = ref("");

onMounted(() => {
	void loadSettings();
	loadConnectCodeInfo().catch(() => undefined);
});

/**
 * 读取错误对象中的文案，没有时使用默认文案
 * @param error 捕获到的错误
 * @param fallbackText 默认文案
 */
function readErrorText(error: unknown, fallbackText: string): string {
	return error instanceof Error ? error.message : fallbackText;
}

/**
 * 打开固定密码弹窗并清空输入
 */
function openPasswordDialog(): void {
	passwordInput.value = "";
	passwordConfirm.value = "";
	passwordError.value = "";
	confirmError.value = "";
	isPasswordOpen.value = true;
}

/**
 * 清除固定密码
 */
async function clearPassword(): Promise<void> {
	try {
		await clearFixedPassword();
		toast.success("固定密码已清除");
	} catch (error) {
		toast.error(readErrorText(error, "清除固定密码失败"));
	}
}

/**
 * 保存临时验证码连接是否需要本机确认
 * @param isRequired 是否需要确认
 */
async function changeConfirmRequired(isRequired: boolean): Promise<void> {
	try {
		await saveConfirmRequired(isRequired);
	} catch (error) {
		toast.error(readErrorText(error, "保存设置失败"));
	}
}

/**
 * 保存是否允许局域网验证码连接，失败时由 store 回滚开关并在此提示原因
 * @param isAllowed 是否允许
 */
async function changeLanConnectAllowed(isAllowed: boolean): Promise<void> {
	try {
		await saveLanConnectAllowed(isAllowed);
	} catch (error) {
		toast.error(readErrorText(error, "保存设置失败"));
	}
}

/**
 * 保存防窥模式开关，失败时由 store 回滚开关并在此提示原因
 * @param isEnabled 是否开启防窥模式
 */
async function changePrivacyModeEnabled(isEnabled: boolean): Promise<void> {
	try {
		await savePrivacyModeEnabled(isEnabled);
	} catch (error) {
		toast.error(readErrorText(error, "保存设置失败"));
	}
}

/**
 * 校验并保存固定密码
 */
async function savePassword(): Promise<void> {
	passwordError.value = PASSWORD_PATTERN.test(passwordInput.value) ? "" : "8 到 64 位，需同时包含字母和数字";
	confirmError.value = passwordInput.value === passwordConfirm.value ? "" : "两次输入不一致";

	if (passwordError.value || confirmError.value) {
		return;
	}

	try {
		await saveFixedPassword(passwordInput.value);
		isPasswordOpen.value = false;
		toast.success("固定密码已保存");
	} catch (error) {
		passwordError.value = readErrorText(error, "保存固定密码失败");
	}
}
</script>

<style scoped>
.host {
	display: grid;
	gap: var(--desk-space-4);
}

.host__password-actions {
	display: flex;
	gap: var(--desk-space-2);
}

.host__dir {
	display: flex;
	align-items: center;
	gap: var(--desk-space-2);
	min-width: 0;
}

.host__dir-path {
	min-width: 0;
	max-width: 280px;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.host__form {
	display: grid;
	gap: 14px;
}
</style>
