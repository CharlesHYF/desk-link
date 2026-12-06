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

import type { ConnectRequestEvent, DeskDataSource } from "@/types";

type WatchHandler = (event: ConnectRequestEvent) => void;

const sourceCalls = vi.hoisted(() => ({
	responses: [] as { requestId: string; isAllowed: boolean }[],
	handler: null as WatchHandler | null,
	signal: null as AbortSignal | null,
}));

vi.mock("@/services", () => {
	const source: Partial<DeskDataSource> = {
		async getConnectCodeInfo() {
			return {
				temporaryCode: "123456",
				hasFixedPassword: true,
				isConfirmRequired: false,
				isSuspended: true,
				lanIps: ["192.168.1.5"],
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
		},
	};

	return { deskDataSource: source };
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
});
