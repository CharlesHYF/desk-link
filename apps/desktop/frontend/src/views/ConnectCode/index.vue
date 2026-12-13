<!--
设备 ID 连接：输入伙伴的设备 ID，再在弹窗中输入验证码或固定密码后发起连接
创建日期：2026-12-04
修改日期：2026-12-12
-->
<template>
	<div
		class="code-page"
	>
		<header
			class="code-page__head"
		>
			<h2
				class="code-page__title"
			>
				用设备 ID 连接
			</h2>

			<p
				class="desk-muted code-page__lead"
			>
				对方没有登录同一账号时使用。请对方打开 DeskLink，在首页把"设备 ID + 验证码"告诉你。
			</p>
		</header>

		<ChCard
			class="code-page__card"
			:reveal="false"
		>
			<form
				class="code-page__form"
				novalidate
				@submit.prevent="openCodeDialog"
			>
				<ChInput
					v-model="deviceInput"
					label="伙伴的设备 ID"
					placeholder="例如 541 995 352"
					:disabled="phase === 'connecting'"
					data-testid="device-input"
				/>

				<div
					class="desk-expand"
					:class="{
						'is-open': phase === 'error' || phase === 'success' || phase === 'verify',
					}"
				>
					<div
						class="desk-expand__inner"
					>
						<div
							class="desk-expand__content"
						>
							<Transition
								name="desk-swap"
								mode="out-in"
							>
								<ChAlert
									v-if="phase === 'verify'"
									key="verify"
									type="warning"
									title="对方电脑的证书与上次连接时不同"
									data-testid="fingerprint-panel"
								>
									<p
										class="code-page__verify-text"
									>
										可能是对方重装了 DeskLink，也可能有人冒充对方电脑。验证码还没有发送，确认对方重装过再继续，否则请取消。
									</p>

									<div
										class="code-page__verify-actions"
									>
										<ChButton
											size="sm"
											data-action="confirm-fingerprint"
											@click="confirmFingerprint"
										>
											仍然连接
										</ChButton>

										<ChButton
											size="sm"
											variant="secondary"
											data-action="reject-fingerprint"
											@click="rejectFingerprint"
										>
											取消
										</ChButton>
									</div>
								</ChAlert>

								<ChAlert
									v-else-if="phase === 'error'"
									key="error"
									type="danger"
									:title="`无法连接到 ${formattedDeviceCode || '对方'}`"
									data-testid="connect-error"
								>
									{{ errorMessage || FALLBACK_ERROR_MESSAGE }}
								</ChAlert>

								<ChAlert
									v-else
									key="success"
									type="success"
									title="已连接"
								>
									对方已接受连接，正在打开串流窗口。
								</ChAlert>
							</Transition>
						</div>
					</div>
				</div>

				<div
					class="code-page__actions"
				>
					<ChButton
						native-type="submit"
						:disabled="!isDeviceCodeReady"
						:loading="phase === 'connecting'"
						:success="phase === 'success'"
						data-action="open-code-dialog"
					>
						{{ phase === "connecting" ? "连接中" : "连接" }}
					</ChButton>
				</div>

				<div
					class="code-page__hints"
				>
					<p
						class="desk-faint code-page__hint"
						data-testid="tailscale-hint"
					>
						{{ TAILSCALE_HINT }}
					</p>

					<p
						class="desk-faint code-page__hint"
						data-testid="lock-rule-hint"
					>
						{{ LOCK_RULE_HINT }}
					</p>
				</div>
			</form>
		</ChCard>

		<ChModal
			v-model="isCodeDialogOpen"
			title="输入验证码"
			width="420px"
			:close-on-overlay="phase !== 'connecting'"
			:show-close="phase !== 'connecting'"
		>
			<form
				class="code-page__dialog"
				novalidate
				@submit.prevent="submitCode"
			>
				<p
					class="desk-muted code-page__dialog-tip"
				>
					请输入 {{ formattedDeviceCode }} 上显示的验证码；对方只使用固定密码时请输入固定密码。
				</p>

				<ChInput
					v-model="secretInput"
					label="验证码或固定密码"
					placeholder="例如 PC4WKYFT"
					:error="dialogError"
					:disabled="phase === 'connecting'"
					data-testid="code-input"
				/>

				<p
					v-if="phase === 'connecting'"
					class="desk-muted code-page__progress"
					data-testid="connect-progress"
				>
					正在连接对方电脑，已等待 {{ waitedSeconds }} 秒，对方不在线时约 {{ CONNECT_TIMEOUT_HINT_SECONDS }} 秒后提示
				</p>
			</form>

			<template
				#footer
			>
				<ChButton
					variant="secondary"
					:disabled="phase === 'connecting'"
					data-action="cancel-code"
					@click="closeCodeDialog"
				>
					取消
				</ChButton>

				<ChButton
					:loading="phase === 'connecting'"
					data-action="submit-code"
					@click="submitCode"
				>
					{{ phase === "connecting" ? "连接中" : "连接" }}
				</ChButton>
			</template>
		</ChModal>

		<section
			class="code-page__recent"
		>
			<h3
				class="code-page__sub"
			>
				最近连接
			</h3>

			<DeskStatePane
				:skeleton-count="2"
				empty-title="还没有连接记录"
				empty-description="用设备 ID 连过的电脑会出现在这里，方便下次填写"
			>
				<ChEmpty
					v-if="recentRecords.length === 0"
					title="还没有连接记录"
					description="用设备 ID 连过的电脑会出现在这里，方便下次填写"
					data-testid="recent-empty"
				/>

				<TransitionGroup
					v-else
					name="desk-row"
					tag="div"
					class="code-page__list"
				>
					<ChCard
						v-for="record in recentRecords"
						:key="record.recordId"
						class="code-page__item"
						:reveal="false"
						hoverable
						@click="fillRecord(record.peerName)"
					>
						<div
							class="code-page__item-row"
						>
							<span
								class="code-page__item-name"
							>
								{{ record.peerName }}
							</span>

							<span
								class="desk-faint"
							>
								{{ formatRecordTime(record.startedAt) }}
							</span>
						</div>
					</ChCard>
				</TransitionGroup>
			</DeskStatePane>
		</section>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";

import { connectByDeviceCode, deskStatus, loadRecentConnectionRecords, prototypeState, recordsState } from "@/store";
import { padNumber } from "@/utils/date";
import { formatDeviceCode, isCompleteDeviceCode, normalizeDeviceCode } from "@/utils/deviceCode";

import type { ConnectionRecordRespVO, ViewState } from "@/types";

type CodePhase = "form" | "connecting" | "success" | "error" | "verify";

const CERTIFICATE_UNVERIFIED_REASON = "certificate-unverified";

const CREDENTIAL_REJECTED_REASON = "credential-rejected";

const SUCCESS_ENTER_DELAY_MS = 700;

const RECENT_RECORD_LIMIT = 5;

const PROGRESS_TICK_MS = 1000;

const CONNECT_TIMEOUT_HINT_SECONDS = 20;

const TAILSCALE_HINT = "没有登录 Tailscale 时，只能按设备 ID 找到同一局域网内的电脑。跨网络连接请两边都登录同一个 Tailscale 账号。";

const LOCK_RULE_HINT = "同一来源连续输错 5 次锁定 5 分钟并刷新验证码，累计输错 10 次锁定 30 分钟；1 小时内全部来源累计输错 20 次，对方会暂停验证码连接。";

const FALLBACK_ERROR_MESSAGE = "按设备 ID 只能连到同一局域网或同一 Tailscale 账号下的电脑；对方在其他网络时，请双方登录同一 Tailscale 账号。";

const VIEW_TO_PHASE: Record<ViewState, CodePhase> = {
	empty: "form",
	loading: "connecting",
	success: "form",
	error: "error",
};

const router = useRouter();

const deviceInput = ref("");

const secretInput = ref("");

const dialogError = ref("");

const isCodeDialogOpen = ref(false);

const phase = ref<CodePhase>("form");

const errorMessage = ref("");

const peerFingerprint = ref("");

const waitedSeconds = ref(0);

let pendingDeviceCode = "";

let enterTimer: ReturnType<typeof setTimeout> | null = null;

let progressTimer: ReturnType<typeof setInterval> | null = null;

const isDeviceCodeReady = computed(() => isCompleteDeviceCode(deviceInput.value) && phase.value !== "connecting");

const formattedDeviceCode = computed(() => formatDeviceCode(deviceInput.value.trim()));

const recentRecords = computed(() => {
	const records: ConnectionRecordRespVO[] = [];
	const seenPeerNames = new Set<string>();

	for (const record of recordsState.recentRecords) {
		if (!isCompleteDeviceCode(record.peerName) || seenPeerNames.has(record.peerName)) {
			continue;
		}

		seenPeerNames.add(record.peerName);
		records.push(record);

		if (records.length >= RECENT_RECORD_LIMIT) {
			break;
		}
	}

	return records;
});

onMounted(() => {
	void loadRecentConnectionRecords();
});

watch(() => prototypeState.viewState, (state) => {
	phase.value = VIEW_TO_PHASE[state];

	if (state === "empty") {
		deviceInput.value = "";
		secretInput.value = "";
	}
});

watch(() => deskStatus.connect.status, (status) => {
	if (pendingDeviceCode === "" || deskStatus.connect.deviceId !== pendingDeviceCode) {
		return;
	}

	if (status === "failed") {
		pendingDeviceCode = "";
		handleConnectFailure();

		return;
	}

	if (status === "success") {
		const deviceCode = pendingDeviceCode;

		pendingDeviceCode = "";
		isCodeDialogOpen.value = false;
		phase.value = "success";
		enterTimer = setTimeout(() => {
			void router.push(`/stream/${deviceCode}`);
		}, SUCCESS_ENTER_DELAY_MS);
	}
}, {
	flush: "sync",
});

watch(phase, (currentPhase) => {
	stopProgressTimer();

	if (currentPhase !== "connecting") {
		return;
	}

	waitedSeconds.value = 0;
	progressTimer = setInterval(() => {
		waitedSeconds.value++;
	}, PROGRESS_TICK_MS);
}, {
	flush: "sync",
});

watch(deviceInput, () => {
	peerFingerprint.value = "";
});

/**
 * 把记录开始时间格式化为月日时分
 * @param startedAt 开始时间，Unix 毫秒
 */
function formatRecordTime(startedAt: number): string {
	const date = new Date(startedAt);

	return `${date.getMonth() + 1} 月 ${date.getDate()} 日 ${padNumber(date.getHours())}:${padNumber(date.getMinutes())}`;
}

/**
 * 停止连接中的等待计时
 */
function stopProgressTimer(): void {
	if (progressTimer === null) {
		return;
	}

	clearInterval(progressTimer);
	progressTimer = null;
}

/**
 * 用历史记录填入设备 ID
 * @param deviceCode 记录里分组显示的设备 ID
 */
function fillRecord(deviceCode: string): void {
	deviceInput.value = deviceCode;
}

/**
 * 按失败原因展示结果：凭据被拒时留在弹窗内提示，证书变化时询问是否继续，其余关闭弹窗并在页面提示
 */
function handleConnectFailure(): void {
	const message = deskStatus.connect.message;

	if (deskStatus.connect.reason === CREDENTIAL_REJECTED_REASON) {
		phase.value = "form";
		dialogError.value = message;

		return;
	}

	isCodeDialogOpen.value = false;
	errorMessage.value = message;

	if (deskStatus.connect.reason === CERTIFICATE_UNVERIFIED_REASON && deskStatus.connect.peerCertificateFingerprint !== "") {
		peerFingerprint.value = deskStatus.connect.peerCertificateFingerprint;
		phase.value = "verify";

		return;
	}

	phase.value = "error";
}

/**
 * 设备 ID 输满 9 位后打开验证码弹窗
 */
function openCodeDialog(): void {
	if (!isDeviceCodeReady.value) {
		return;
	}

	secretInput.value = "";
	dialogError.value = "";
	errorMessage.value = "";
	phase.value = "form";
	isCodeDialogOpen.value = true;
}

/**
 * 关闭验证码弹窗，连接进行中时不关闭
 */
function closeCodeDialog(): void {
	if (phase.value === "connecting") {
		return;
	}

	isCodeDialogOpen.value = false;
}

/**
 * 校验弹窗里的验证码后发起连接
 */
async function submitCode(): Promise<void> {
	if (phase.value === "connecting") {
		return;
	}

	if (secretInput.value.trim() === "") {
		dialogError.value = "请输入验证码或固定密码";

		return;
	}

	dialogError.value = "";
	await startConnect();
}

/**
 * 向被控端提交设备 ID 与凭据，结果由连接状态变化驱动，成功后进入串流页
 * 用户确认对方证书变化后才带上新指纹，否则证书变化时不会发出校验值
 */
async function startConnect(): Promise<void> {
	const deviceCode = normalizeDeviceCode(deviceInput.value);

	errorMessage.value = "";
	phase.value = "connecting";
	pendingDeviceCode = deviceCode;

	await connectByDeviceCode({
		deviceCode,
		credential: secretInput.value,
		peerFingerprint: peerFingerprint.value,
	});
}

/**
 * 用户确认对方证书变化属于预期（例如对方重装）后，信任新指纹重新发起连接
 */
async function confirmFingerprint(): Promise<void> {
	await startConnect();
}

/**
 * 用户取消证书变化警告时放弃本次连接，清除待确认的指纹并回到表单
 */
function rejectFingerprint(): void {
	peerFingerprint.value = "";
	errorMessage.value = "";
	phase.value = "form";
}

onBeforeUnmount(() => {
	pendingDeviceCode = "";
	stopProgressTimer();

	if (enterTimer !== null) {
		clearTimeout(enterTimer);
	}
});
</script>

<style scoped>
.code-page {
	display: grid;
	align-content: start;
	gap: 20px;
	max-width: 620px;
	margin: 0 auto;
	padding: var(--desk-space-8) var(--desk-space-7) var(--desk-space-7);
}

.code-page__title {
	margin: 0 0 6px;
	font-size: 20px;
}

.code-page__lead {
	margin: 0;
	line-height: 1.6;
}

.code-page__form {
	display: grid;
	gap: 16px;
}

.code-page__actions {
	display: flex;
	align-items: center;
	justify-content: flex-end;
	gap: 12px;
}

.code-page__progress {
	margin: 0;
	font-size: 13px;
	line-height: 1.6;
}

.code-page__hints {
	display: grid;
	gap: 6px;
}

.code-page__hint {
	margin: 0;
	font-size: 12px;
	line-height: 1.6;
}

.code-page__dialog {
	display: grid;
	gap: 14px;
}

.code-page__dialog-tip {
	margin: 0;
	line-height: 1.6;
}

.code-page__verify-text {
	margin: 0 0 8px;
	line-height: 1.6;
}

.code-page__verify-actions {
	display: flex;
	gap: 8px;
}

.code-page__sub {
	margin: 0 0 10px;
	font-size: 14px;
}

.code-page__list {
	position: relative;
	display: grid;
	gap: 6px;
}

.code-page__item {
	cursor: pointer;
}

.code-page__item :deep(.ch-card__body) {
	padding: 10px 14px;
}

.code-page__item-row {
	display: grid;
	grid-template-columns: 1fr auto;
	gap: 16px;
	align-items: center;
}

.code-page__item-name {
	font-weight: 500;
}
</style>
