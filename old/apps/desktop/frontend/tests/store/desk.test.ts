/**
 * 界面数据读取、本机状态同步、设备刷新、登录、连接、剪贴板同步与文件传输事件的单元测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-12
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LOCAL_STATUS_POLL_INTERVAL_MS } from "@/constants";
import {
	cancelConnect,
	cancelTransfer,
	clearConnectionRecords,
	connectDevice,
	deskClipboard,
	deskData,
	deskStatus,
	deskTransferBatches,
	deskTransferNotice,
	endActiveSession,
	endConnection,
	exportDiagnostics,
	getReceiveDirectory,
	loadConnectionRecords,
	loadDeskData,
	loadRecentConnectionRecords,
	logout,
	pickFilesToSend,
	pickReceiveDirectory,
	prototypeState,
	recordsState,
	refreshDevices,
	reopenLoginPage,
	retryConnect,
	saveLanConnectAllowed,
	savePrivacyModeEnabled,
	sendFiles,
	setClipboardSyncEnabled,
	setRemoteControlAllowed,
	startActiveSessionWatch,
	startDevicePolling,
	startLocalStatusPolling,
	startLogin,
	stopDevicePolling,
	stopLocalStatusPolling,
} from "@/store";

import type { ConnectionRecordRespVO, LocalStatusRespVO, PeerLinkRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	handlers: {} as Record<string, (payload: unknown) => void>,
	unsubscribes: [] as Array<ReturnType<typeof vi.fn>>,
	getLocalStatus: vi.fn(),
	listPeerLinks: vi.fn(),
	startLogin: vi.fn(),
	openLoginPage: vi.fn(),
	logout: vi.fn(),
	setRemoteControlAllowed: vi.fn(),
	setPrivacyModeEnabled: vi.fn(),
	connectDevice: vi.fn(),
	cancelConnect: vi.fn(),
	endConnection: vi.fn(),
	endActiveSession: vi.fn(),
	exportDiagnostics: vi.fn(),
	listConnectionRecords: vi.fn(),
	clearConnectionRecords: vi.fn(),
	setLanConnectAllowed: vi.fn(),
	getClipboardState: vi.fn(),
	setClipboardSyncEnabled: vi.fn(),
	pickFilesToSend: vi.fn(),
	sendFiles: vi.fn(),
	cancelTransfer: vi.fn(),
	getReceiveDirectory: vi.fn(),
	pickReceiveDirectory: vi.fn(),
}));

vi.mock("@/services", async () => {
	const mockModule = await vi.importActual<typeof import("@/services/modules/mock")>("@/services/modules/mock");

	/**
	 * 登记事件处理函数并返回可观察的取消订阅函数
	 */
	function subscribe(eventName: string) {
		return (handler: (payload: unknown) => void) => {
			const unsubscribe = vi.fn();

			fakeSource.handlers[eventName] = handler;
			fakeSource.unsubscribes.push(unsubscribe);

			return unsubscribe;
		};
	}

	return {
		deskDataSource: {
			loadSnapshot: mockModule.mockDeskDataSource.loadSnapshot,
			getLocalStatus: fakeSource.getLocalStatus,
			listPeerLinks: fakeSource.listPeerLinks,
			startLogin: fakeSource.startLogin,
			openLoginPage: fakeSource.openLoginPage,
			logout: fakeSource.logout,
			setRemoteControlAllowed: fakeSource.setRemoteControlAllowed,
			setPrivacyModeEnabled: fakeSource.setPrivacyModeEnabled,
			connectDevice: fakeSource.connectDevice,
			cancelConnect: fakeSource.cancelConnect,
			endConnection: fakeSource.endConnection,
			endActiveSession: fakeSource.endActiveSession,
			exportDiagnostics: fakeSource.exportDiagnostics,
			getClipboardState: fakeSource.getClipboardState,
			setClipboardSyncEnabled: fakeSource.setClipboardSyncEnabled,
			pickFilesToSend: fakeSource.pickFilesToSend,
			sendFiles: fakeSource.sendFiles,
			cancelTransfer: fakeSource.cancelTransfer,
			getReceiveDirectory: fakeSource.getReceiveDirectory,
			pickReceiveDirectory: fakeSource.pickReceiveDirectory,
			onClipboardState: subscribe("clipboardState"),
			onClipboardSynced: subscribe("clipboardSynced"),
			onClipboardSkipped: subscribe("clipboardSkipped"),
			onTransferStarted: subscribe("transferStarted"),
			onTransferProgress: subscribe("transferProgress"),
			onTransferFinished: subscribe("transferFinished"),
			onNodeState: subscribe("nodeState"),
			onServiceStatus: subscribe("serviceStatus"),
			onConnectProgress: subscribe("connectProgress"),
			onConnectFinished: subscribe("connectFinished"),
			onSessionEnded: subscribe("sessionEnded"),
			onActiveSession: subscribe("activeSession"),
		},
		connectionRecordDataSource: {
			listConnectionRecords: fakeSource.listConnectionRecords,
			clearConnectionRecords: fakeSource.clearConnectionRecords,
			setLanConnectAllowed: fakeSource.setLanConnectAllowed,
		},
		connectCodeDataSource: mockModule.mockConnectCodeDataSource,
		installerDataSource: {},
	};
});

/**
 * 组装测试用本机状态
 */
function buildStatus(overrides: Partial<LocalStatusRespVO>): LocalStatusRespVO {
	return {
		state: "running",
		authUrl: "",
		hostname: "Real-Mac",
		dnsName: "real-mac.tail.example.com",
		tailscaleIps: ["100.64.0.9"],
		accountLoginName: "real@example.com",
		tailnetName: "real.example.com",
		deviceId: "local-1",
		os: "macos",
		isRemoteControlAllowed: true,
		hasActiveSession: false,
		activeClientName: "",
		...overrides,
	};
}

/**
 * 组装测试用对端链路
 */
function buildPeer(overrides: Partial<PeerLinkRespVO>): PeerLinkRespVO {
	return {
		deviceId: "peer-1",
		name: "Peer",
		dnsName: "peer.tail.example.com",
		regionName: "",
		kind: "direct",
		latencyMs: 8,
		...overrides,
	};
}

/**
 * 向已登记的事件处理函数推送载荷
 */
function emit(eventName: string, payload: unknown): void {
	fakeSource.handlers[eventName](payload);
}

beforeEach(async () => {
	vi.useFakeTimers();
	fakeSource.unsubscribes.length = 0;
	fakeSource.getLocalStatus.mockReset().mockResolvedValue(buildStatus({}));
	fakeSource.listPeerLinks.mockReset().mockResolvedValue([]);
	fakeSource.startLogin.mockReset().mockResolvedValue(undefined);
	fakeSource.openLoginPage.mockReset().mockResolvedValue(undefined);
	fakeSource.logout.mockReset().mockResolvedValue(undefined);
	fakeSource.setRemoteControlAllowed.mockReset().mockResolvedValue(undefined);
	fakeSource.setPrivacyModeEnabled.mockReset().mockResolvedValue(undefined);
	fakeSource.connectDevice.mockReset().mockResolvedValue(undefined);
	fakeSource.cancelConnect.mockReset().mockResolvedValue(undefined);
	fakeSource.endConnection.mockReset().mockResolvedValue(undefined);
	fakeSource.endActiveSession.mockReset().mockResolvedValue(undefined);
	fakeSource.exportDiagnostics.mockReset().mockResolvedValue({ filePath: "", isCancelled: true });
	fakeSource.listConnectionRecords.mockReset().mockResolvedValue([]);
	fakeSource.clearConnectionRecords.mockReset().mockResolvedValue(undefined);
	fakeSource.setLanConnectAllowed.mockReset().mockResolvedValue(undefined);
	fakeSource.getClipboardState.mockReset().mockResolvedValue({
		isEnabled: true,
		isSessionActive: false,
		isSupported: true,
	});
	fakeSource.setClipboardSyncEnabled.mockReset().mockResolvedValue(undefined);
	fakeSource.pickFilesToSend.mockReset().mockResolvedValue([]);
	fakeSource.sendFiles.mockReset().mockResolvedValue("t-1");
	fakeSource.cancelTransfer.mockReset().mockResolvedValue(undefined);
	fakeSource.getReceiveDirectory.mockReset().mockResolvedValue("");
	fakeSource.pickReceiveDirectory.mockReset().mockResolvedValue("");
	stopDevicePolling();
	deskStatus.devicesError = "";
	deskStatus.isLoginPending = false;
	deskStatus.loginError = "";
	deskStatus.connect.status = "idle";
	deskStatus.connect.reason = "";
	deskStatus.connect.message = "";
	deskData.transfers = [];
	deskTransferBatches.splice(0, deskTransferBatches.length);
	deskTransferNotice.nonce = 0;
	deskClipboard.syncedNonce = 0;
	deskClipboard.skippedNonce = 0;
	deskClipboard.lastNotice = "";
	await loadDeskData();
});

afterEach(() => {
	stopDevicePolling();
	vi.useRealTimers();
});

describe("loadDeskData", () => {
	it("读取数据源后填充界面数据并同步本机连接码", async () => {
		await loadDeskData();

		expect(deskData.devices.length).toBeGreaterThan(0);
		expect(prototypeState.connectCode).toBe(deskData.localMachine.connectCode);
		expect(prototypeState.hasFixedPassword).toBe(deskData.localMachine.hasFixedPassword);
		expect(deskData.localMachine.lanIp).toBe("192.168.1.23");
	});

	it("连接码状态读取失败时清空模拟的连接码与局域网 IP", async () => {
		const mockModule = await vi.importActual<typeof import("@/services/modules/mock")>("@/services/modules/mock");
		const spy = vi.spyOn(mockModule.mockConnectCodeDataSource, "getConnectCodeInfo").mockRejectedValue(new Error("本机服务未启动"));

		try {
			await loadDeskData();

			expect(prototypeState.connectCode).toBe("");
			expect(prototypeState.hasFixedPassword).toBe(false);
			expect(deskData.localMachine.lanIp).toBe("");
		} finally {
			spy.mockRestore();
		}
	});

	it("每次读取得到的是数据副本，修改界面数据不影响数据源", async () => {
		await loadDeskData();
		const originalName = deskData.devices[0].name;
		deskData.devices[0].name = "已被修改";

		await loadDeskData();

		expect(deskData.devices[0].name).toBe(originalName);
	});

	it("真实本机状态覆盖账号与本机信息，范围外字段保留模拟数据", async () => {
		await loadDeskData();

		expect(deskData.account.email).toBe("real@example.com");
		expect(deskData.account.tailnetName).toBe("real.example.com");
		expect(deskData.localMachine.name).toBe("Real-Mac");
		expect(deskData.localMachine.tailnetIp).toBe("100.64.0.9");
		expect(deskData.localMachine.connectCode).not.toBe("");
		expect(deskData.releaseNotes.length).toBeGreaterThan(0);
	});

	it("nodeState 为 running 时 isSignedIn 为 true，并同步被控开关与控制端", async () => {
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			isRemoteControlAllowed: false,
			hasActiveSession: true,
			activeClientName: "Lin 的笔记本",
		}));

		await loadDeskData();

		expect(deskStatus.nodeState).toBe("running");
		expect(prototypeState.isSignedIn).toBe(true);
		expect(prototypeState.isAllowRemote).toBe(false);
		expect(prototypeState.isBeingControlled).toBe(true);
		expect(prototypeState.controllerName).toBe("Lin 的笔记本");
		expect(deskStatus.activeClientName).toBe("Lin 的笔记本");
	});

	it("未登录时 isSignedIn 为 false", async () => {
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			state: "needs-login",
			accountLoginName: "",
		}));

		await loadDeskData();

		expect(prototypeState.isSignedIn).toBe(false);
	});

	it("读取本机状态失败时标记服务不可用但不抛出", async () => {
		fakeSource.getLocalStatus.mockRejectedValue(new Error("未连接到 DeskLink 后台服务，请确认服务已启动"));

		await expect(loadDeskData()).resolves.toBeUndefined();

		expect(deskStatus.isServiceAvailable).toBe(false);
		expect(deskStatus.serviceMessage).toContain("未连接到 DeskLink 后台服务");
	});

	it("重复读取时先取消上一轮订阅", async () => {
		const previousUnsubscribes = [...fakeSource.unsubscribes];

		await loadDeskData();

		expect(previousUnsubscribes.length).toBe(11);

		for (const unsubscribe of previousUnsubscribes) {
			expect(unsubscribe).toHaveBeenCalledTimes(1);
		}
	});

	it("订阅全部十一类事件", () => {
		expect(Object.keys(fakeSource.handlers).sort()).toEqual([
			"clipboardSkipped",
			"clipboardState",
			"clipboardSynced",
			"connectFinished",
			"connectProgress",
			"nodeState",
			"serviceStatus",
			"sessionEnded",
			"transferFinished",
			"transferProgress",
			"transferStarted",
		]);
	});
});

describe("连接码状态补读", () => {
	afterEach(() => {
		stopLocalStatusPolling();
	});

	it("后台服务晚于桌面应用启动时，本机状态轮询恢复后补读连接码与局域网 IP", async () => {
		const mockModule = await vi.importActual<typeof import("@/services/modules/mock")>("@/services/modules/mock");
		const spy = vi.spyOn(mockModule.mockConnectCodeDataSource, "getConnectCodeInfo").mockRejectedValueOnce(new Error("本机服务未启动"));
		fakeSource.getLocalStatus.mockRejectedValueOnce(new Error("未连接到 DeskLink 后台服务，请确认服务已启动"));

		try {
			await loadDeskData();

			expect(deskStatus.isServiceAvailable).toBe(false);
			expect(prototypeState.connectCode).toBe("");
			expect(deskData.localMachine.lanIp).toBe("");

			startLocalStatusPolling();
			await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS);

			expect(prototypeState.connectCode).not.toBe("");
			expect(deskData.localMachine.lanIp).toBe("192.168.1.23");
		} finally {
			spy.mockRestore();
		}
	});

	it("连接码已读到时本机状态轮询不再重复读取", async () => {
		await loadDeskData();
		const mockModule = await vi.importActual<typeof import("@/services/modules/mock")>("@/services/modules/mock");
		const spy = vi.spyOn(mockModule.mockConnectCodeDataSource, "getConnectCodeInfo");

		try {
			startLocalStatusPolling();
			await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS * 3);

			expect(spy).not.toHaveBeenCalled();
		} finally {
			spy.mockRestore();
		}
	});
});

describe("服务状态事件", () => {
	it("记录后台服务可用性与提示", () => {
		emit("serviceStatus", {
			isAvailable: false,
			message: "未连接到 DeskLink 后台服务，请确认服务已启动",
		});

		expect(deskStatus.isServiceAvailable).toBe(false);
		expect(deskStatus.serviceMessage).toContain("未连接");

		emit("serviceStatus", {
			isAvailable: true,
			message: "",
		});

		expect(deskStatus.isServiceAvailable).toBe(true);
	});

	it("后台服务晚于桌面应用启动时，恢复可用后重新读取本机状态", async () => {
		fakeSource.getLocalStatus.mockReset().mockRejectedValueOnce(new Error("未连接到 DeskLink 后台服务，请确认服务已启动"));
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			state: "needs-login",
			os: "windows",
			hostname: "WIN-PC",
			isRemoteControlAllowed: true,
			accountLoginName: "",
		}));

		await loadDeskData();

		expect(deskStatus.isServiceAvailable).toBe(false);
		expect(deskData.localMachine.os).not.toBe("windows");
		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);

		emit("serviceStatus", {
			isAvailable: true,
			message: "",
		});
		emit("nodeState", {
			state: "needs-login",
			authUrl: "",
			isLoginFinished: false,
			errorMessage: "",
		});
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(2);
		expect(deskData.localMachine.os).toBe("windows");
		expect(deskData.localMachine.name).toBe("WIN-PC");
		expect(deskStatus.isRemoteControlAllowed).toBe(true);
		expect(deskStatus.isServiceAvailable).toBe(true);
	});

	it("恢复可用后本机状态为 running 时读取设备列表并写入", async () => {
		fakeSource.listPeerLinks.mockResolvedValue([buildPeer({
			deviceId: "peer-recovered",
		})]);

		emit("serviceStatus", {
			isAvailable: true,
			message: "",
		});
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.listPeerLinks).toHaveBeenCalledTimes(1);
		expect(deskData.devices[0].id).toBe("peer-recovered");
	});

	it("恢复可用后本机状态为 needs-login 时不读取设备列表", async () => {
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			state: "needs-login",
		}));
		fakeSource.getLocalStatus.mockClear();

		emit("serviceStatus", {
			isAvailable: true,
			message: "",
		});
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);
		expect(fakeSource.listPeerLinks).not.toHaveBeenCalled();
	});

	it("恢复可用后重新读取本机状态失败时不读取设备列表", async () => {
		deskStatus.nodeState = "running";
		fakeSource.getLocalStatus.mockRejectedValue(new Error("后台服务仍不可用"));

		emit("serviceStatus", {
			isAvailable: true,
			message: "",
		});
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.listPeerLinks).not.toHaveBeenCalled();
		expect(deskStatus.isServiceAvailable).toBe(false);
		expect(deskStatus.serviceMessage).toBe("后台服务仍不可用");
	});

	it("后台服务变为不可用时只记录状态，不读取本机状态与设备列表", async () => {
		fakeSource.getLocalStatus.mockClear();

		emit("serviceStatus", {
			isAvailable: false,
			message: "后台服务已停止",
		});
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.getLocalStatus).not.toHaveBeenCalled();
		expect(fakeSource.listPeerLinks).not.toHaveBeenCalled();
		expect(deskStatus.isServiceAvailable).toBe(false);
		expect(deskStatus.serviceMessage).toBe("后台服务已停止");
	});
});

describe("登录", () => {
	it("startLogin 进入等待，登录完成后结束等待并刷新本机状态与设备", async () => {
		fakeSource.listPeerLinks.mockResolvedValue([buildPeer({})]);

		await startLogin();

		expect(deskStatus.isLoginPending).toBe(true);
		expect(fakeSource.startLogin).toHaveBeenCalledTimes(1);

		fakeSource.getLocalStatus.mockClear();
		emit("nodeState", {
			state: "running",
			authUrl: "",
			isLoginFinished: true,
			errorMessage: "",
		});
		await vi.advanceTimersByTimeAsync(0);

		expect(deskStatus.isLoginPending).toBe(false);
		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);
		expect(fakeSource.listPeerLinks).toHaveBeenCalledTimes(1);
		expect(deskData.devices[0].id).toBe("peer-1");
	});

	it("仅 isLoginFinished 为 true 时也结束等待", async () => {
		await startLogin();

		emit("nodeState", {
			state: "starting",
			authUrl: "",
			isLoginFinished: true,
			errorMessage: "",
		});

		expect(deskStatus.isLoginPending).toBe(false);
	});

	it("收到 needs-login 与登录链接时保持等待并记录链接", async () => {
		await startLogin();

		emit("nodeState", {
			state: "needs-login",
			authUrl: "https://login.example.com/a/1",
			isLoginFinished: false,
			errorMessage: "",
		});

		expect(deskStatus.isLoginPending).toBe(true);
		expect(deskStatus.authUrl).toBe("https://login.example.com/a/1");
		expect(prototypeState.isSignedIn).toBe(false);
	});

	it("startLogin 失败时结束等待并记录原因", async () => {
		fakeSource.startLogin.mockRejectedValue(new Error("登录失败"));

		await startLogin();

		expect(deskStatus.isLoginPending).toBe(false);
		expect(deskStatus.loginError).toBe("登录失败");
	});

	it("reopenLoginPage 失败时记录原因，成功时清除", async () => {
		fakeSource.openLoginPage.mockRejectedValueOnce(new Error("还没有登录链接，请先点击登录 Tailscale"));

		await reopenLoginPage();

		expect(deskStatus.loginError).toContain("还没有登录链接");

		await reopenLoginPage();

		expect(deskStatus.loginError).toBe("");
	});

	it("logout 清空设备列表并刷新为未登录", async () => {
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			state: "needs-login",
			accountLoginName: "",
			tailnetName: "",
		}));

		await logout();

		expect(deskData.devices).toEqual([]);
		expect(prototypeState.isSignedIn).toBe(false);
		expect(deskData.account.email).toBe("");
	});

	it("logout 失败时抛出错误并保留设备列表", async () => {
		fakeSource.logout.mockRejectedValue(new Error("退出失败"));
		const deviceCount = deskData.devices.length;

		await expect(logout()).rejects.toThrow("退出失败");

		expect(deskData.devices.length).toBe(deviceCount);
	});
});

describe("refreshDevices", () => {
	it("转换并按在线优先排序写入设备列表", async () => {
		fakeSource.listPeerLinks.mockResolvedValue([
			buildPeer({
				deviceId: "off",
				name: "A 离线",
				kind: "offline",
			}),

			buildPeer({
				deviceId: "on-b",
				name: "B 在线",
			}),

			buildPeer({
				deviceId: "on-a",
				name: "A 在线",
				kind: "relay",
				regionName: "香港",
			}),
		]);

		await refreshDevices();

		const ids = [];

		for (const device of deskData.devices) {
			ids.push(device.id);
		}

		expect(ids).toEqual(["on-a", "on-b", "off"]);
		expect(deskData.devices[0].regionName).toBe("香港");
		expect(deskStatus.devicesError).toBe("");
	});

	it("失败时保留上次列表并写入 devicesError", async () => {
		fakeSource.listPeerLinks.mockResolvedValueOnce([buildPeer({})]);
		await refreshDevices();

		fakeSource.listPeerLinks.mockRejectedValueOnce(new Error("读取设备失败"));
		await refreshDevices();

		expect(deskData.devices.length).toBe(1);
		expect(deskData.devices[0].id).toBe("peer-1");
		expect(deskStatus.devicesError).toBe("读取设备失败");
	});

	it("首次读取结束后标记设备列表已加载，读取失败也算结束", async () => {
		deskStatus.isDevicesLoaded = false;
		fakeSource.listPeerLinks.mockRejectedValueOnce(new Error("读取设备失败"));

		await refreshDevices();

		expect(deskStatus.isDevicesLoaded).toBe(true);

		deskStatus.isDevicesLoaded = false;
		fakeSource.listPeerLinks.mockResolvedValueOnce([]);

		await refreshDevices();

		expect(deskStatus.isDevicesLoaded).toBe(true);
	});

	it("再次成功后清除 devicesError", async () => {
		fakeSource.listPeerLinks.mockRejectedValueOnce(new Error("读取设备失败"));
		await refreshDevices();

		fakeSource.listPeerLinks.mockResolvedValueOnce([]);
		await refreshDevices();

		expect(deskStatus.devicesError).toBe("");
	});

	it("沿用上一轮已知的显示器与系统信息", async () => {
		await loadDeskData();
		const knownDevice = deskData.devices[0];
		fakeSource.listPeerLinks.mockResolvedValue([buildPeer({
			deviceId: knownDevice.id,
			name: knownDevice.name,
		})]);

		await refreshDevices();

		expect(deskData.devices[0].displays.length).toBe(knownDevice.displays.length);
		expect(deskData.devices[0].os).toBe(knownDevice.os);
	});
});

describe("设备轮询", () => {
	it("已登录时每 5 秒刷新一次", async () => {
		startDevicePolling();

		await vi.advanceTimersByTimeAsync(4999);

		expect(fakeSource.listPeerLinks).not.toHaveBeenCalled();

		await vi.advanceTimersByTimeAsync(1);

		expect(fakeSource.listPeerLinks).toHaveBeenCalledTimes(1);

		await vi.advanceTimersByTimeAsync(5000);

		expect(fakeSource.listPeerLinks).toHaveBeenCalledTimes(2);
	});

	it("重复开始不会叠加定时器，停止后不再请求", async () => {
		startDevicePolling();
		startDevicePolling();
		await vi.advanceTimersByTimeAsync(5000);

		expect(fakeSource.listPeerLinks).toHaveBeenCalledTimes(1);

		stopDevicePolling();
		await vi.advanceTimersByTimeAsync(20000);

		expect(fakeSource.listPeerLinks).toHaveBeenCalledTimes(1);
	});

	it("未登录时不请求设备", async () => {
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			state: "needs-login",
		}));
		await loadDeskData();

		startDevicePolling();
		await vi.advanceTimersByTimeAsync(15000);

		expect(fakeSource.listPeerLinks).not.toHaveBeenCalled();
	});
});

describe("本机状态轮询", () => {
	afterEach(() => {
		stopLocalStatusPolling();
	});

	it("会话中途开始与结束时被控状态随之更新", async () => {
		fakeSource.getLocalStatus.mockClear();
		startLocalStatusPolling();

		expect(prototypeState.isBeingControlled).toBe(false);

		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			hasActiveSession: true,
			activeClientName: "家里 NUC",
		}));
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS);

		expect(prototypeState.isBeingControlled).toBe(true);
		expect(prototypeState.controllerName).toBe("家里 NUC");

		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			hasActiveSession: false,
		}));
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS);

		expect(prototypeState.isBeingControlled).toBe(false);
	});

	it("间隔不足时不请求，到点每次请求一次", async () => {
		fakeSource.getLocalStatus.mockClear();
		startLocalStatusPolling();

		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS - 1);

		expect(fakeSource.getLocalStatus).not.toHaveBeenCalled();

		await vi.advanceTimersByTimeAsync(1);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);

		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(2);
	});

	it("上一次请求未返回时不发起第二次请求，返回后恢复", async () => {
		let resolveStatus: (status: LocalStatusRespVO) => void = () => undefined;

		fakeSource.getLocalStatus.mockClear();
		fakeSource.getLocalStatus.mockReturnValueOnce(new Promise<LocalStatusRespVO>((resolve) => {
			resolveStatus = resolve;
		}));
		startLocalStatusPolling();
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS * 3);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);

		resolveStatus(buildStatus({}));
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(2);
	});

	it("请求失败后下一次触发仍继续请求", async () => {
		fakeSource.getLocalStatus.mockClear();
		fakeSource.getLocalStatus.mockRejectedValueOnce(new Error("服务未响应"));
		startLocalStatusPolling();
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS * 2);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(2);
		expect(deskStatus.isServiceAvailable).toBe(true);
	});

	it("停止后不再请求", async () => {
		fakeSource.getLocalStatus.mockClear();
		startLocalStatusPolling();
		stopLocalStatusPolling();
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS * 5);

		expect(fakeSource.getLocalStatus).not.toHaveBeenCalled();
	});

	it("重复开始只建立一个定时器", async () => {
		fakeSource.getLocalStatus.mockClear();
		startLocalStatusPolling();
		startLocalStatusPolling();
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);

		stopLocalStatusPolling();
		await vi.advanceTimersByTimeAsync(LOCAL_STATUS_POLL_INTERVAL_MS * 3);

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);
	});
});

describe("被控开关", () => {
	it("设置成功后同步 deskStatus 与原型状态", async () => {
		await setRemoteControlAllowed(false);

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: false,
		});
		expect(deskStatus.isRemoteControlAllowed).toBe(false);
		expect(prototypeState.isAllowRemote).toBe(false);
	});

	it("设置失败时回滚开关并抛出错误", async () => {
		fakeSource.setRemoteControlAllowed.mockRejectedValue(new Error("设置失败"));

		await expect(setRemoteControlAllowed(false)).rejects.toThrow("设置失败");

		expect(deskStatus.isRemoteControlAllowed).toBe(true);
		expect(prototypeState.isAllowRemote).toBe(true);
	});
});

describe("防窥模式开关", () => {
	it("本机服务未返回防窥字段时按关闭处理", async () => {
		deskStatus.isPrivacyModeEnabled = true;

		await loadDeskData();

		expect(deskStatus.isPrivacyModeEnabled).toBe(false);
	});

	it("读取本机状态时同步防窥设置", async () => {
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			isPrivacyModeEnabled: true,
		}));

		await loadDeskData();

		expect(deskStatus.isPrivacyModeEnabled).toBe(true);
	});

	it("设置成功后更新 deskStatus", async () => {
		deskStatus.isPrivacyModeEnabled = false;

		await savePrivacyModeEnabled(true);

		expect(fakeSource.setPrivacyModeEnabled).toHaveBeenCalledWith(true);
		expect(deskStatus.isPrivacyModeEnabled).toBe(true);
	});

	it("设置失败时回滚开关并抛出错误", async () => {
		deskStatus.isPrivacyModeEnabled = false;
		fakeSource.setPrivacyModeEnabled.mockRejectedValue(new Error("设置失败"));

		await expect(savePrivacyModeEnabled(true)).rejects.toThrow("设置失败");

		expect(deskStatus.isPrivacyModeEnabled).toBe(false);
	});
});

describe("endActiveSession", () => {
	it("成功后先调用数据源再刷新本机状态，横幅取刷新后的会话状态", async () => {
		prototypeState.isBeingControlled = true;
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			hasActiveSession: false,
			activeClientName: "",
		}));

		fakeSource.getLocalStatus.mockClear();

		await endActiveSession();

		expect(fakeSource.endActiveSession).toHaveBeenCalledTimes(1);
		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);
		expect(fakeSource.endActiveSession.mock.invocationCallOrder[0]).toBeLessThan(fakeSource.getLocalStatus.mock.invocationCallOrder[0]);
		expect(prototypeState.isBeingControlled).toBe(false);
	});

	it("数据源失败时仍刷新本机状态并抛出原错误，后台仍有会话时保持被控", async () => {
		prototypeState.isBeingControlled = true;
		fakeSource.endActiveSession.mockRejectedValue(new Error("断开失败"));
		fakeSource.getLocalStatus.mockResolvedValue(buildStatus({
			hasActiveSession: true,
			activeClientName: "家里 NUC",
		}));

		fakeSource.getLocalStatus.mockClear();

		await expect(endActiveSession()).rejects.toThrow("断开失败");

		expect(fakeSource.getLocalStatus).toHaveBeenCalledTimes(1);
		expect(prototypeState.isBeingControlled).toBe(true);
		expect(prototypeState.controllerName).toBe("家里 NUC");
	});
});

describe("连接", () => {
	it("发起连接后进入运行状态，进度事件更新步骤", async () => {
		await connectDevice("peer-9");

		expect(fakeSource.connectDevice).toHaveBeenCalledWith({
			deviceId: "peer-9",
			deviceName: "peer-9",
		});
		expect(deskStatus.connect.status).toBe("running");
		expect(deskStatus.connect.deviceId).toBe("peer-9");

		emit("connectProgress", {
			deviceId: "peer-9",
			stage: "pairing",
		});

		expect(deskStatus.connect.stage).toBe("pairing");
		expect(deskStatus.connect.status).toBe("running");
	});

	it("连接失败写入原因与提示", async () => {
		await connectDevice("peer-9");

		emit("connectFinished", {
			deviceId: "peer-9",
			deviceName: "办公室台式机",
			isSuccess: false,
			stage: "identity",
			reason: "account-mismatch",
			message: "账号不一致",
		});

		expect(deskStatus.connect.status).toBe("failed");
		expect(deskStatus.connect.stage).toBe("identity");
		expect(deskStatus.connect.reason).toBe("account-mismatch");
		expect(deskStatus.connect.message).toBe("账号不一致");
		expect(deskStatus.connect.deviceName).toBe("办公室台式机");
	});

	it("失败事件不带设备名时保留发起连接时的设备名", async () => {
		await connectDevice("peer-9");
		const nameBeforeFinish = deskStatus.connect.deviceName;

		emit("connectFinished", {
			deviceId: "peer-9",
			deviceName: "",
			isSuccess: false,
			stage: "pairing",
			reason: "pairing-timeout",
			message: "配对超时",
		});

		expect(nameBeforeFinish).not.toBe("");
		expect(deskStatus.connect.deviceName).toBe(nameBeforeFinish);
		expect(deskStatus.connect.status).toBe("failed");
	});

	it("连接成功写入 success", async () => {
		await connectDevice("peer-9");

		emit("connectFinished", {
			deviceId: "peer-9",
			deviceName: "办公室台式机",
			isSuccess: true,
			stage: "streaming",
			reason: "",
			message: "",
		});

		expect(deskStatus.connect.status).toBe("success");
		expect(deskStatus.connect.reason).toBe("");
	});

	it("用户取消后回到空闲并保留 cancelled 原因", async () => {
		await connectDevice("peer-9");

		emit("connectFinished", {
			deviceId: "peer-9",
			deviceName: "办公室台式机",
			isSuccess: false,
			stage: "network",
			reason: "cancelled",
			message: "已取消",
		});

		expect(deskStatus.connect.status).toBe("idle");
		expect(deskStatus.connect.reason).toBe("cancelled");
	});

	it("发起连接时把设备列表中的设备名放进请求", async () => {
		fakeSource.listPeerLinks.mockResolvedValue([buildPeer({
			deviceId: "office-pc",
			name: "办公室台式机",
		})]);
		await refreshDevices();

		await connectDevice("office-pc");

		expect(fakeSource.connectDevice).toHaveBeenCalledWith({
			deviceId: "office-pc",
			deviceName: "办公室台式机",
		});
	});

	it("发起连接被拒绝时直接标记失败", async () => {
		fakeSource.connectDevice.mockRejectedValue(new Error("已有连接正在进行"));

		await connectDevice("peer-9");

		expect(deskStatus.connect.status).toBe("failed");
		expect(deskStatus.connect.reason).toBe("unknown");
		expect(deskStatus.connect.message).toBe("已有连接正在进行");
	});

	it("retryConnect 重用上次的设备 ID 并清除上次失败", async () => {
		await connectDevice("peer-9");
		emit("connectFinished", {
			deviceId: "peer-9",
			deviceName: "办公室台式机",
			isSuccess: false,
			stage: "pairing",
			reason: "pairing-timeout",
			message: "配对超时",
		});
		fakeSource.connectDevice.mockClear();

		await retryConnect();

		expect(fakeSource.connectDevice).toHaveBeenCalledWith({
			deviceId: "peer-9",
			deviceName: "peer-9",
		});
		expect(deskStatus.connect.status).toBe("running");
		expect(deskStatus.connect.reason).toBe("");
	});

	it("cancelConnect 转交数据源，失败时抛出错误", async () => {
		await cancelConnect();

		expect(fakeSource.cancelConnect).toHaveBeenCalledTimes(1);

		fakeSource.cancelConnect.mockRejectedValue(new Error("取消失败"));

		await expect(cancelConnect()).rejects.toThrow("取消失败");
	});

	it("endConnection 结束会话并回到空闲", async () => {
		deskStatus.connect.status = "success";

		await endConnection();

		expect(fakeSource.endConnection).toHaveBeenCalledTimes(1);
		expect(deskStatus.connect.status).toBe("idle");
	});

	it("收到 session-ended 回到空闲并更新会话结束状态，不再修改 connectionLostNonce", () => {
		deskStatus.connect.status = "success";
		const nonceBefore = deskStatus.sessionEnded.nonce;
		const prototypeBefore = JSON.stringify(prototypeState);

		emit("sessionEnded", {
			deviceId: "peer-9",
			errorMessage: "对端退出了 Moonlight",
		});

		expect(deskStatus.connect.status).toBe("idle");
		expect(deskStatus.sessionEnded.nonce).toBe(nonceBefore + 1);
		expect(deskStatus.sessionEnded.deviceId).toBe("peer-9");
		expect(deskStatus.sessionEnded.message).toBe("对端退出了 Moonlight");
		expect(JSON.stringify(prototypeState)).toBe(prototypeBefore);
		expect("connectionLostNonce" in prototypeState).toBe(false);
	});

	it("连续收到 session-ended 时每次都递增会话结束计数", () => {
		const nonceBefore = deskStatus.sessionEnded.nonce;

		emit("sessionEnded", {
			deviceId: "peer-9",
			errorMessage: "",
		});
		emit("sessionEnded", {
			deviceId: "peer-9",
			errorMessage: "",
		});

		expect(deskStatus.sessionEnded.nonce).toBe(nonceBefore + 2);
		expect(deskStatus.sessionEnded.message).toBe("");
	});
});

/**
 * 组装测试用连接记录
 */
function buildRecord(overrides: Partial<ConnectionRecordRespVO>): ConnectionRecordRespVO {
	return {
		recordId: "rec-1",
		startedAt: 1796692320000,
		direction: "control",
		peerName: "192.168.1.8",
		method: "temporary-code",
		linkKind: "lan",
		regionName: "",
		durationMs: 60000,
		isInProgress: false,
		result: "success",
		endReason: "controller-ended",
		...overrides,
	};
}

describe("被控会话事件", () => {
	it("startActiveSessionWatch 订阅后事件写入控制端名称，取消订阅生效", () => {
		const unsubscribe = startActiveSessionWatch();

		emit("activeSession", {
			hasActiveSession: true,
			clientName: "Lin 的笔记本",
			sessionId: "s-1",
		});

		expect(deskStatus.hasActiveSession).toBe(true);
		expect(deskStatus.activeClientName).toBe("Lin 的笔记本");
		expect(prototypeState.isBeingControlled).toBe(true);
		expect(prototypeState.controllerName).toBe("Lin 的笔记本");

		emit("activeSession", {
			hasActiveSession: false,
			clientName: "",
			sessionId: "",
		});

		expect(deskStatus.hasActiveSession).toBe(false);
		expect(prototypeState.isBeingControlled).toBe(false);

		unsubscribe();

		expect(fakeSource.unsubscribes[fakeSource.unsubscribes.length - 1]).toHaveBeenCalledTimes(1);
	});
});

describe("连接记录", () => {
	it("loadConnectionRecords 以筛选条件读取并写入列表", async () => {
		fakeSource.listConnectionRecords.mockResolvedValue([buildRecord({})]);

		await loadConnectionRecords({
			direction: "control",
			result: "success",
		});

		expect(fakeSource.listConnectionRecords).toHaveBeenCalledWith({
			direction: "control",
			result: "success",
		});
		expect(recordsState.records).toHaveLength(1);
		expect(recordsState.isLoading).toBe(false);
		expect(recordsState.errorMessage).toBe("");
	});

	it("读取失败时保留原列表并记录原因", async () => {
		fakeSource.listConnectionRecords.mockResolvedValueOnce([buildRecord({})]);
		await loadConnectionRecords({ direction: "all", result: "all" });
		fakeSource.listConnectionRecords.mockRejectedValueOnce(new Error("本机服务未启动"));

		await loadConnectionRecords({ direction: "all", result: "all" });

		expect(recordsState.records).toHaveLength(1);
		expect(recordsState.errorMessage).toBe("本机服务未启动");
		expect(recordsState.isLoading).toBe(false);
	});

	it("较早发出的请求晚返回时被丢弃", async () => {
		let resolveFirst: (value: ConnectionRecordRespVO[]) => void = () => undefined;

		fakeSource.listConnectionRecords.mockImplementationOnce(() => new Promise<ConnectionRecordRespVO[]>((resolve) => {
			resolveFirst = resolve;
		}));
		fakeSource.listConnectionRecords.mockResolvedValueOnce([buildRecord({ recordId: "new" })]);

		const first = loadConnectionRecords({ direction: "control", result: "all" });
		const second = loadConnectionRecords({ direction: "controlled", result: "all" });

		await second;
		resolveFirst([buildRecord({ recordId: "old" })]);
		await first;

		expect(recordsState.records).toHaveLength(1);
		expect(recordsState.records[0].recordId).toBe("new");
	});

	it("loadRecentConnectionRecords 只读取本机控制过且成功的记录，失败时清空", async () => {
		fakeSource.listConnectionRecords.mockResolvedValueOnce([buildRecord({})]);

		await loadRecentConnectionRecords();

		expect(fakeSource.listConnectionRecords).toHaveBeenCalledWith({
			direction: "control",
			result: "success",
		});
		expect(recordsState.recentRecords).toHaveLength(1);

		fakeSource.listConnectionRecords.mockRejectedValueOnce(new Error("失败"));
		await loadRecentConnectionRecords();

		expect(recordsState.recentRecords).toEqual([]);
	});

	it("clearConnectionRecords 成功后清空两个列表，失败时保留并抛出", async () => {
		fakeSource.listConnectionRecords.mockResolvedValue([buildRecord({})]);
		await loadConnectionRecords({ direction: "all", result: "all" });
		await loadRecentConnectionRecords();

		fakeSource.clearConnectionRecords.mockRejectedValueOnce(new Error("清空失败"));

		await expect(clearConnectionRecords()).rejects.toThrow("清空失败");
		expect(recordsState.records).toHaveLength(1);

		await clearConnectionRecords();

		expect(recordsState.records).toEqual([]);
		expect(recordsState.recentRecords).toEqual([]);
	});
});

describe("局域网连接开关与诊断导出", () => {
	it("saveLanConnectAllowed 成功后写入状态", async () => {
		await saveLanConnectAllowed(false);

		expect(fakeSource.setLanConnectAllowed).toHaveBeenCalledWith(false);
		expect(deskStatus.isLanConnectAllowed).toBe(false);
	});

	it("saveLanConnectAllowed 失败时回滚并抛出原错误", async () => {
		deskStatus.isLanConnectAllowed = true;
		fakeSource.setLanConnectAllowed.mockRejectedValue(new Error("保存失败"));

		await expect(saveLanConnectAllowed(false)).rejects.toThrow("保存失败");
		expect(deskStatus.isLanConnectAllowed).toBe(true);
	});

	it("读取连接码状态后同步局域网连接开关", async () => {
		const mockModule = await vi.importActual<typeof import("@/services/modules/mock")>("@/services/modules/mock");
		const spy = vi.spyOn(mockModule.mockConnectCodeDataSource, "getConnectCodeInfo").mockResolvedValue({
			deviceCode: "541995352",
			verificationMode: "temporary-code",
			temporaryCode: "PC4WKYFT",
			hasFixedPassword: false,
			isConfirmRequired: true,
			isSuspended: false,
			lanIps: [],
			certificateFingerprint: "",
			isLanConnectAllowed: false,
		});

		try {
			await loadDeskData();

			expect(deskStatus.isLanConnectAllowed).toBe(false);
		} finally {
			spy.mockRestore();
		}
	});

	it("exportDiagnostics 转交数据源并原样返回结果", async () => {
		fakeSource.exportDiagnostics.mockResolvedValue({
			filePath: "/Users/demo/Desktop/desklink-diagnostics.zip",
			isCancelled: false,
		});

		expect(await exportDiagnostics()).toEqual({
			filePath: "/Users/demo/Desktop/desklink-diagnostics.zip",
			isCancelled: false,
		});
	});
});

describe("剪贴板同步状态", () => {
	it("读取数据时写入后台的剪贴板状态，并同步原型开关", async () => {
		fakeSource.getClipboardState.mockResolvedValue({
			isEnabled: false,
			isSessionActive: true,
			isSupported: true,
		});

		await loadDeskData();

		expect(deskClipboard.isEnabled).toBe(false);
		expect(deskClipboard.isSessionActive).toBe(true);
		expect(prototypeState.isClipboardSync).toBe(false);
	});

	it("读取剪贴板状态失败时保留当前状态且不抛出", async () => {
		fakeSource.getClipboardState.mockRejectedValue(new Error("服务不可用"));
		prototypeState.isClipboardSync = true;

		await expect(loadDeskData()).resolves.toBeUndefined();

		expect(deskClipboard.isEnabled).toBe(true);
		expect(prototypeState.isClipboardSync).toBe(true);
	});

	it("收到 clipboard-state 事件时更新状态与开关，当前系统不支持时标记不支持", () => {
		emit("clipboardState", {
			isEnabled: false,
			isSessionActive: false,
			isSupported: false,
		});

		expect(deskClipboard.isEnabled).toBe(false);
		expect(deskClipboard.isSupported).toBe(false);
		expect(prototypeState.isClipboardSync).toBe(false);
	});

	it("收到 clipboard-synced 事件时递增同步计数", () => {
		const nonceBefore = deskClipboard.syncedNonce;

		emit("clipboardSynced", {
			direction: "incoming",
			contentType: "text",
			sizeBytes: 12,
		});

		expect(deskClipboard.syncedNonce).toBe(nonceBefore + 1);
	});

	it("收到 clipboard-skipped 事件时记录提示并递增跳过计数，没有文案时使用默认提示", () => {
		const nonceBefore = deskClipboard.skippedNonce;

		emit("clipboardSkipped", {
			contentType: "image",
			sizeBytes: 20000000,
			message: "",
		});

		expect(deskClipboard.skippedNonce).toBe(nonceBefore + 1);
		expect(deskClipboard.lastNotice).toBe("剪贴板内容过大，未同步");

		emit("clipboardSkipped", {
			contentType: "text",
			sizeBytes: 20000000,
			message: "内容过大",
		});

		expect(deskClipboard.lastNotice).toBe("内容过大");
	});

	it("切换同步开关调用后台并保持新值", async () => {
		await setClipboardSyncEnabled(false);

		expect(fakeSource.setClipboardSyncEnabled).toHaveBeenCalledWith(false);
		expect(deskClipboard.isEnabled).toBe(false);
		expect(prototypeState.isClipboardSync).toBe(false);
	});

	it("切换同步开关失败时回滚开关并抛出原错误", async () => {
		fakeSource.setClipboardSyncEnabled.mockRejectedValue(new Error("当前系统不支持剪贴板同步"));

		await expect(setClipboardSyncEnabled(false)).rejects.toThrow("当前系统不支持剪贴板同步");

		expect(deskClipboard.isEnabled).toBe(true);
		expect(prototypeState.isClipboardSync).toBe(true);
	});
});

describe("文件传输事件", () => {
	/**
	 * 推送一批两个文件的开始事件
	 */
	function startBatch(transferId: string): void {
		emit("transferStarted", {
			transferId,
			deviceId: "peer-1",
			files: [
				{
					fileId: "f1",
					name: "报告.pdf",
					relativePath: "报告.pdf",
					sizeBytes: 1000,
				},

				{
					fileId: "f2",
					name: "图.png",
					relativePath: "资料/图.png",
					sizeBytes: 500,
				},
			],
		});
	}

	it("started 建立批次与排队中的文件行", () => {
		startBatch("t-1");

		expect(deskTransferBatches.length).toBe(1);
		expect(deskTransferBatches[0].status).toBe("running");
		expect(deskTransferBatches[0].fileCount).toBe(2);
		expect(deskData.transfers.length).toBe(2);
		expect(deskData.transfers[0].status).toBe("queued");
		expect(deskData.transfers[0].percent).toBe(0);
		expect(deskData.transfers[1].relativePath).toBe("资料/图.png");
	});

	it("progress 依次更新百分比、速度、剩余时间与状态", () => {
		startBatch("t-1");

		emit("transferProgress", {
			transferId: "t-1",
			fileId: "f1",
			sentBytes: 250,
			sizeBytes: 1000,
			bytesPerSecond: 100,
			remainingSeconds: 12,
			status: "running",
			message: "",
		});

		expect(deskData.transfers[0].percent).toBe(25);
		expect(deskData.transfers[0].bytesPerSecond).toBe(100);
		expect(deskData.transfers[0].remainingSeconds).toBe(12);
		expect(deskData.transfers[0].status).toBe("running");

		emit("transferProgress", {
			transferId: "t-1",
			fileId: "f1",
			sentBytes: 1000,
			sizeBytes: 1000,
			bytesPerSecond: 200,
			remainingSeconds: 3,
			status: "done",
			message: "",
		});

		expect(deskData.transfers[0].percent).toBe(100);
		expect(deskData.transfers[0].status).toBe("done");
		expect(deskData.transfers[1].status).toBe("queued");
	});

	it("progress 找不到对应文件行时忽略", () => {
		startBatch("t-1");

		emit("transferProgress", {
			transferId: "t-other",
			fileId: "f1",
			sentBytes: 1,
			sizeBytes: 1000,
			bytesPerSecond: 1,
			remainingSeconds: 1,
			status: "running",
			message: "",
		});

		expect(deskData.transfers[0].status).toBe("queued");
	});

	it("finished 汇总整批结果与提示，递增结束提示计数", () => {
		startBatch("t-1");
		emit("transferProgress", {
			transferId: "t-1",
			fileId: "f1",
			sentBytes: 1000,
			sizeBytes: 1000,
			bytesPerSecond: 0,
			remainingSeconds: 0,
			status: "done",
			message: "",
		});
		emit("transferProgress", {
			transferId: "t-1",
			fileId: "f2",
			sentBytes: 0,
			sizeBytes: 500,
			bytesPerSecond: 0,
			remainingSeconds: 0,
			status: "failed",
			message: "发送失败: 磁盘错误",
		});

		emit("transferFinished", {
			transferId: "t-1",
			status: "failed",
			message: "1 个文件发送失败",
			fileCount: 2,
			failedCount: 1,
		});

		expect(deskTransferBatches[0].status).toBe("failed");
		expect(deskTransferBatches[0].message).toBe("1 个文件发送失败");
		expect(deskTransferBatches[0].failedCount).toBe(1);
		expect(deskData.transfers[1].message).toBe("发送失败: 磁盘错误");
		expect(deskTransferNotice.nonce).toBe(1);
		expect(deskTransferNotice.status).toBe("failed");
		expect(deskTransferNotice.message).toBe("1 个文件发送失败");
	});

	it("取消时整批结束，排队与进行中的文件行收尾为已取消", () => {
		startBatch("t-1");
		emit("transferProgress", {
			transferId: "t-1",
			fileId: "f1",
			sentBytes: 300,
			sizeBytes: 1000,
			bytesPerSecond: 100,
			remainingSeconds: 7,
			status: "running",
			message: "",
		});

		emit("transferFinished", {
			transferId: "t-1",
			status: "cancelled",
			message: "已取消发送",
			fileCount: 2,
			failedCount: 0,
		});

		expect(deskTransferBatches[0].status).toBe("cancelled");
		expect(deskData.transfers[0].status).toBe("cancelled");
		expect(deskData.transfers[0].bytesPerSecond).toBe(0);
		expect(deskData.transfers[0].remainingSeconds).toBe(0);
		expect(deskData.transfers[1].status).toBe("cancelled");
	});

	it("预检被拒绝时批次为 rejected，文件行显示后台文案", () => {
		startBatch("local-1");

		emit("transferFinished", {
			transferId: "local-1",
			status: "rejected",
			message: "对方磁盘剩余空间不足，已取消发送",
			fileCount: 2,
			failedCount: 0,
		});

		expect(deskTransferBatches[0].status).toBe("rejected");
		expect(deskData.transfers[0].status).toBe("failed");
		expect(deskData.transfers[0].message).toBe("对方磁盘剩余空间不足，已取消发送");
	});

	it("新批次排在最前，批次数超过 20 时删除最旧的已结束批次，进行中的批次保留", () => {
		for (let index = 1; index <= 22; index++) {
			startBatch(`t-${index}`);

			if (index > 1) {
				emit("transferFinished", {
					transferId: `t-${index}`,
					status: "done",
					message: "",
					fileCount: 2,
					failedCount: 0,
				});
			}
		}

		expect(deskTransferBatches.length).toBe(20);
		expect(deskTransferBatches[0].transferId).toBe("t-22");
		expect(deskTransferBatches[deskTransferBatches.length - 1].transferId).toBe("t-1");
		expect(deskData.transfers.length).toBe(40);
	});

	it("传输动作转交给数据源", async () => {
		fakeSource.pickFilesToSend.mockResolvedValue(["/a/b.txt"]);
		fakeSource.getReceiveDirectory.mockResolvedValue("/下载/DeskLink");
		fakeSource.pickReceiveDirectory.mockResolvedValue("/新目录");

		expect(await pickFilesToSend(true)).toEqual(["/a/b.txt"]);
		expect(await sendFiles("peer-1", ["/a/b.txt"])).toBe("t-1");

		await cancelTransfer("t-1");

		expect(fakeSource.pickFilesToSend).toHaveBeenCalledWith(true);
		expect(fakeSource.sendFiles).toHaveBeenCalledWith("peer-1", ["/a/b.txt"]);
		expect(fakeSource.cancelTransfer).toHaveBeenCalledWith("t-1");
		expect(await getReceiveDirectory()).toBe("/下载/DeskLink");
		expect(await pickReceiveDirectory()).toBe("/新目录");
	});
});
