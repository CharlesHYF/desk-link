/**
 * 卸载向导页面的单元测试：保留数据选项、活动会话确认、加载状态、残留项展示
 * 创建日期：2026-12-04
 * 修改日期：2026-12-13
 */
import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI } from "@/components";
import UninstallerView from "@/views/Uninstaller/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { InstallProgressRespVO, UninstallFinishedRespVO } from "@/types";

const fakeSource = vi.hoisted(() => {
	const progressHandlers: Array<(payload: unknown) => void> = [];
	const finishedHandlers: Array<(payload: unknown) => void> = [];

	return {
		progressHandlers,
		finishedHandlers,
		getUninstallInfo: vi.fn(),
		uninstall: vi.fn(),
		quit: vi.fn(),
		onUninstallProgress: (handler: (payload: unknown) => void) => {
			progressHandlers.push(handler);

			return () => {};
		},
		onUninstallFinished: (handler: (payload: unknown) => void) => {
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

/**
 * 创建挂载好并完成首次数据读取的卸载向导
 * @param hasActiveSession 后台报告是否有正在进行的远程会话
 */
async function mountUninstaller(hasActiveSession: boolean): Promise<VueWrapper> {
	fakeSource.getUninstallInfo.mockResolvedValue({
		hasActiveSession,
		installDir: "C:\\Program Files\\DeskLink",
	});

	const wrapper = mount(UninstallerView, {
		global: {
			plugins: [ChUI],
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 读取按钮是否被禁用
 * @param wrapper 卸载向导
 * @param action 按钮的 data-action
 */
function isButtonDisabled(wrapper: VueWrapper, action: string): boolean {
	return wrapper.get(`[data-action="${action}"]`).attributes("disabled") !== undefined;
}

/**
 * 让后台推送一条卸载进度事件
 * @param payload 进度事件
 */
async function emitProgress(payload: InstallProgressRespVO): Promise<void> {
	for (const handler of fakeSource.progressHandlers) {
		handler(payload);
	}

	await flushPromises();
}

/**
 * 让后台推送卸载结束事件
 * @param payload 结束事件
 */
async function emitFinished(payload: UninstallFinishedRespVO): Promise<void> {
	for (const handler of fakeSource.finishedHandlers) {
		handler(payload);
	}

	await flushPromises();
}

beforeEach(() => {
	fakeSource.progressHandlers.length = 0;
	fakeSource.finishedHandlers.length = 0;
	fakeSource.getUninstallInfo.mockReset();
	fakeSource.uninstall.mockReset().mockResolvedValue(undefined);
	fakeSource.quit.mockReset().mockResolvedValue(undefined);
});

describe("卸载向导确认页", () => {
	it("保留我的数据复选框默认不勾选，卸载时按所选请求", async () => {
		const wrapper = await mountUninstaller(false);
		const keepDataInput = wrapper.get('[data-testid="keep-data"] input');

		expect(wrapper.get('[data-testid="keep-data"]').text()).toContain("保留我的数据（设置、连接记录、配对信息）");
		expect((keepDataInput.element as HTMLInputElement).checked).toBe(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();

		expect(fakeSource.uninstall).toHaveBeenLastCalledWith({
			keepData: false,
		});
	});

	it("勾选保留数据后以 keepData 为 true 请求卸载", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-testid="keep-data"] input').setValue(true);
		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();

		expect(fakeSource.uninstall).toHaveBeenLastCalledWith({
			keepData: true,
		});
	});

	it("没有活动会话时不显示警告，可直接卸载", async () => {
		const wrapper = await mountUninstaller(false);

		expect(wrapper.find('[data-testid="session-warning"]').exists()).toBe(false);
		expect(isButtonDisabled(wrapper, "uninstall-start")).toBe(false);
	});

	it("有活动会话时显示警告，再次确认后才能卸载", async () => {
		const wrapper = await mountUninstaller(true);

		expect(wrapper.get('[data-testid="session-warning"]').text()).toContain("有一个远程会话正在进行，卸载会立即断开它");
		expect(isButtonDisabled(wrapper, "uninstall-start")).toBe(true);

		await wrapper.get('[data-testid="confirm-session"] input').setValue(true);

		expect(isButtonDisabled(wrapper, "uninstall-start")).toBe(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();

		expect(fakeSource.uninstall).toHaveBeenCalledTimes(1);
	});

	it("取消按钮退出卸载器", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-cancel"]').trigger("click");
		await flushPromises();

		expect(fakeSource.quit).toHaveBeenCalledTimes(1);
	});
});

describe("卸载向导进度页与完成页", () => {
	it("按卸载进度事件显示步骤状态", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();
		await emitProgress({
			stepId: "remove-service-core",
			title: "删除 DeskLink 服务",
			state: "running",
			percent: 20,
			message: "",
		});

		expect(wrapper.get('[data-state="running"]').text()).toContain("删除 DeskLink 服务");
	});

	it("卸载期间按钮禁用并显示旋转图标与当前步骤文案，结束后加载状态消失", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();

		expect(isButtonDisabled(wrapper, "uninstall-busy")).toBe(true);
		expect(wrapper.get('[data-action="uninstall-busy"]').text()).toContain("卸载中…");
		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在准备卸载…");
		expect(wrapper.find('[data-testid="progress-caption"] .ch-spinner').exists()).toBe(true);

		await emitProgress({
			stepId: "stop-processes",
			title: "结束相关进程",
			state: "running",
			percent: 5,
			message: "",
		});

		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在结束相关进程");

		await emitProgress({
			stepId: "stop-processes",
			title: "结束相关进程",
			state: "done",
			percent: 10,
			message: "",
		});
		await emitProgress({
			stepId: "remove-program-files",
			title: "删除程序文件",
			state: "running",
			percent: 60,
			message: "",
		});

		expect(wrapper.get('[data-testid="progress-caption"]').text()).toContain("正在删除程序文件");

		await emitFinished({
			isSuccess: true,
			reason: "",
			leftovers: [],
			keptDataDirs: [],
			rebootRequired: false,
			logPath: "C:\\Temp\\DeskLink\\uninstall.log",
		});

		expect(wrapper.find('[data-testid="progress-caption"]').exists()).toBe(false);
		expect(wrapper.find('[data-action="uninstall-busy"]').exists()).toBe(false);
		expect(isButtonDisabled(wrapper, "uninstall-finish")).toBe(false);
	});

	it("请求开始卸载失败时结束加载状态并显示失败原因", async () => {
		fakeSource.uninstall.mockRejectedValue(new Error("服务忙"));

		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();

		expect(wrapper.find('[data-testid="progress-caption"]').exists()).toBe(false);
		expect(wrapper.find('[data-action="uninstall-busy"]').exists()).toBe(false);
		expect(wrapper.get('[data-testid="uninstall-failure"]').text()).toContain("无法开始卸载：服务忙");
	});

	it("完成页列出残留项的项目、原因与手动处理方法，并提示需要重启", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();
		await emitFinished({
			isSuccess: true,
			reason: "",
			leftovers: [
				{
					item: "文件 C:\\Program Files\\DeskLink\\desklink.exe",
					reason: "文件正在被占用",
					manualAction: "重启电脑后删除该文件",
				},
			],
			keptDataDirs: ["C:\\ProgramData\\DeskLink"],
			rebootRequired: true,
			logPath: "C:\\Temp\\DeskLink\\uninstall.log",
		});

		const leftoverText = wrapper.get('[data-testid="leftover-list"]').text();

		expect(leftoverText).toContain("文件 C:\\Program Files\\DeskLink\\desklink.exe");
		expect(leftoverText).toContain("文件正在被占用");
		expect(leftoverText).toContain("重启电脑后删除该文件");
		expect(wrapper.find('[data-testid="reboot-required"]').exists()).toBe(true);
		expect(wrapper.get('[data-testid="kept-data"]').text()).toContain("C:\\ProgramData\\DeskLink");
	});

	it("没有残留时不显示残留列表与重启提示", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();
		await emitFinished({
			isSuccess: true,
			reason: "",
			leftovers: [],
			keptDataDirs: [],
			rebootRequired: false,
			logPath: "C:\\Temp\\DeskLink\\uninstall.log",
		});

		expect(wrapper.find('[data-testid="leftover-list"]').exists()).toBe(false);
		expect(wrapper.find('[data-testid="reboot-required"]').exists()).toBe(false);
		expect(wrapper.text()).toContain("已卸载");
	});

	it("前置校验失败时显示原因与日志路径，关闭按钮退出", async () => {
		const wrapper = await mountUninstaller(false);

		await wrapper.get('[data-action="uninstall-start"]').trigger("click");
		await flushPromises();
		await emitFinished({
			isSuccess: false,
			reason: "卸载失败：不是 DeskLink 的安装目录",
			leftovers: [],
			keptDataDirs: [],
			rebootRequired: false,
			logPath: "C:\\Temp\\DeskLink\\uninstall.log",
		});

		expect(wrapper.get('[data-testid="uninstall-failure"]').text()).toContain("C:\\Temp\\DeskLink\\uninstall.log");

		await wrapper.get('[data-action="uninstall-finish"]').trigger("click");
		await flushPromises();

		expect(fakeSource.quit).toHaveBeenCalledTimes(1);
	});
});
