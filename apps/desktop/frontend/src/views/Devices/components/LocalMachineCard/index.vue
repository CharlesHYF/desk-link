<!--
本机卡片：展示本机设备 ID 与临时验证码，管理验证方式、固定密码与允许被控开关
创建日期：2026-12-04
修改日期：2026-12-12
-->
<template>
	<ChCard
		class="local"
		:reveal="false"
	>
		<div
			class="local__grid"
		>
			<div
				class="local__identity"
			>
				<span
					class="local__os"
					v-html="deskData.localMachine.os === 'macos' ? ICONS.apple : ICONS.windows"
				>
				</span>

				<div>
					<div
						class="local__name"
					>
						<ChTag
							type="primary"
							data-testid="local-tag"
						>
							本机
						</ChTag>

						<span
							data-testid="local-name"
						>
							{{ deskData.localMachine.name }}
						</span>
					</div>

					<div
						class="local__ips"
					>
						<span
							class="desk-faint"
						>
							局域网
						</span>

						<span
							class="desk-mono"
						>
							{{ deskData.localMachine.lanIp }}
						</span>

						<span
							class="desk-faint"
						>
							Tailscale
						</span>

						<span
							class="desk-mono"
						>
							{{ tailnetIpText }}
						</span>
					</div>
				</div>
			</div>

			<div
				class="local__code-col"
			>
				<div
					class="local__code-head"
				>
					<span
						class="desk-faint"
					>
						设备 ID
					</span>
				</div>

				<div
					class="local__code-row"
				>
					<div
						class="local__device desk-mono"
						data-testid="device-code"
					>
						{{ deviceCodeText }}
					</div>

					<ChTooltip
						content="复制并分享"
					>
						<ChButton
							icon
							size="sm"
							variant="ghost"
							aria-label="复制并分享"
							data-action="copy-code"
							@click="copyCode"
						>
							<Transition
								name="desk-swap"
								mode="out-in"
							>
								<span
									:key="String(isCopied)"
									class="local__copy"
									v-html="isCopied ? ICONS.check : ICONS.copy"
								>
								</span>
							</Transition>
						</ChButton>
					</ChTooltip>
				</div>

				<div
					class="local__code-head"
				>
					<span
						class="desk-faint"
					>
						验证码
					</span>

					<span
						class="desk-faint"
					>
						每次远控结束后自动更换
					</span>
				</div>

				<div
					v-if="isTemporaryCodeEnabled"
					class="local__code-row"
					:class="{
						'is-disabled': !prototypeState.isAllowRemote,
					}"
				>
					<div
						class="local__code desk-mono"
						data-testid="connect-code"
					>
						<span
							v-for="(digit, digitIndex) in codeDigits"
							:key="digitIndex"
							class="desk-digit"
						>
							<Transition
								name="desk-digit"
							>
								<span
									:key="`${digitIndex}-${digit}`"
									:style="{
										transitionDelay: `${digitIndex * 30}ms`,
									}"
								>
									{{ digit }}
								</span>
							</Transition>
						</span>
					</div>

					<ChTooltip
						:content="isCodeVisible ? '隐藏验证码' : '显示验证码'"
					>
						<ChButton
							icon
							size="sm"
							variant="ghost"
							:aria-label="isCodeVisible ? '隐藏验证码' : '显示验证码'"
							data-action="toggle-code"
							@click="isCodeVisible = !isCodeVisible"
						>
							<span
								class="local__copy"
								v-html="isCodeVisible ? ICONS.eye : ICONS.eyeOff"
							>
							</span>
						</ChButton>
					</ChTooltip>

					<ChTooltip
						content="刷新验证码"
					>
						<ChButton
							icon
							size="sm"
							variant="ghost"
							aria-label="刷新验证码"
							data-action="refresh-code"
							@click="refreshCode"
						>
							<span
								class="local__refresh"
								:style="{
									transform: `rotate(${refreshTurns * 360}deg)`,
								}"
								v-html="ICONS.rotate"
							>
							</span>
						</ChButton>
					</ChTooltip>
				</div>

				<p
					v-else
					class="desk-faint local__code-off"
					data-testid="code-disabled"
				>
					当前仅使用固定密码验证
				</p>

				<ChAlert
					v-if="prototypeState.isConnectCodeSuspended"
					type="warning"
					title="验证码连接已暂停"
					data-testid="code-suspended"
				>
					短时间内输错次数过多，已自动刷新验证码。
					<ChButton
						size="sm"
						variant="secondary"
						data-action="resume-code"
						@click="resumeCode"
					>
						恢复连接
					</ChButton>
				</ChAlert>
			</div>

			<div
				class="local__controls"
			>
				<ChSwitch
					:key="permissionGuideState.resetNonce"
					:model-value="prototypeState.isAllowRemote"
					data-testid="allow-remote"
					@change="requestRemoteControlAllowed"
				>
					允许被远程控制
				</ChSwitch>

				<button
					v-if="!isHostReady"
					type="button"
					class="ch-tag ch-tag--warning local__missing"
					data-testid="host-permission-missing"
					@click="openPermissionGuide"
				>
					缺少权限，不能被控制
				</button>

				<div
					class="local__password"
				>
					<span
						class="desk-faint"
					>
						固定密码
					</span>

					<Transition
						name="desk-swap"
						mode="out-in"
					>
						<ChTag
							:key="String(prototypeState.hasFixedPassword)"
							:type="prototypeState.hasFixedPassword ? 'primary' : 'default'"
						>
							{{ prototypeState.hasFixedPassword ? "已设置" : "未设置" }}
						</ChTag>
					</Transition>

					<ChButton
						size="sm"
						variant="ghost"
						data-action="password"
						@click="openPasswordDialog"
					>
						{{ prototypeState.hasFixedPassword ? "重置" : "设置" }}
					</ChButton>
				</div>

				<div
					class="local__password"
				>
					<span
						class="desk-faint"
					>
						验证方式
					</span>

					<ChButton
						size="sm"
						variant="ghost"
						data-action="verification-mode"
						data-testid="verification-mode"
						@click="openModeDialog"
					>
						{{ VERIFICATION_MODE_LABELS[prototypeState.verificationMode] }}
					</ChButton>
				</div>
			</div>
		</div>

		<ChModal
			v-model="isModeOpen"
			title="验证方式"
			width="420px"
		>
			<ChRadioGroup
				v-model="modeDraft"
				:options="modeOptions"
				data-testid="mode-options"
			/>

			<template
				#footer
			>
				<ChButton
					variant="secondary"
					@click="isModeOpen = false"
				>
					取消
				</ChButton>

				<ChButton
					data-action="save-mode"
					@click="saveMode"
				>
					保存
				</ChButton>
			</template>
		</ChModal>

		<ChModal
			v-model="isPasswordOpen"
			:title="prototypeState.hasFixedPassword ? '重置固定密码' : '设置固定密码'"
			width="420px"
		>
			<div
				class="local__form"
			>
				<p
					class="desk-muted local__form-tip"
				>
					设置后，可以把验证方式改为包含固定密码，其他电脑用"本机设备 ID + 固定密码"长期连接。
				</p>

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
					v-if="prototypeState.hasFixedPassword"
					variant="ghost"
					@click="clearPassword"
				>
					清除密码
				</ChButton>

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
	</ChCard>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { toast } from "@/components";
import {
	clearFixedPassword,
	deskData,
	isHostReady,
	openPermissionGuide,
	permissionGuideState,
	prototypeState,
	refreshConnectCode,
	requestRemoteControlAllowed,
	resumeConnectCode,
	saveFixedPassword,
	saveVerificationMode,
} from "@/store";
import { buildShareText, formatDeviceCode } from "@/utils/deviceCode";
import { ICONS } from "@/utils/icons";

import type { OptionItem, OptionValue, VerificationMode } from "@/types";

const PASSWORD_PATTERN = /^(?=.*[A-Za-z])(?=.*\d).{8,64}$/;

const MASKED_CODE_CHARACTER = "•";

const VERIFICATION_MODE_LABELS: Record<VerificationMode, string> = {
	"temporary-code": "仅使用临时验证码",
	"fixed-password": "仅使用固定密码",
	any: "临时验证码和固定密码均可",
};

const refreshTurns = ref(0);

const isCopied = ref(false);

const isCodeVisible = ref(true);

const isPasswordOpen = ref(false);

const isModeOpen = ref(false);

const modeDraft = ref<OptionValue>("temporary-code");

const passwordInput = ref("");

const passwordConfirm = ref("");

const passwordError = ref("");

const confirmError = ref("");

const isTemporaryCodeEnabled = computed(() => prototypeState.verificationMode !== "fixed-password");

const tailnetIpText = computed(() => {
	if (!prototypeState.isSignedIn) {
		return "未登录";
	}

	return deskData.localMachine.tailnetIp === "" ? "获取中" : deskData.localMachine.tailnetIp;
});

const deviceCodeText = computed(() => (prototypeState.deviceCode === "" ? "获取中" : formatDeviceCode(prototypeState.deviceCode)));

const codeDigits = computed(() => {
	const digits = prototypeState.connectCode.split("");

	if (isCodeVisible.value) {
		return digits;
	}

	const maskedDigits: string[] = [];

	for (let index = 0; index < digits.length; index++) {
		maskedDigits.push(MASKED_CODE_CHARACTER);
	}

	return maskedDigits;
});

const modeOptions = computed<OptionItem[]>(() => [
	{
		label: VERIFICATION_MODE_LABELS["temporary-code"],
		value: "temporary-code",
	},

	{
		label: VERIFICATION_MODE_LABELS["fixed-password"],
		value: "fixed-password",
		desc: prototypeState.hasFixedPassword ? "" : "需先设置固定密码",
		disabled: !prototypeState.hasFixedPassword,
	},

	{
		label: VERIFICATION_MODE_LABELS.any,
		value: "any",
		desc: prototypeState.hasFixedPassword ? "" : "需先设置固定密码",
		disabled: !prototypeState.hasFixedPassword,
	},
]);

/**
 * 手动刷新临时验证码
 */
async function refreshCode(): Promise<void> {
	try {
		await refreshConnectCode();
		refreshTurns.value++;
	} catch (error) {
		toast.error(readErrorText(error, "刷新验证码失败"));
	}
}

/**
 * 恢复被暂停的验证码连接
 */
async function resumeCode(): Promise<void> {
	try {
		await resumeConnectCode();
		toast.success("已恢复验证码连接");
	} catch (error) {
		toast.error(readErrorText(error, "恢复失败"));
	}
}

/**
 * 读取错误对象中的文案，没有时使用默认文案
 * @param error 捕获到的错误
 * @param fallbackText 默认文案
 */
function readErrorText(error: unknown, fallbackText: string): string {
	return error instanceof Error ? error.message : fallbackText;
}

/**
 * 复制设备 ID 与验证码的分享文案，仅使用固定密码时只复制设备 ID
 */
function copyCode(): void {
	const text = buildShareText(prototypeState.deviceCode, prototypeState.connectCode, prototypeState.verificationMode);

	navigator.clipboard?.writeText(text).catch(() => undefined);
	isCopied.value = true;
	toast.success(isTemporaryCodeEnabled.value ? "已复制设备 ID 与验证码" : "已复制设备 ID");
	setTimeout(() => {
		isCopied.value = false;
	}, 1600);
}

/**
 * 打开验证方式弹窗并选中当前方式
 */
function openModeDialog(): void {
	modeDraft.value = prototypeState.verificationMode;
	isModeOpen.value = true;
}

/**
 * 保存选中的验证方式，失败时提示原因并保留弹窗
 */
async function saveMode(): Promise<void> {
	try {
		await saveVerificationMode(modeDraft.value as VerificationMode);
		isModeOpen.value = false;
		toast.success("验证方式已保存");
	} catch (error) {
		toast.error(readErrorText(error, "保存验证方式失败"));
	}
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
		isPasswordOpen.value = false;
		toast.info("已清除固定密码，只能使用临时验证码连接");
	} catch (error) {
		toast.error(readErrorText(error, "清除固定密码失败"));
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
.local__grid {
	display: grid;
	grid-template-columns: 1.2fr 1fr 1fr;
	gap: 24px;
	align-items: center;
}

.local__identity {
	display: flex;
	align-items: center;
	gap: 12px;
}

.local__os {
	display: flex;
	align-items: center;
	justify-content: center;
	flex: none;
	width: 44px;
	height: 44px;
	border-radius: 12px;
	background: var(--ch-primary-soft);
	color: var(--ch-primary);
}

.local__os :deep(svg) {
	width: 22px;
	height: 22px;
}

.local__name {
	display: flex;
	align-items: center;
	gap: 8px;
	font-size: 15px;
	font-weight: 600;
}

.local__ips {
	display: grid;
	grid-template-columns: auto auto;
	gap: 2px 8px;
	margin-top: 6px;
	font-size: 13px;
}

.local__code-head {
	display: flex;
	justify-content: space-between;
}

.local__code-row {
	display: flex;
	align-items: center;
	gap: 4px;
	margin-top: 4px;
	transition: opacity var(--desk-d) var(--desk-ease);
}

.local__code-row.is-disabled {
	opacity: 0.35;
}

.local__device {
	flex: 1;
	font-size: 20px;
	font-weight: 600;
	letter-spacing: 0.04em;
}

.local__code-off {
	margin: 4px 0 0;
	font-size: 13px;
}

.local__code {
	flex: 1;
	display: flex;
	gap: 2px;
	font-size: 28px;
	font-weight: 600;
	letter-spacing: 0.06em;
}

.local__refresh,
.local__copy {
	display: flex;
	transition: transform var(--desk-d-slow) var(--desk-spring);
}

.local__refresh :deep(svg),
.local__copy :deep(svg) {
	width: 16px;
	height: 16px;
}

.local__controls {
	display: grid;
	gap: 8px;
	justify-items: start;
}

.local__missing {
	cursor: pointer;
	font-family: inherit;
}

.local__missing:hover {
	text-decoration: underline;
}

.local__missing:focus-visible {
	outline: 2px solid var(--ch-primary);
	outline-offset: 2px;
}

.local__password {
	display: flex;
	align-items: center;
	gap: 8px;
}

.local__form {
	display: grid;
	gap: 14px;
}

.local__form-tip {
	margin: 0;
	line-height: 1.6;
}
</style>
