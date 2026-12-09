/**
 * macOS 部署状态、系统权限状态与部署数据源的类型
 * 创建日期：2026-12-04
 * 修改日期：2026-12-09
 */

export type DeployState = "not-deployed" | "outdated" | "stopped" | "ready" | "unsupported" | "bundle-not-installed";

export type PermissionState = "granted" | "missing" | "not-determined" | "not-required" | "unknown";

export type PermissionKind = "screen-recording" | "input";

export type PermissionCheckAction = "start" | "cancel" | "restart";

export type PermissionCheckState = "not-required" | "not-installed" | "no-gui-session" | "idle" | "checking" | "expired" | "unsupported-api" | "unavailable" | "ready";

export interface DeployStatusRespVO {
	isServiceLoaded?: boolean;
	state: DeployState;
	appVersion: string;
	serviceVersion: string;
	message: string;
}

export interface RuntimeRecoveryRespVO {
	message: string;
}

export interface PermissionStatusRespVO {
	screenRecording: PermissionItemRespVO;
	input: PermissionItemRespVO;
	checkStatus: PermissionCheckState;
	isHostReady: boolean;
	isRestartRequired: boolean;
	isReauthRequired: boolean;
}

export interface PermissionItemRespVO {
	status: PermissionState;
	isRequired: boolean;
	isVerifiable: boolean;
	isRequestable: boolean;
	settingsEntryName: string;
}

export interface OpenPermissionSettingsReqVO {
	kind: PermissionKind;
}

export interface UpdatePermissionCheckReqVO {
	action: PermissionCheckAction;
}

/**
 * 部署与权限数据来源，Wails 中调用本机绑定，浏览器预览用模拟数据
 */
export interface DeskSetupSource {
	getDeployStatus(): Promise<DeployStatusRespVO>;
	watchRuntimeRecovery(handler: (status: RuntimeRecoveryRespVO) => void): () => void;
	deploy(): Promise<DeployStatusRespVO>;
	getPermissionStatus(): Promise<PermissionStatusRespVO>;
	updatePermissionCheck(request: UpdatePermissionCheckReqVO): Promise<void>;
	openPermissionSettings(request: OpenPermissionSettingsReqVO): Promise<void>;
	acknowledgeReauth(): Promise<void>;
}
