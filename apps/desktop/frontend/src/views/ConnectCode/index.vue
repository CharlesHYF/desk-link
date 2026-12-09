<!--
连接码连接：输入对方 IP 与临时连接码或固定密码后发起连接
创建日期：2026-12-04
修改日期：2026-12-09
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
				用连接码连接
			</h2>

			<p
				class="desk-muted code-page__lead"
			>
				对方没有登录同一账号时使用。请对方打开 DeskLink，在首页把"IP + 临时连接码"告诉你。
			</p>
		</header>

		<ChCard
			class="code-page__card"
			:reveal="false"
		>
			<form
				class="code-page__form"
				novalidate
				@submit.prevent="submit"
			>
				<ChInput
					v-model="ipInput"
					label="对方 IP 地址"
					placeholder="例如 192.168.1.41 或 100.88.41.17"
					:error="ipError"
					:disabled="phase === 'connecting'"
					data-testid="ip-input"
				/>

				<ChTabs
					v-model="credentialType"
					:items="CREDENTIAL_ITEMS"
					variant="pill"
				/>

				<Transition
					name="desk-swap"
					mode="out-in"
				>
					<ChInput
						v-if="credentialType === 'code'"
						key="code"
						v-model="secretInput"
						label="6 位临时连接码"
						placeholder="000000"
						:error="secretError"
						:disabled="phase === 'connecting'"
						data-testid="code-input"
					/>

					<ChInput
						v-else
						key="password"
						v-model="secretInput"
						label="固定密码"
						type="password"
						show-password
						:error="secretError"
						:disabled="phase === 'connecting'"
					/>
				</Transition>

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
									title="尚未校验连接码，请先核对对方电脑的证书指纹"
									data-testid="fingerprint-panel"
								>
									<p
										class="code-page__verify-text"
									>
										连接码和固定密码还没有发送给对方，对方尚未校验连接码，核对指纹后才会提交。
									</p>

									<p
										class="desk-mono code-page__fingerprint"
										data-testid="peer-fingerprint"
									>
										{{ peerFingerprintText }}
									</p>

									<p
										class="code-page__verify-text"
									>
										请在对方电脑的 DeskLink 首页展开"连接详情"，找到"证书指纹"，逐段对照上面这串字符。一致再提交连接码，不一致说明网络可能被他人拦截，请取消。
									</p>

									<div
										class="code-page__verify-actions"
									>
										<ChButton
											size="sm"
											data-action="confirm-fingerprint"
											@click="confirmFingerprint"
										>
											指纹一致，提交连接码
										</ChButton>

										<ChButton
											size="sm"
											variant="secondary"
											data-action="reject-fingerprint"
											@click="rejectFingerprint"
										>
											不一致，取消
										</ChButton>
									</div>
								</ChAlert>

								<ChAlert
									v-else-if="phase === 'error'"
									key="error"
									type="danger"
									:title="`无法连接到 ${ipInput || '对方'}`"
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

				<p
					v-if="phase === 'connecting'"
					class="desk-muted code-page__progress"
					data-testid="connect-progress"
				>
					正在连接对方电脑，已等待 {{ waitedSeconds }} 秒，对方不在线时约 {{ CONNECT_TIMEOUT_HINT_SECONDS }} 秒后提示
				</p>

				<div
					class="code-page__actions"
				>
					<ChButton
						native-type="submit"
						:loading="phase === 'connecting'"
						:success="phase === 'success'"
						data-action="submit-code"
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
				empty-description="用连接码连过的电脑会出现在这里，方便下次填写"
			>
				<ChEmpty
					v-if="recentRecords.length === 0"
					title="还没有连接记录"
					description="用连接码连过的电脑会出现在这里，方便下次填写"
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

import { CONNECT_CODE_LENGTH } from "@/constants";
import { connectByCode, deskStatus, loadRecentConnectionRecords, prototypeState, recordsState } from "@/store";
import { padNumber } from "@/utils/date";
import { formatFingerprint } from "@/utils/fingerprint";
import { isValidIpAddress } from "@/utils/ipAddress";

import type { ConnectionRecordRespVO, ViewState } from "@/types";

type CodePhase = "form" | "connecting" | "success" | "error" | "verify";

const CREDENTIAL_ITEMS = [
	{
		label: "临时连接码",
		value: "code",
	},

	{
		label: "固定密码",
		value: "password",
	},
];

const CERTIFICATE_UNVERIFIED_REASON = "certificate-unverified";

const CODE_PATTERN = new RegExp(`^\\d{${CONNECT_CODE_LENGTH}}$`);

const SUCCESS_ENTER_DELAY_MS = 700;

const RECENT_RECORD_LIMIT = 5;

const PROGRESS_TICK_MS = 1000;

const CONNECT_TIMEOUT_HINT_SECONDS = 20;

const TAILSCALE_HINT = "没有登录 Tailscale 时，只能连接同一局域网内的电脑，或有公网 IP 且放行了端口的电脑。跨网络连接请两边都登录同一个 Tailscale 账号。";

const LOCK_RULE_HINT = "同一来源连续输错 5 次，会锁定 5 分钟；1 小时内累计输错 20 次，对方会暂停连接码连接并刷新临时码。";

const FALLBACK_ERROR_MESSAGE = "连接码方式只能连到同一局域网或有公网 IP 的电脑；对方在路由器或公司网络后面时，请双方登录同一 Tailscale 账号。";

const VIEW_TO_PHASE: Record<ViewState, CodePhase> = {
	empty: "form",
	loading: "connecting",
	success: "form",
	error: "error",
};

const router = useRouter();

const ipInput = ref("");

const secretInput = ref("");

const credentialType = ref<string | number | boolean>("code");

const ipError = ref("");

const secretError = ref("");

const phase = ref<CodePhase>("form");

const errorMessage = ref("");

const peerFingerprint = ref("");

const waitedSeconds = ref(0);

let pendingAddress = "";

let enterTimer: ReturnType<typeof setTimeout> | null = null;

let progressTimer: ReturnType<typeof setInterval> | null = null;

const peerFingerprintText = computed(() => formatFingerprint(peerFingerprint.value));

const recentRecords = computed(() => {
	const records: ConnectionRecordRespVO[] = [];
	const seenPeerNames = new Set<string>();

	for (const record of recordsState.recentRecords) {
		if (!isValidIpAddress(record.peerName) || seenPeerNames.has(record.peerName)) {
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
		ipInput.value = "";
		secretInput.value = "";
	}
});

watch(() => deskStatus.connect.status, (status) => {
	if (pendingAddress === "" || deskStatus.connect.deviceId !== pendingAddress) {
		return;
	}

	if (status === "failed") {
		pendingAddress = "";
		errorMessage.value = deskStatus.connect.message;

		if (deskStatus.connect.reason === CERTIFICATE_UNVERIFIED_REASON && deskStatus.connect.peerCertificateFingerprint !== "") {
			peerFingerprint.value = deskStatus.connect.peerCertificateFingerprint;
			phase.value = "verify";

			return;
		}

		phase.value = "error";

		return;
	}

	if (status === "success") {
		const address = pendingAddress;

		pendingAddress = "";
		phase.value = "success";
		enterTimer = setTimeout(() => {
			void router.push(`/stream/${address}`);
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

watch(credentialType, () => {
	secretInput.value = "";
	secretError.value = "";
});

watch(ipInput, () => {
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
 * 用历史记录填入 IP
 * @param ip 对方 IP
 */
function fillRecord(ip: string): void {
	ipInput.value = ip;
	ipError.value = "";
}

/**
 * 校验输入，返回是否通过
 */
function validate(): boolean {
	ipError.value = isValidIpAddress(ipInput.value) ? "" : "请输入正确的 IP 地址";

	if (credentialType.value === "code") {
		secretError.value = CODE_PATTERN.test(secretInput.value.trim()) ? "" : "连接码是 6 位数字";
	} else {
		secretError.value = secretInput.value ? "" : "请输入固定密码";
	}

	return !ipError.value && !secretError.value;
}

/**
 * 发起连接：向被控端提交 IP 与连接码或固定密码，结果由连接状态变化驱动，成功后进入串流页
 * 只有用户核对过指纹后才带上它，否则被控端不会收到凭据
 */
async function submit(): Promise<void> {
	if (phase.value === "connecting" || !validate()) {
		return;
	}

	const address = ipInput.value.trim();

	errorMessage.value = "";
	phase.value = "connecting";
	pendingAddress = address;

	await connectByCode({
		address,
		method: credentialType.value === "code" ? "code" : "password",
		credential: credentialType.value === "code" ? secretInput.value.trim() : secretInput.value,
		peerFingerprint: peerFingerprint.value,
	});
}

/**
 * 用户确认对方电脑首页显示的指纹与这里一致后，带着该指纹重新发起连接
 */
async function confirmFingerprint(): Promise<void> {
	await submit();
}

/**
 * 用户发现指纹不一致时放弃本次连接，清除待核对的指纹并回到表单
 */
function rejectFingerprint(): void {
	peerFingerprint.value = "";
	errorMessage.value = "";
	phase.value = "form";
}

onBeforeUnmount(() => {
	pendingAddress = "";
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

.code-page__verify-text {
	margin: 0 0 8px;
	line-height: 1.6;
}

.code-page__fingerprint {
	margin: 0 0 8px;
	font-size: 13px;
	word-break: break-all;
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
