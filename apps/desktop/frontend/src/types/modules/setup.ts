/**
 * macOS 部署状态、系统权限状态与部署数据源的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */

export type DeployState = "not-deployed" | "outdated" | "stopped" | "ready" | "unsupported" | "bundle-not-installed";

export type PermissionState = "granted" | "missing" | "not-required";

export type PermissionKind = "screen-recording" | "accessibility";

export interface DeployStatusRespVO {
	state: DeployState;
	appVersion: string;
	serviceVersion: string;
	message: string;
}

export interface PermissionStatusRespVO {
	screenRecording: PermissionState;
	accessibility: PermissionState;
	isReauthRequired: boolean;
	settingsEntryName: string;
}

export interface OpenPermissionSettingsReqVO {
	kind: PermissionKind;
}

/**
 * 部署与权限数据来源，Wails 中调用本机绑定，浏览器预览用模拟数据
 */
export interface DeskSetupSource {
	getDeployStatus(): Promise<DeployStatusRespVO>;
	deploy(): Promise<DeployStatusRespVO>;
	getPermissionStatus(): Promise<PermissionStatusRespVO>;
	openPermissionSettings(request: OpenPermissionSettingsReqVO): Promise<void>;
	acknowledgeReauth(): Promise<PermissionStatusRespVO>;
}
