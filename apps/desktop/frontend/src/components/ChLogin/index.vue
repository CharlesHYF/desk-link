<!--
登录面板，支持密码、验证码与扫码三种方式滑动切换以及第三方登录
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-login"
	>
		<div
			class="ch-login__brand"
		>
			<span
				class="ch-login__logo"
			>
				{{ brand.slice(0, BRAND_MAX_LENGTH) }}
			</span>

			<div>
				<b>
					{{ title }}
				</b>

				<span>
					{{ subtitle }}
				</span>
			</div>
		</div>

		<div
			class="ch-login__tabs"
			role="tablist"
		>
			<span
				class="ch-login__ink"
				:class="{
					'is-ready': ink.isReady,
				}"
				:style="{
					width: `${ink.width}px`,
					transform: `translateX(${ink.offset}px)`,
				}"
			>
			</span>

			<button
				v-for="(tab, tabIndex) in LOGIN_TABS"
				:key="tab.value"
				:ref="(element) => setTabElement(element, tabIndex)"
				type="button"
				role="tab"
				:class="{
					'is-on': activeTab === tab.value,
				}"
				:aria-selected="activeTab === tab.value"
				@click="switchTab(tab.value)"
			>
				{{ tab.label }}
			</button>
		</div>

		<div
			class="ch-login__panes"
			:data-dir="paneDirection"
		>
			<form
				class="ch-login__pane"
				:class="getPaneClass('pwd')"
				novalidate
				@submit.prevent="submitPassword"
			>
				<label
					class="ch-login__field"
					:class="{
						'is-error': shakingFields.account,
					}"
				>
					<span>
						账号
					</span>

					<input
						v-model="account"
						name="account"
						autocomplete="username"
						placeholder="邮箱 / 手机号"
						@input="clearFieldError('account')"
					/>

					<em>
						{{ fieldErrors.account }}
					</em>
				</label>

				<label
					class="ch-login__field"
					:class="{
						'is-error': shakingFields.password,
					}"
				>
					<span>
						密码
					</span>

					<div
						class="ch-login__pwd"
					>
						<input
							v-model="password"
							name="password"
							:type="isPasswordVisible ? 'text' : 'password'"
							autocomplete="current-password"
							placeholder="至少 6 位"
							@input="clearFieldError('password')"
						/>

						<button
							type="button"
							class="ch-login__eye"
							:aria-label="isPasswordVisible ? '隐藏密码' : '显示密码'"
							@click="isPasswordVisible = !isPasswordVisible"
							v-html="isPasswordVisible ? ICONS.eyeOff : ICONS.eye"
						>
						</button>
					</div>

					<em>
						{{ fieldErrors.password }}
					</em>
				</label>

				<div
					class="ch-login__row"
				>
					<ChCheckbox
						v-model="isRemembered"
					>
						记住我
					</ChCheckbox>

					<a
						href="#"
						@click.prevent
					>
						忘记密码？
					</a>
				</div>

				<button
					type="submit"
					class="ch-btn ch-btn--primary ch-btn--lg is-block ch-login__submit"
					:class="getSubmitClass('pwd')"
					:disabled="submitStates.pwd !== 'idle'"
				>
					<span
						class="ch-btn__fx"
					>
					</span>

					<span
						class="ch-btn__label"
					>
						<span
							v-if="submitStates.pwd === 'loading'"
							class="ch-spinner"
						>
						</span>

						<span
							v-if="submitStates.pwd === 'success'"
							class="ch-login__ok"
							v-html="ICONS.check"
						>
						</span>

						<span>
							{{ getSubmitText("pwd", "登录") }}
						</span>
					</span>
				</button>
			</form>

			<form
				class="ch-login__pane"
				:class="getPaneClass('sms')"
				novalidate
				@submit.prevent="submitSms"
			>
				<label
					class="ch-login__field"
					:class="{
						'is-error': shakingFields.phone,
					}"
				>
					<span>
						手机号
					</span>

					<input
						v-model="phone"
						name="phone"
						inputmode="tel"
						placeholder="请输入手机号"
						@input="clearFieldError('phone')"
					/>

					<em>
						{{ fieldErrors.phone }}
					</em>
				</label>

				<label
					class="ch-login__field"
					:class="{
						'is-error': shakingFields.code,
					}"
				>
					<span>
						验证码
					</span>

					<div
						class="ch-login__code"
					>
						<input
							v-model="smsCode"
							name="code"
							inputmode="numeric"
							:maxlength="SMS_CODE_LENGTH"
							placeholder="6 位验证码"
							@input="clearFieldError('code')"
						/>

						<button
							type="button"
							class="ch-btn ch-btn--secondary"
							:disabled="smsRemain > 0"
							@click="sendSmsCode"
						>
							<span
								class="ch-btn__fx"
							>
							</span>

							<span
								class="ch-btn__label"
							>
								{{ smsButtonText }}
							</span>
						</button>
					</div>

					<em>
						{{ fieldErrors.code }}
					</em>
				</label>

				<button
					type="submit"
					class="ch-btn ch-btn--primary ch-btn--lg is-block ch-login__submit"
					:class="getSubmitClass('sms')"
					:disabled="submitStates.sms !== 'idle'"
				>
					<span
						class="ch-btn__fx"
					>
					</span>

					<span
						class="ch-btn__label"
					>
						<span
							v-if="submitStates.sms === 'loading'"
							class="ch-spinner"
						>
						</span>

						<span
							v-if="submitStates.sms === 'success'"
							class="ch-login__ok"
							v-html="ICONS.check"
						>
						</span>

						<span>
							{{ getSubmitText("sms", "登录 / 注册") }}
						</span>
					</span>
				</button>
			</form>

			<div
				class="ch-login__pane"
				:class="getPaneClass('qr')"
			>
				<div
					class="ch-login__qr"
				>
					<div
						class="ch-login__qrbox"
						:class="{
							'is-refresh': isQrRefreshing,
						}"
					>
						<svg
							viewBox="-1 -1 23 23"
							class="ch-login__qrsvg"
						>
							<rect
								v-for="cell in qrCells"
								:key="`${cell.x}-${cell.y}`"
								:x="cell.x"
								:y="cell.y"
								width="1"
								height="1"
							>
							</rect>
						</svg>

						<i
							class="ch-login__scan"
						>
						</i>
					</div>

					<span>
						使用 App 扫码登录
					</span>

					<button
						type="button"
						class="ch-btn ch-btn--ghost ch-btn--sm"
						@click="refreshQr"
					>
						<span
							class="ch-login__ok"
							v-html="ICONS.retry"
						>
						</span>

						<span>
							刷新二维码
						</span>
					</button>
				</div>
			</div>
		</div>

		<div
			class="ch-login__or"
		>
			<span>
				其他方式登录
			</span>
		</div>

		<div
			class="ch-login__sso"
			:class="{
				'is-single': providerList.length === 1,
			}"
		>
			<button
				v-for="provider in providerList"
				:key="provider"
				type="button"
				class="ch-login__oauth"
				:class="{
					'is-loading': loadingProvider === provider,
				}"
				:style="{
					'--b': LOGIN_BRANDS[provider].color,
				}"
				:aria-label="LOGIN_BRANDS[provider].name"
				@click="startOauth(provider)"
			>
				<span
					class="ch-login__ok"
					v-html="LOGIN_BRANDS[provider].icon"
				>
				</span>

				<span>
					{{ providerList.length === 1 ? `使用 ${LOGIN_BRANDS[provider].name} 登录` : LOGIN_BRANDS[provider].name }}
				</span>
			</button>
		</div>

		<div
			class="ch-login__foot"
		>
			<span>
				还没有账号？
			</span>

			<a
				href="#"
				@click.prevent
			>
				立即注册
			</a>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";

import ChCheckbox from "@/components/ChCheckbox/index.vue";
import { ICONS } from "@/utils/icons";

import type { ComponentPublicInstance } from "vue";
import type { LoginMethod, LoginPayload, LoginProvider } from "@/types";

type SubmitState = "idle" | "loading" | "success";

type LoginField = "account" | "password" | "phone" | "code";

interface LoginProps {
	brand?: string;
	title?: string;
	subtitle?: string;
	providers?: string;
}

interface QrCell {
	x: number;
	y: number;
}

interface BrandInfo {
	name: string;
	color: string;
	icon: string;
}

const BRAND_MAX_LENGTH = 2;

const SMS_CODE_LENGTH = 6;

const SMS_COUNTDOWN_SECONDS = 60;

const MIN_PASSWORD_LENGTH = 6;

const SUBMIT_DELAY_MS = 1100;

const SUCCESS_RESET_MS = 1600;

const OAUTH_LOADING_MS = 1200;

const QR_REFRESH_MS = 380;

const MS_PER_SECOND = 1000;

const QR_SIZE = 21;

const QR_FINDER_SIZE = 7;

const QR_FINDER_OFFSET = 14;

const QR_FINDER_EDGE = 6;

const QR_FINDER_CORE_MIN = 1;

const QR_FINDER_CORE_MAX = 5;

const QR_FILL_RATIO = 0.52;

const RANDOM_MULTIPLIER = 16807;

const RANDOM_MODULUS = 2147483647;

const PHONE_PATTERN = /^1\d{10}$/;

const SMS_CODE_PATTERN = /^\d{6}$/;

const LOGIN_TABS: Array<{ label: string; value: LoginMethod }> = [
	{
		label: "密码登录",
		value: "pwd",
	},

	{
		label: "验证码",
		value: "sms",
	},

	{
		label: "扫码",
		value: "qr",
	},
];

const LOGIN_BRANDS: Record<LoginProvider, BrandInfo> = {
	feishu: {
		name: "飞书",
		color: "#3370ff",
		icon: "<svg viewBox=\"0 0 48 48\" fill=\"none\" xmlns=\"http://www.w3.org/2000/svg\"><path d=\"M10 8c0 1 7 3.5 14.745 16.744 0 0 4.184-4.363 6.255-5.744 1.5-1 2.712-1.332 2.712-1.332C33.712 15.156 29.5 8 28 8z\" fill=\"#00d6b9\"/><path d=\"M43.5 18.5c-1-.667-3.65-1.771-6.5-1.5a15 15 0 0 0-3.288.668S32.5 18 31 19c-2.07 1.38-6.255 5.744-6.255 5.744-1.428 1.397-3.05 2.732-5.245 3.756 0 0 7 3 11.5 3 5.063 0 7-3.5 7-3.5 1.5-3.305 3.5-7 5.5-9.5\" fill=\"#163c9a\"/><path d=\"M4 17.5v17c0 1 6 5.5 15 5.5 10 0 17.05-7.705 19-12 0 0-1.937 3.5-7 3.5-4.5 0-11.5-3-11.5-3-5.117-2.239-10.03-6.577-12.906-9.117C4.974 17.953 4 17.093 4 17.5\" fill=\"#3370ff\"/></svg>",
	},
	wechat: {
		name: "微信",
		color: "#07c160",
		icon: "<svg viewBox=\"0 0 24 24\" fill=\"#07c160\"><path d=\"M9.2 4C5.2 4 2 6.7 2 10c0 1.9 1 3.6 2.7 4.7L4 17l2.6-1.3c.8.2 1.7.4 2.6.4h.6a5.3 5.3 0 01-.2-1.4c0-3.4 3.2-6.1 7.1-6.1h.5C16.5 5.9 13.2 4 9.2 4zM6.7 8.9a1 1 0 110-2 1 1 0 010 2zm5 0a1 1 0 110-2 1 1 0 010 2z\"/><path d=\"M22 14.7c0-2.8-2.7-5-6-5s-6 2.2-6 5 2.7 5 6 5c.7 0 1.4-.1 2-.3l2 1.1-.5-1.8c1.5-1 2.5-2.4 2.5-4zm-8-.9a.8.8 0 110-1.6.8.8 0 010 1.6zm4 0a.8.8 0 110-1.6.8.8 0 010 1.6z\"/></svg>",
	},
	github: {
		name: "GitHub",
		color: "#18181a",
		icon: "<svg viewBox=\"0 0 16 16\" fill=\"currentColor\"><path d=\"M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z\"/></svg>",
	},
	google: {
		name: "Google",
		color: "#4285f4",
		icon: "<svg viewBox=\"0 0 24 24\"><path fill=\"#4285f4\" d=\"M21.6 12.2c0-.7-.1-1.4-.2-2H12v3.8h5.4a4.6 4.6 0 01-2 3v2.5h3.2c1.9-1.7 3-4.3 3-7.3z\"/><path fill=\"#34a853\" d=\"M12 22c2.7 0 5-.9 6.6-2.4l-3.2-2.5c-.9.6-2 1-3.4 1-2.6 0-4.8-1.8-5.6-4.1H3.1v2.6A10 10 0 0012 22z\"/><path fill=\"#fbbc05\" d=\"M6.4 14c-.2-.6-.3-1.3-.3-2s.1-1.4.3-2V7.4H3.1a10 10 0 000 9.2L6.4 14z\"/><path fill=\"#ea4335\" d=\"M12 5.9c1.5 0 2.8.5 3.8 1.5l2.9-2.9A10 10 0 003.1 7.4L6.4 10c.8-2.4 3-4.1 5.6-4.1z\"/></svg>",
	},
};

const props = withDefaults(defineProps<LoginProps>(), {
	brand: "CH",
	title: "欢迎回来",
	subtitle: "登录以继续使用",
	providers: "feishu,wechat,github,google",
});

const emit = defineEmits<{
	login: [payload: LoginPayload];
	oauth: [provider: LoginProvider];
}>();

const activeTab = ref<LoginMethod>("pwd");
const paneDirection = ref<"next" | "prev">("next");
const account = ref("");
const password = ref("");
const phone = ref("");
const smsCode = ref("");
const isRemembered = ref(false);
const isPasswordVisible = ref(false);
const isQrRefreshing = ref(false);
const qrSeed = ref(3);
const smsRemain = ref(0);
const hasSentSms = ref(false);
const loadingProvider = ref<LoginProvider | "">("");
const tabElements: Array<HTMLElement | null> = [];
const fieldErrors = reactive<Record<LoginField, string>>({
	account: "",
	password: "",
	phone: "",
	code: "",
});
const shakingFields = reactive<Record<LoginField, boolean>>({
	account: false,
	password: false,
	phone: false,
	code: false,
});
const submitStates = reactive<Record<"pwd" | "sms", SubmitState>>({
	pwd: "idle",
	sms: "idle",
});
const ink = reactive({
	offset: 0,
	width: 0,
	isReady: false,
});
const timers = new Set<ReturnType<typeof setTimeout>>();
let smsTimer: ReturnType<typeof setInterval> | null = null;

const providerList = computed<LoginProvider[]>(() => {
	const providers: LoginProvider[] = [];

	for (const name of props.providers.split(",")) {
		const trimmed = name.trim();

		if (Object.prototype.hasOwnProperty.call(LOGIN_BRANDS, trimmed)) {
			providers.push(trimmed as LoginProvider);
		}
	}

	return providers;
});

const qrCells = computed<QrCell[]>(() => buildQrCells(qrSeed.value));

const smsButtonText = computed(() => {
	if (smsRemain.value > 0) {
		return `${smsRemain.value} 秒后重发`;
	}

	return hasSentSms.value ? "重新获取" : "获取验证码";
});

onMounted(() => {
	void nextTick(measureInk);
});

onBeforeUnmount(() => {
	for (const timer of timers) {
		clearTimeout(timer);
	}

	if (smsTimer !== null) {
		clearInterval(smsTimer);
	}
});

/**
 * 按种子生成伪随机二维码格子，三个角固定为定位图案
 * @param seed 随机种子
 */
function buildQrCells(seed: number): QrCell[] {
	const cells: QrCell[] = [];
	let state = seed;

	const nextRandom = (): number => {
		state = (state * RANDOM_MULTIPLIER) % RANDOM_MODULUS;

		return state / RANDOM_MODULUS;
	};

	for (let y = 0; y < QR_SIZE; y++) {
		for (let x = 0; x < QR_SIZE; x++) {
			const isFinder = (x < QR_FINDER_SIZE && y < QR_FINDER_SIZE)
				|| (x > QR_FINDER_OFFSET - 1 && y < QR_FINDER_SIZE)
				|| (x < QR_FINDER_SIZE && y > QR_FINDER_OFFSET - 1);
			const localX = x % QR_FINDER_OFFSET;
			const localY = y % QR_FINDER_OFFSET;
			const isFinderBorder = localX === 0 || localX === QR_FINDER_EDGE || localY === 0 || localY === QR_FINDER_EDGE;
			const isFinderCore = localX > QR_FINDER_CORE_MIN && localX < QR_FINDER_CORE_MAX && localY > QR_FINDER_CORE_MIN && localY < QR_FINDER_CORE_MAX;
			let isFilled = false;

			if (isFinder) {
				isFilled = isFinderBorder || isFinderCore;
			} else {
				isFilled = nextRandom() > QR_FILL_RATIO;
			}

			if (isFilled) {
				cells.push({
					x,
					y,
				});
			}
		}
	}

	return cells;
}

/**
 * 延迟执行并在卸载时统一清理
 * @param task 任务
 * @param delay 延迟毫秒
 */
function scheduleTask(task: () => void, delay: number): void {
	const timer = setTimeout(() => {
		timers.delete(timer);
		task();
	}, delay);
	timers.add(timer);
}

/**
 * 记录标签按钮元素用于测量指示条
 * @param element 按钮元素
 * @param tabIndex 标签序号
 */
function setTabElement(element: Element | ComponentPublicInstance | null, tabIndex: number): void {
	tabElements[tabIndex] = element instanceof HTMLElement ? element : null;
}

/**
 * 测量当前标签并移动指示条
 */
function measureInk(): void {
	const activeIndex = LOGIN_TABS.findIndex((tab) => tab.value === activeTab.value);
	const element = tabElements[activeIndex];

	if (!element) {
		return;
	}

	ink.offset = element.offsetLeft;
	ink.width = element.offsetWidth;

	if (!ink.isReady) {
		requestAnimationFrame(() => {
			ink.isReady = true;
		});
	}
}

/**
 * 计算面板的进出场样式类
 * @param method 面板对应的登录方式
 */
function getPaneClass(method: LoginMethod): Record<string, boolean> {
	const paneIndex = LOGIN_TABS.findIndex((tab) => tab.value === method);
	const activeIndex = LOGIN_TABS.findIndex((tab) => tab.value === activeTab.value);

	return {
		"is-on": paneIndex === activeIndex,
		"is-left": paneIndex < activeIndex,
	};
}

/**
 * 切换登录方式并记录滑动方向
 * @param method 目标登录方式
 */
function switchTab(method: LoginMethod): void {
	const currentIndex = LOGIN_TABS.findIndex((tab) => tab.value === activeTab.value);
	const targetIndex = LOGIN_TABS.findIndex((tab) => tab.value === method);
	paneDirection.value = targetIndex > currentIndex ? "next" : "prev";
	activeTab.value = method;
	void nextTick(measureInk);
}

/**
 * 标记字段错误并重新触发抖动动画
 * @param field 字段
 * @param message 错误文案
 */
function showFieldError(field: LoginField, message: string): void {
	fieldErrors[field] = message;
	shakingFields[field] = false;
	requestAnimationFrame(() => {
		shakingFields[field] = true;
	});
}

/**
 * 输入时清除字段错误状态
 * @param field 字段
 */
function clearFieldError(field: LoginField): void {
	shakingFields[field] = false;
}

/**
 * 计算提交按钮的状态类
 * @param method 表单对应的登录方式
 */
function getSubmitClass(method: "pwd" | "sms"): Record<string, boolean> {
	return {
		"is-loading": submitStates[method] === "loading",
		"is-success": submitStates[method] === "success",
	};
}

/**
 * 生成提交按钮文案
 * @param method 表单对应的登录方式
 * @param idleText 空闲时的文案
 */
function getSubmitText(method: "pwd" | "sms", idleText: string): string {
	if (submitStates[method] === "loading") {
		return "登录中…";
	}

	if (submitStates[method] === "success") {
		return "登录成功";
	}

	return idleText;
}

/**
 * 发送验证码并开始 60 秒倒计时
 */
function sendSmsCode(): void {
	if (smsRemain.value > 0) {
		return;
	}

	if (!PHONE_PATTERN.test(phone.value)) {
		showFieldError("phone", "请先输入正确的手机号");

		return;
	}

	hasSentSms.value = true;
	smsRemain.value = SMS_COUNTDOWN_SECONDS;
	smsTimer = setInterval(() => {
		smsRemain.value--;

		if (smsRemain.value <= 0 && smsTimer !== null) {
			clearInterval(smsTimer);
			smsTimer = null;
		}
	}, MS_PER_SECOND);
}

/**
 * 刷新二维码图案
 */
function refreshQr(): void {
	isQrRefreshing.value = true;
	scheduleTask(() => {
		qrSeed.value++;
		isQrRefreshing.value = false;
	}, QR_REFRESH_MS);
}

/**
 * 发起第三方登录并短暂显示加载态
 * @param provider 第三方平台
 */
function startOauth(provider: LoginProvider): void {
	loadingProvider.value = provider;
	scheduleTask(() => {
		loadingProvider.value = "";
	}, OAUTH_LOADING_MS);
	emit("oauth", provider);
}

/**
 * 模拟登录请求，成功后短暂显示成功态
 * @param method 登录方式
 * @param accountName 账号
 */
function runLogin(method: "pwd" | "sms", accountName: string): void {
	submitStates[method] = "loading";
	scheduleTask(() => {
		submitStates[method] = "success";
		emit("login", {
			method,
			account: accountName,
		});
		scheduleTask(() => {
			submitStates[method] = "idle";
		}, SUCCESS_RESET_MS);
	}, SUBMIT_DELAY_MS);
}

/**
 * 校验并提交密码登录
 */
function submitPassword(): void {
	let isValid = true;

	if (!account.value.trim()) {
		showFieldError("account", "请输入账号");
		isValid = false;
	}

	if (password.value.length < MIN_PASSWORD_LENGTH) {
		showFieldError("password", "密码至少 6 位");
		isValid = false;
	}

	if (isValid) {
		runLogin("pwd", account.value.trim());
	}
}

/**
 * 校验并提交验证码登录
 */
function submitSms(): void {
	let isValid = true;

	if (!PHONE_PATTERN.test(phone.value)) {
		showFieldError("phone", "手机号格式不正确");
		isValid = false;
	}

	if (!SMS_CODE_PATTERN.test(smsCode.value)) {
		showFieldError("code", "请输入 6 位验证码");
		isValid = false;
	}

	if (isValid) {
		runLogin("sms", phone.value);
	}
}
</script>
