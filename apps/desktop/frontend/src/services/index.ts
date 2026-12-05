/**
 * 界面数据源的唯一入口，桌面数据当前指向模拟数据，安装器在 Wails 窗口内使用真实服务
 * 创建日期：2026-12-04
 * 修改日期：2026-12-05
 */
import { isWailsEnvironment, isWailsHost, waitForWailsEnvironment, wailsInstallerDataSource } from "@/services/modules/installer";
import { mockDeskDataSource, mockInstallerDataSource } from "@/services/modules/mock";

import type {
	DeskDataSource,
	InstallerDataSource,
	InstallerUnsubscribe,
	InstallReqVO,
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

export const deskDataSource: DeskDataSource = mockDeskDataSource;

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
