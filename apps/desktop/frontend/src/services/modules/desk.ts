/**
 * 桌面真实数据源，经 Wails 运行时调用 DeskService 并订阅 desk:* 事件
 * 创建日期：2026-12-06
 * 修改日期：2026-12-12
 */
import { buildDeskDevice } from "@/utils/deskDevice";

import type {
	ActiveSessionRespVO,
	ClipboardSkippedRespVO,
	ClipboardStateRespVO,
	ClipboardSyncedRespVO,
	ConnectByDeviceCodeReqVO,
	ConnectDeviceReqVO,
	ConnectFinishedRespVO,
	ConnectProgressRespVO,
	ConnectRequestsRespVO,
	DeskDevice,
	DeskRealSnapshot,
	DiagnosticsExportRespVO,
	InstallerEventHandler,
	InstallerUnsubscribe,
	LocalStatusRespVO,
	NodeStateRespVO,
	PeerLinkRespVO,
	ServiceStatusRespVO,
	SessionEndedRespVO,
	SetRemoteControlReqVO,
	TransferFinishedRespVO,
	TransferProgressRespVO,
	TransferStartedRespVO,
} from "@/types";

type WailsRuntime = typeof import("@wailsio/runtime");

export const DESK_SERVICE_NAME = "github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice.DeskService";

export const DESK_EVENTS = {
	nodeState: "desk:node-state",
	serviceStatus: "desk:service-status",
	connectProgress: "desk:connect-progress",
	connectFinished: "desk:connect-finished",
	sessionEnded: "desk:session-ended",
	activeSession: "desk:active-session",
	connectRequests: "desk:connect-requests",
	clipboardState: "desk:clipboard-state",
	clipboardSynced: "desk:clipboard-synced",
	clipboardSkipped: "desk:clipboard-skipped",
	transferStarted: "desk:transfer-started",
	transferProgress: "desk:transfer-progress",
	transferFinished: "desk:transfer-finished",
} as const;

let wailsRuntimePromise: Promise<WailsRuntime> | null = null;

/**
 * 首次使用时才加载 Wails 运行时，浏览器开发模式与单元测试不会启动它的轮询定时器
 */
function loadWailsRuntime(): Promise<WailsRuntime> {
	if (wailsRuntimePromise === null) {
		wailsRuntimePromise = import("@wailsio/runtime").catch((error: unknown) => {
			wailsRuntimePromise = null;

			throw error;
		});
	}

	return wailsRuntimePromise;
}

/**
 * 按方法名调用 DeskService
 * @param methodName 服务方法名，不含包路径
 * @param args 方法参数
 */
async function callService<TResult>(methodName: string, ...args: unknown[]): Promise<TResult> {
	const runtime = await loadWailsRuntime();

	return await runtime.Call.ByName(`${DESK_SERVICE_NAME}.${methodName}`, ...args) as TResult;
}

/**
 * 订阅后台事件并返回取消订阅函数
 * @param eventName 事件名
 * @param handler 收到载荷后的处理函数
 */
function subscribeEvent<TPayload>(eventName: string, handler: InstallerEventHandler<TPayload>): InstallerUnsubscribe {
	let isCancelled = false;
	let cancelSubscription: (() => void) | null = null;

	void loadWailsRuntime().then((runtime) => {
		if (isCancelled) {
			return;
		}

		cancelSubscription = runtime.Events.On(eventName, (event) => {
			handler(event.data as TPayload);
		});
	});

	return () => {
		isCancelled = true;

		if (cancelSubscription !== null) {
			cancelSubscription();
		}
	};
}

/**
 * 把后台返回的本机状态补齐为非空字段，Go 的空切片可能序列化为 null
 * @param rawStatus 后台返回的本机状态
 */
function parseLocalStatus(rawStatus: LocalStatusRespVO): LocalStatusRespVO {
	return {
		...rawStatus,
		tailscaleIps: rawStatus.tailscaleIps ?? [],
	};
}

/**
 * 读取本机状态与对端链路，组装真实服务能提供的快照字段，节点未运行时设备列表为空
 */
async function loadRealSnapshot(): Promise<DeskRealSnapshot> {
	const status = parseLocalStatus(await callService<LocalStatusRespVO>("GetLocalStatus"));
	const devices: DeskDevice[] = [];

	if (status.state === "running") {
		const peerLinks = await callService<PeerLinkRespVO[]>("ListPeerLinks");

		for (const peerLink of peerLinks ?? []) {
			devices.push(buildDeskDevice(peerLink));
		}
	}

	return {
		account: {
			email: status.accountLoginName,
			tailnetName: status.tailnetName,
		},
		localMachine: {
			name: status.hostname,
			os: status.os,
			tailnetIp: status.tailscaleIps.length > 0 ? status.tailscaleIps[0] : "",
		},
		devices,
	};
}

export const wailsDeskDataSource = {
	loadRealSnapshot,

	async getLocalStatus(): Promise<LocalStatusRespVO> {
		return parseLocalStatus(await callService<LocalStatusRespVO>("GetLocalStatus"));
	},

	async listPeerLinks(): Promise<PeerLinkRespVO[]> {
		const peerLinks = await callService<PeerLinkRespVO[] | null>("ListPeerLinks");

		return peerLinks ?? [];
	},

	async startLogin(): Promise<void> {
		await callService<void>("StartLogin");
	},

	async openLoginPage(): Promise<void> {
		await callService<void>("OpenLoginPage");
	},

	async logout(): Promise<void> {
		await callService<void>("Logout");
	},

	async setRemoteControlAllowed(request: SetRemoteControlReqVO): Promise<void> {
		await callService<void>("SetRemoteControlAllowed", request.isAllowed);
	},

	async setPrivacyModeEnabled(isEnabled: boolean): Promise<void> {
		await callService<void>("SetPrivacyModeEnabled", isEnabled);
	},

	async endActiveSession(): Promise<void> {
		await callService<void>("EndActiveSession");
	},

	async getConnectRequests(): Promise<ConnectRequestsRespVO> {
		return await callService<ConnectRequestsRespVO>("GetConnectRequests");
	},

	async subscribeConnectRequests(handler: InstallerEventHandler<ConnectRequestsRespVO>): Promise<InstallerUnsubscribe> {
		const runtime = await loadWailsRuntime();

		return runtime.Events.On(DESK_EVENTS.connectRequests, (event) => {
			handler(event.data as ConnectRequestsRespVO);
		});
	},

	async exportDiagnostics(): Promise<DiagnosticsExportRespVO> {
		return await callService<DiagnosticsExportRespVO>("ExportDiagnostics");
	},

	async connectDevice(request: ConnectDeviceReqVO): Promise<void> {
		await callService<void>("ConnectDevice", request.deviceId, request.deviceName);
	},

	async connectByDeviceCode(request: ConnectByDeviceCodeReqVO): Promise<void> {
		await callService<void>("ConnectByDeviceCode", request.deviceCode, request.credential, request.peerFingerprint);
	},

	async cancelConnect(): Promise<void> {
		await callService<void>("CancelConnect");
	},

	async endConnection(): Promise<void> {
		await callService<void>("EndConnection");
	},

	async getClipboardState(): Promise<ClipboardStateRespVO> {
		return await callService<ClipboardStateRespVO>("GetClipboardState");
	},

	async setClipboardSyncEnabled(isEnabled: boolean): Promise<void> {
		await callService<void>("SetClipboardSyncEnabled", isEnabled);
	},

	async pickFilesToSend(isDirectory: boolean): Promise<string[]> {
		const paths = await callService<string[] | null>("PickFilesToSend", isDirectory);

		return paths ?? [];
	},

	async sendFiles(deviceId: string, paths: string[]): Promise<string> {
		return await callService<string>("SendFiles", deviceId, paths);
	},

	async cancelTransfer(transferId: string): Promise<void> {
		await callService<void>("CancelTransfer", transferId);
	},

	async getReceiveDirectory(): Promise<string> {
		return await callService<string>("GetReceiveDirectory");
	},

	async pickReceiveDirectory(): Promise<string> {
		return await callService<string>("PickReceiveDirectory");
	},

	onNodeState(handler: InstallerEventHandler<NodeStateRespVO>): InstallerUnsubscribe {
		return subscribeEvent<NodeStateRespVO>(DESK_EVENTS.nodeState, handler);
	},

	onServiceStatus(handler: InstallerEventHandler<ServiceStatusRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ServiceStatusRespVO>(DESK_EVENTS.serviceStatus, handler);
	},

	onConnectProgress(handler: InstallerEventHandler<ConnectProgressRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ConnectProgressRespVO>(DESK_EVENTS.connectProgress, handler);
	},

	onConnectFinished(handler: InstallerEventHandler<ConnectFinishedRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ConnectFinishedRespVO>(DESK_EVENTS.connectFinished, handler);
	},

	onSessionEnded(handler: InstallerEventHandler<SessionEndedRespVO>): InstallerUnsubscribe {
		return subscribeEvent<SessionEndedRespVO>(DESK_EVENTS.sessionEnded, handler);
	},

	onActiveSession(handler: InstallerEventHandler<ActiveSessionRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ActiveSessionRespVO>(DESK_EVENTS.activeSession, handler);
	},

	onClipboardState(handler: InstallerEventHandler<ClipboardStateRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ClipboardStateRespVO>(DESK_EVENTS.clipboardState, handler);
	},

	onClipboardSynced(handler: InstallerEventHandler<ClipboardSyncedRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ClipboardSyncedRespVO>(DESK_EVENTS.clipboardSynced, handler);
	},

	onClipboardSkipped(handler: InstallerEventHandler<ClipboardSkippedRespVO>): InstallerUnsubscribe {
		return subscribeEvent<ClipboardSkippedRespVO>(DESK_EVENTS.clipboardSkipped, handler);
	},

	onTransferStarted(handler: InstallerEventHandler<TransferStartedRespVO>): InstallerUnsubscribe {
		return subscribeEvent<TransferStartedRespVO>(DESK_EVENTS.transferStarted, handler);
	},

	onTransferProgress(handler: InstallerEventHandler<TransferProgressRespVO>): InstallerUnsubscribe {
		return subscribeEvent<TransferProgressRespVO>(DESK_EVENTS.transferProgress, handler);
	},

	onTransferFinished(handler: InstallerEventHandler<TransferFinishedRespVO>): InstallerUnsubscribe {
		return subscribeEvent<TransferFinishedRespVO>(DESK_EVENTS.transferFinished, handler);
	},
};
