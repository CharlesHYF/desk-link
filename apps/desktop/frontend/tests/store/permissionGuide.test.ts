/**
 * 被控权限引导状态的单元测试：打开开关的分支、轮询与焦点检测、自动允许与暂不授权
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { toast } from "@/components";
import { PERMISSION_POLL_MS } from "@/constants";
import {
	closePermissionGuide,
	deskStatus,
	openPermissionGuide,
	permissionGuideState,
	prototypeState,
	requestRemoteControlAllowed,
	setupState,
} from "@/store";

import type { PermissionState, PermissionStatusRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	getPermissionStatus: vi.fn(),
	setRemoteControlAllowed: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskSetupSource: {
		getPermissionStatus: fakeSource.getPermissionStatus,
	},
	deskDataSource: {
		setRemoteControlAllowed: fakeSource.setRemoteControlAllowed,
	},
	connectCodeDataSource: {},
	connectionRecordDataSource: {},
	installerDataSource: {},
	settingsDataSource: {},
	updateDataSource: {},
	qualityDataSource: {},
}));

/**
 * 组装测试用的权限状态
 * @param screenRecording 屏幕录制状态
 * @param accessibility 辅助功能状态
 */
function buildPermissionStatus(screenRecording: PermissionState, accessibility: PermissionState): PermissionStatusRespVO {
	return {
		screenRecording,
		accessibility,
		isReauthRequired: false,
		settingsEntryName: "DeskLink",
	};
}

beforeEach(() => {
	vi.useFakeTimers();
	fakeSource.getPermissionStatus.mockReset().mockResolvedValue(buildPermissionStatus("missing", "missing"));
	fakeSource.setRemoteControlAllowed.mockReset().mockResolvedValue(undefined);
	setupState.permissionStatus = buildPermissionStatus("missing", "missing");
	prototypeState.isAllowRemote = false;
	deskStatus.isRemoteControlAllowed = false;
	closePermissionGuide();
	permissionGuideState.resetNonce = 0;
});

afterEach(() => {
	closePermissionGuide();
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("requestRemoteControlAllowed 关闭开关", () => {
	it("直接调用 setRemoteControlAllowed(false) 并提示已关闭，不检测权限", async () => {
		const infoSpy = vi.spyOn(toast, "info");

		await requestRemoteControlAllowed(false);

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: false,
		});
		expect(fakeSource.getPermissionStatus).not.toHaveBeenCalled();
		expect(infoSpy).toHaveBeenCalledWith("已关闭被控，其他设备将无法连接本机");
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("关闭失败时提示失败原因", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.setRemoteControlAllowed.mockRejectedValue(new Error("后台不可用"));

		await requestRemoteControlAllowed(false);

		expect(errorSpy).toHaveBeenCalledWith("设置失败：后台不可用");
	});
});

describe("requestRemoteControlAllowed 打开开关", () => {
	it("两项权限已授权时先检测再直接打开并提示已允许", async () => {
		const successSpy = vi.spyOn(toast, "success");

		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));

		await requestRemoteControlAllowed(true);

		expect(fakeSource.getPermissionStatus).toHaveBeenCalledTimes(1);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(successSpy).toHaveBeenCalledWith("已允许本机被远程控制");
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("权限为不需要时同样直接打开", async () => {
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("not-required", "not-required"));

		await requestRemoteControlAllowed(true);

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("缺少权限时不调用后台，开关保持关闭，打开引导并记录待允许", async () => {
		const successSpy = vi.spyOn(toast, "success");

		await requestRemoteControlAllowed(true);

		expect(fakeSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(successSpy).not.toHaveBeenCalled();
		expect(prototypeState.isAllowRemote).toBe(false);
		expect(permissionGuideState.isOpen).toBe(true);
		expect(permissionGuideState.pendingAllow).toBe(true);
		expect(permissionGuideState.resetNonce).toBe(1);
	});

	it("只授权了一项时仍打开引导", async () => {
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "missing"));

		await requestRemoteControlAllowed(true);

		expect(permissionGuideState.isOpen).toBe(true);
		expect(fakeSource.setRemoteControlAllowed).not.toHaveBeenCalled();
	});

	it("直接打开失败时提示失败原因，不打开引导", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		fakeSource.setRemoteControlAllowed.mockRejectedValue(new Error("后台不可用"));

		await requestRemoteControlAllowed(true);

		expect(errorSpy).toHaveBeenCalledWith("设置失败：后台不可用");
		expect(permissionGuideState.isOpen).toBe(false);
	});
});

describe("引导打开期间", () => {
	it("按固定间隔轮询，两项通过后自动允许并关闭", async () => {
		const successSpy = vi.spyOn(toast, "success");

		await requestRemoteControlAllowed(true);

		const callsAfterOpen = fakeSource.getPermissionStatus.mock.calls.length;

		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS);

		expect(fakeSource.getPermissionStatus.mock.calls.length).toBe(callsAfterOpen + 1);
		expect(permissionGuideState.isOpen).toBe(true);

		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS);

		expect(successSpy).toHaveBeenCalledWith("可以被远程控制了");
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(permissionGuideState.isOpen).toBe(false);
		expect(permissionGuideState.pendingAllow).toBe(false);
	});

	it("窗口获得焦点时立即检测", async () => {
		await requestRemoteControlAllowed(true);

		const callsAfterOpen = fakeSource.getPermissionStatus.mock.calls.length;

		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		window.dispatchEvent(new Event("focus"));
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.getPermissionStatus.mock.calls.length).toBe(callsAfterOpen + 1);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("自动允许失败时提示失败原因并关闭引导", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		await requestRemoteControlAllowed(true);

		fakeSource.setRemoteControlAllowed.mockRejectedValue(new Error("后台不可用"));
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS);

		expect(errorSpy).toHaveBeenCalledWith("设置失败：后台不可用");
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("只打开引导时授权完成后只提示，不修改被控开关", async () => {
		const successSpy = vi.spyOn(toast, "success");

		openPermissionGuide();
		await vi.advanceTimersByTimeAsync(0);

		expect(permissionGuideState.isOpen).toBe(true);
		expect(permissionGuideState.pendingAllow).toBe(false);

		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS);

		expect(successSpy).toHaveBeenCalledWith("可以被远程控制了");
		expect(fakeSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("打开引导时立即检测一次，权限已通过则直接关闭", async () => {
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));

		openPermissionGuide();
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.getPermissionStatus).toHaveBeenCalledTimes(1);
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("暂不授权后停止轮询与焦点检测，不再允许被控", async () => {
		await requestRemoteControlAllowed(true);

		closePermissionGuide();

		const callsAfterClose = fakeSource.getPermissionStatus.mock.calls.length;

		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		window.dispatchEvent(new Event("focus"));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS * 2);

		expect(permissionGuideState.isOpen).toBe(false);
		expect(permissionGuideState.pendingAllow).toBe(false);
		expect(fakeSource.getPermissionStatus.mock.calls.length).toBe(callsAfterClose);
		expect(fakeSource.setRemoteControlAllowed).not.toHaveBeenCalled();
	});

	it("上一次检测未返回时不叠加新的检测", async () => {
		await requestRemoteControlAllowed(true);

		const callsAfterOpen = fakeSource.getPermissionStatus.mock.calls.length;

		fakeSource.getPermissionStatus.mockImplementation(() => new Promise(() => undefined));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS * 3);

		expect(fakeSource.getPermissionStatus.mock.calls.length).toBe(callsAfterOpen + 1);
	});
});
