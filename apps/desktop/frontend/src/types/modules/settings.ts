/**
 * 桌面端设置的读取、保存请求与响应类型，以及设置数据来源接口
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
export type SettingsLanguage = "zh-CN";

export interface SettingsRespVO {
	isOpenWindowAtLogin: boolean;
	isCloseToTray: boolean;
	language: SettingsLanguage;
	isPrivacyAutoOn: boolean;
	fileReceiveDir: string;
}

export interface SettingsSaveReqVO {
	isOpenWindowAtLogin: boolean;
	isCloseToTray: boolean;
	language: SettingsLanguage;
	isPrivacyAutoOn: boolean;
	fileReceiveDir: string;
}

/**
 * 设置数据来源，Wails 环境调用 SettingsService，浏览器开发模式使用模拟实现
 */
export interface SettingsDataSource {
	getSettings(): Promise<SettingsRespVO>;
	saveSettings(request: SettingsSaveReqVO): Promise<SettingsRespVO>;
	chooseFileReceiveDir(): Promise<string>;
}
