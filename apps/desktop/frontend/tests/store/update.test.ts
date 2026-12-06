/**
 * 更新界面状态、事件订阅与检查、安装、自动检查开关操作的单元测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { updateDataSource } from "@/services";
import {
	changeAutoCheck,
	checkUpdateNow,
	hasNewVersion,
	loadUpdateStatus,
	startUpdateInstall,
	startUpdateWatch,
	updateDownloadPercent,
	updateState,
} from "@/store";

import type { UpdateStage, UpdateStatusHandler, UpdateStatusRespVO } from "@/types";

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

beforeEach(() => {
	updateState.status = buildStatus();
	updateState.isChecking = false;
	updateState.actionError = "";
});

afterEach(() => {
	vi.restoreAllMocks();
});

describe("loadUpdateStatus", () => {
	it("读取后端状态写入界面状态", async () => {
		const status = buildStatus({
			state: "available",
			latestVersion: "1.1.0",
		});

		vi.spyOn(updateDataSource, "getStatus").mockResolvedValue(status);

		await loadUpdateStatus();

		expect(updateState.status).toEqual(status);
	});

	it("读取失败时记录错误文案", async () => {
		vi.spyOn(updateDataSource, "getStatus").mockRejectedValue(new Error("服务未就绪"));

		await loadUpdateStatus();

		expect(updateState.actionError).toBe("服务未就绪");
	});
});

describe("startUpdateWatch", () => {
	it("读取一次状态并按事件更新，重复调用只订阅一次，取消后不再更新", async () => {
		let pushStatus: UpdateStatusHandler = () => {};
		const cancelSubscription = vi.fn();

		vi.spyOn(updateDataSource, "getStatus").mockResolvedValue(buildStatus());
		const subscribeSpy = vi.spyOn(updateDataSource, "onStatusChanged").mockImplementation((handler) => {
			pushStatus = handler;

			return cancelSubscription;
		});

		const stopWatch = startUpdateWatch();

		startUpdateWatch();

		expect(subscribeSpy).toHaveBeenCalledTimes(1);

		pushStatus(buildStatus({
			state: "downloading",
			latestVersion: "1.1.0",
			downloadedBytes: 50,
			totalBytes: 100,
		}));

		expect(updateState.status.state).toBe("downloading");
		expect(updateDownloadPercent.value).toBe(50);

		stopWatch();

		expect(cancelSubscription).toHaveBeenCalledTimes(1);

		startUpdateWatch()();

		expect(subscribeSpy).toHaveBeenCalledTimes(2);
	});
});

describe("hasNewVersion", () => {
	it("已发现版本且流程未结束的阶段为 true", () => {
		const visibleStages: UpdateStage[] = [
			"available",
			"downloading",
			"waiting-session",
			"installing",
			"failed",
		];

		for (const stage of visibleStages) {
			updateState.status = buildStatus({
				state: stage,
				latestVersion: "1.1.0",
			});

			expect(hasNewVersion.value).toBe(true);
		}
	});

	it("空闲、检查中或没有版本号时为 false", () => {
		updateState.status = buildStatus({
			state: "idle",
			latestVersion: "1.1.0",
		});

		expect(hasNewVersion.value).toBe(false);

		updateState.status = buildStatus({
			state: "checking",
		});

		expect(hasNewVersion.value).toBe(false);

		updateState.status = buildStatus({
			state: "available",
			latestVersion: "",
		});

		expect(hasNewVersion.value).toBe(false);
	});
});

describe("updateDownloadPercent", () => {
	it("总大小未知时为 0，下载完成时为 100", () => {
		updateState.status = buildStatus({
			downloadedBytes: 10,
			totalBytes: 0,
		});

		expect(updateDownloadPercent.value).toBe(0);

		updateState.status = buildStatus({
			downloadedBytes: 100,
			totalBytes: 100,
		});

		expect(updateDownloadPercent.value).toBe(100);
	});
});

describe("checkUpdateNow", () => {
	it("检查成功时写入返回的状态并恢复 isChecking", async () => {
		const status = buildStatus({
			state: "available",
			latestVersion: "1.1.0",
		});

		vi.spyOn(updateDataSource, "checkNow").mockResolvedValue(status);

		await checkUpdateNow();

		expect(updateState.status).toEqual(status);
		expect(updateState.isChecking).toBe(false);
	});

	it("检查失败时记录错误并重新读取状态", async () => {
		const failedStatus = buildStatus({
			errorMessage: "检查更新失败：网络不可用",
		});

		vi.spyOn(updateDataSource, "checkNow").mockRejectedValue(new Error("网络不可用"));
		vi.spyOn(updateDataSource, "getStatus").mockResolvedValue(failedStatus);

		await checkUpdateNow();

		expect(updateState.actionError).toBe("网络不可用");
		expect(updateState.status.errorMessage).toBe("检查更新失败：网络不可用");
		expect(updateState.isChecking).toBe(false);
	});

	it("检查进行中再次调用不会重复请求", async () => {
		let finishCheck: (status: UpdateStatusRespVO) => void = () => {};
		const checkSpy = vi.spyOn(updateDataSource, "checkNow").mockImplementation(() => {
			return new Promise((resolve) => {
				finishCheck = resolve;
			});
		});

		const firstCheck = checkUpdateNow();

		await checkUpdateNow();

		expect(checkSpy).toHaveBeenCalledTimes(1);
		expect(updateState.isChecking).toBe(true);

		finishCheck(buildStatus());
		await firstCheck;

		expect(updateState.isChecking).toBe(false);
	});
});

describe("startUpdateInstall", () => {
	it("调用后端开始下载并安装", async () => {
		const startSpy = vi.spyOn(updateDataSource, "startUpdate").mockResolvedValue();

		await startUpdateInstall();

		expect(startSpy).toHaveBeenCalledTimes(1);
		expect(updateState.actionError).toBe("");
	});

	it("后端拒绝时记录错误文案", async () => {
		vi.spyOn(updateDataSource, "startUpdate").mockRejectedValue(new Error("更新正在进行"));

		await startUpdateInstall();

		expect(updateState.actionError).toBe("更新正在进行");
	});
});

describe("changeAutoCheck", () => {
	it("立即反映开关并保存到后端", async () => {
		const setSpy = vi.spyOn(updateDataSource, "setAutoCheck").mockResolvedValue();

		await changeAutoCheck(false);

		expect(setSpy).toHaveBeenCalledWith(false);
		expect(updateState.status.isAutoCheckEnabled).toBe(false);
	});

	it("保存失败时记录错误并恢复为后端的实际值", async () => {
		vi.spyOn(updateDataSource, "setAutoCheck").mockRejectedValue(new Error("保存自动检查设置失败"));
		vi.spyOn(updateDataSource, "getStatus").mockResolvedValue(buildStatus({
			isAutoCheckEnabled: true,
		}));

		await changeAutoCheck(false);

		expect(updateState.actionError).toBe("保存自动检查设置失败");
		expect(updateState.status.isAutoCheckEnabled).toBe(true);
	});
});
