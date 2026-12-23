/**
 * 部署与权限界面状态的单元测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-09
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { buildPermissionStatus } from "../permissions";

import { deskSetupSource } from "@/services";
import {
	acknowledgeReauth,
	isHostReady,
	loadDeployStatus,
	openPermissionSettings,
	refreshPermissionStatus,
	runDeploy,
	setupState,
} from "@/store";

import type { DeployStatusRespVO } from "@/types";

const NOT_DEPLOYED_STATUS: DeployStatusRespVO = {
	state: "not-deployed",
	appVersion: "1.0.0",
	serviceVersion: "",
	message: "后台服务尚未部署",
};

const READY_STATUS: DeployStatusRespVO = {
	state: "ready",
	appVersion: "1.0.0",
	serviceVersion: "1.0.0",
	message: "后台服务运行正常",
};

beforeEach(() => {
	setupState.deployStatus = {
		...NOT_DEPLOYED_STATUS,
	};
	setupState.permissionStatus = buildPermissionStatus("missing", "missing");
	setupState.isDeploying = false;
	setupState.deployError = "";
	setupState.permissionError = "";
});

afterEach(() => {
	vi.restoreAllMocks();
});

describe("runDeploy", () => {
	it("部署成功后状态变为 ready 并结束加载", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockResolvedValue(READY_STATUS);

		await runDeploy();

		expect(setupState.deployStatus.state).toBe("ready");
		expect(setupState.isDeploying).toBe(false);
		expect(setupState.deployError).toBe("");
	});

	it("取消管理员授权时记录取消文案且状态不变", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockRejectedValue(new Error("已取消管理员授权"));

		await runDeploy();

		expect(setupState.deployError).toBe("已取消管理员授权");
		expect(setupState.deployStatus.state).toBe("not-deployed");
		expect(setupState.isDeploying).toBe(false);
	});

	it("重试成功后清除上一次的错误", async () => {
		const deploySpy = vi.spyOn(deskSetupSource, "deploy");
		deploySpy.mockRejectedValueOnce(new Error("已取消管理员授权"));
		deploySpy.mockResolvedValueOnce(READY_STATUS);

		await runDeploy();
		await runDeploy();

		expect(setupState.deployError).toBe("");
		expect(setupState.deployStatus.state).toBe("ready");
	});

	it("非 Error 类型的拒绝值也转成文案", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockRejectedValue("部署失败了");

		await runDeploy();

		expect(setupState.deployError).toBe("部署失败了");
	});

	it("部署进行中再次调用不会重复发起", async () => {
		let finishDeploy: (status: DeployStatusRespVO) => void = () => undefined;
		const deploySpy = vi.spyOn(deskSetupSource, "deploy").mockImplementation(() => {
			return new Promise<DeployStatusRespVO>((resolve) => {
				finishDeploy = resolve;
			});
		});

		const firstRun = runDeploy();

		expect(setupState.isDeploying).toBe(true);

		await runDeploy();
		finishDeploy(READY_STATUS);
		await firstRun;

		expect(deploySpy).toHaveBeenCalledTimes(1);
		expect(setupState.isDeploying).toBe(false);
	});

	it("后台未加载时保留状态并显示部署错误", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockResolvedValue({
			state: "stopped",
			appVersion: "1.0.0",
			serviceVersion: "1.0.0",
			message: "后台服务已部署但没有运行",
		});

		await runDeploy();

		expect(setupState.deployStatus.state).toBe("stopped");
		expect(setupState.deployError).toBe("后台服务已部署但没有运行");
		expect(setupState.isDeploying).toBe(false);
	});

	it("后端返回 bundle-not-installed 时保留后端文案", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockResolvedValue({
			state: "bundle-not-installed",
			appVersion: "1.0.0",
			serviceVersion: "",
			message: "请先把 DeskLink 拖进'应用程序'再打开",
		});

		await runDeploy();

		expect(setupState.deployStatus.state).toBe("bundle-not-installed");
		expect(setupState.deployStatus.message).toBe("请先把 DeskLink 拖进'应用程序'再打开");
		expect(setupState.deployError).toBe("");
	});
});

describe("loadDeployStatus", () => {
	it("读取成功后写入部署状态", async () => {
		vi.spyOn(deskSetupSource, "getDeployStatus").mockResolvedValue(READY_STATUS);

		await loadDeployStatus();

		expect(setupState.deployStatus.state).toBe("ready");
	});

	it("读取失败时记录错误并保留原状态", async () => {
		vi.spyOn(deskSetupSource, "getDeployStatus").mockRejectedValue(new Error("查询失败"));

		await loadDeployStatus();

		expect(setupState.deployError).toBe("查询失败");
		expect(setupState.deployStatus.state).toBe("not-deployed");
	});
});

describe("isHostReady", () => {
	it("两项都是 granted 时为 true", () => {
		setupState.permissionStatus = buildPermissionStatus("granted", "granted");

		expect(isHostReady.value).toBe(true);
	});

	it("两项都是 not-required 时为 true", () => {
		setupState.permissionStatus = buildPermissionStatus("not-required", "not-required");

		expect(isHostReady.value).toBe(true);
	});

	it("granted 与 not-required 混合时为 true", () => {
		setupState.permissionStatus = buildPermissionStatus("granted", "not-required");

		expect(isHostReady.value).toBe(true);
	});

	it("任意一项 missing 时为 false", () => {
		setupState.permissionStatus = buildPermissionStatus("granted", "missing");

		expect(isHostReady.value).toBe(false);

		setupState.permissionStatus = buildPermissionStatus("missing", "granted");

		expect(isHostReady.value).toBe(false);
	});
});

describe("权限相关动作", () => {
	it("refreshPermissionStatus 写入最新权限状态", async () => {
		vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus("granted", "granted"));

		await refreshPermissionStatus();

		expect(isHostReady.value).toBe(true);
	});

	it("refreshPermissionStatus 失败时保留原状态并记录错误", async () => {
		vi.spyOn(deskSetupSource, "getPermissionStatus").mockRejectedValue(new Error("检测失败"));

		await refreshPermissionStatus();

		expect(setupState.permissionError).toBe("检测失败");
		expect(setupState.permissionStatus.screenRecording.status).toBe("unknown");
	});

	it("openPermissionSettings 以权限类型调用数据源", async () => {
		const openSpy = vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);

		await openPermissionSettings("input");

		expect(openSpy).toHaveBeenCalledWith({
			kind: "input",
		});
	});

	it("openPermissionSettings 失败时记录错误", async () => {
		vi.spyOn(deskSetupSource, "openPermissionSettings").mockRejectedValue(new Error("无法打开系统设置"));

		await openPermissionSettings("screen-recording");

		expect(setupState.permissionError).toBe("无法打开系统设置");
	});

	it("acknowledgeReauth 无返回值，成功后重新检测并保持权限状态完整", async () => {
		setupState.permissionStatus = {
			...buildPermissionStatus("missing", "missing"),
			isReauthRequired: true,
		};
		const acknowledgeSpy = vi.spyOn(deskSetupSource, "acknowledgeReauth").mockResolvedValue(undefined);
		const getSpy = vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus("missing", "missing"));

		await acknowledgeReauth();

		expect(acknowledgeSpy).toHaveBeenCalledTimes(1);
		expect(getSpy).toHaveBeenCalledTimes(1);
		expect(setupState.permissionStatus.isReauthRequired).toBe(false);
		expect(setupState.permissionStatus.screenRecording.status).toBe("missing");
		expect(setupState.permissionStatus.screenRecording.settingsEntryName).toBe("Sunshine");
	});

	it("acknowledgeReauth 失败时保留重新授权标记并记录错误", async () => {
		setupState.permissionStatus = {
			...buildPermissionStatus("missing", "missing"),
			isReauthRequired: true,
		};
		vi.spyOn(deskSetupSource, "acknowledgeReauth").mockRejectedValue(new Error("确认失败"));
		const getSpy = vi.spyOn(deskSetupSource, "getPermissionStatus");

		await acknowledgeReauth();

		expect(getSpy).not.toHaveBeenCalled();
		expect(setupState.permissionError).toBe("确认失败");
		expect(setupState.permissionStatus.isReauthRequired).toBe(true);
	});

	it("权限动作成功后清除上一次的权限错误", async () => {
		setupState.permissionError = "检测失败";
		vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus("granted", "missing"));

		await refreshPermissionStatus();

		expect(setupState.permissionError).toBe("");

		setupState.permissionError = "无法打开系统设置";
		vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);

		await openPermissionSettings("screen-recording");

		expect(setupState.permissionError).toBe("");
	});
});
