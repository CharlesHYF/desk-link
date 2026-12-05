/**
 * 界面数据源与部署权限数据源的唯一入口，Wails 中调用本机绑定，其余环境使用模拟数据
 * 创建日期：2026-12-04
 * 修改日期：2026-12-06
 */
import { mockDeskDataSource, mockDeskSetupSource } from "@/services/modules/mock";
import { wailsDeskSetupSource } from "@/services/modules/wails";

import type { DeskDataSource, DeskSetupSource, OpenPermissionSettingsReqVO } from "@/types";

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
