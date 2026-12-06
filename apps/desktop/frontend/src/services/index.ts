/**
 * 界面数据源、部署权限数据源、安装器数据源与更新数据源的唯一入口，按运行环境选择 Wails 实现或模拟数据
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { isWailsEnvironment, isWailsHost, waitForWailsEnvironment, wailsInstallerDataSource } from "@/services/modules/installer";
import { mockDeskDataSource, mockDeskSetupSource, mockInstallerDataSource, mockUpdateDataSource } from "@/services/modules/mock";
import { wailsUpdateDataSource } from "@/services/modules/update";
import { wailsDeskSetupSource } from "@/services/modules/wails";

import type {
	DeskDataSource,
	DeskSetupSource,
	InstallerDataSource,
	InstallerUnsubscribe,
	InstallReqVO,
	OpenPermissionSettingsReqVO,
	UninstallReqVO,
	UpdateDataSource,
	UpdateStatusRespVO,
	ValidateInstallDirReqVO,
} from "@/types";

interface WebviewMessageBridge {
	chrome?: {
		webview?: unknown;
	};
	webkit?: {
		messageHandlers?: {
			external?: unknown;
		};
	};
}

/**
 * 判断当前页面是否运行在 Wails 窗口中，每次调用时重新检测
 * macOS 的 window._wails 在页面加载完成后才注入，所以同时检测 WebView 在页面脚本执行前就存在的消息通道
 */
function isWailsRuntime(): boolean {
	if (typeof window === "undefined") {
		return false;
	}

	if ("_wails" in window) {
		return true;
	}

	const bridge = window as unknown as WebviewMessageBridge;

	return bridge.webkit?.messageHandlers?.external !== undefined || bridge.chrome?.webview !== undefined;
}

function selectSetupSource(): DeskSetupSource {
	return isWailsRuntime() ? wailsDeskSetupSource : mockDeskSetupSource;
}

/**
 * 每次调用时才选择数据源，因为 Wails 窗口在页面脚本之后才注入 environment
 * 已注入或页面由 Wails 原生窗口承载时使用真实服务，否则使用模拟实现
 * @param wailsSource Wails 真实实现
 * @param mockSource 浏览器预览用的模拟实现
 */
async function resolveSource<TSource>(wailsSource: TSource, mockSource: TSource): Promise<TSource> {
	if (isWailsEnvironment()) {
		return wailsSource;
	}

	if (!isWailsHost()) {
		return mockSource;
	}

	await waitForWailsEnvironment();

	return wailsSource;
}

function resolveInstallerDataSource(): Promise<InstallerDataSource> {
	return resolveSource(wailsInstallerDataSource, mockInstallerDataSource);
}

function resolveUpdateDataSource(): Promise<UpdateDataSource> {
	return resolveSource(wailsUpdateDataSource, mockUpdateDataSource);
}

/**
 * 订阅事件时数据源可能尚未确定，确定后再订阅，取消订阅对两种时机都有效
 * @param resolve 获取已确定的数据源
 * @param subscribe 在已确定的数据源上订阅事件并返回取消订阅函数
 */
function subscribeWhenResolved<TSource>(resolve: () => Promise<TSource>, subscribe: (dataSource: TSource) => InstallerUnsubscribe): InstallerUnsubscribe {
	let isCancelled = false;
	let cancelSubscription: InstallerUnsubscribe | null = null;

	void resolve().then((dataSource) => {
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

function subscribeInstallerWhenResolved(subscribe: (dataSource: InstallerDataSource) => InstallerUnsubscribe): InstallerUnsubscribe {
	return subscribeWhenResolved(resolveInstallerDataSource, subscribe);
}

export const deskDataSource: DeskDataSource = mockDeskDataSource;

export const deskSetupSource: DeskSetupSource = {
	getDeployStatus() {
		return selectSetupSource().getDeployStatus();
	},

	deploy() {
		return selectSetupSource().deploy();
	},

	getPermissionStatus() {
		return selectSetupSource().getPermissionStatus();
	},

	openPermissionSettings(request: OpenPermissionSettingsReqVO) {
		return selectSetupSource().openPermissionSettings(request);
	},

	acknowledgeReauth() {
		return selectSetupSource().acknowledgeReauth();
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
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onInstallProgress(handler));
	},

	onInstallFinished(handler) {
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onInstallFinished(handler));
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
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onUninstallProgress(handler));
	},

	onUninstallFinished(handler) {
		return subscribeInstallerWhenResolved((dataSource) => dataSource.onUninstallFinished(handler));
	},

	async quit() {
		await (await resolveInstallerDataSource()).quit();
	},
};

export const updateDataSource: UpdateDataSource = {
	async getStatus() {
		return (await resolveUpdateDataSource()).getStatus();
	},

	async checkNow() {
		return (await resolveUpdateDataSource()).checkNow();
	},

	async startUpdate() {
		await (await resolveUpdateDataSource()).startUpdate();
	},

	async setAutoCheck(isEnabled: boolean) {
		await (await resolveUpdateDataSource()).setAutoCheck(isEnabled);
	},

	onStatusChanged(handler: (status: UpdateStatusRespVO) => void) {
		return subscribeWhenResolved(resolveUpdateDataSource, (dataSource) => dataSource.onStatusChanged(handler));
	},
};
