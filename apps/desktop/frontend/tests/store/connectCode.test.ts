/**
 * 设备 ID 与验证码状态操作、验证方式与本机确认事件的单元测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { connectCodeDataSource } from "@/services";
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
	saveVerificationMode,
	startWatchConnectRequests,
} from "@/store";

import type { ConnectCodeDataSource, ConnectRequestRespVO, ConnectRequestsRespVO } from "@/types";

type WatchHandler = (snapshot: ConnectRequestsRespVO) => void;

const sourceCalls = vi.hoisted(() => ({
	responses: [] as { requestId: string; isAllowed: boolean }[],
	handler: null as WatchHandler | null,
	getConnectRequests: vi.fn(),
	subscribeConnectRequests: vi.fn(),
	verifyConnectRequest: vi.fn(),
	unsubscribe: vi.fn(),
	setVerificationMode: vi.fn(),
}));

let stopWatchRequests: (() => void) | undefined;

vi.mock("@/services", () => {
	const source: ConnectCodeDataSource = {
		async getConnectCodeInfo() {
			return {
				deviceCode: "541995352",
				verificationMode: "any",
				temporaryCode: "PC4WKYFT",
				hasFixedPassword: true,
				isConfirmRequired: false,
				isSuspended: true,
				lanIps: ["192.168.1.5"],
				certificateFingerprint: "ABCD",
			};
		},
		async refreshConnectCode() {
			return "HX7KM2QR";
		},
		setVerificationMode: sourceCalls.setVerificationMode,
		async setFixedPassword() {},
		async clearFixedPassword() {},
		async setConfirmRequired() {},
		async resumeConnectCode() {},
		verifyConnectRequest: sourceCalls.verifyConnectRequest,
		async respondConnectRequest(requestId, isAllowed) {
			sourceCalls.responses.push({ requestId, isAllowed });
		},
	};

	return {
		connectCodeDataSource: source,
		connectRequestDataSource: {
			getConnectRequests: sourceCalls.getConnectRequests,
			subscribeConnectRequests: sourceCalls.subscribeConnectRequests,
		},
	};
});

function buildPendingRequest(requestId = "req-1", expiresAtMs = Date.now() + 30000): ConnectRequestRespVO {
	return {
		requestId,
		sourceHost: "192.168.1.8",
		expiresAtMs,
	};
}

function buildSnapshot(revision: number, pending: ConnectRequestRespVO | null, isStateChanged = false): ConnectRequestsRespVO {
	return {
		revision,
		pending,
		isStateChanged,
	};
}

async function startWatching(): Promise<void> {
	stopWatchRequests = startWatchConnectRequests();
	await flushPromises();
}

beforeEach(() => {
	sourceCalls.responses.length = 0;
	sourceCalls.handler = null;
	sourceCalls.unsubscribe.mockReset();
	sourceCalls.getConnectRequests.mockReset().mockResolvedValue(buildSnapshot(0, null));
	sourceCalls.verifyConnectRequest.mockReset().mockResolvedValue(false);
	sourceCalls.subscribeConnectRequests.mockReset().mockImplementation(async (handler: WatchHandler) => {
		sourceCalls.handler = handler;

		return sourceCalls.unsubscribe;
	});
	connectRequestState.pending = null;
});

afterEach(() => {
	stopWatchRequests?.();
	stopWatchRequests = undefined;
	vi.useRealTimers();
});

describe("设备 ID 与验证码状态", () => {
	it("读取状态后同步设备 ID、验证方式、临时验证码、固定密码、确认开关、暂停与局域网 IP", async () => {
		await loadConnectCodeInfo();

		expect(prototypeState.deviceCode).toBe("541995352");
		expect(prototypeState.verificationMode).toBe("any");
		expect(prototypeState.connectCode).toBe("PC4WKYFT");
		expect(prototypeState.hasFixedPassword).toBe(true);
		expect(prototypeState.isConfirmRequired).toBe(false);
		expect(prototypeState.isConnectCodeSuspended).toBe(true);
		expect(deskData.localMachine.lanIp).toBe("192.168.1.5");
	});

	it("刷新、设置、清除与确认开关都会更新界面状态", async () => {
		await refreshConnectCode();
		expect(prototypeState.connectCode).toBe("HX7KM2QR");

		prototypeState.hasFixedPassword = false;
		await saveFixedPassword("Passw0rdLong");
		expect(prototypeState.hasFixedPassword).toBe(true);

		prototypeState.verificationMode = "any";
		await clearFixedPassword();
		expect(prototypeState.hasFixedPassword).toBe(false);
		expect(prototypeState.verificationMode).toBe("temporary-code");

		await saveConfirmRequired(true);
		expect(prototypeState.isConfirmRequired).toBe(true);
	});

	it("保存验证方式成功后更新界面，失败时保留原方式并抛出原因", async () => {
		sourceCalls.setVerificationMode.mockReset().mockResolvedValue(undefined);
		prototypeState.verificationMode = "temporary-code";

		await saveVerificationMode("fixed-password");

		expect(sourceCalls.setVerificationMode).toHaveBeenCalledWith("fixed-password");
		expect(prototypeState.verificationMode).toBe("fixed-password");

		sourceCalls.setVerificationMode.mockRejectedValue(new Error("请先设置固定密码"));

		await expect(saveVerificationMode("any")).rejects.toThrow("请先设置固定密码");
		expect(prototypeState.verificationMode).toBe("fixed-password");
	});

	it("恢复连接后重新读取状态", async () => {
		prototypeState.isConnectCodeSuspended = false;

		await resumeConnectCode();

		expect(prototypeState.isConnectCodeSuspended).toBe(true);
	});
});

describe("本机确认请求", () => {
	it("先监听桌面事件，启动时读取已存在的确认请求", async () => {
		const request = buildPendingRequest();

		sourceCalls.getConnectRequests.mockImplementation(async () => {
			expect(sourceCalls.handler).not.toBeNull();

			return buildSnapshot(1, request);
		});

		await startWatching();

		expect(connectRequestState.pending).toEqual(request);
		sourceCalls.handler?.(buildSnapshot(2, null, true));
		expect(connectRequestState.pending).toBeNull();
	});

	it("较旧的启动快照在结束事件之后返回时不会重新显示请求", async () => {
		let resolveSnapshot: (snapshot: ConnectRequestsRespVO) => void = () => undefined;

		sourceCalls.getConnectRequests.mockImplementationOnce(() => new Promise<ConnectRequestsRespVO>((resolve) => {
			resolveSnapshot = resolve;
		}));
		await startWatching();
		sourceCalls.handler?.(buildSnapshot(2, null, true));
		resolveSnapshot(buildSnapshot(1, buildPendingRequest()));
		await flushPromises();

		expect(connectRequestState.pending).toBeNull();
	});

	it("收到状态变化事件后重新读取临时码与暂停状态，不影响当前弹窗", async () => {
		await startWatching();

		const request = buildPendingRequest();

		prototypeState.connectCode = "000000";
		prototypeState.isConnectCodeSuspended = false;
		sourceCalls.handler?.(buildSnapshot(1, request));
		sourceCalls.handler?.(buildSnapshot(2, request, true));
		sourceCalls.handler?.(buildSnapshot(1, null));
		await flushPromises();

		expect(prototypeState.connectCode).toBe("PC4WKYFT");
		expect(prototypeState.isConnectCodeSuspended).toBe(true);
		expect(connectRequestState.pending).toEqual(request);
	});

	it("恢复前台时补读漏掉的请求，取消订阅后不再更新", async () => {
		await startWatching();

		const request = buildPendingRequest();

		sourceCalls.getConnectRequests.mockResolvedValueOnce(buildSnapshot(2, request));
		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(connectRequestState.pending).toEqual(request);
		stopWatchRequests?.();
		stopWatchRequests = undefined;
		window.dispatchEvent(new Event("focus"));
		sourceCalls.handler?.(buildSnapshot(3, request));
		await flushPromises();

		expect(sourceCalls.unsubscribe).toHaveBeenCalledTimes(1);
		expect(sourceCalls.getConnectRequests).toHaveBeenCalledTimes(2);
		expect(connectRequestState.pending).toBeNull();
	});

	it("重连前清除旧请求，重连补收到的新请求可允许一次", async () => {
		await startWatching();

		const request = buildPendingRequest("req-new");

		sourceCalls.handler?.(buildSnapshot(1, buildPendingRequest()));
		expect(connectRequestState.pending?.requestId).toBe("req-1");
		sourceCalls.handler?.(buildSnapshot(2, null, true));
		expect(connectRequestState.pending).toBeNull();
		sourceCalls.handler?.(buildSnapshot(3, request));
		expect(connectRequestState.pending).toEqual(request);

		await respondConnectRequest(true);
		sourceCalls.handler?.(buildSnapshot(4, request));
		await respondConnectRequest(false);

		expect(sourceCalls.responses).toEqual([{ requestId: "req-new", isAllowed: true }]);
		expect(connectRequestState.pending).toBeNull();
	});

	it("拒绝会提交并关闭弹窗，没有请求时不提交", async () => {
		await respondConnectRequest(true);
		expect(sourceCalls.responses).toHaveLength(0);

		connectRequestState.pending = buildPendingRequest("req-deny");
		await respondConnectRequest(false);

		expect(sourceCalls.responses).toEqual([{ requestId: "req-deny", isAllowed: false }]);
		expect(connectRequestState.pending).toBeNull();
	});

	it("到期后关闭弹窗，重连重放已过期请求不展示也不提交", async () => {
		vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
		await startWatching();

		const request = buildPendingRequest("req-expiring", Date.now() + 1000);

		sourceCalls.handler?.(buildSnapshot(1, request));
		expect(connectRequestState.pending).toEqual(request);
		await vi.advanceTimersByTimeAsync(1000);
		expect(connectRequestState.pending).toBeNull();
		sourceCalls.handler?.(buildSnapshot(2, request));
		await respondConnectRequest(true);

		expect(sourceCalls.responses).toEqual([]);
		expect(connectRequestState.pending).toBeNull();
	});
});

describe("确认窗短暂交付失败后的恢复", () => {
	it("主机已收到答复时，未更新的桌面快照不恢复弹窗或再次提交", async () => {
		vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });

		const pending = buildPendingRequest("pending-after-host-accepted");
		const desktopCache = buildSnapshot(5, pending);
		let accepted = 0;

		sourceCalls.getConnectRequests.mockResolvedValue(desktopCache);
		sourceCalls.verifyConnectRequest.mockImplementation(async () => accepted === 0);
		await startWatching();

		const respond = vi.spyOn(connectCodeDataSource, "respondConnectRequest").mockImplementation(async () => {
			if (accepted === 0) {
				accepted += 1;

				throw new Error("缺少答复结果");
			}

			throw new Error("请求已结束");
		});

		try {
			await expect(respondConnectRequest(true)).rejects.toThrow("缺少答复结果");
			expect(accepted).toBe(1);
			await vi.advanceTimersByTimeAsync(350);

			const shownAgain = connectRequestState.pending?.requestId ?? null;

			await respondConnectRequest(false).catch(() => undefined);
			sourceCalls.handler?.(buildSnapshot(6, null, true));
			expect(sourceCalls.verifyConnectRequest).toHaveBeenCalledExactlyOnceWith(pending.requestId);
			expect({
				shownAgain,
				sent: respond.mock.calls.length,
				accepted,
			}).toEqual({
				shownAgain: null,
				sent: 1,
				accepted: 1,
			});
		} finally {
			respond.mockRestore();
		}
	});

	it("答复未送达后前台快照仍有原请求，人工可以再次确认", async () => {
		const pending = buildPendingRequest("pending-after-send-error");
		const snapshot = buildSnapshot(5, pending);

		sourceCalls.getConnectRequests.mockResolvedValue(snapshot);
		sourceCalls.verifyConnectRequest.mockResolvedValue(true);
		await startWatching();

		const respond = vi.spyOn(connectCodeDataSource, "respondConnectRequest").mockRejectedValueOnce(new Error("服务未收到答复"));

		try {
			await expect(respondConnectRequest(true)).rejects.toThrow("服务未收到答复");
			window.dispatchEvent(new Event("focus"));
			await flushPromises();
			expect(sourceCalls.getConnectRequests).toHaveBeenCalledTimes(2);
			expect(connectRequestState.pending?.requestId).toBe(pending.requestId);
			await respondConnectRequest(true);
			expect(respond).toHaveBeenCalledTimes(2);
			expect(sourceCalls.verifyConnectRequest.mock.calls).toEqual([[pending.requestId], [pending.requestId]]);
		} finally {
			respond.mockRestore();
		}
	});

	it("重新显示后请求在主机端结束，点击重试时只核验并关闭", async () => {
		const pending = buildPendingRequest("pending-resolved-before-manual-retry");
		const snapshot = buildSnapshot(5, pending);

		sourceCalls.getConnectRequests.mockResolvedValue(snapshot);
		sourceCalls.verifyConnectRequest.mockResolvedValueOnce(true);
		await startWatching();

		const respond = vi.spyOn(connectCodeDataSource, "respondConnectRequest").mockRejectedValueOnce(new Error("服务未收到答复"));

		try {
			await expect(respondConnectRequest(true)).rejects.toThrow("服务未收到答复");
			window.dispatchEvent(new Event("focus"));
			await flushPromises();
			expect(connectRequestState.pending).toEqual(pending);

			await respondConnectRequest(false);
			sourceCalls.handler?.(snapshot);
			expect(respond).toHaveBeenCalledTimes(1);
			expect(sourceCalls.verifyConnectRequest.mock.calls).toEqual([[pending.requestId], [pending.requestId]]);
			expect(connectRequestState.pending).toBeNull();
		} finally {
			respond.mockRestore();
		}
	});

	it("权威核验尚未返回时收到结束事件，迟到的待处理答复不恢复弹窗", async () => {
		const pending = buildPendingRequest("pending-resolved-during-verification");
		const snapshot = buildSnapshot(5, pending);
		let resolveVerification: (isPending: boolean) => void = () => undefined;

		sourceCalls.getConnectRequests.mockResolvedValue(snapshot);
		sourceCalls.verifyConnectRequest.mockImplementationOnce(() => new Promise<boolean>((resolve) => {
			resolveVerification = resolve;
		}));
		await startWatching();

		const respond = vi.spyOn(connectCodeDataSource, "respondConnectRequest").mockRejectedValueOnce(new Error("缺少答复结果"));

		try {
			await expect(respondConnectRequest(true)).rejects.toThrow("缺少答复结果");
			window.dispatchEvent(new Event("focus"));
			await flushPromises();
			expect(sourceCalls.verifyConnectRequest).toHaveBeenCalledExactlyOnceWith(pending.requestId);
			sourceCalls.handler?.(buildSnapshot(6, null, true));
			resolveVerification(true);
			await flushPromises();
			expect(connectRequestState.pending).toBeNull();
			await respondConnectRequest(false);
			expect(respond).toHaveBeenCalledTimes(1);
		} finally {
			respond.mockRestore();
		}
	});

	it("提交中不重复答复，丢失响应后旧快照和已结束请求不恢复弹窗", async () => {
		vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });

		const pending = buildPendingRequest("pending-after-lost-reply");
		const snapshot = buildSnapshot(5, pending);
		let resolveSnapshot: (snapshot: ConnectRequestsRespVO) => void = () => undefined;
		let rejectReply: (error: Error) => void = () => undefined;

		sourceCalls.getConnectRequests.mockResolvedValueOnce(snapshot);
		await startWatching();
		sourceCalls.getConnectRequests.mockImplementationOnce(() => new Promise<ConnectRequestsRespVO>((resolve) => {
			resolveSnapshot = resolve;
		}));
		window.dispatchEvent(new Event("focus"));

		const respond = vi.spyOn(connectCodeDataSource, "respondConnectRequest").mockImplementationOnce(() => new Promise<void>((_resolve, reject) => {
			rejectReply = reject;
		}));

		try {
			const submission = respondConnectRequest(true);

			sourceCalls.handler?.(snapshot);
			await respondConnectRequest(false);
			expect(respond).toHaveBeenCalledTimes(1);
			expect(connectRequestState.pending).toBeNull();

			const failure = expect(submission).rejects.toThrow("未收到答复结果");

			rejectReply(new Error("未收到答复结果"));
			await failure;
			resolveSnapshot(snapshot);
			sourceCalls.handler?.(snapshot);
			await flushPromises();
			expect(connectRequestState.pending).toBeNull();

			sourceCalls.getConnectRequests.mockResolvedValueOnce(buildSnapshot(6, null));
			await vi.advanceTimersByTimeAsync(350);
			sourceCalls.handler?.(snapshot);
			await respondConnectRequest(false);
			expect(sourceCalls.getConnectRequests).toHaveBeenCalledTimes(3);
			expect(respond).toHaveBeenCalledTimes(1);
			expect(connectRequestState.pending).toBeNull();
		} finally {
			respond.mockRestore();
		}
	});

	it("初次桌面事件注册临时失败，恢复前台可以读取有效请求", async () => {
		const pending = buildPendingRequest("pending-after-subscription-error");

		sourceCalls.subscribeConnectRequests.mockRejectedValueOnce(new Error("注册暂时不可用"));
		await startWatching();
		expect(sourceCalls.getConnectRequests).toHaveBeenCalledTimes(1);
		expect(connectRequestState.pending).toBeNull();
		sourceCalls.getConnectRequests.mockResolvedValue(buildSnapshot(9, pending));
		window.dispatchEvent(new Event("focus"));
		await flushPromises();
		expect(connectRequestState.pending?.requestId).toBe(pending.requestId);
	});

	it("监听临时失败后自动重试，失败监听和卸载后的回调不能更新弹窗", async () => {
		vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });

		const pending = buildPendingRequest("pending-after-subscription-retry");
		let rejectedHandler: WatchHandler = () => undefined;

		sourceCalls.subscribeConnectRequests.mockImplementationOnce(async (handler: WatchHandler) => {
			rejectedHandler = handler;

			throw new Error("注册暂时不可用");
		});
		await startWatching();
		await vi.advanceTimersByTimeAsync(500);
		expect(sourceCalls.subscribeConnectRequests).toHaveBeenCalledTimes(2);
		rejectedHandler(buildSnapshot(3, pending));
		expect(connectRequestState.pending).toBeNull();
		sourceCalls.handler?.(buildSnapshot(2, pending));
		expect(connectRequestState.pending).toEqual(pending);

		stopWatchRequests?.();
		stopWatchRequests = undefined;
		sourceCalls.handler?.(buildSnapshot(4, pending));
		await vi.advanceTimersByTimeAsync(4000);
		expect(sourceCalls.subscribeConnectRequests).toHaveBeenCalledTimes(2);
		expect(sourceCalls.unsubscribe).toHaveBeenCalledTimes(1);
		expect(connectRequestState.pending).toBeNull();
	});

	it("注册持续失败时退避有上限，卸载后收到注册结果立即取消", async () => {
		vi.useFakeTimers({ toFake: ["Date", "setTimeout", "clearTimeout"] });
		let resolveSubscription: (unsubscribe: () => void) => void = () => undefined;

		sourceCalls.subscribeConnectRequests.mockRejectedValue(new Error("注册暂时不可用"));
		await startWatching();
		await vi.advanceTimersByTimeAsync(10000);
		expect(sourceCalls.subscribeConnectRequests).toHaveBeenCalledTimes(4);

		sourceCalls.subscribeConnectRequests.mockImplementationOnce(() => new Promise<() => void>((resolve) => {
			resolveSubscription = resolve;
		}));
		window.dispatchEvent(new Event("focus"));
		stopWatchRequests?.();
		stopWatchRequests = undefined;
		resolveSubscription(sourceCalls.unsubscribe);
		await flushPromises();

		expect(sourceCalls.subscribeConnectRequests).toHaveBeenCalledTimes(5);
		expect(sourceCalls.unsubscribe).toHaveBeenCalledTimes(1);
	});
});
