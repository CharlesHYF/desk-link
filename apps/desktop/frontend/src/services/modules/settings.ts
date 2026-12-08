/**
 * 桌面设置数据源，经 Wails 运行时调用 SettingsService 读取、保存设置并选择文件接收目录
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import type { SettingsDataSource, SettingsRespVO, SettingsSaveReqVO } from "@/types";

export const SETTINGS_SERVICE_NAME = "github.com/CharlesHYF/desk-link/apps/desktop/internal/settings.SettingsService";

/**
 * 按方法名调用 SettingsService，运行时在首次调用时才加载，浏览器开发模式与单元测试不会启动它
 * @param methodName 服务方法名，不含包路径
 * @param args 方法参数
 */
async function callService<TResult>(methodName: string, ...args: unknown[]): Promise<TResult> {
	const { Call } = await import("@wailsio/runtime");

	return await Call.ByName(`${SETTINGS_SERVICE_NAME}.${methodName}`, ...args) as TResult;
}

export const wailsSettingsDataSource: SettingsDataSource = {
	getSettings() {
		return callService<SettingsRespVO>("GetSettings");
	},

	saveSettings(request: SettingsSaveReqVO) {
		return callService<SettingsRespVO>("SaveSettings", request);
	},

	chooseFileReceiveDir() {
		return callService<string>("ChooseFileReceiveDir");
	},
};
