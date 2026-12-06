/**
 * 界面数据源的唯一入口，桌面数据与安装器在 Wails 窗口内使用真实服务，浏览器开发模式使用模拟实现
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { isWailsEnvironment, isWailsHost, waitForWailsEnvironment, wailsInstallerDataSource } from "@/services/modules/installer";
import { wailsDeskDataSource } from "@/services/modules/desk";
import { mockDeskDataSource, mockInstallerDataSource } from "@/services/modules/mock";

import type {
	ConnectDeviceReqVO,
	DeskDataSource,
	DeskRealSnapshot,
	DeskSnapshot,
	InstallerDataSource,
	InstallerUnsubscribe,
	InstallReqVO,
	PermissionKind,
	SetRemoteControlReqVO,
	UninstallReqVO,
	ValidateInstallDirReqVO,
} from "@/types";

/**
 * 每次调用时才选择安装器数据源，因为 Wails 窗口在页面脚本之后才注入 environment
 * 已注入或页面由 Wails 原生窗口承载时使用真实服务，否则使用模拟实现
 */
async function resolveInstallerDataSource(): Promise<InstallerDataSource> {
	if (isWailsEnvironment()) {
		return wailsInstallerDataSource;
	}

	if (!isWailsHost()) {
		return mockInstallerDataSource;
	}

	await waitForWailsEnvironment();

	return wailsInstallerDataSource;
}

/**
 * 订阅事件时数据源可能尚未确定，确定后再订阅，取消订阅对两种时机都有效
 * @param subscribe 在已确定的数据源上订阅事件并返回取消订阅函数
 */
function subscribeWhenResolved(subscribe: (dataSource: InstallerDataSource) => InstallerUnsubscribe): InstallerUnsubscribe {
	let isCancelled = false;
	let cancelSubscription: InstallerUnsubscribe | null = null;

	void resolveInstallerDataSource().then((dataSource) => {
		if (isCancelled) {
			return;
		}

		cancelSubscription = subscribe(dataSource);
	});

	return () => {
		isCancelled = true;

		if (cancelSubscription !== null) {
			cancelSubscription();
		}
	};
}

/**
 * 每次调用时才选择桌面数据源，选择规则与安装器一致
 * @returns 真实数据源或 null，null 表示使用模拟实现
 */
async function resolveWailsDeskDataSource(): Promise<typeof wailsDeskDataSource | null> {
	if (isWailsEnvironment()) {
		return wailsDeskDataSource;
	}

	if (!isWailsHost()) {
		return null;
	}

	await waitForWailsEnvironment();

	return wailsDeskDataSource;
}

/**
 * 订阅桌面事件时数据源可能尚未确定，确定后再订阅，取消订阅对两种时机都有效
 * @param subscribe 在已确定的数据源上订阅事件并返回取消订阅函数
 */
function subscribeDeskWhenResolved(
	subscribe: (dataSource: DeskDataSource | typeof wailsDeskDataSource) => InstallerUnsubscribe,
): InstallerUnsubscribe {
	let isCancelled = false;
	let cancelSubscription: InstallerUnsubscribe | null = null;

	void resolveWailsDeskDataSource().then((wailsSource) => {
		if (isCancelled) {
			return;
		}

		cancelSubscription = subscribe(wailsSource ?? mockDeskDataSource);
	});

	return () => {
		isCancelled = true;

		if (cancelSubscription !== null) {
			cancelSubscription();
		}
	};
}

/**
 * 读取界面快照：Wails 窗口内账号、本机名称与系统、tailnet IP、设备列表来自真实服务，其余字段暂用模拟数据
 * 真实服务不可用时这些字段为空，由 store 的本机状态读取记录不可用原因
 */
async function loadDeskSnapshot(): Promise<DeskSnapshot> {
	const mockSnapshot = await mockDeskDataSource.loadSnapshot();
	const wailsSource = await resolveWailsDeskDataSource();

	if (wailsSource === null) {
		return mockSnapshot;
	}

	let realSnapshot: DeskRealSnapshot;

	try {
		realSnapshot = await wailsSource.loadRealSnapshot();
	} catch {
		realSnapshot = {
			account: {
				email: "",
				tailnetName: "",
			},
			localMachine: {
				name: "",
				os: "unknown",
				tailnetIp: "",
			},
			devices: [],
		};
	}

	return {
		...mockSnapshot,
		account: realSnapshot.account,
		localMachine: {
			...mockSnapshot.localMachine,
			name: realSnapshot.localMachine.name,
			os: realSnapshot.localMachine.os,
			tailnetIp: realSnapshot.localMachine.tailnetIp,
		},
		devices: realSnapshot.devices,
	};
}

export const deskDataSource: DeskDataSource = {
	loadSnapshot: loadDeskSnapshot,

	async getLocalStatus() {
		return (await resolveWailsDeskDataSource() ?? mockDeskDataSource).getLocalStatus();
	},

	async listPeerLinks() {
		return (await resolveWailsDeskDataSource() ?? mockDeskDataSource).listPeerLinks();
	},

	async startLogin() {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).startLogin();
	},

	async openLoginPage() {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).openLoginPage();
	},

	async logout() {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).logout();
	},

	async setRemoteControlAllowed(request: SetRemoteControlReqVO) {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).setRemoteControlAllowed(request);
	},

	async endActiveSession() {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).endActiveSession();
	},

	async openPermissionSettings(permission: PermissionKind) {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).openPermissionSettings(permission);
	},

	async connectDevice(request: ConnectDeviceReqVO) {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).connectDevice(request);
	},

	async cancelConnect() {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).cancelConnect();
	},

	async endConnection() {
		await (await resolveWailsDeskDataSource() ?? mockDeskDataSource).endConnection();
	},

	onNodeState(handler) {
		return subscribeDeskWhenResolved((dataSource) => dataSource.onNodeState(handler));
	},

	onServiceStatus(handler) {
		return subscribeDeskWhenResolved((dataSource) => dataSource.onServiceStatus(handler));
	},

	onConnectProgress(handler) {
		return subscribeDeskWhenResolved((dataSource) => dataSource.onConnectProgress(handler));
	},

	onConnectFinished(handler) {
		return subscribeDeskWhenResolved((dataSource) => dataSource.onConnectFinished(handler));
	},

	onSessionEnded(handler) {
		return subscribeDeskWhenResolved((dataSource) => dataSource.onSessionEnded(handler));
	},
};

export const installerDataSource: InstallerDataSource = {
	async getInstallInfo() {
		return (await resolveInstallerDataSource()).getInstallInfo();
	},

	async getLicenseText(componentId: string) {
		return (await resolveInstallerDataSource()).getLicenseText(componentId);
	},

	async validateInstallDir(request: ValidateInstallDirReqVO) {
		return (await resolveInstallerDataSource()).validateInstallDir(request);
	},

	async browseInstallDir() {
		return (await resolveInstallerDataSource()).browseInstallDir();
	},

	async install(request: InstallReqVO) {
		await (await resolveInstallerDataSource()).install(request);
	},

	onInstallProgress(handler) {
		return subscribeWhenResolved((dataSource) => dataSource.onInstallProgress(handler));
	},

	onInstallFinished(handler) {
		return subscribeWhenResolved((dataSource) => dataSource.onInstallFinished(handler));
	},

	async launchDesktop() {
		await (await resolveInstallerDataSource()).launchDesktop();
	},

	async getUninstallInfo() {
		return (await resolveInstallerDataSource()).getUninstallInfo();
	},

	async uninstall(request: UninstallReqVO) {
		await (await resolveInstallerDataSource()).uninstall(request);
	},

	onUninstallProgress(handler) {
		return subscribeWhenResolved((dataSource) => dataSource.onUninstallProgress(handler));
	},

	onUninstallFinished(handler) {
		return subscribeWhenResolved((dataSource) => dataSource.onUninstallFinished(handler));
	},

	async quit() {
		await (await resolveInstallerDataSource()).quit();
	},
};
