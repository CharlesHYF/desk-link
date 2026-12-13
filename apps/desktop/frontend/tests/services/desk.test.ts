/**
 * 桌面数据源的单元测试：Wails 调用与事件订阅、环境选择、快照合并、浏览器模拟登录、连接、剪贴板与文件传输
 * 创建日期：2026-12-06
 * 修改日期：2026-12-12
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type {
	ClipboardStateRespVO,
	ConnectFinishedRespVO,
	ConnectProgressRespVO,
	NodeStateRespVO,
	PeerLinkRespVO,
	TransferFinishedRespVO,
	TransferProgressRespVO,
	TransferStartedRespVO,
} from "@/types";

const wailsRuntime = vi.hoisted(() => ({
	callByName: vi.fn(),
	eventsOn: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByName: wailsRuntime.callByName,
	},
	Events: {
		On: wailsRuntime.eventsOn,
	},
}));

const MOCK_FINGERPRINT = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";

const SERVICE_PREFIX = "github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice.DeskService";

type WailsWindow = {
	_wails?: { environment?: { OS: string } };
	chrome?: { webview?: { postMessage: () => void } };
};

/**
 * 重置模块缓存后重新加载数据源入口、真实实现与模拟实现
 */
async function loadModules() {
	vi.resetModules();

	const services = await import("@/services");
	const deskModule = await import("@/services/modules/desk");
	const mockModule = await import("@/services/modules/mock");

	return {
		connectRequestDataSource: services.connectRequestDataSource,
		deskDataSource: services.deskDataSource,
		wailsDataSource: deskModule.wailsDeskDataSource,
		mockDataSource: mockModule.mockDeskDataSource,
	};
}

/**
 * 模拟 Wails 已注入 environment
 */
function injectWailsEnvironment(): void {
	(window as unknown as WailsWindow)._wails = {
		environment: {
			OS: "darwin",
		},
	};
}

beforeEach(() => {
	wailsRuntime.callByName.mockReset();
	wailsRuntime.eventsOn.mockReset();
});

afterEach(() => {
	delete (window as unknown as WailsWindow)._wails;
	delete (window as unknown as WailsWindow).chrome;
	vi.useRealTimers();
});

describe("Wails 数据源方法调用", () => {
	const METHOD_CASES: Array<{ method: string; serviceMethod: string; args: unknown[]; call: (source: Awaited<ReturnType<typeof loadModules>>["wailsDataSource"]) => Promise<unknown> }> = [
		{
			method: "getLocalStatus",
			serviceMethod: "GetLocalStatus",
			args: [],
			call: (source) => source.getLocalStatus(),
		},

		{
			method: "listPeerLinks",
			serviceMethod: "ListPeerLinks",
			args: [],
			call: (source) => source.listPeerLinks(),
		},

		{
			method: "startLogin",
			serviceMethod: "StartLogin",
			args: [],
			call: (source) => source.startLogin(),
		},

		{
			method: "openLoginPage",
			serviceMethod: "OpenLoginPage",
			args: [],
			call: (source) => source.openLoginPage(),
		},

		{
			method: "logout",
			serviceMethod: "Logout",
			args: [],
			call: (source) => source.logout(),
		},

		{
			method: "setRemoteControlAllowed",
			serviceMethod: "SetRemoteControlAllowed",
			args: [false],
			call: (source) => source.setRemoteControlAllowed({
				isAllowed: false,
			}),
		},

		{
			method: "setPrivacyModeEnabled",
			serviceMethod: "SetPrivacyModeEnabled",
			args: [true],
			call: (source) => source.setPrivacyModeEnabled(true),
		},

		{
			method: "connectDevice",
			serviceMethod: "ConnectDevice",
			args: ["peer-1", "家里 NUC"],
			call: (source) => source.connectDevice({
				deviceId: "peer-1",
				deviceName: "家里 NUC",
			}),
		},

		{
			method: "connectByDeviceCode",
			serviceMethod: "ConnectByDeviceCode",
			args: ["541995352", "PC4WKYFT", "ab12"],
			call: (source) => source.connectByDeviceCode({
				deviceCode: "541995352",
				credential: "PC4WKYFT",
				peerFingerprint: "ab12",
			}),
		},

		{
			method: "cancelConnect",
			serviceMethod: "CancelConnect",
			args: [],
			call: (source) => source.cancelConnect(),
		},

		{
			method: "endConnection",
			serviceMethod: "EndConnection",
			args: [],
			call: (source) => source.endConnection(),
		},

		{
			method: "endActiveSession",
			serviceMethod: "EndActiveSession",
			args: [],
			call: (source) => source.endActiveSession(),
		},

		{
			method: "exportDiagnostics",
			serviceMethod: "ExportDiagnostics",
			args: [],
			call: (source) => source.exportDiagnostics(),
		},

		{
			method: "getClipboardState",
			serviceMethod: "GetClipboardState",
			args: [],
			call: (source) => source.getClipboardState(),
		},

		{
			method: "setClipboardSyncEnabled",
			serviceMethod: "SetClipboardSyncEnabled",
			args: [false],
			call: (source) => source.setClipboardSyncEnabled(false),
		},

		{
			method: "pickFilesToSend",
			serviceMethod: "PickFilesToSend",
			args: [true],
			call: (source) => source.pickFilesToSend(true),
		},

		{
			method: "sendFiles",
			serviceMethod: "SendFiles",
			args: ["peer-1", ["/a/b.txt", "/a/c"]],
			call: (source) => source.sendFiles("peer-1", ["/a/b.txt", "/a/c"]),
		},

		{
			method: "cancelTransfer",
			serviceMethod: "CancelTransfer",
			args: ["t-1"],
			call: (source) => source.cancelTransfer("t-1"),
		},

		{
			method: "getReceiveDirectory",
			serviceMethod: "GetReceiveDirectory",
			args: [],
			call: (source) => source.getReceiveDirectory(),
		},

		{
			method: "pickReceiveDirectory",
			serviceMethod: "PickReceiveDirectory",
			args: [],
			call: (source) => source.pickReceiveDirectory(),
		},
	];

	for (const methodCase of METHOD_CASES) {
		it(`${methodCase.method} 调用 ${methodCase.serviceMethod} 并按位置传参`, async () => {
			wailsRuntime.callByName.mockResolvedValue(methodCase.serviceMethod === "GetLocalStatus" ? { tailscaleIps: [] } : null);
			const { wailsDataSource } = await loadModules();

			await methodCase.call(wailsDataSource);

			expect(wailsRuntime.callByName).toHaveBeenCalledTimes(1);
			expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.${methodCase.serviceMethod}`, ...methodCase.args);
		});
	}

	it("pickFilesToSend 收到 null 时返回空数组，用户取消不报错", async () => {
		wailsRuntime.callByName.mockResolvedValue(null);
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.pickFilesToSend(false)).toEqual([]);
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.PickFilesToSend`, false);
	});

	it("sendFiles 返回后台的批次编号，getReceiveDirectory 返回目录文本", async () => {
		wailsRuntime.callByName.mockResolvedValueOnce("t-7");
		wailsRuntime.callByName.mockResolvedValueOnce("/Users/lin/Downloads/DeskLink");
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.sendFiles("peer-1", ["/a"])).toBe("t-7");
		expect(await wailsDataSource.getReceiveDirectory()).toBe("/Users/lin/Downloads/DeskLink");
	});

	it("getClipboardState 原样返回后台的三个字段", async () => {
		wailsRuntime.callByName.mockResolvedValue({
			isEnabled: true,
			isSessionActive: false,
			isSupported: true,
		});
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.getClipboardState()).toEqual({
			isEnabled: true,
			isSessionActive: false,
			isSupported: true,
		});
	});

	it("listPeerLinks 收到 null 时返回空数组", async () => {
		wailsRuntime.callByName.mockResolvedValue(null);
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.listPeerLinks()).toEqual([]);
	});

	it("getLocalStatus 把 null 的 tailscaleIps 补为空数组", async () => {
		wailsRuntime.callByName.mockResolvedValue({
			state: "running",
			tailscaleIps: null,
		});
		const { wailsDataSource } = await loadModules();

		const status = await wailsDataSource.getLocalStatus();

		expect(status.tailscaleIps).toEqual([]);
	});

	it("exportDiagnostics 原样返回保存路径与取消标记", async () => {
		wailsRuntime.callByName.mockResolvedValue({
			filePath: "/Users/demo/Desktop/desklink-diagnostics.zip",
			isCancelled: false,
		});
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.exportDiagnostics()).toEqual({
			filePath: "/Users/demo/Desktop/desklink-diagnostics.zip",
			isCancelled: false,
		});
	});

	it("服务方法失败时错误原样抛出", async () => {
		wailsRuntime.callByName.mockRejectedValue(new Error("已有连接正在进行"));
		const { wailsDataSource } = await loadModules();

		await expect(wailsDataSource.connectDevice({
			deviceId: "peer-1",
			deviceName: "家里 NUC",
		})).rejects.toThrow("已有连接正在进行");
	});
});

describe("Wails 数据源事件订阅", () => {
	const EVENT_CASES = [
		{
			method: "onNodeState",
			eventName: "desk:node-state",
		},

		{
			method: "onServiceStatus",
			eventName: "desk:service-status",
		},

		{
			method: "onConnectProgress",
			eventName: "desk:connect-progress",
		},

		{
			method: "onConnectFinished",
			eventName: "desk:connect-finished",
		},

		{
			method: "onSessionEnded",
			eventName: "desk:session-ended",
		},

		{
			method: "onActiveSession",
			eventName: "desk:active-session",
		},

		{
			method: "onClipboardState",
			eventName: "desk:clipboard-state",
		},

		{
			method: "onClipboardSynced",
			eventName: "desk:clipboard-synced",
		},

		{
			method: "onClipboardSkipped",
			eventName: "desk:clipboard-skipped",
		},

		{
			method: "onTransferStarted",
			eventName: "desk:transfer-started",
		},

		{
			method: "onTransferProgress",
			eventName: "desk:transfer-progress",
		},

		{
			method: "onTransferFinished",
			eventName: "desk:transfer-finished",
		},
	] as const;

	for (const eventCase of EVENT_CASES) {
		it(`${eventCase.method} 订阅 ${eventCase.eventName} 并把载荷交给处理函数`, async () => {
			const cancelEvent = vi.fn();
			wailsRuntime.eventsOn.mockReturnValue(cancelEvent);
			const { wailsDataSource } = await loadModules();
			const handler = vi.fn();

			const unsubscribe = wailsDataSource[eventCase.method](handler);
			await vi.waitFor(() => expect(wailsRuntime.eventsOn).toHaveBeenCalledTimes(1));

			expect(wailsRuntime.eventsOn.mock.calls[0][0]).toBe(eventCase.eventName);

			wailsRuntime.eventsOn.mock.calls[0][1]({
				data: {
					marker: eventCase.eventName,
				},
			});

			expect(handler).toHaveBeenCalledWith({
				marker: eventCase.eventName,
			});

			unsubscribe();

			expect(cancelEvent).toHaveBeenCalledTimes(1);
		});

		it(`${eventCase.method} 在运行时加载完成前取消订阅则不再订阅`, async () => {
			wailsRuntime.eventsOn.mockReturnValue(vi.fn());
			const { wailsDataSource } = await loadModules();

			const unsubscribe = wailsDataSource[eventCase.method](vi.fn());
			unsubscribe();
			await new Promise((resolve) => {
				setTimeout(resolve, 20);
			});

			expect(wailsRuntime.eventsOn).not.toHaveBeenCalled();
		});
	}
});

describe("桌面数据源选择与快照合并", () => {
	it("确认请求通过 Wails 事件立即递交，启动快照通过 Go 绑定读取", async () => {
		injectWailsEnvironment();

		const unsubscribe = vi.fn();
		const handler = vi.fn();
		const snapshot = {
			revision: 1,
			pending: {
				requestId: "req-1",
				sourceHost: "192.0.2.1",
				expiresAtMs: Date.now() + 30000,
			},
			isStateChanged: false,
		};

		wailsRuntime.eventsOn.mockReturnValue(unsubscribe);
		wailsRuntime.callByName.mockResolvedValue(snapshot);

		const { connectRequestDataSource } = await loadModules();
		const stop = await connectRequestDataSource.subscribeConnectRequests(handler);

		expect(wailsRuntime.eventsOn.mock.calls[0][0]).toBe("desk:connect-requests");
		wailsRuntime.eventsOn.mock.calls[0][1]({ data: snapshot });
		expect(handler).toHaveBeenCalledWith(snapshot);
		await expect(connectRequestDataSource.getConnectRequests()).resolves.toEqual(snapshot);
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetConnectRequests`);

		stop();
		expect(unsubscribe).toHaveBeenCalledTimes(1);
	});

	it("浏览器预览无本机确认请求，不调用 Wails 运行时", async () => {
		const { connectRequestDataSource } = await loadModules();
		const stop = await connectRequestDataSource.subscribeConnectRequests(vi.fn());

		await expect(connectRequestDataSource.getConnectRequests()).resolves.toEqual({
			revision: 0,
			pending: null,
			isStateChanged: false,
		});
		stop();
		expect(wailsRuntime.callByName).not.toHaveBeenCalled();
		expect(wailsRuntime.eventsOn).not.toHaveBeenCalled();
	});

	it("非 Wails 环境使用模拟实现，不调用 Wails 运行时", async () => {
		const { deskDataSource } = await loadModules();

		const snapshot = await deskDataSource.loadSnapshot();
		const status = await deskDataSource.getLocalStatus();

		expect(snapshot.account.email).toBe("lin.chen@example.com");
		expect(status.state).toBe("running");
		expect(wailsRuntime.callByName).not.toHaveBeenCalled();
	});

	it("浏览器预览的快照仍返回模拟的串流统计与验证码", async () => {
		const { deskDataSource } = await loadModules();

		const snapshot = await deskDataSource.loadSnapshot();

		expect(snapshot.localMachine.connectCode).toBe("PC4WKYFT");
		expect(snapshot.streamStats).not.toBeNull();
		expect(snapshot.streamStats?.bitrateHistory.length).toBeGreaterThan(0);
	});

	it("environment 已注入时调用真实服务", async () => {
		injectWailsEnvironment();
		wailsRuntime.callByName.mockResolvedValue({
			state: "running",
			tailscaleIps: [],
		});
		const { deskDataSource } = await loadModules();

		await deskDataSource.getLocalStatus();

		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetLocalStatus`);
	});

	it("页面由 Wails 窗口承载但尚未注入 environment 时等待注入后再调用", async () => {
		(window as unknown as WailsWindow).chrome = {
			webview: {
				postMessage: () => undefined,
			},
		};
		wailsRuntime.callByName.mockResolvedValue({
			state: "running",
			tailscaleIps: [],
		});
		const { deskDataSource } = await loadModules();

		const pendingStatus = deskDataSource.getLocalStatus();
		await new Promise((resolve) => {
			setTimeout(resolve, 10);
		});

		expect(wailsRuntime.callByName).not.toHaveBeenCalled();

		injectWailsEnvironment();
		window.dispatchEvent(new Event("wails:runtime-config-ready"));
		await pendingStatus;

		expect(wailsRuntime.callByName).toHaveBeenCalledTimes(1);
	});

	it("Wails 窗口内快照只含真实服务字段，没有真实来源的字段为空值或安全默认值", async () => {
		injectWailsEnvironment();
		const peerLinks: PeerLinkRespVO[] = [
			{
				deviceId: "peer-1",
				name: "办公室台式机",
				dnsName: "office.tail.example.com",
				regionName: "香港",
				kind: "relay",
				latencyMs: 86,
			},
		];
		wailsRuntime.callByName.mockImplementation(async (name: string) => {
			if (name === `${SERVICE_PREFIX}.GetLocalStatus`) {
				return {
					state: "running",
					hostname: "Real-Mac",
					tailscaleIps: ["100.64.0.9", "fd7a::9"],
					accountLoginName: "real@example.com",
					tailnetName: "real.example.com",
					os: "macos",
				};
			}

			return peerLinks;
		});
		const { deskDataSource } = await loadModules();

		const snapshot = await deskDataSource.loadSnapshot();

		expect(snapshot.account.email).toBe("real@example.com");
		expect(snapshot.localMachine.name).toBe("Real-Mac");
		expect(snapshot.localMachine.tailnetIp).toBe("100.64.0.9");
		expect(snapshot.devices.length).toBe(1);
		expect(snapshot.devices[0].regionName).toBe("香港");
		expect(snapshot.localMachine.lanIp).toBe("");
		expect(snapshot.localMachine.connectCode).toBe("");
		expect(snapshot.localMachine.hasFixedPassword).toBe(false);
		expect(snapshot.localMachine.certificateFingerprint).toBe("");
		expect(snapshot.transfers).toEqual([]);
		expect(snapshot.controller.displayText).toBe("");
		expect(snapshot.controller.decoderCodecs).toEqual([]);
		expect(snapshot.releaseNotes).toEqual([]);
		expect(snapshot.installTasks).toEqual([]);
		expect(snapshot.uninstallTasks).toEqual([]);
		expect(snapshot.streamStats ?? null).toBeNull();
	});

	it("节点未运行时不请求设备列表", async () => {
		injectWailsEnvironment();
		wailsRuntime.callByName.mockResolvedValue({
			state: "needs-login",
			hostname: "Real-Mac",
			tailscaleIps: [],
			accountLoginName: "",
			tailnetName: "",
			os: "macos",
		});
		const { deskDataSource } = await loadModules();

		const snapshot = await deskDataSource.loadSnapshot();

		expect(snapshot.devices).toEqual([]);
		expect(wailsRuntime.callByName).toHaveBeenCalledTimes(1);
	});

	it("真实服务读取失败时快照退回空账号、空设备与空连接码", async () => {
		injectWailsEnvironment();
		wailsRuntime.callByName.mockRejectedValue(new Error("未连接到 DeskLink 后台服务，请确认服务已启动"));
		const { deskDataSource } = await loadModules();

		const snapshot = await deskDataSource.loadSnapshot();

		expect(snapshot.account.email).toBe("");
		expect(snapshot.devices).toEqual([]);
		expect(snapshot.localMachine.connectCode).toBe("");
	});

	it("入口事件订阅在 Wails 环境内订阅真实事件，取消订阅生效", async () => {
		injectWailsEnvironment();
		const cancelEvent = vi.fn();
		wailsRuntime.eventsOn.mockReturnValue(cancelEvent);
		const { deskDataSource } = await loadModules();

		const unsubscribe = deskDataSource.onSessionEnded(vi.fn());
		await vi.waitFor(() => expect(wailsRuntime.eventsOn).toHaveBeenCalledTimes(1));
		unsubscribe();

		expect(wailsRuntime.eventsOn.mock.calls[0][0]).toBe("desk:session-ended");
		expect(cancelEvent).toHaveBeenCalledTimes(1);
	});

	it("入口把剪贴板与传输方法转交给真实服务", async () => {
		injectWailsEnvironment();
		wailsRuntime.callByName.mockResolvedValue("t-1");
		const { deskDataSource } = await loadModules();

		await deskDataSource.sendFiles("peer-1", ["/a"]);
		await deskDataSource.cancelTransfer("t-1");
		await deskDataSource.setClipboardSyncEnabled(true);

		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.SendFiles`, "peer-1", ["/a"]);
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.CancelTransfer`, "t-1");
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.SetClipboardSyncEnabled`, true);
	});

	it("入口事件订阅在订阅函数返回前取消时不订阅", async () => {
		injectWailsEnvironment();
		const { deskDataSource } = await loadModules();

		const unsubscribe = deskDataSource.onNodeState(vi.fn());
		unsubscribe();
		await new Promise((resolve) => {
			setTimeout(resolve, 20);
		});

		expect(wailsRuntime.eventsOn).not.toHaveBeenCalled();
	});
});

describe("浏览器模拟实现", () => {
	/**
	 * 收集模拟数据源的进度与结束事件
	 */
	async function collectConnectEvents() {
		const { mockDataSource } = await loadModules();
		const progressEvents: ConnectProgressRespVO[] = [];
		const finishedEvents: ConnectFinishedRespVO[] = [];

		mockDataSource.onConnectProgress((payload) => {
			progressEvents.push(payload);
		});
		mockDataSource.onConnectFinished((payload) => {
			finishedEvents.push(payload);
		});

		return {
			mockDataSource,
			progressEvents,
			finishedEvents,
		};
	}

	it("登录先推送登录链接，数秒后推送 isLoginFinished", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();
		const nodeEvents: NodeStateRespVO[] = [];
		mockDataSource.onNodeState((payload) => {
			nodeEvents.push(payload);
		});

		await mockDataSource.startLogin();

		expect(nodeEvents.length).toBe(1);
		expect(nodeEvents[0].state).toBe("needs-login");
		expect(nodeEvents[0].authUrl).not.toBe("");
		expect((await mockDataSource.getLocalStatus()).state).toBe("needs-login");

		await vi.advanceTimersByTimeAsync(3000);

		expect(nodeEvents.length).toBe(2);
		expect(nodeEvents[1].isLoginFinished).toBe(true);
		expect(nodeEvents[1].state).toBe("running");
		expect((await mockDataSource.getLocalStatus()).state).toBe("running");
	});

	it("登录等待期间退出账号后不会再自动登录完成", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();
		const nodeEvents: NodeStateRespVO[] = [];
		mockDataSource.onNodeState((payload) => {
			nodeEvents.push(payload);
		});

		await mockDataSource.startLogin();
		await mockDataSource.logout();
		await vi.advanceTimersByTimeAsync(3000);

		expect((await mockDataSource.getLocalStatus()).state).toBe("running");
		expect(nodeEvents[nodeEvents.length - 1].isLoginFinished).toBe(true);
	});

	it("连接按网络、身份、配对、画面四步推送进度后成功", async () => {
		vi.useFakeTimers();
		const { mockDataSource, progressEvents, finishedEvents } = await collectConnectEvents();

		await mockDataSource.connectDevice({
			deviceId: "office-pc",
			deviceName: "office-pc",
		});
		await vi.advanceTimersByTimeAsync(5000);

		const stages = [];

		for (const progress of progressEvents) {
			stages.push(progress.stage);
		}

		expect(stages).toEqual(["network", "identity", "pairing", "streaming"]);
		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].isSuccess).toBe(true);
		expect(finishedEvents[0].stage).toBe("streaming");
		expect((await mockDataSource.getLocalStatus()).hasActiveSession).toBe(true);

		await mockDataSource.endConnection();
	});

	it("每种失败原因都有可触发的模拟设备，并在对应步骤失败", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();
		const peerLinks = await mockDataSource.listPeerLinks();
		const failurePeerIds: string[] = [];

		for (const peerLink of peerLinks) {
			if (peerLink.deviceId.startsWith("mock-fail-")) {
				failurePeerIds.push(peerLink.deviceId);
			}
		}

		expect(failurePeerIds.length).toBe(8);

		for (const peerId of failurePeerIds) {
			const finishedEvents: ConnectFinishedRespVO[] = [];
			const cancelSubscription = mockDataSource.onConnectFinished((payload) => {
				finishedEvents.push(payload);
			});

			await mockDataSource.connectDevice({
				deviceId: peerId,
				deviceName: peerId,
			});
			await vi.advanceTimersByTimeAsync(5000);
			cancelSubscription();

			expect(finishedEvents.length, peerId).toBe(1);
			expect(finishedEvents[0].isSuccess, peerId).toBe(false);
			expect(`mock-fail-${finishedEvents[0].reason}`, peerId).toBe(peerId);
			expect(finishedEvents[0].message, peerId).not.toBe("");
		}
	});

	it("设备 ID 直连走完四步后成功并以去掉空格的设备 ID 作为标识", async () => {
		vi.useFakeTimers();
		const { mockDataSource, progressEvents, finishedEvents } = await collectConnectEvents();

		await mockDataSource.connectByDeviceCode({
			deviceCode: "541 995 352",
			credential: "PC4WKYFT",
			peerFingerprint: MOCK_FINGERPRINT,
		});
		await vi.advanceTimersByTimeAsync(5000);

		expect(progressEvents.length).toBe(4);
		expect(progressEvents[0].deviceId).toBe("541995352");
		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].isSuccess).toBe(true);
		expect(finishedEvents[0].deviceId).toBe("541995352");
		expect(finishedEvents[0].deviceName).toBe("541 995 352");

		await mockDataSource.endConnection();
	});

	it("设备 ID 直连首次连接没有指纹时信任对端证书，不在验证身份步骤因指纹失败", async () => {
		vi.useFakeTimers();
		const { mockDataSource, finishedEvents } = await collectConnectEvents();

		await mockDataSource.connectByDeviceCode({
			deviceCode: "541995352",
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});
		await vi.advanceTimersByTimeAsync(5000);

		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].reason).not.toBe("certificate-unverified");
	});

	it("设备 ID 直连确认的指纹与对端不一致时失败", async () => {
		vi.useFakeTimers();
		const { mockDataSource, finishedEvents } = await collectConnectEvents();

		await mockDataSource.connectByDeviceCode({
			deviceCode: "541995352",
			credential: "PC4WKYFT",
			peerFingerprint: "ABCD",
		});
		await vi.advanceTimersByTimeAsync(5000);

		expect(finishedEvents[0].reason).toBe("certificate-unverified");
	});

	it("演示用错误或过期验证码在验证身份步骤失败并给出各自的文案", async () => {
		vi.useFakeTimers();
		const credentialCases = [
			{
				credential: "ZZZZZZZZ",
				message: "验证码错误，还可以再试 4 次",
			},

			{
				credential: "YYYYYYYY",
				message: "验证码已过期，请向对方索取新的验证码",
			},
		];

		for (const credentialCase of credentialCases) {
			const { mockDataSource, finishedEvents } = await collectConnectEvents();

			await mockDataSource.connectByDeviceCode({
				deviceCode: "541995352",
				credential: credentialCase.credential,
				peerFingerprint: MOCK_FINGERPRINT,
			});
			await vi.advanceTimersByTimeAsync(5000);

			expect(finishedEvents.length).toBe(1);
			expect(finishedEvents[0].stage).toBe("identity");
			expect(finishedEvents[0].reason).toBe("credential-rejected");
			expect(finishedEvents[0].message).toBe(credentialCase.message);
		}
	});

	it("演示用设备 ID 分别给出不存在、离线与未开启远程协助的失败原因", async () => {
		vi.useFakeTimers();
		const deviceCases = [
			{
				deviceCode: "100000000",
				reason: "device-not-found",
			},

			{
				deviceCode: "200000000",
				reason: "peer-offline",
			},

			{
				deviceCode: "300000000",
				reason: "remote-control-disabled",
			},
		];

		for (const deviceCase of deviceCases) {
			const { mockDataSource, finishedEvents } = await collectConnectEvents();

			await mockDataSource.connectByDeviceCode({
				deviceCode: deviceCase.deviceCode,
				credential: "PC4WKYFT",
				peerFingerprint: "",
			});
			await vi.advanceTimersByTimeAsync(5000);

			expect(finishedEvents.length).toBe(1);
			expect(finishedEvents[0].isSuccess).toBe(false);
			expect(finishedEvents[0].reason).toBe(deviceCase.reason);
		}
	});

	it("已有连接进行时再次连接被拒绝", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();

		await mockDataSource.connectDevice({
			deviceId: "office-pc",
			deviceName: "office-pc",
		});

		await expect(mockDataSource.connectDevice({
			deviceId: "home-studio",
			deviceName: "home-studio",
		})).rejects.toThrow("已有连接正在进行");

		await mockDataSource.cancelConnect();
	});

	it("取消连接推送 cancelled 且不再推送后续进度", async () => {
		vi.useFakeTimers();
		const { mockDataSource, progressEvents, finishedEvents } = await collectConnectEvents();

		await mockDataSource.connectDevice({
			deviceId: "office-pc",
			deviceName: "office-pc",
		});
		await mockDataSource.cancelConnect();
		await vi.advanceTimersByTimeAsync(5000);

		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].reason).toBe("cancelled");
		expect(progressEvents.length).toBe(1);
	});

	it("会话中结束连接推送 session-ended，没有会话时不推送", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();
		const endedEvents: string[] = [];
		mockDataSource.onSessionEnded((payload) => {
			endedEvents.push(payload.deviceId);
		});

		await mockDataSource.endConnection();

		expect(endedEvents).toEqual([]);

		await mockDataSource.connectDevice({
			deviceId: "office-pc",
			deviceName: "office-pc",
		});
		await vi.advanceTimersByTimeAsync(5000);
		await mockDataSource.endConnection();

		expect(endedEvents).toEqual(["office-pc"]);
	});

	it("取消订阅后不再收到事件", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();
		const handler = vi.fn();

		const unsubscribe = mockDataSource.onNodeState(handler);
		unsubscribe();
		await mockDataSource.logout();

		expect(handler).not.toHaveBeenCalled();
	});

	it("endActiveSession 清除模拟本机状态的会话标记", async () => {
		const { mockDataSource } = await loadModules();

		await mockDataSource.endActiveSession();

		const status = await mockDataSource.getLocalStatus();

		expect(status.hasActiveSession).toBe(false);
		expect(status.activeClientName).toBe("");
	});

	it("被控开关与本机状态一致", async () => {
		const { mockDataSource } = await loadModules();

		await mockDataSource.setRemoteControlAllowed({
			isAllowed: false,
		});

		expect((await mockDataSource.getLocalStatus()).isRemoteControlAllowed).toBe(false);
	});
});

describe("浏览器模拟的连接记录、局域网开关与诊断导出", () => {
	it("连接记录按方向与结果筛选，清空后为空", async () => {
		const { mockConnectionRecordDataSource } = await import("@/services/modules/mock");

		const allRecords = await mockConnectionRecordDataSource.listConnectionRecords({
			direction: "all",
			result: "all",
		});
		const controlRecords = await mockConnectionRecordDataSource.listConnectionRecords({
			direction: "control",
			result: "all",
		});
		const failedRecords = await mockConnectionRecordDataSource.listConnectionRecords({
			direction: "all",
			result: "wrong-password",
		});

		expect(allRecords.length).toBeGreaterThan(controlRecords.length);
		expect(controlRecords.every((record) => record.direction === "control")).toBe(true);
		expect(failedRecords.length).toBeGreaterThan(0);
		expect(failedRecords.every((record) => record.result === "wrong-password")).toBe(true);

		await mockConnectionRecordDataSource.clearConnectionRecords();

		expect(await mockConnectionRecordDataSource.listConnectionRecords({
			direction: "all",
			result: "all",
		})).toEqual([]);
	});

	it("局域网连接开关写入连接码状态", async () => {
		const { mockConnectCodeDataSource, mockConnectionRecordDataSource } = await import("@/services/modules/mock");

		await mockConnectionRecordDataSource.setLanConnectAllowed(false);

		expect((await mockConnectCodeDataSource.getConnectCodeInfo()).isLanConnectAllowed).toBe(false);

		await mockConnectionRecordDataSource.setLanConnectAllowed(true);

		expect((await mockConnectCodeDataSource.getConnectCodeInfo()).isLanConnectAllowed).toBe(true);
	});

	it("诊断导出返回保存路径，结束被控会话时推送无会话事件", async () => {
		const { mockDeskDataSource } = await import("@/services/modules/mock");
		const handler = vi.fn();
		const unsubscribe = mockDeskDataSource.onActiveSession(handler);

		const result = await mockDeskDataSource.exportDiagnostics();

		expect(result.isCancelled).toBe(false);
		expect(result.filePath).not.toBe("");

		await mockDeskDataSource.endActiveSession();

		expect(handler).toHaveBeenCalledWith({
			hasActiveSession: false,
			clientName: "",
			sessionId: "",
		});

		unsubscribe();
	});
});

describe("浏览器模拟剪贴板与文件传输", () => {
	/**
	 * 收集模拟数据源的传输事件
	 */
	async function collectTransferEvents() {
		const { mockDataSource } = await loadModules();
		const startedEvents: TransferStartedRespVO[] = [];
		const progressEvents: TransferProgressRespVO[] = [];
		const finishedEvents: TransferFinishedRespVO[] = [];

		mockDataSource.onTransferStarted((payload) => {
			startedEvents.push(payload);
		});
		mockDataSource.onTransferProgress((payload) => {
			progressEvents.push(payload);
		});
		mockDataSource.onTransferFinished((payload) => {
			finishedEvents.push(payload);
		});

		return {
			mockDataSource,
			startedEvents,
			progressEvents,
			finishedEvents,
		};
	}

	it("剪贴板状态默认开启，切换开关后推送状态事件", async () => {
		const { mockDataSource } = await loadModules();
		const stateEvents: ClipboardStateRespVO[] = [];
		mockDataSource.onClipboardState((payload) => {
			stateEvents.push(payload);
		});

		expect((await mockDataSource.getClipboardState()).isEnabled).toBe(true);

		await mockDataSource.setClipboardSyncEnabled(false);

		expect((await mockDataSource.getClipboardState()).isEnabled).toBe(false);
		expect(stateEvents.length).toBe(1);
		expect(stateEvents[0].isEnabled).toBe(false);
	});

	it("选择文件返回两个路径，选择文件夹返回一个路径", async () => {
		const { mockDataSource } = await loadModules();

		expect((await mockDataSource.pickFilesToSend(false)).length).toBe(2);
		expect((await mockDataSource.pickFilesToSend(true)).length).toBe(1);
	});

	it("发送文件后推送 started，逐个文件推进进度，完成后推送 done", async () => {
		vi.useFakeTimers();
		const { mockDataSource, startedEvents, progressEvents, finishedEvents } = await collectTransferEvents();

		const transferId = await mockDataSource.sendFiles("peer-1", ["/a/报告.pdf"]);
		await vi.advanceTimersByTimeAsync(20000);

		expect(startedEvents.length).toBe(1);
		expect(startedEvents[0].transferId).toBe(transferId);
		expect(startedEvents[0].files.length).toBe(1);
		expect(startedEvents[0].files[0].name).toBe("报告.pdf");
		expect(progressEvents.length).toBeGreaterThan(2);
		expect(progressEvents[0].status).toBe("running");
		expect(progressEvents[progressEvents.length - 1].status).toBe("done");
		expect(progressEvents[progressEvents.length - 1].sentBytes).toBe(progressEvents[0].sizeBytes);
		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].status).toBe("done");
		expect(finishedEvents[0].fileCount).toBe(1);
	});

	it("文件夹展开为多个带相对路径的文件", async () => {
		vi.useFakeTimers();
		const { mockDataSource, startedEvents } = await collectTransferEvents();

		await mockDataSource.sendFiles("peer-1", await mockDataSource.pickFilesToSend(true));
		await mockDataSource.cancelTransfer(startedEvents[0].transferId);

		expect(startedEvents[0].files.length).toBe(3);
		expect(startedEvents[0].files[0].relativePath).toBe("项目资料/需求说明.docx");
		expect(startedEvents[0].files[0].fileId).toBe("f1");
	});

	it("进行中取消整批：文件标记取消并推送 cancelled，之后不再推进", async () => {
		vi.useFakeTimers();
		const { mockDataSource, progressEvents, finishedEvents } = await collectTransferEvents();

		const transferId = await mockDataSource.sendFiles("peer-1", ["/a/b.pdf", "/a/c.pdf"]);
		await vi.advanceTimersByTimeAsync(500);
		await mockDataSource.cancelTransfer(transferId);
		const eventCountAfterCancel = progressEvents.length;
		await vi.advanceTimersByTimeAsync(20000);

		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].status).toBe("cancelled");
		expect(finishedEvents[0].message).toBe("已取消发送");
		expect(progressEvents.length).toBe(eventCountAfterCancel);
		expect(progressEvents[progressEvents.length - 1].status).toBe("cancelled");
	});

	it("取消不存在的批次时不推送任何事件", async () => {
		const { mockDataSource, finishedEvents } = await collectTransferEvents();

		await mockDataSource.cancelTransfer("missing");

		expect(finishedEvents).toEqual([]);
	});

	it("已有批次进行中时再次发送被拒绝，没有路径时报没有可发送的文件", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();

		await expect(mockDataSource.sendFiles("peer-1", [])).rejects.toThrow("没有可发送的文件");

		const transferId = await mockDataSource.sendFiles("peer-1", ["/a/b.pdf"]);

		await expect(mockDataSource.sendFiles("peer-1", ["/a/c.pdf"])).rejects.toThrow("正在传输文件，请等待完成或取消后再发送");

		await mockDataSource.cancelTransfer(transferId);
	});

	it("超过 1000 个文件时拒绝并报错，不推送 started", async () => {
		const { mockDataSource, startedEvents } = await collectTransferEvents();

		await expect(mockDataSource.sendFiles("peer-1", ["/a/mock-too-many"])).rejects.toThrow("单次最多发送 1000 个文件，请分批发送");

		expect(startedEvents).toEqual([]);
	});

	it("对方磁盘不足时用 local 编号推送 started 与 rejected，且不占用批次", async () => {
		vi.useFakeTimers();
		const { mockDataSource, startedEvents, finishedEvents } = await collectTransferEvents();

		const localId = await mockDataSource.sendFiles("peer-1", ["/a/mock-disk-full.bin"]);

		expect(localId.startsWith("local-")).toBe(true);
		expect(startedEvents[0].transferId).toBe(localId);
		expect(finishedEvents[0].status).toBe("rejected");
		expect(finishedEvents[0].message).toBe("对方磁盘剩余空间不足，已取消发送");

		const nextId = await mockDataSource.sendFiles("peer-1", ["/a/b.pdf"]);

		expect(nextId.startsWith("mock-transfer-")).toBe(true);

		await mockDataSource.cancelTransfer(nextId);
	});

	it("会话结束时中断进行中的传输并推送会话结束文案", async () => {
		vi.useFakeTimers();
		const { mockDataSource, finishedEvents } = await collectTransferEvents();

		await mockDataSource.connectDevice({
			deviceId: "office-pc",
			deviceName: "office-pc",
		});
		await vi.advanceTimersByTimeAsync(5000);
		await mockDataSource.sendFiles("office-pc", ["/a/b.pdf"]);
		await mockDataSource.endConnection();

		expect(finishedEvents.length).toBe(1);
		expect(finishedEvents[0].status).toBe("cancelled");
		expect(finishedEvents[0].message).toBe("会话已结束，传输中断");
	});

	it("接收目录可更改，更改后读取到新目录", async () => {
		const { mockDataSource } = await loadModules();

		const firstDirectory = await mockDataSource.getReceiveDirectory();
		const pickedDirectory = await mockDataSource.pickReceiveDirectory();

		expect(pickedDirectory).not.toBe(firstDirectory);
		expect(await mockDataSource.getReceiveDirectory()).toBe(pickedDirectory);
	});

	it("会话建立后按间隔推送剪贴板同步，关闭同步时不推送，会话结束后停止", async () => {
		vi.useFakeTimers();
		const { mockDataSource } = await loadModules();
		let syncedCount = 0;
		let skippedCount = 0;
		mockDataSource.onClipboardSynced(() => {
			syncedCount += 1;
		});
		mockDataSource.onClipboardSkipped(() => {
			skippedCount += 1;
		});

		await mockDataSource.connectDevice({
			deviceId: "office-pc",
			deviceName: "office-pc",
		});
		await vi.advanceTimersByTimeAsync(5000);
		await vi.advanceTimersByTimeAsync(15000);

		expect(syncedCount).toBe(2);
		expect(skippedCount).toBe(1);

		await mockDataSource.setClipboardSyncEnabled(false);
		await vi.advanceTimersByTimeAsync(15000);

		expect(syncedCount).toBe(2);

		await mockDataSource.setClipboardSyncEnabled(true);
		await mockDataSource.endConnection();
		await vi.advanceTimersByTimeAsync(15000);

		expect(syncedCount).toBe(2);
	});
});
