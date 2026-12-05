/**
 * 安装器真实数据源，经 Wails 运行时调用 InstallerService 并订阅安装与卸载事件
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import type {
	InstallerDataSource,
	InstallerEventHandler,
	InstallerUnsubscribe,
	InstallFinishedRespVO,
	InstallInfoRespVO,
	InstallProgressRespVO,
	InstallReqVO,
	InstallStepState,
	UninstallFinishedRespVO,
	UninstallInfoRespVO,
	UninstallReqVO,
	ValidateInstallDirReqVO,
	ValidateInstallDirRespVO,
} from "@/types";

type WailsRuntime = typeof import("@wailsio/runtime");

export const INSTALLER_SERVICE_NAME = "github.com/CharlesHYF/desk-link/apps/installer/internal/app.InstallerService";

export const INSTALLER_EVENTS = {
	installProgress: "installer:progress",
	installFinished: "installer:finished",
	uninstallProgress: "uninstaller:progress",
	uninstallFinished: "uninstaller:finished",
} as const;

/**
 * 后台推送的进度事件载荷，字段名与 Go 的 progress.Progress 一致
 */
interface RawProgressPayload {
	StepID: string;
	Title: string;
	State: InstallStepState;
	Percent: number;
	Message: string;
}

export const WAILS_CONFIG_READY_EVENT = "wails:runtime-config-ready";

/**
 * 判断 Wails 是否已注入 environment，原生层在页面导航完成后才注入，页面脚本执行时通常还没有
 */
export function isWailsEnvironment(): boolean {
	const wailsGlobal = (window as unknown as { _wails?: { environment?: unknown } })._wails;

	return Boolean(wailsGlobal?.environment);
}

/**
 * 判断页面是否由 Wails 原生窗口承载，依据与 Wails 运行时发送消息所用的宿主对象一致
 */
export function isWailsHost(): boolean {
	const hostWindow = window as unknown as {
		chrome?: { webview?: { postMessage?: unknown } };
		webkit?: { messageHandlers?: { external?: { postMessage?: unknown } } };
	};

	if (hostWindow.chrome?.webview?.postMessage) {
		return true;
	}

	return Boolean(hostWindow.webkit?.messageHandlers?.external?.postMessage);
}

/**
 * 等待 Wails 注入 environment，已注入时立即返回，否则等待 wails:runtime-config-ready 事件
 */
export function waitForWailsEnvironment(): Promise<void> {
	if (isWailsEnvironment()) {
		return Promise.resolve();
	}

	return new Promise((resolve) => {
		const handleReady = () => {
			window.removeEventListener(WAILS_CONFIG_READY_EVENT, handleReady);
			resolve();
		};

		window.addEventListener(WAILS_CONFIG_READY_EVENT, handleReady);

		if (isWailsEnvironment()) {
			handleReady();
		}
	});
}

let wailsRuntimePromise: Promise<WailsRuntime> | null = null;

/**
 * 首次使用时才加载 Wails 运行时，浏览器开发模式与单元测试不会启动它的轮询定时器
 */
function loadWailsRuntime(): Promise<WailsRuntime> {
	if (wailsRuntimePromise === null) {
		wailsRuntimePromise = import("@wailsio/runtime");
	}

	return wailsRuntimePromise;
}

/**
 * 按方法名调用 InstallerService
 * @param methodName 服务方法名，不含包路径
 * @param args 方法参数
 */
async function callService<TResult>(methodName: string, ...args: unknown[]): Promise<TResult> {
	const runtime = await loadWailsRuntime();

	return await runtime.Call.ByName(`${INSTALLER_SERVICE_NAME}.${methodName}`, ...args) as TResult;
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
 * 把后台的进度载荷转换为界面使用的驼峰字段
 * @param rawPayload 后台推送的进度载荷
 */
function parseProgress(rawPayload: RawProgressPayload): InstallProgressRespVO {
	return {
		stepId: rawPayload.StepID,
		title: rawPayload.Title,
		state: rawPayload.State,
		percent: rawPayload.Percent,
		message: rawPayload.Message ?? "",
	};
}

export const wailsInstallerDataSource: InstallerDataSource = {
	getInstallInfo() {
		return callService<InstallInfoRespVO>("GetInstallInfo");
	},

	getLicenseText(componentId: string) {
		return callService<string>("GetLicenseText", componentId);
	},

	validateInstallDir(request: ValidateInstallDirReqVO) {
		return callService<ValidateInstallDirRespVO>("ValidateInstallDir", request);
	},

	browseInstallDir() {
		return callService<string>("BrowseInstallDir");
	},

	async install(request: InstallReqVO) {
		await callService<void>("Install", request);
	},

	onInstallProgress(handler) {
		return subscribeEvent<RawProgressPayload>(INSTALLER_EVENTS.installProgress, (rawPayload) => {
			handler(parseProgress(rawPayload));
		});
	},

	onInstallFinished(handler) {
		return subscribeEvent<InstallFinishedRespVO>(INSTALLER_EVENTS.installFinished, handler);
	},

	async launchDesktop() {
		await callService<void>("LaunchDesktop");
	},

	getUninstallInfo() {
		return callService<UninstallInfoRespVO>("GetUninstallInfo");
	},

	async uninstall(request: UninstallReqVO) {
		await callService<void>("Uninstall", request);
	},

	onUninstallProgress(handler) {
		return subscribeEvent<RawProgressPayload>(INSTALLER_EVENTS.uninstallProgress, (rawPayload) => {
			handler(parseProgress(rawPayload));
		});
	},

	onUninstallFinished(handler) {
		return subscribeEvent<UninstallFinishedRespVO>(INSTALLER_EVENTS.uninstallFinished, handler);
	},

	async quit() {
		await callService<void>("Quit");
	},
};
