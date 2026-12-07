/**
 * 连接码状态操作与本机确认事件的单元测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
	clearFixedPassword,
	connectRequestState,
	deskData,
	loadConnectCodeInfo,
	prototypeState,
	refreshConnectCode,
	respondConnectRequest,
	resumeConnectCode,
	saveConfirmRequired,
	saveFixedPassword,
	startWatchConnectRequests,
} from "@/store";

import type { ConnectCodeDataSource, ConnectRequestEvent } from "@/types";

type WatchHandler = (event: ConnectRequestEvent) => void;

const sourceCalls = vi.hoisted(() => ({
	responses: [] as { requestId: string; isAllowed: boolean }[],
	handler: null as WatchHandler | null,
	signal: null as AbortSignal | null,
	watchCount: 0,
	nextWatchResult: "hang" as "resolve" | "reject" | "hang",
	endWatch: null as (() => void) | null,
}));

vi.mock("@/services", () => {
	const source: ConnectCodeDataSource = {
		async getConnectCodeInfo() {
			return {
				temporaryCode: "123456",
				hasFixedPassword: true,
				isConfirmRequired: false,
				isSuspended: true,
				lanIps: ["192.168.1.5"],
				certificateFingerprint: "ABCD",
			};
		},
		async refreshConnectCode() {
			return "654321";
		},
		async setFixedPassword() {},
		async clearFixedPassword() {},
		async setConfirmRequired() {},
		async resumeConnectCode() {},
		async respondConnectRequest(requestId, isAllowed) {
			sourceCalls.responses.push({ requestId, isAllowed });
		},
		async watchConnectRequests(onEvent, signal) {
			sourceCalls.handler = onEvent;
			sourceCalls.signal = signal;
			sourceCalls.watchCount += 1;

			if (sourceCalls.nextWatchResult === "reject") {
				throw new Error("service unavailable");
			}

			if (sourceCalls.nextWatchResult === "hang") {
				await new Promise<void>((resolve) => {
					sourceCalls.endWatch = resolve;
					signal.addEventListener("abort", () => resolve(), { once: true });
				});
			}
		},
	};

	return { connectCodeDataSource: source };
});

const pendingRequest: ConnectRequestEvent = {
	requestId: "req-1",
	sourceHost: "192.168.1.8",
	expiresAtMs: Date.now() + 30000,
	isResolved: false,
	isStateChanged: false,
};

describe("连接码状态", () => {
	beforeEach(() => {
		sourceCalls.responses.length = 0;
		sourceCalls.handler = null;
		sourceCalls.watchCount = 0;
		sourceCalls.nextWatchResult = "hang";
		sourceCalls.endWatch = null;
		connectRequestState.pending = null;
	});

	it("读取状态后同步临时码、固定密码、确认开关、暂停与局域网 IP", async () => {
		await loadConnectCodeInfo();

		expect(prototypeState.connectCode).toBe("123456");
		expect(prototypeState.hasFixedPassword).toBe(true);
		expect(prototypeState.isConfirmRequired).toBe(false);
		expect(prototypeState.isConnectCodeSuspended).toBe(true);
		expect(deskData.localMachine.lanIp).toBe("192.168.1.5");
	});

	it("刷新、设置、清除与确认开关都会更新界面状态", async () => {
		await refreshConnectCode();
		expect(prototypeState.connectCode).toBe("654321");

		prototypeState.hasFixedPassword = false;
		await saveFixedPassword("Passw0rdLong");
		expect(prototypeState.hasFixedPassword).toBe(true);

		await clearFixedPassword();
		expect(prototypeState.hasFixedPassword).toBe(false);

		await saveConfirmRequired(true);
		expect(prototypeState.isConfirmRequired).toBe(true);
	});

	it("恢复连接后重新读取状态", async () => {
		prototypeState.isConnectCodeSuspended = false;

		await resumeConnectCode();

		expect(prototypeState.isConnectCodeSuspended).toBe(true);
	});

	it("收到请求事件后展示弹窗，结束事件关闭弹窗", () => {
		const stop = startWatchConnectRequests();

		sourceCalls.handler?.(pendingRequest);
		expect(connectRequestState.pending?.requestId).toBe("req-1");

		sourceCalls.handler?.({ ...pendingRequest, isResolved: true });
		expect(connectRequestState.pending).toBeNull();

		stop();
		expect(sourceCalls.signal?.aborted).toBe(true);
	});

	it("其他请求的结束事件不会关闭当前弹窗", () => {
		const stop = startWatchConnectRequests();

		sourceCalls.handler?.(pendingRequest);
		sourceCalls.handler?.({ ...pendingRequest, requestId: "other", isResolved: true });

		expect(connectRequestState.pending?.requestId).toBe("req-1");

		stop();
	});

	it("收到状态变化事件后重新读取临时码与暂停状态，不影响当前弹窗", async () => {
		const stop = startWatchConnectRequests();

		prototypeState.connectCode = "000000";
		prototypeState.isConnectCodeSuspended = false;
		sourceCalls.handler?.(pendingRequest);
		sourceCalls.handler?.({ requestId: "", sourceHost: "", expiresAtMs: 0, isResolved: false, isStateChanged: true });

		await vi.waitFor(() => expect(prototypeState.connectCode).toBe("123456"));
		expect(prototypeState.isConnectCodeSuspended).toBe(true);
		expect(connectRequestState.pending?.requestId).toBe("req-1");

		stop();
	});

	it("允许或拒绝会提交并关闭弹窗，没有请求时不提交", async () => {
		await respondConnectRequest(true);
		expect(sourceCalls.responses).toHaveLength(0);

		connectRequestState.pending = pendingRequest;
		await respondConnectRequest(false);

		expect(sourceCalls.responses).toEqual([{ requestId: "req-1", isAllowed: false }]);
		expect(connectRequestState.pending).toBeNull();
	});

	it("订阅失败后按退避间隔重连，停止订阅后不再重连", async () => {
		vi.useFakeTimers();

		try {
			sourceCalls.nextWatchResult = "reject";

			const stop = startWatchConnectRequests();

			await vi.advanceTimersByTimeAsync(0);
			expect(sourceCalls.watchCount).toBe(1);

			await vi.advanceTimersByTimeAsync(2000);
			expect(sourceCalls.watchCount).toBe(2);

			sourceCalls.nextWatchResult = "resolve";
			await vi.advanceTimersByTimeAsync(4000);
			expect(sourceCalls.watchCount).toBe(3);

			stop();

			const countAfterStop = sourceCalls.watchCount;

			await vi.advanceTimersByTimeAsync(60000);
			expect(sourceCalls.watchCount).toBe(countAfterStop);
		} finally {
			vi.useRealTimers();
		}
	});

	it("订阅流结束后清除旧弹窗并重新订阅", async () => {
		vi.useFakeTimers();

		try {
			const stop = startWatchConnectRequests();

			await vi.advanceTimersByTimeAsync(0);
			sourceCalls.handler?.(pendingRequest);
			expect(sourceCalls.watchCount).toBe(1);
			expect(connectRequestState.pending?.requestId).toBe("req-1");

			sourceCalls.endWatch?.();
			await vi.advanceTimersByTimeAsync(0);
			expect(connectRequestState.pending).toBeNull();

			await vi.advanceTimersByTimeAsync(1000);
			expect(sourceCalls.watchCount).toBe(2);

			sourceCalls.handler?.(pendingRequest);
			expect(connectRequestState.pending?.requestId).toBe("req-1");

			stop();
		} finally {
			vi.useRealTimers();
		}
	});

	it("连续多次断线后重连间隔最长 10 秒，不再增长", async () => {
		vi.useFakeTimers();

		try {
			sourceCalls.nextWatchResult = "reject";

			const stop = startWatchConnectRequests();

			await vi.advanceTimersByTimeAsync(0);
			expect(sourceCalls.watchCount).toBe(1);

			await vi.advanceTimersByTimeAsync(1999);
			expect(sourceCalls.watchCount).toBe(1);
			await vi.advanceTimersByTimeAsync(1);
			expect(sourceCalls.watchCount).toBe(2);

			await vi.advanceTimersByTimeAsync(4000);
			expect(sourceCalls.watchCount).toBe(3);

			await vi.advanceTimersByTimeAsync(8000);
			expect(sourceCalls.watchCount).toBe(4);

			await vi.advanceTimersByTimeAsync(9999);
			expect(sourceCalls.watchCount).toBe(4);
			await vi.advanceTimersByTimeAsync(1);
			expect(sourceCalls.watchCount).toBe(5);

			await vi.advanceTimersByTimeAsync(10000);
			expect(sourceCalls.watchCount).toBe(6);

			await vi.advanceTimersByTimeAsync(10000);
			expect(sourceCalls.watchCount).toBe(7);

			stop();
		} finally {
			vi.useRealTimers();
		}
	});

	it("订阅恢复后退避间隔回到 1 秒，再次断线时重新累计", async () => {
		vi.useFakeTimers();

		try {
			sourceCalls.nextWatchResult = "reject";

			const stop = startWatchConnectRequests();

			await vi.advanceTimersByTimeAsync(0);
			await vi.advanceTimersByTimeAsync(2000);
			expect(sourceCalls.watchCount).toBe(2);

			sourceCalls.nextWatchResult = "resolve";
			await vi.advanceTimersByTimeAsync(4000);
			expect(sourceCalls.watchCount).toBe(3);

			await vi.advanceTimersByTimeAsync(999);
			expect(sourceCalls.watchCount).toBe(3);
			await vi.advanceTimersByTimeAsync(1);
			expect(sourceCalls.watchCount).toBe(4);

			sourceCalls.nextWatchResult = "hang";
			await vi.advanceTimersByTimeAsync(1000);
			expect(sourceCalls.watchCount).toBe(5);

			sourceCalls.handler?.(pendingRequest);
			expect(connectRequestState.pending?.requestId).toBe("req-1");

			sourceCalls.nextWatchResult = "reject";
			sourceCalls.endWatch?.();
			await vi.advanceTimersByTimeAsync(1000);
			expect(sourceCalls.watchCount).toBe(6);

			await vi.advanceTimersByTimeAsync(1999);
			expect(sourceCalls.watchCount).toBe(6);
			await vi.advanceTimersByTimeAsync(1);
			expect(sourceCalls.watchCount).toBe(7);

			stop();
		} finally {
			vi.useRealTimers();
		}
	});

	it("重连期间到来的请求在重连后由服务重新推送并弹出确认", async () => {
		vi.useFakeTimers();

		try {
			const stop = startWatchConnectRequests();

			await vi.advanceTimersByTimeAsync(0);
			expect(sourceCalls.watchCount).toBe(1);

			sourceCalls.endWatch?.();
			await vi.advanceTimersByTimeAsync(0);
			expect(connectRequestState.pending).toBeNull();

			await vi.advanceTimersByTimeAsync(1000);
			expect(sourceCalls.watchCount).toBe(2);

			sourceCalls.handler?.(pendingRequest);
			expect(connectRequestState.pending?.requestId).toBe("req-1");

			await respondConnectRequest(true);

			expect(sourceCalls.responses).toEqual([{ requestId: "req-1", isAllowed: true }]);
			expect(connectRequestState.pending).toBeNull();

			stop();
		} finally {
			vi.useRealTimers();
		}
	});

	it("重连期间已超时结束的请求不会再弹出确认", async () => {
		vi.useFakeTimers();

		try {
			const stop = startWatchConnectRequests();

			await vi.advanceTimersByTimeAsync(0);
			sourceCalls.handler?.(pendingRequest);
			expect(connectRequestState.pending?.requestId).toBe("req-1");

			sourceCalls.endWatch?.();
			await vi.advanceTimersByTimeAsync(0);
			expect(connectRequestState.pending).toBeNull();

			await vi.advanceTimersByTimeAsync(1000);
			expect(sourceCalls.watchCount).toBe(2);

			sourceCalls.handler?.({
				...pendingRequest,
				isResolved: true,
			});
			expect(connectRequestState.pending).toBeNull();

			await respondConnectRequest(true);

			expect(sourceCalls.responses).toEqual([]);

			stop();
		} finally {
			vi.useRealTimers();
		}
	});
});
