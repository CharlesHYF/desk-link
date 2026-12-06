<!--
首次启动引导：欢迎、部署后台服务、系统权限、登录 Tailscale、允许被控、完成
创建日期：2026-12-04
修改日期：2026-12-07
-->
<template>
	<div
		class="onboard"
	>
		<div
			class="onboard__steps"
		>
			<ChSteps
				:items="visibleSteps"
				:current="stepIndex"
			/>
		</div>

		<div
			class="onboard__stage"
		>
			<Transition
				:name="direction === 'next' ? 'desk-step-next' : 'desk-step-prev'"
				mode="out-in"
			>
				<section
					v-if="stepKey === 'welcome'"
					key="welcome"
					class="onboard__panel onboard__panel--center"
				>
					<DeskBrandLogo
						class="onboard__hero"
					/>

					<h1
						class="onboard__title"
					>
						欢迎使用 DeskLink
					</h1>

					<p
						class="onboard__lead"
					>
						在自己的几台电脑之间远程控制。每台电脑既可以控制别人，也可以被控制；网络和串流组件都已内置，无需额外安装。
					</p>

					<div
						class="onboard__features"
					>
						<div
							v-for="feature in FEATURES"
							:key="feature.title"
							class="onboard__feature"
						>
							<span
								class="onboard__feature-icon"
								v-html="feature.icon"
							>
							</span>

							<b>
								{{ feature.title }}
							</b>

							<span
								class="desk-faint"
							>
								{{ feature.desc }}
							</span>
						</div>
					</div>

					<ChButton
						size="lg"
						data-action="next"
						@click="goNext"
					>
						开始设置
					</ChButton>
				</section>
				<section
					v-else-if="stepKey === 'deploy'"
					key="deploy"
					class="onboard__panel"
				>
					<h2
						class="onboard__title"
					>
						部署后台服务
					</h2>

					<p
						class="onboard__lead onboard__lead--left"
					>
						DeskLink 需要安装两个后台服务，开机后自动运行，这样本机才能随时被远程控制。点"继续"后系统会弹出管理员授权框，输入本机密码即可。
					</p>

					<ChCard
						:reveal="false"
					>
						<ul
							class="onboard__guide"
						>
							<li>
								DeskLink 服务：保持网络连接、处理连接请求
							</li>

							<li>
								DeskLink Sunshine：采集屏幕画面并接收键鼠输入
							</li>
						</ul>
					</ChCard>

					<ChAlert
						v-if="setupState.deployStatus.state === 'bundle-not-installed'"
						type="warning"
						title="需要先安装 DeskLink"
						data-testid="deploy-bundle-hint"
					>
						{{ setupState.deployStatus.message }}
					</ChAlert>

					<ChAlert
						v-else-if="setupState.deployError !== ''"
						type="error"
						title="部署没有完成"
						data-testid="deploy-error"
					>
						{{ deployErrorText }}
					</ChAlert>

					<div
						class="onboard__nav"
					>
						<ChButton
							variant="ghost"
							@click="goPrev"
						>
							上一步
						</ChButton>

						<ChButton
							data-action="deploy"
							:loading="setupState.isDeploying"
							:disabled="setupState.deployStatus.state === 'bundle-not-installed'"
							@click="continueDeploy"
						>
							继续
						</ChButton>
					</div>
				</section>

				<section
					v-else-if="stepKey === 'permission'"
					key="permission"
					class="onboard__panel"
				>
					<div
						class="onboard__panel-head"
					>
						<div>
							<h2
								class="onboard__title"
							>
								系统权限
							</h2>

							<p
								class="onboard__lead onboard__lead--left"
							>
								被远程控制时需要读取屏幕画面并接收键鼠输入。
							</p>
						</div>
					</div>

					<div
						v-if="isMacos"
						key="macos"
						class="onboard__perm-list"
					>
						<ChCard
							v-for="permission in permissionItems"
							:key="permission.key"
							:reveal="false"
						>
							<div
								class="onboard__perm"
							>
								<span
									class="onboard__perm-icon"
									v-html="permission.icon"
								>
								</span>

								<div
									class="onboard__perm-text"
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

						<ChAlert
							v-if="setupState.permissionError !== ''"
							type="error"
							title="系统设置没有打开或权限检测失败"
							data-testid="permission-error"
						>
							{{ setupState.permissionError }}
						</ChAlert>

						<ChAlert
							v-if="isHostReady"
							type="success"
							title="可以被远程控制了"
							data-testid="permission-ready"
						>
							屏幕录制与辅助功能都已授权。
						</ChAlert>

						<ChCollapse>
							<ChCollapseItem
								name="unsigned"
								title="提示'无法打开 DeskLink，因为无法验证开发者'？"
							>
								<ol
									class="onboard__guide"
								>
									<li>
										在"应用程序"里按住 Control 点击 DeskLink，选择"打开"。
									</li>

									<li>
										或者打开 系统设置 > 隐私与安全性，在页面底部点"仍要打开"。
									</li>

									<li>
										再次确认"打开"，之后就不会再提示。
									</li>
								</ol>
							</ChCollapseItem>

							<ChCollapseItem
								name="update"
								title="更新后权限失效了？"
							>
								<p
									class="onboard__guide-text"
								>
									未签名的应用每次更新后，macOS 会把它当成新应用。请在 系统设置 > 隐私与安全性 中先选中旧的 DeskLink 条目点"-"移除，再重新添加并勾选"屏幕录制"和"辅助功能"。DeskLink 检测到权限失效时会自动弹出提示。
								</p>
							</ChCollapseItem>
						</ChCollapse>
					</div>

					<div
						v-else
						key="windows"
					>
						<ChAlert
							type="success"
							title="Windows 无需额外授权"
						>
							安装器已注册 desk-link 服务并添加防火墙规则。如果 Windows 防火墙弹窗询问，请选择"允许访问"。
						</ChAlert>
					</div>

					<div
						class="onboard__nav"
					>
						<ChButton
							variant="ghost"
							@click="goPrev"
						>
							上一步
						</ChButton>

						<ChButton
							data-action="next"
							@click="goNext"
						>
							{{ isHostReady ? "继续" : "暂不授权" }}
						</ChButton>
					</div>
				</section>

				<section
					v-else-if="stepKey === 'login'"
					key="login"
					class="onboard__panel onboard__panel--center"
				>
					<h2
						class="onboard__title"
					>
						登录 Tailscale
					</h2>

					<p
						class="onboard__lead"
					>
						登录后，同一账号下的电脑会自动出现在设备列表里，可以跨网络一键连接。
					</p>

					<div
						class="onboard__login"
					>
						<Transition
							name="desk-swap"
							mode="out-in"
						>
							<div
								v-if="loginPhase === 'idle'"
								key="idle"
								class="onboard__login-box"
							>
								<ChButton
									size="lg"
									data-action="login"
									:disabled="!deskStatus.isServiceAvailable"
									@click="beginLogin"
								>
									登录 Tailscale
								</ChButton>

								<span
									class="desk-faint"
								>
									支持 Google、Microsoft、GitHub、Apple 账号
								</span>
							</div>

							<div
								v-else-if="loginPhase === 'waiting'"
								key="waiting"
								class="onboard__login-box"
							>
								<ChSpinner
									:size="28"
								/>

								<b>
									请在浏览器中完成登录
								</b>

								<span
									class="desk-faint"
								>
									完成登录后会自动进入下一步
								</span>

								<ChButton
									size="sm"
									variant="ghost"
									data-action="reopen-login"
									@click="reopenLogin"
								>
									重新打开登录页
								</ChButton>
							</div>

							<div
								v-else-if="loginPhase === 'approval'"
								key="approval"
								class="onboard__login-box"
							>
								<ChSpinner
									:size="28"
								/>

								<b>
									等待 tailnet 管理员批准本设备
								</b>

								<span
									class="desk-faint"
								>
									批准后会自动进入下一步
								</span>
							</div>

							<div
								v-else-if="loginPhase === 'success'"
								key="success"
								class="onboard__login-box"
							>
								<span
									class="onboard__ok"
									v-html="ICONS.check"
								>
								</span>

								<b>
									已登录 {{ deskData.account.email }}
								</b>

								<span
									class="desk-faint"
								>
									本机已加入网络 {{ deskData.account.tailnetName }}
								</span>

								<ChButton
									data-action="next"
									@click="goNext"
								>
									继续
								</ChButton>
							</div>

							<div
								v-else
								key="error"
								class="onboard__login-box"
							>
								<span
									class="onboard__fail"
									v-html="ICONS.x"
								>
								</span>

								<b>
									登录没有完成
								</b>

								<span
									class="desk-faint"
									data-testid="login-error"
								>
									{{ loginErrorText }}
								</span>

								<ChButton
									data-action="retry-login"
									:disabled="!deskStatus.isServiceAvailable"
									@click="beginLogin"
								>
									重试
								</ChButton>
							</div>
						</Transition>
					</div>

					<p
						v-if="!deskStatus.isServiceAvailable"
						class="onboard__service-tip"
						data-testid="service-message"
					>
						{{ serviceTipText }}
					</p>

					<ChButton
						variant="ghost"
						data-action="skip-login"
						@click="skipLogin"
					>
						不登录，用连接码连接
					</ChButton>
				</section>

				<section
					v-else-if="stepKey === 'host'"
					key="host"
					class="onboard__panel"
				>
					<h2
						class="onboard__title"
					>
						允许本机被远程控制？
					</h2>

					<p
						class="onboard__lead onboard__lead--left"
					>
						开启后，你的其他设备可以直接连接这台电脑；其他人需要输入本机的临时连接码或固定密码。随时可以在设置里关闭。
					</p>

					<ChCard
						:reveal="false"
					>
						<ChSwitch
							:model-value="deskStatus.isRemoteControlAllowed"
							data-testid="onboard-allow"
							@update:model-value="changeRemoteControl"
						>
							允许本机被远程控制
						</ChSwitch>

						<div
							class="desk-expand"
							:class="{
								'is-open': deskStatus.isRemoteControlAllowed,
							}"
						>
							<div
								class="desk-expand__inner"
							>
								<div
									class="desk-expand__content onboard__code"
								>
									<span
										class="desk-faint"
									>
										本机临时连接码
									</span>

									<b
										class="desk-mono onboard__code-value"
									>
										{{ prototypeState.connectCode }}
									</b>

									<span
										class="desk-faint"
									>
										每 5 分钟自动更换，也可以在首页手动刷新
									</span>
								</div>
							</div>
						</div>
					</ChCard>

					<div
						class="onboard__nav"
					>
						<ChButton
							variant="ghost"
							@click="goPrev"
						>
							上一步
						</ChButton>

						<ChButton
							data-action="next"
							@click="goNext"
						>
							继续
						</ChButton>
					</div>
				</section>

				<section
					v-else
					key="done"
					class="onboard__panel onboard__panel--center"
				>
					<Transition
						name="desk-pop"
						appear
					>
						<span
							class="onboard__ok onboard__ok--large"
							v-html="ICONS.check"
						>
						</span>
					</Transition>

					<h2
						class="onboard__title"
					>
						设置完成
					</h2>

					<ChDescriptions
						:items="summaryItems"
						:columns="1"
						bordered
					/>

					<ChButton
						size="lg"
						data-action="finish"
						@click="finishOnboarding"
					>
						进入设备列表
					</ChButton>
				</section>
			</Transition>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import { toast } from "@/components";
import { ONBOARDING_STEPS, PERMISSION_POLL_MS } from "@/constants";
import { ONBOARDING_COMPLETED_KEY } from "@/router";
import {
	deskData,
	deskStatus,
	isHostReady,
	openPermissionSettings,
	prototypeState,
	refreshPermissionStatus,
	reopenLoginPage,
	runDeploy,
	setRemoteControlAllowed,
	setupState,
	startLogin,
} from "@/store";
import { ICONS } from "@/utils/icons";

import type { PermissionKind, PermissionState } from "@/types";

type LoginPhase = "idle" | "waiting" | "approval" | "success" | "error";

type StepKey = (typeof ONBOARDING_STEPS)[number]["key"];

interface PermissionItem {
	key: string;
	kind: PermissionKind;
	title: string;
	desc: string;
	icon: string;
	state: PermissionState;
}

const FEATURES = [
	{
		title: "同账号一键连接",
		desc: "内置 Tailscale，跨网络直连",
		icon: ICONS.globe,
	},

	{
		title: "低延迟串流",
		desc: "内置 Sunshine 与 Moonlight",
		icon: ICONS.zap,
	},

	{
		title: "IP + 连接码",
		desc: "不登录也能临时协助",
		icon: ICONS.key,
	},
];

const PERMISSION_STATUS_TEXT: Record<PermissionState, string> = {
	missing: "未授权",
	granted: "已授权",
	"not-required": "无需授权",
};

const DEPLOY_CANCELED_TEXT = "已取消管理员授权";

const DEFAULT_SERVICE_TIP = "后台服务不可用，暂时无法登录";

const route = useRoute();

const router = useRouter();

const stepKey = ref<StepKey>(route.query.step === "deploy" ? "deploy" : "welcome");

const direction = ref<"next" | "prev">("next");

const hasRequestedLogin = ref(false);

const localLoginError = ref("");

let permissionTimer: ReturnType<typeof setInterval> | null = null;

const isMacos = computed(() => setupState.deployStatus.state !== "unsupported");

const visibleSteps = computed(() => {
	const steps = [];

	for (const step of ONBOARDING_STEPS) {
		if (step.key === "deploy" && !isMacos.value) {
			continue;
		}

		steps.push(step);
	}

	return steps;
});

const stepIndex = computed(() => {
	const index = visibleSteps.value.findIndex((step) => step.key === stepKey.value);

	return Math.max(index, 0);
});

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

const deployErrorText = computed(() => {
	if (setupState.deployError.includes(DEPLOY_CANCELED_TEXT)) {
		return `${DEPLOY_CANCELED_TEXT}，点继续重试`;
	}

	return `部署失败：${setupState.deployError}`;
});

const loginErrorText = computed(() => {
	if (deskStatus.loginError !== "") {
		return deskStatus.loginError;
	}

	return localLoginError.value;
});

const serviceTipText = computed(() => {
	if (deskStatus.serviceMessage !== "") {
		return deskStatus.serviceMessage;
	}

	return DEFAULT_SERVICE_TIP;
});

const loginPhase = computed<LoginPhase>(() => {
	if (deskStatus.nodeState === "running") {
		return "success";
	}

	if (deskStatus.nodeState === "needs-machine-auth") {
		return "approval";
	}

	if (loginErrorText.value !== "") {
		return "error";
	}

	if (deskStatus.isLoginPending || hasRequestedLogin.value) {
		return "waiting";
	}

	return "idle";
});

const summaryItems = computed(() => [
	{
		label: "账号",
		value: deskStatus.nodeState === "running" ? deskData.account.email : "未登录（仅连接码）",
	},

	{
		label: "系统权限",
		value: isHostReady.value ? "已全部授权" : "部分未授权，被控时会再次提示",
	},

	{
		label: "允许被远程控制",
		value: deskStatus.isRemoteControlAllowed ? "已开启" : "已关闭",
	},
]);

watch(() => deskStatus.nodeState, (state) => {
	if (stepKey.value === "login" && state === "running") {
		goNext();
	}
});

watch(stepKey, (key) => {
	stopPermissionPolling();

	if (key === "permission") {
		startPermissionPolling();
	}
}, {
	immediate: true,
});

onMounted(() => {
	window.addEventListener("focus", handleWindowFocus);
	document.addEventListener("visibilitychange", handleVisibilityChange);
});

onBeforeUnmount(() => {
	window.removeEventListener("focus", handleWindowFocus);
	document.removeEventListener("visibilitychange", handleVisibilityChange);
	stopPermissionPolling();
});

/**
 * 前进到下一步
 */
function goNext(): void {
	const nextIndex = Math.min(stepIndex.value + 1, visibleSteps.value.length - 1);

	direction.value = "next";
	stepKey.value = visibleSteps.value[nextIndex].key;
}

/**
 * 回到上一步
 */
function goPrev(): void {
	const previousIndex = Math.max(stepIndex.value - 1, 0);

	direction.value = "prev";
	stepKey.value = visibleSteps.value[previousIndex].key;
}

/**
 * 窗口重新获得焦点时重新检测权限，用户从系统设置回来后立刻生效
 */
function handleWindowFocus(): void {
	refreshPermissionStatus();
}

/**
 * 页面从后台切回前台时重新检测权限
 */
function handleVisibilityChange(): void {
	if (document.visibilityState === "visible") {
		refreshPermissionStatus();
	}
}

/**
 * 进入权限页时立即检测一次，并按固定间隔继续检测
 */
function startPermissionPolling(): void {
	refreshPermissionStatus();
	permissionTimer = setInterval(() => {
		refreshPermissionStatus();
	}, PERMISSION_POLL_MS);
}

/**
 * 清除权限检测计时器
 */
function stopPermissionPolling(): void {
	if (permissionTimer) {
		clearInterval(permissionTimer);
		permissionTimer = null;
	}
}

/**
 * 触发管理员授权部署，部署完成后自动进入权限页
 */
async function continueDeploy(): Promise<void> {
	if (setupState.deployStatus.state !== "ready") {
		await runDeploy();
	}

	if (setupState.deployStatus.state === "ready" && setupState.deployError === "") {
		goNext();
	}
}

/**
 * 打开系统设置中对应权限的页面，失败原因由 setupState.permissionError 呈现
 * @param kind 权限类型
 */
function grantPermission(kind: PermissionKind): void {
	void openPermissionSettings(kind);
}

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
 * 写入引导已完成标记，本地存储不可用时跳过
 */
function markOnboardingCompleted(): void {
	try {
		localStorage.setItem(ONBOARDING_COMPLETED_KEY, "1");
	} catch {
		// 本地存储不可用时只影响下次启动是否再次进入引导
	}
}

/**
 * 发起 Tailscale 登录，异常时记录错误文案允许重试
 */
async function beginLogin(): Promise<void> {
	localLoginError.value = "";
	hasRequestedLogin.value = true;

	try {
		await startLogin();
	} catch (error) {
		localLoginError.value = getErrorText(error);
	}
}

/**
 * 重新用浏览器打开登录页，异常时记录错误文案
 */
async function reopenLogin(): Promise<void> {
	try {
		await reopenLoginPage();
	} catch (error) {
		localLoginError.value = getErrorText(error);
	}
}

/**
 * 跳过登录并跳转连接码页面
 */
function skipLogin(): void {
	markOnboardingCompleted();
	void router.push("/connect-code");
}

/**
 * 修改是否允许被远程控制，失败时提示原因，开关由 store 回滚
 * @param isAllowed 是否允许
 */
async function changeRemoteControl(isAllowed: boolean): Promise<void> {
	try {
		await setRemoteControlAllowed(isAllowed);
	} catch (error) {
		toast.error(`设置失败，已恢复原状态：${getErrorText(error)}`);
	}
}

/**
 * 完成引导并进入设备列表
 */
function finishOnboarding(): void {
	markOnboardingCompleted();
	void router.push("/devices");
}
</script>

<style scoped>
.onboard {
	display: flex;
	flex-direction: column;
	height: 100%;
	background: var(--ch-surface);
}

.onboard__steps {
	padding: 24px 120px 8px;
}

.onboard__stage {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	overflow-x: hidden;
}

.onboard__panel {
	display: grid;
	gap: 16px;
	max-width: 640px;
	margin: 0 auto;
	padding: 28px 24px 40px;
}

.onboard__panel--center {
	justify-items: center;
	text-align: center;
}

.onboard__panel-head {
	display: flex;
	align-items: flex-start;
	justify-content: space-between;
	gap: 16px;
}

.onboard__hero {
	height: 60px;
	margin-bottom: 4px;
	animation: onboard-hero-in calc(var(--desk-d-slow) * 2) var(--desk-ease) both;
}

@keyframes onboard-hero-in {
	from {
		opacity: 0;
		transform: translateY(10px) scale(0.96);
		filter: blur(4px);
	}

	to {
		opacity: 1;
		transform: none;
		filter: none;
	}
}

@media (prefers-reduced-motion: reduce) {
	.onboard__hero {
		animation: none;
	}
}

.onboard__title {
	margin: 0;
	font-size: 22px;
}

.onboard__lead {
	max-width: 520px;
	margin: 0;
	color: var(--ch-text-2);
	line-height: 1.7;
}

.onboard__lead--left {
	text-align: left;
}

.onboard__features {
	display: grid;
	grid-template-columns: repeat(3, 1fr);
	gap: 12px;
	width: 100%;
	margin: 8px 0;
}

.onboard__feature {
	display: grid;
	justify-items: center;
	gap: 4px;
	padding: 16px 8px;
	border: 1px solid var(--ch-border);
	border-radius: var(--ch-radius);
}

.onboard__feature-icon {
	display: flex;
	color: var(--ch-primary);
}

.onboard__feature-icon :deep(svg) {
	width: 22px;
	height: 22px;
}

.onboard__login {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 100%;
	min-height: 200px;
	border: 1px dashed var(--ch-border-strong);
	border-radius: var(--ch-radius-lg);
}

.onboard__login-box {
	display: grid;
	justify-items: center;
	gap: 8px;
}

.onboard__row {
	display: flex;
	gap: 4px;
}

.onboard__service-tip {
	margin: 0;
	color: var(--ch-danger);
}

.onboard__ok,
.onboard__fail {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 44px;
	height: 44px;
	border-radius: 50%;
	background: var(--ch-success);
	color: var(--ch-on-primary);
}

.onboard__fail {
	background: var(--ch-danger);
}

.onboard__ok :deep(svg),
.onboard__fail :deep(svg) {
	width: 22px;
	height: 22px;
}

.onboard__ok--large {
	width: 64px;
	height: 64px;
}

.onboard__perm-list {
	display: grid;
	gap: 12px;
}

.onboard__perm {
	display: flex;
	align-items: center;
	gap: 12px;
}

.onboard__perm-icon {
	display: flex;
	color: var(--ch-primary);
}

.onboard__perm-icon :deep(svg) {
	width: 22px;
	height: 22px;
}

.onboard__perm-text {
	flex: 1;
	display: grid;
	gap: 2px;
}

.onboard__guide {
	display: grid;
	gap: 6px;
	margin: 0;
	padding-left: 18px;
}

.onboard__guide-text {
	margin: 0;
}

.onboard__code {
	display: grid;
	gap: 4px;
	padding-top: 14px;
}

.onboard__code-value {
	font-size: 26px;
	letter-spacing: 0.08em;
}

.onboard__nav {
	display: flex;
	justify-content: space-between;
	margin-top: 8px;
}
</style>
