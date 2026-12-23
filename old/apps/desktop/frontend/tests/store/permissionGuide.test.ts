/**
 * 被控权限引导状态的单元测试：打开开关的分支、轮询与焦点检测、自动允许与暂不授权
 * 创建日期：2026-12-08
 * 修改日期：2026-12-10
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { buildPermissionStatus } from "../permissions";

import { toast } from "@/components";
import { PERMISSION_POLL_MS } from "@/constants";
import {
	closePermissionGuide,
	deskStatus,
	openPermissionGuide,
	openPermissionSettings,
	permissionGuideState,
	prototypeState,
	requestRemoteControlAllowed,
	setupState,
} from "@/store";


const fakeSource = vi.hoisted(() => ({
	getPermissionStatus: vi.fn(),
	setRemoteControlAllowed: vi.fn(),
	openPermissionSettings: vi.fn(),
	updatePermissionCheck: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskSetupSource: {
		getPermissionStatus: fakeSource.getPermissionStatus,
		openPermissionSettings: fakeSource.openPermissionSettings,
		updatePermissionCheck: fakeSource.updatePermissionCheck,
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

beforeEach(() => {
	vi.useFakeTimers();
	fakeSource.getPermissionStatus.mockReset().mockResolvedValue(buildPermissionStatus("missing", "missing"));
	fakeSource.setRemoteControlAllowed.mockReset().mockResolvedValue(undefined);
	fakeSource.openPermissionSettings.mockReset().mockResolvedValue(undefined);
	fakeSource.updatePermissionCheck.mockReset().mockResolvedValue(undefined);
	setupState.isAwaitingPermissionGrant = false;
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

	it("去系统设置授权后回到窗口时重启 Sunshine 复查，新进程读到授权后自动允许", async () => {
		await requestRemoteControlAllowed(true);
		await openPermissionSettings("screen-recording");

		fakeSource.updatePermissionCheck.mockImplementation(async () => {
			fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		});
		window.dispatchEvent(new Event("focus"));
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.updatePermissionCheck).toHaveBeenCalledWith({
			action: "restart",
		});
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("没有去系统设置时窗口获得焦点不重启 Sunshine", async () => {
		await requestRemoteControlAllowed(true);

		window.dispatchEvent(new Event("focus"));
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.updatePermissionCheck).not.toHaveBeenCalled();
	});

	it("每次去系统设置后只在回到窗口时重启一次", async () => {
		await requestRemoteControlAllowed(true);
		await openPermissionSettings("input");

		window.dispatchEvent(new Event("focus"));
		document.dispatchEvent(new Event("visibilitychange"));
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.updatePermissionCheck).toHaveBeenCalledTimes(1);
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

		let resolvePermission!: (permission: ReturnType<typeof buildPermissionStatus>) => void;
		fakeSource.getPermissionStatus.mockReturnValueOnce(new Promise((resolve) => {
			resolvePermission = resolve;
		}));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS * 3);

		expect(fakeSource.getPermissionStatus.mock.calls.length).toBe(callsAfterOpen + 1);
		resolvePermission(buildPermissionStatus("missing", "missing"));
		await vi.advanceTimersByTimeAsync(0);
	});
});

describe("连续操作的被控开关", () => {
	it("关闭意图使仍在等待的打开检测失效", async () => {
		let resolvePermission!: (permission: ReturnType<typeof buildPermissionStatus>) => void;
		fakeSource.getPermissionStatus.mockReturnValueOnce(new Promise((resolve) => {
			resolvePermission = resolve;
		}));

		const opening = requestRemoteControlAllowed(true);
		await requestRemoteControlAllowed(false);
		resolvePermission(buildPermissionStatus("granted", "granted"));
		await opening;

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenLastCalledWith({
			isAllowed: false,
		});
		expect(permissionGuideState.pendingAllow).toBe(false);
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("关闭在先前已提交的开启保存后生效", async () => {
		let resolveOpening!: () => void;
		let isSavedAllowed = false;
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		fakeSource.setRemoteControlAllowed
			.mockImplementationOnce(async () => {
				await new Promise<void>((resolve) => {
					resolveOpening = resolve;
				});

				isSavedAllowed = true;
			})
			.mockImplementationOnce(async () => {
				isSavedAllowed = false;
			});

		const opening = requestRemoteControlAllowed(true);
		await vi.advanceTimersByTimeAsync(0);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		const closing = requestRemoteControlAllowed(false);
		await vi.advanceTimersByTimeAsync(0);
		resolveOpening();
		await Promise.all([
			opening,

			closing,
		]);

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenNthCalledWith(1, {
			isAllowed: true,
		});
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenNthCalledWith(2, {
			isAllowed: false,
		});
		expect(isSavedAllowed).toBe(false);
		expect(deskStatus.isRemoteControlAllowed).toBe(false);
	});

	it("手动打开权限引导仍保留待保存的关闭请求", async () => {
		let resolveOpening!: () => void;
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		fakeSource.setRemoteControlAllowed.mockReturnValueOnce(new Promise<void>((resolve) => {
			resolveOpening = resolve;
		}));

		const opening = requestRemoteControlAllowed(true);
		await vi.advanceTimersByTimeAsync(0);
		const closing = requestRemoteControlAllowed(false);
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("missing", "missing"));
		openPermissionGuide();
		await vi.advanceTimersByTimeAsync(0);
		resolveOpening();
		await Promise.all([
			opening,

			closing,
		]);

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(2);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenLastCalledWith({
			isAllowed: false,
		});
		expect(deskStatus.isRemoteControlAllowed).toBe(false);
		expect(permissionGuideState.isOpen).toBe(true);
	});

	it("已关闭的引导不会被延迟返回的缺失状态重新打开", async () => {
		let resolvePermission!: (permission: ReturnType<typeof buildPermissionStatus>) => void;
		fakeSource.getPermissionStatus.mockReturnValueOnce(new Promise((resolve) => {
			resolvePermission = resolve;
		}));

		const opening = requestRemoteControlAllowed(true);
		await requestRemoteControlAllowed(false);
		resolvePermission(buildPermissionStatus("missing", "missing"));
		await opening;

		expect(permissionGuideState.pendingAllow).toBe(false);
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("关闭使旧引导轮询失效，重新打开以新查询为准", async () => {
		let resolvePreviousCheck!: (permission: ReturnType<typeof buildPermissionStatus>) => void;
		await requestRemoteControlAllowed(true);
		fakeSource.getPermissionStatus.mockReturnValueOnce(new Promise((resolve) => {
			resolvePreviousCheck = resolve;
		}));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS);
		await requestRemoteControlAllowed(false);
		expect(permissionGuideState.isOpen).toBe(false);
		await requestRemoteControlAllowed(true);
		resolvePreviousCheck(buildPermissionStatus("granted", "granted"));
		await vi.advanceTimersByTimeAsync(0);

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(permissionGuideState.pendingAllow).toBe(true);
		expect(permissionGuideState.isOpen).toBe(true);
	});
});
