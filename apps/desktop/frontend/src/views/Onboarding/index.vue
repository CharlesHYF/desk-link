<!--
首次启动引导：欢迎、登录 Tailscale、系统权限、被控设置、完成
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="onboard"
	>
		<div
			class="onboard__steps"
		>
			<ChSteps
				:items="ONBOARDING_STEPS"
				:current="step"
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
					v-if="step === 0"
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
					v-else-if="step === 1"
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
									@click="startLogin"
								>
									使用浏览器登录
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
									已在浏览器中打开登录页
								</b>

								<span
									class="desk-faint"
								>
									完成登录后会自动回到这里
								</span>

								<div
									class="onboard__row"
								>
									<ChButton
										size="sm"
										variant="ghost"
										@click="startLogin"
									>
										重新打开浏览器
									</ChButton>

									<ChButton
										size="sm"
										variant="ghost"
										@click="setLoginPhase('idle')"
									>
										取消
									</ChButton>
								</div>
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
								>
									浏览器中取消了授权，或等待超过 5 分钟
								</span>

								<ChButton
									@click="startLogin"
								>
									重新登录
								</ChButton>
							</div>
						</Transition>
					</div>

					<ChButton
						variant="ghost"
						data-action="skip-login"
						@click="skipLogin"
					>
						跳过，不登录（仅使用 IP + 连接码）
					</ChButton>
				</section>

				<section
					v-else-if="step === 2"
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

						<ChTabs
							v-model="previewOs"
							:items="osItems"
							variant="pill"
						/>
					</div>

					<Transition
						name="desk-swap"
						mode="out-in"
					>
						<div
							v-if="previewOs === 'macos'"
							key="macos"
							class="onboard__perm-list"
						>
							<ChCard
								v-for="permission in permissions"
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
									</div>

									<Transition
										name="desk-swap"
										mode="out-in"
									>
										<ChTag
											:key="permission.status"
											:type="permission.status === 'granted' ? 'success' : 'warning'"
										>
											{{ PERMISSION_STATUS_TEXT[permission.status] }}
										</ChTag>
									</Transition>

									<ChButton
										size="sm"
										variant="secondary"
										:loading="permission.status === 'checking'"
										:disabled="permission.status === 'granted'"
										:data-action="`grant-${permission.key}`"
										@click="grantPermission(permission)"
									>
										打开系统设置
									</ChButton>
								</div>
							</ChCard>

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
										未签名的应用每次更新后，macOS 会把它当成新应用。请在 系统设置 > 隐私与安全性 中先移除旧的 DeskLink，再重新勾选一次"屏幕录制"和"辅助功能"。DeskLink 检测到权限失效时会自动弹出这个页面。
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
					</Transition>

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
							{{ isAllGranted || previewOs === 'windows' ? "继续" : "稍后授权，继续" }}
						</ChButton>
					</div>
				</section>

				<section
					v-else-if="step === 3"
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
							v-model="prototypeState.isAllowRemote"
							data-testid="onboard-allow"
						>
							允许本机被远程控制
						</ChSwitch>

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
						@click="router.push('/devices')"
					>
						进入设备列表
					</ChButton>
				</section>
			</Transition>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import { useRouter } from "vue-router";

import { ONBOARDING_STEPS, OS_OPTIONS } from "@/constants";
import { deskData, prototypeState } from "@/store";
import { ICONS } from "@/utils/icons";

import type { ViewState } from "@/types";

type LoginPhase = "idle" | "waiting" | "success" | "error";

interface PermissionItem {
	key: string;
	title: string;
	desc: string;
	icon: string;
	status: "missing" | "checking" | "granted";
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

const VIEW_TO_LOGIN: Record<ViewState, LoginPhase> = {
	empty: "idle",
	loading: "waiting",
	success: "success",
	error: "error",
};

const PERMISSION_STATUS_TEXT: Record<PermissionItem["status"], string> = {
	missing: "未授权",
	checking: "等待授权",
	granted: "已授权",
};

const LOGIN_WAIT_MS = 2200;

const PERMISSION_WAIT_MS = 1200;

const router = useRouter();

const step = ref(0);

const direction = ref<"next" | "prev">("next");

const loginPhase = ref<LoginPhase>("idle");

const previewOs = ref<string | number | boolean>("macos");

const osItems = [...OS_OPTIONS];

const permissions = reactive<PermissionItem[]>([
	{
		key: "screen",
		title: "屏幕录制",
		desc: "让远端看到本机画面",
		icon: ICONS.monitor,
		status: "missing",
	},

	{
		key: "accessibility",
		title: "辅助功能",
		desc: "让远端的键盘和鼠标操作生效",
		icon: ICONS.sliders,
		status: "missing",
	},
]);

let loginTimer: ReturnType<typeof setTimeout> | null = null;

const isAllGranted = computed(() => {
	for (const permission of permissions) {
		if (permission.status !== "granted") {
			return false;
		}
	}

	return true;
});

const summaryItems = computed(() => [
	{
		label: "账号",
		value: prototypeState.isSignedIn ? deskData.account.email : "未登录（仅连接码）",
	},

	{
		label: "系统权限",
		value: isAllGranted.value ? "已全部授权" : "部分未授权，被控时会再次提示",
	},

	{
		label: "允许被远程控制",
		value: prototypeState.isAllowRemote ? "已开启" : "已关闭",
	},
]);

watch(() => prototypeState.viewState, (state) => {
	if (step.value === 1) {
		setLoginPhase(VIEW_TO_LOGIN[state]);
	}
});

/**
 * 前进到下一步
 */
function goNext(): void {
	direction.value = "next";
	step.value = Math.min(step.value + 1, ONBOARDING_STEPS.length - 1);
}

/**
 * 回到上一步
 */
function goPrev(): void {
	direction.value = "prev";
	step.value = Math.max(step.value - 1, 0);
}

/**
 * 设置登录阶段并清理等待计时器
 * @param phase 登录阶段
 */
function setLoginPhase(phase: LoginPhase): void {
	if (loginTimer) {
		clearTimeout(loginTimer);
		loginTimer = null;
	}

	loginPhase.value = phase;
}

/**
 * 模拟打开浏览器登录，等待后成功
 */
function startLogin(): void {
	setLoginPhase("waiting");
	loginTimer = setTimeout(() => {
		loginPhase.value = "success";
		prototypeState.isSignedIn = true;
	}, LOGIN_WAIT_MS);
}

/**
 * 跳过登录，只使用连接码
 */
function skipLogin(): void {
	setLoginPhase("idle");
	prototypeState.isSignedIn = false;
	goNext();
}

/**
 * 模拟跳到系统设置授权，等待后变为已授权
 * @param permission 权限项
 */
function grantPermission(permission: PermissionItem): void {
	permission.status = "checking";
	setTimeout(() => {
		permission.status = "granted";
	}, PERMISSION_WAIT_MS);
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
