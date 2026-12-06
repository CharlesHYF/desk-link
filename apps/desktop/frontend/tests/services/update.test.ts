/**
 * 更新数据源选择、Wails 绑定调用、事件订阅与模拟实现的单元测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createMockUpdateDataSource } from "@/services/modules/mock";
import { wailsUpdateDataSource } from "@/services/modules/update";

import type { UpdateStatusRespVO } from "@/types";

const mocks = vi.hoisted(() => ({
	callByName: vi.fn(),
	eventsOn: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByName: mocks.callByName,
	},
	Events: {
		On: mocks.eventsOn,
	},
}));

const BINDING_PREFIX = "github.com/CharlesHYF/desk-link/apps/desktop/internal/update.Service";

const AVAILABLE_STATUS: UpdateStatusRespVO = {
	state: "available",
	currentVersion: "1.0.0",
	latestVersion: "1.1.0",
	releaseNotes: "- 修复问题",
	releaseUrl: "https://github.com/CharlesHYF/desk-link/releases/tag/v1.1.0",
	downloadedBytes: 0,
	totalBytes: 100,
	lastCheckedAt: "2026-12-07T08:00:00Z",
	isAutoCheckEnabled: true,
	message: "有新版本 1.1.0",
	errorMessage: "",
	installResultMessage: "",
	isInstallResultFailed: false,
};

beforeEach(() => {
	mocks.callByName.mockReset();
	mocks.eventsOn.mockReset();
	vi.resetModules();
});

afterEach(() => {
	Reflect.deleteProperty(window, "_wails");
	vi.useRealTimers();
});

describe("wailsUpdateDataSource", () => {
	it("getStatus 调用 GetUpdateStatus 绑定", async () => {
		mocks.callByName.mockResolvedValue(AVAILABLE_STATUS);

		const status = await wailsUpdateDataSource.getStatus();

		expect(status).toEqual(AVAILABLE_STATUS);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetUpdateStatus`);
	});

	it("checkNow 调用 CheckUpdate 绑定", async () => {
		mocks.callByName.mockResolvedValue(AVAILABLE_STATUS);

		const status = await wailsUpdateDataSource.checkNow();

		expect(status.state).toBe("available");
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.CheckUpdate`);
	});

	it("startUpdate 调用 StartUpdate 绑定，后端返回错误时抛出", async () => {
		mocks.callByName.mockResolvedValueOnce(undefined);
		await wailsUpdateDataSource.startUpdate();

		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.StartUpdate`);

		mocks.callByName.mockRejectedValueOnce(new Error("没有可安装的新版本"));

		await expect(wailsUpdateDataSource.startUpdate()).rejects.toThrow("没有可安装的新版本");
	});

	it("setAutoCheck 调用 SetAutoCheck 绑定并传入开关值", async () => {
		mocks.callByName.mockResolvedValue(undefined);

		await wailsUpdateDataSource.setAutoCheck(false);

		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.SetAutoCheck`, false);
	});

	it("onStatusChanged 订阅 update:status 事件并转发载荷，取消后释放订阅", async () => {
		const cancelEvent = vi.fn();

		mocks.eventsOn.mockReturnValue(cancelEvent);

		const handler = vi.fn();
		const cancelSubscription = wailsUpdateDataSource.onStatusChanged(handler);

		await vi.waitFor(() => {
			expect(mocks.eventsOn).toHaveBeenCalledTimes(1);
		});

		const [eventName, listener] = mocks.eventsOn.mock.calls[0];

		expect(eventName).toBe("update:status");

		listener({
			data: AVAILABLE_STATUS,
		});

		expect(handler).toHaveBeenCalledWith(AVAILABLE_STATUS);

		cancelSubscription();

		expect(cancelEvent).toHaveBeenCalledTimes(1);
	});

	it("订阅完成前就取消时不再注册事件", async () => {
		const cancelSubscription = wailsUpdateDataSource.onStatusChanged(vi.fn());

		cancelSubscription();
		await Promise.resolve();
		await Promise.resolve();

		expect(mocks.eventsOn).not.toHaveBeenCalled();
	});
});

describe("updateDataSource 选择", () => {
	it("Wails 已注入 environment 时使用 Wails 实现", async () => {
		Reflect.set(window, "_wails", {
			environment: {},
		});
		mocks.callByName.mockResolvedValue(AVAILABLE_STATUS);

		const { updateDataSource } = await import("@/services");
		const status = await updateDataSource.getStatus();

		expect(status).toEqual(AVAILABLE_STATUS);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetUpdateStatus`);
	});

	it("没有 Wails 时使用模拟实现且不调用 Wails", async () => {
		const { updateDataSource } = await import("@/services");
		const status = await updateDataSource.getStatus();

		expect(status.state).toBe("idle");
		expect(mocks.callByName).not.toHaveBeenCalled();
	});

	it("Wails 环境下事件订阅走 Wails 事件", async () => {
		Reflect.set(window, "_wails", {
			environment: {},
		});
		mocks.eventsOn.mockReturnValue(vi.fn());

		const { updateDataSource } = await import("@/services");

		updateDataSource.onStatusChanged(vi.fn());

		await vi.waitFor(() => {
			expect(mocks.eventsOn).toHaveBeenCalledWith("update:status", expect.any(Function));
		});
	});
});

describe("createMockUpdateDataSource", () => {
	it("检查后发现新版本并推送 checking 与 available", async () => {
		const mockSource = createMockUpdateDataSource("1.0.0");
		const states: string[] = [];

		mockSource.onStatusChanged((status) => {
			states.push(status.state);
		});

		const status = await mockSource.checkNow();

		expect(status.state).toBe("available");
		expect(status.latestVersion).toBe("1.0.1");
		expect(states).toEqual([
			"checking",
			"available",
		]);
	});

	it("没有新版本时不能开始更新", async () => {
		const mockSource = createMockUpdateDataSource("1.0.0");

		await expect(mockSource.startUpdate()).rejects.toThrow("没有可安装的新版本");
	});

	it("开始更新后推进下载并进入安装阶段", async () => {
		vi.useFakeTimers();

		const mockSource = createMockUpdateDataSource("1.0.0");
		const checkPromise = mockSource.checkNow();

		await vi.runAllTimersAsync();
		await checkPromise;
		await mockSource.startUpdate();

		expect((await mockSource.getStatus()).state).toBe("downloading");

		await vi.runAllTimersAsync();

		const status = await mockSource.getStatus();

		expect(status.state).toBe("installing");
		expect(status.downloadedBytes).toBe(status.totalBytes);
	});

	it("setAutoCheck 更新开关并推送状态", async () => {
		const mockSource = createMockUpdateDataSource("1.0.0");

		await mockSource.setAutoCheck(false);

		expect((await mockSource.getStatus()).isAutoCheckEnabled).toBe(false);
	});
});
