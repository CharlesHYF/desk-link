/**
 * 更新入口、新版本弹窗与设置页更新区的界面测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-11
 */
import { flushPromises, mount } from "@vue/test-utils";

import { buildPermissionStatus } from "../permissions";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import { deskSetupSource, updateDataSource } from "@/services";
import { loadDeskData, prototypeState, setupState, updateState } from "@/store";
import UpdateSection from "@/views/Settings/components/UpdateSection/index.vue";
import ShellView from "@/views/Shell/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { UpdateStatusRespVO } from "@/types";

const STUB_COMPONENT = {
	template: "<div></div>",
};

/**
 * 组装测试用的更新状态
 * @param changes 覆盖的字段
 */
function buildStatus(changes: Partial<UpdateStatusRespVO> = {}): UpdateStatusRespVO {
	return {
		state: "idle",
		currentVersion: "1.0.0",
		latestVersion: "",
		releaseNotes: "",
		releaseUrl: "",
		downloadedBytes: 0,
		totalBytes: 0,
		lastCheckedAt: "0001-01-01T00:00:00Z",
		isAutoCheckEnabled: true,
		message: "",
		errorMessage: "",
		installResultMessage: "",
		isInstallResultFailed: false,
		...changes,
	};
}

/**
 * 设置界面状态并让 Shell 启动时读到同一份状态
 * @param status 更新状态
 */
function setUpdateStatus(status: UpdateStatusRespVO): void {
	updateState.status = status;
	vi.spyOn(updateDataSource, "getStatus").mockResolvedValue(status);
}

/**
 * 挂载带主界面路由的 Shell
 */
async function mountShell(): Promise<VueWrapper> {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/devices",
				name: "devices",
				component: STUB_COMPONENT,
				meta: {
					layout: "main",
					title: "设备",
				},
			},
		],
	});

	await router.push("/devices");
	await router.isReady();

	const wrapper = mount(ShellView, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
				router,
			],
			components: {
				DeskBrandLogo,
			},
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 挂载设置页的更新区
 */
async function mountSection(): Promise<VueWrapper> {
	const wrapper = mount(UpdateSection, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 点击页面中带 data-action 的按钮
 * @param action data-action 取值
 */
async function clickAction(action: string): Promise<void> {
	const button = document.body.querySelector(`[data-action="${action}"]`);

	button?.dispatchEvent(new Event("click"));
	await flushPromises();
}

beforeEach(async () => {
	await loadDeskData();
	updateState.status = buildStatus();
	updateState.isChecking = false;
	updateState.actionError = "";
	prototypeState.isUpdateDialogOpen = false;
	setupState.deployStatus = {
		state: "unsupported",
		appVersion: "1.0.0",
		serviceVersion: "1.0.0",
		message: "",
	};
	vi.spyOn(deskSetupSource, "getDeployStatus").mockImplementation(async () => setupState.deployStatus);
	vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus("not-required", "not-required"));
});

afterEach(() => {
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("右上角新版本入口", () => {
	it("没有新版本时不显示入口", async () => {
		setUpdateStatus(buildStatus());

		const wrapper = await mountShell();

		expect(document.body.querySelector('[data-action="open-update-badge"]')).toBeNull();

		wrapper.unmount();
	});

	it("发现新版本时显示'有新版本 {版本号}'，点击打开更新弹窗", async () => {
		setUpdateStatus(buildStatus({
			state: "available",
			latestVersion: "1.1.0",
			releaseNotes: "- 修复剪贴板\n- 升级组件",
		}));

		const wrapper = await mountShell();
		const badge = document.body.querySelector('[data-action="open-update-badge"]');

		expect(badge?.textContent).toContain("有新版本 1.1.0");

		await clickAction("open-update-badge");

		expect(prototypeState.isUpdateDialogOpen).toBe(true);
		expect(document.body.textContent).toContain("发现新版本 DeskLink 1.1.0");
		expect(document.body.textContent).toContain("修复剪贴板");
		expect(document.body.textContent).toContain("升级组件");

		wrapper.unmount();
	});

	it("收到 update:status 事件后入口出现", async () => {
		let pushStatus: (status: UpdateStatusRespVO) => void = () => {};

		vi.spyOn(updateDataSource, "getStatus").mockResolvedValue(buildStatus());
		vi.spyOn(updateDataSource, "onStatusChanged").mockImplementation((handler) => {
			pushStatus = handler;

			return () => {};
		});

		const wrapper = await mountShell();

		expect(document.body.querySelector('[data-action="open-update-badge"]')).toBeNull();

		pushStatus(buildStatus({
			state: "available",
			latestVersion: "1.2.0",
		}));
		await flushPromises();

		expect(document.body.querySelector('[data-action="open-update-badge"]')?.textContent).toContain("有新版本 1.2.0");

		wrapper.unmount();
	});
});

describe("新版本弹窗", () => {
	it("available 时显示'下载并安装'与'稍后'，点击下载并安装调用 StartUpdate", async () => {
		setUpdateStatus(buildStatus({
			state: "available",
			latestVersion: "1.1.0",
		}));

		const startSpy = vi.spyOn(updateDataSource, "startUpdate").mockResolvedValue();
		const wrapper = await mountShell();

		prototypeState.isUpdateDialogOpen = true;
		await flushPromises();

		expect(document.body.querySelector('[data-action="start-update"]')?.textContent).toContain("下载并安装");
		expect(document.body.querySelector('[data-action="postpone-update"]')?.textContent).toContain("稍后");

		await clickAction("start-update");

		expect(startSpy).toHaveBeenCalledTimes(1);

		wrapper.unmount();
	});

	it("点击'稍后'关闭弹窗且不开始下载", async () => {
		setUpdateStatus(buildStatus({
			state: "available",
			latestVersion: "1.1.0",
		}));

		const startSpy = vi.spyOn(updateDataSource, "startUpdate").mockResolvedValue();
		const wrapper = await mountShell();

		prototypeState.isUpdateDialogOpen = true;
		await flushPromises();
		await clickAction("postpone-update");

		expect(prototypeState.isUpdateDialogOpen).toBe(false);
		expect(startSpy).not.toHaveBeenCalled();

		wrapper.unmount();
	});

	it("下载中显示下载进度并隐藏开始按钮", async () => {
		setUpdateStatus(buildStatus({
			state: "downloading",
			latestVersion: "1.1.0",
			downloadedBytes: 30,
			totalBytes: 100,
		}));

		const wrapper = await mountShell();

		prototypeState.isUpdateDialogOpen = true;
		await flushPromises();

		expect(document.body.textContent).toContain("正在下载更新包 30%");
		expect(document.body.querySelector('[data-action="start-update"]')).toBeNull();

		wrapper.unmount();
	});

	it("会话中等待安装时显示'会话结束后将自动安装更新'", async () => {
		setUpdateStatus(buildStatus({
			state: "waiting-session",
			latestVersion: "1.1.0",
			message: "会话结束后将自动安装更新",
		}));

		const wrapper = await mountShell();

		prototypeState.isUpdateDialogOpen = true;
		await flushPromises();

		expect(document.body.querySelector('[data-test="update-waiting"]')?.textContent).toContain("会话结束后将自动安装更新");
		expect(document.body.querySelector('[data-action="start-update"]')).toBeNull();

		wrapper.unmount();
	});

	it("校验失败时显示后端的失败提示并提供重试", async () => {
		const checksumMessage = "下载的更新文件校验失败，已删除，请稍后重试";

		setUpdateStatus(buildStatus({
			state: "failed",
			latestVersion: "1.1.0",
			message: checksumMessage,
			errorMessage: checksumMessage,
		}));

		const startSpy = vi.spyOn(updateDataSource, "startUpdate").mockResolvedValue();
		const wrapper = await mountShell();

		prototypeState.isUpdateDialogOpen = true;
		await flushPromises();

		expect(document.body.querySelector('[data-test="update-failed"]')?.textContent).toContain(checksumMessage);
		expect(document.body.querySelector('[data-action="start-update"]')?.textContent).toContain("重试");

		await clickAction("start-update");

		expect(startSpy).toHaveBeenCalledTimes(1);

		wrapper.unmount();
	});

	it("StartUpdate 被拒绝时在弹窗里显示错误", async () => {
		setUpdateStatus(buildStatus({
			state: "available",
			latestVersion: "1.1.0",
		}));
		vi.spyOn(updateDataSource, "startUpdate").mockRejectedValue(new Error("更新正在进行"));

		const wrapper = await mountShell();

		prototypeState.isUpdateDialogOpen = true;
		await flushPromises();
		await clickAction("start-update");

		expect(document.body.querySelector('[data-test="update-action-error"]')?.textContent).toContain("更新正在进行");

		wrapper.unmount();
	});
});

describe("设置页更新区", () => {
	it("空闲且从未检查时显示当前版本与'尚未检查'", async () => {
		updateState.status = buildStatus();

		const wrapper = await mountSection();

		expect(wrapper.find('[data-test="update-title"]').text()).toBe("DeskLink 1.0.0");
		expect(wrapper.find('[data-test="update-desc"]').text()).toBe("尚未检查");

		wrapper.unmount();
	});

	it("点击'立即检查'调用 CheckUpdate，发现新版本后显示'查看更新'", async () => {
		const checkSpy = vi.spyOn(updateDataSource, "checkNow").mockResolvedValue(buildStatus({
			state: "available",
			latestVersion: "1.1.0",
			lastCheckedAt: "2026-12-07T08:00:00Z",
		}));
		const wrapper = await mountSection();

		await wrapper.find('[data-action="check-update"]').trigger("click");
		await flushPromises();

		expect(checkSpy).toHaveBeenCalledTimes(1);
		expect(wrapper.find('[data-test="update-title"]').text()).toBe("有新版本 1.1.0");

		await wrapper.find('[data-action="open-update"]').trigger("click");

		expect(prototypeState.isUpdateDialogOpen).toBe(true);

		wrapper.unmount();
	});

	it("没有检查错误时显示启动核对上次安装的结果提示", async () => {
		setUpdateStatus(buildStatus({
			installResultMessage: "上次更新到 1.1.0 没有完成，已保留当前版本",
			isInstallResultFailed: true,
		}));

		const wrapper = await mountSection();

		expect(wrapper.find('[data-test="update-desc"]').text()).toBe("上次更新到 1.1.0 没有完成，已保留当前版本");

		wrapper.unmount();
	});

	it("检查失败时显示后端的失败原因", async () => {
		vi.spyOn(updateDataSource, "checkNow").mockResolvedValue(buildStatus({
			errorMessage: "检查更新失败：网络不可用",
		}));

		const wrapper = await mountSection();

		await wrapper.find('[data-action="check-update"]').trigger("click");
		await flushPromises();

		expect(wrapper.find('[data-test="update-desc"]').text()).toBe("检查更新失败：网络不可用");

		wrapper.unmount();
	});

	it("自动检查开关反映后端值，切换后调用 SetAutoCheck", async () => {
		updateState.status = buildStatus({
			isAutoCheckEnabled: true,
		});

		const setSpy = vi.spyOn(updateDataSource, "setAutoCheck").mockResolvedValue();
		const wrapper = await mountSection();
		const switchNode = wrapper.find('[data-action="toggle-auto-check"]');

		expect(switchNode.attributes("aria-checked")).toBe("true");

		await switchNode.trigger("click");
		await flushPromises();

		expect(setSpy).toHaveBeenCalledWith(false);
		expect(updateState.status.isAutoCheckEnabled).toBe(false);

		wrapper.unmount();
	});

	it("更新设置不再显示组件版本区块", async () => {
		updateState.status = buildStatus({
			state: "available",
			latestVersion: "1.1.0",
		});

		const wrapper = await mountSection();

		expect(wrapper.text()).not.toContain("组件版本");
		expect(wrapper.text()).not.toContain("随 DeskLink 1.1.0 更新");

		wrapper.unmount();
	});
});
