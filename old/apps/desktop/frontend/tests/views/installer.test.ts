/**
 * 安装向导页面的单元测试：许可确认、空间校验、加载状态、失败展示与完成页启动
 * 创建日期：2026-12-04
 * 修改日期：2026-12-13
 */
import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI } from "@/components";
import InstallerView from "@/views/Installer/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type {
	InstallFinishedRespVO,
	InstallInfoRespVO,
	InstallProgressRespVO,
	ValidateInstallDirReqVO,
	ValidateInstallDirRespVO,
} from "@/types";

const fakeSource = vi.hoisted(() => {
	const progressHandlers: Array<(payload: unknown) => void> = [];
	const finishedHandlers: Array<(payload: unknown) => void> = [];

	return {
		progressHandlers,
		finishedHandlers,
		getInstallInfo: vi.fn(),
		getLicenseText: vi.fn(),
		validateInstallDir: vi.fn(),
		browseInstallDir: vi.fn(),
		install: vi.fn(),
		launchDesktop: vi.fn(),
		quit: vi.fn(),
		onInstallProgress: (handler: (payload: unknown) => void) => {
			progressHandlers.push(handler);

			return () => {};
		},
		onInstallFinished: (handler: (payload: unknown) => void) => {
			finishedHandlers.push(handler);

			return () => {};
		},
	};
});

vi.mock("@/services", () => ({
	deskDataSource: {
		loadSnapshot: vi.fn(),
	},
	installerDataSource: fakeSource,
}));

const MEGABYTE = 1024 * 1024;

const INSTALL_INFO: InstallInfoRespVO = {
	productVersion: "1.0.0",
	defaultInstallDir: "C:\\Program Files\\DeskLink",
	isUpgrade: false,
	previousVersion: "",
	requiredBytes: 312 * MEGABYTE,
	components: [
		{
			id: "desklink",
			name: "DeskLink 主程序",
			version: "1.0.0",
			license: "GPL-3.0",
		},

		{
			id: "moonlight",
			name: "Moonlight",
			version: "6.0.0",
			license: "GPL-3.0",
		},
	],
};

const ENOUGH_RESPONSE: ValidateInstallDirRespVO = {
	normalizedPath: "C:\\Program Files\\DeskLink",
	freeBytes: 80 * 1024 * MEGABYTE,
	isEnough: true,
	errorMessage: "",
};

/**
 * 创建挂载好并完成首次数据读取的安装向导
 */
async function mountInstaller(): Promise<VueWrapper> {
	const wrapper = mount(InstallerView, {
		global: {
			plugins: [ChUI],
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 读取底部主按钮是否被禁用
 * @param wrapper 安装向导
 * @param action 按钮的 data-action
 */
function isButtonDisabled(wrapper: VueWrapper, action: string): boolean {
	return wrapper.get(`[data-action="${action}"]`).attributes("disabled") !== undefined;
}

/**
 * 勾选许可并进入安装位置页
 * @param wrapper 安装向导
 */
async function goToLocationStep(wrapper: VueWrapper): Promise<void> {
	await wrapper.get('[data-testid="accept-license"] input').setValue(true);
	await wrapper.get('[data-action="installer-next"]').trigger("click");
	await flushPromises();
}

/**
 * 让后台推送一条安装进度事件
 * @param payload 进度事件
 */
async function emitProgress(payload: InstallProgressRespVO): Promise<void> {
	for (const handler of fakeSource.progressHandlers) {
		handler(payload);
	}

	await flushPromises();
}

/**
 * 让后台推送安装结束事件
 * @param payload 结束事件
 */
async function emitFinished(payload: InstallFinishedRespVO): Promise<void> {
	for (const handler of fakeSource.finishedHandlers) {
		handler(payload);
	}

	await flushPromises();
}

beforeEach(() => {
	fakeSource.progressHandlers.length = 0;
	fakeSource.finishedHandlers.length = 0;
	fakeSource.getInstallInfo.mockReset().mockResolvedValue(INSTALL_INFO);
	fakeSource.getLicenseText.mockReset().mockResolvedValue("GNU GENERAL PUBLIC LICENSE Version 3");
	fakeSource.validateInstallDir.mockReset().mockResolvedValue(ENOUGH_RESPONSE);
	fakeSource.browseInstallDir.mockReset().mockResolvedValue("");
	fakeSource.install.mockReset().mockResolvedValue(undefined);
	fakeSource.launchDesktop.mockReset().mockResolvedValue(undefined);
	fakeSource.quit.mockReset().mockResolvedValue(undefined);
});

describe("安装向导欢迎与许可页", () => {
	it("显示许可全文与组件清单，步骤栏为四步", async () => {
		const wrapper = await mountInstaller();

		expect(fakeSource.getLicenseText).toHaveBeenCalledWith("product");
		expect(wrapper.get('[data-testid="license-text"]').text()).toContain("GNU GENERAL PUBLIC LICENSE");
		expect(wrapper.get('[data-testid="component-list"]').text()).toContain("Moonlight");
		expect(wrapper.get('[data-testid="component-list"]').text()).toContain("GPL-3.0");
		expect(wrapper.findAll(".frame__step")).toHaveLength(4);
		expect(wrapper.get(".frame__version").text()).toContain("1.0.0");
	});

	it("未勾选许可不能下一步，勾选后可以", async () => {
		const wrapper = await mountInstaller();

		expect(isButtonDisabled(wrapper, "installer-next")).toBe(true);

		await wrapper.get('[data-testid="accept-license"] input').setValue(true);

		expect(isButtonDisabled(wrapper, "installer-next")).toBe(false);
	});
});

describe("安装向导安装位置页", () => {
	it("默认路径取自安装信息，创建桌面快捷方式默认勾选并显示所需与可用空间", async () => {
		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);

		const pathInput = wrapper.get('[data-testid="install-path"] input').element as HTMLInputElement;

		expect(pathInput.value).toBe("C:\\Program Files\\DeskLink");
		expect((wrapper.get('[data-testid="desktop-shortcut"] input').element as HTMLInputElement).checked).toBe(true);
		expect(wrapper.text()).toContain("312.0 MB");
		expect(wrapper.text()).toContain("80.0 GB");
		expect(isButtonDisabled(wrapper, "installer-next")).toBe(false);
	});

	it("空间不足时禁止下一步并给出提示", async () => {
		fakeSource.validateInstallDir.mockResolvedValue({
			normalizedPath: "C:\\Program Files\\DeskLink",
			freeBytes: 100 * MEGABYTE,
			isEnough: false,
			errorMessage: "",
		});

		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);

		expect(isButtonDisabled(wrapper, "installer-next")).toBe(true);
		expect(wrapper.find('[data-testid="space-warning"]').exists()).toBe(true);
	});

	it("目录不可用时显示原因并禁止下一步", async () => {
		fakeSource.validateInstallDir.mockResolvedValue({
			normalizedPath: "",
			freeBytes: 0,
			isEnough: false,
			errorMessage: "安装目录无效: 目录为空",
		});

		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);

		expect(wrapper.get('[data-testid="path-error"]').text()).toContain("安装目录无效");
		expect(isButtonDisabled(wrapper, "installer-next")).toBe(true);
	});

	it("浏览按钮调用目录选择并按所选目录重新校验", async () => {
		fakeSource.browseInstallDir.mockResolvedValue("D:\\Apps");
		fakeSource.validateInstallDir.mockImplementation(async (request: ValidateInstallDirReqVO) => ({
			...ENOUGH_RESPONSE,
			normalizedPath: `${request.path}\\DeskLink`,
		}));

		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-browse"]').trigger("click");
		await flushPromises();

		expect(fakeSource.browseInstallDir).toHaveBeenCalledTimes(1);
		expect(fakeSource.validateInstallDir).toHaveBeenLastCalledWith({
			path: "D:\\Apps",
		});
		expect((wrapper.get('[data-testid="install-path"] input').element as HTMLInputElement).value).toBe("D:\\Apps");
	});

	it("用户取消目录选择时保持原路径", async () => {
		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-browse"]').trigger("click");
		await flushPromises();

		expect((wrapper.get('[data-testid="install-path"] input').element as HTMLInputElement).value).toBe("C:\\Program Files\\DeskLink");
	});

	it("覆盖安装时路径只读、浏览不可用并显示旧版本", async () => {
		fakeSource.getInstallInfo.mockResolvedValue({
			...INSTALL_INFO,
			isUpgrade: true,
			previousVersion: "0.9.0",
		});

		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);

		expect(wrapper.get('[data-testid="install-path"] input').attributes("readonly")).toBeDefined();
		expect(isButtonDisabled(wrapper, "installer-browse")).toBe(true);
		expect(wrapper.get('[data-testid="upgrade-notice"]').text()).toContain("0.9.0");
	});
});

describe("安装向导安装进度页", () => {
	it("点安装后按归一化路径与快捷方式选项请求安装，并按进度事件显示步骤状态", async () => {
		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-testid="desktop-shortcut"] input').setValue(false);
		await wrapper.get('[data-action="installer-next"]').trigger("click");
		await flushPromises();

		expect(fakeSource.install).toHaveBeenCalledWith({
			installDir: "C:\\Program Files\\DeskLink",
			createDesktopShortcut: false,
		});

		await emitProgress({
			stepId: "copy-files",
			title: "复制程序文件",
			state: "running",
			percent: 30,
			message: "",
		});

		expect(wrapper.get('[data-state="running"]').text()).toContain("复制程序文件");

		await emitProgress({
			stepId: "copy-files",
			title: "复制程序文件",
			state: "done",
			percent: 40,
			message: "",
		});

		expect(wrapper.findAll('[data-testid="progress-steps"] li')).toHaveLength(1);
		expect(wrapper.get('[data-state="done"]').text()).toContain("复制程序文件");
	});

	it("收到失败事件显示原因与诊断日志路径，并可重试", async () => {
		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-next"]').trigger("click");
		await flushPromises();

		await emitProgress({
			stepId: "register-services",
			title: "注册后台服务",
			state: "failed",
			percent: 50,
			message: "服务创建失败",
		});
		await emitFinished({
			isSuccess: false,
			reason: "服务创建失败，请确认以管理员身份运行且没有冲突的同名服务",
			failedStepId: "register-services",
			logPath: "C:\\Temp\\DeskLink\\setup-20261204-101500.log",
		});

		const failureText = wrapper.get('[data-testid="install-failure"]').text();

		expect(failureText).toContain("服务创建失败，请确认以管理员身份运行");
		expect(failureText).toContain("C:\\Temp\\DeskLink\\setup-20261204-101500.log");
		expect(isButtonDisabled(wrapper, "installer-retry")).toBe(false);

		await wrapper.get('[data-action="installer-retry"]').trigger("click");
		await flushPromises();

		expect(fakeSource.install).toHaveBeenCalledTimes(2);
		expect(wrapper.find('[data-testid="install-failure"]').exists()).toBe(false);
	});

	it("覆盖安装期间显示正在覆盖安装与当前步骤文案，按钮禁用，成功后加载状态结束", async () => {
		fakeSource.getInstallInfo.mockResolvedValue({
			...INSTALL_INFO,
			isUpgrade: true,
			previousVersion: "0.9.0",
		});

		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-next"]').trigger("click");
		await flushPromises();

		expect(wrapper.text()).toContain("正在覆盖安装");
		expect(isButtonDisabled(wrapper, "installer-retry")).toBe(true);
		expect(wrapper.get('[data-action="installer-retry"]').text()).toContain("安装中…");
		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在准备安装…");
		expect(wrapper.find('[data-testid="progress-caption"] .ch-spinner').exists()).toBe(true);

		await emitProgress({
			stepId: "stop-services",
			title: "停止已有服务",
			state: "running",
			percent: 10,
			message: "",
		});

		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在停止已有服务");

		await emitProgress({
			stepId: "stop-services",
			title: "停止已有服务",
			state: "done",
			percent: 20,
			message: "",
		});
		await emitProgress({
			stepId: "copy-files",
			title: "复制程序文件",
			state: "running",
			percent: 30,
			message: "",
		});

		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在复制程序文件");

		await emitFinished({
			isSuccess: true,
			reason: "",
			failedStepId: "",
			logPath: "C:\\Temp\\DeskLink\\setup.log",
		});

		expect(wrapper.find('[data-testid="progress-caption"]').exists()).toBe(false);
		expect(wrapper.text()).toContain("安装完成");
		expect(isButtonDisabled(wrapper, "installer-finish")).toBe(false);
	});

	it("全新安装进度页标题为正在安装，失败后去掉当前步骤文案并恢复重试按钮", async () => {
		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-next"]').trigger("click");
		await flushPromises();

		expect(wrapper.get(".installer__title").text()).toBe("正在安装");

		await emitProgress({
			stepId: "register-services",
			title: "注册后台服务",
			state: "running",
			percent: 50,
			message: "",
		});

		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在注册后台服务");

		await emitFinished({
			isSuccess: false,
			reason: "服务创建失败",
			failedStepId: "register-services",
			logPath: "C:\\Temp\\DeskLink\\setup.log",
		});

		expect(wrapper.find('[data-testid="progress-caption"]').exists()).toBe(false);
		expect(wrapper.get(".installer__title").text()).toBe("安装没有完成");
		expect(isButtonDisabled(wrapper, "installer-retry")).toBe(false);
		expect(wrapper.get('[data-action="installer-retry"]').text()).toContain("重试");
	});

	it("请求安装本身失败时也显示原因", async () => {
		fakeSource.install.mockRejectedValue(new Error("已有安装或卸载正在执行"));

		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-next"]').trigger("click");
		await flushPromises();

		expect(wrapper.get('[data-testid="install-failure"]').text()).toContain("已有安装或卸载正在执行");
	});
});

describe("安装向导完成页", () => {
	/**
	 * 走完前三步并收到成功事件，停在完成页
	 */
	async function reachFinishedStep(): Promise<VueWrapper> {
		const wrapper = await mountInstaller();

		await goToLocationStep(wrapper);
		await wrapper.get('[data-action="installer-next"]').trigger("click");
		await flushPromises();
		await emitFinished({
			isSuccess: true,
			reason: "",
			failedStepId: "",
			logPath: "C:\\Temp\\DeskLink\\setup.log",
		});

		return wrapper;
	}

	it("立即启动 DeskLink 默认勾选，点完成先调用 LaunchDesktop 再退出", async () => {
		const callOrder: string[] = [];

		fakeSource.launchDesktop.mockImplementation(async () => {
			callOrder.push("launch");
		});
		fakeSource.quit.mockImplementation(async () => {
			callOrder.push("quit");
		});

		const wrapper = await reachFinishedStep();

		expect((wrapper.get('[data-testid="launch-after"] input').element as HTMLInputElement).checked).toBe(true);

		await wrapper.get('[data-action="installer-finish"]').trigger("click");
		await flushPromises();

		expect(callOrder).toEqual(["launch", "quit"]);
	});

	it("取消勾选后点完成只退出，不启动主应用", async () => {
		const wrapper = await reachFinishedStep();

		await wrapper.get('[data-testid="launch-after"] input').setValue(false);
		await wrapper.get('[data-action="installer-finish"]').trigger("click");
		await flushPromises();

		expect(fakeSource.launchDesktop).not.toHaveBeenCalled();
		expect(fakeSource.quit).toHaveBeenCalledTimes(1);
	});

	it("启动失败时显示原因且不退出", async () => {
		fakeSource.launchDesktop.mockRejectedValue(new Error("找不到 desklink.exe"));

		const wrapper = await reachFinishedStep();

		await wrapper.get('[data-action="installer-finish"]').trigger("click");
		await flushPromises();

		expect(wrapper.get('[data-testid="launch-error"]').text()).toContain("找不到 desklink.exe");
		expect(fakeSource.quit).not.toHaveBeenCalled();
	});

	it("启动未结束时连续点完成只启动一次主应用，按钮保持禁用", async () => {
		let resolveLaunch: () => void = () => {};

		fakeSource.launchDesktop.mockImplementation(() => {
			return new Promise<void>((resolve) => {
				resolveLaunch = resolve;
			});
		});

		const wrapper = await reachFinishedStep();
		const finishButton = wrapper.get('[data-action="installer-finish"]');

		await finishButton.trigger("click");
		await finishButton.trigger("click");
		await flushPromises();

		expect(fakeSource.launchDesktop).toHaveBeenCalledTimes(1);
		expect(isButtonDisabled(wrapper, "installer-finish")).toBe(true);

		resolveLaunch();
		await flushPromises();

		expect(fakeSource.quit).toHaveBeenCalledTimes(1);
	});

	it("启动失败后完成按钮恢复可用，再点会重新启动", async () => {
		fakeSource.launchDesktop.mockRejectedValueOnce(new Error("找不到 desklink.exe"));

		const wrapper = await reachFinishedStep();

		await wrapper.get('[data-action="installer-finish"]').trigger("click");
		await flushPromises();

		expect(isButtonDisabled(wrapper, "installer-finish")).toBe(false);

		await wrapper.get('[data-action="installer-finish"]').trigger("click");
		await flushPromises();

		expect(fakeSource.launchDesktop).toHaveBeenCalledTimes(2);
		expect(fakeSource.quit).toHaveBeenCalledTimes(1);
	});
});
