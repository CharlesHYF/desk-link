/**
 * 部署数据源选择与 Wails 绑定调用的单元测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-09
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { buildPermissionStatus } from "../permissions";

import { createMockDeskSetupSource, mockDeskSetupSource } from "@/services/modules/mock";
import { wailsDeskSetupSource } from "@/services/modules/wails";

const mocks = vi.hoisted(() => ({
	callByName: vi.fn(),
	onEvent: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByName: mocks.callByName,
	},
	Events: {
		On: mocks.onEvent,
	},
}));

const BINDING_PREFIX = "github.com/CharlesHYF/desk-link/apps/desktop/internal/setup.Service";

const READY_RESPONSE = {
	state: "ready",
	appVersion: "1.0.0",
	serviceVersion: "1.0.0",
	message: "后台服务运行正常",
};

beforeEach(() => {
	mocks.callByName.mockReset();
	mocks.onEvent.mockReset();
	vi.resetModules();
});

afterEach(() => {
	Reflect.deleteProperty(window, "_wails");
});

describe("deskSetupSource 选择", () => {
	it("存在 window._wails 时使用 Wails 实现", async () => {
		Reflect.set(window, "_wails", {});
		mocks.callByName.mockResolvedValue(READY_RESPONSE);

		const { deskSetupSource } = await import("@/services");
		const status = await deskSetupSource.getDeployStatus();

		expect(status).toEqual(READY_RESPONSE);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetDeployStatus`);
	});

	it("没有 window._wails 时使用模拟实现且不调用 Wails", async () => {
		const { deskSetupSource } = await import("@/services");
		const status = await deskSetupSource.getDeployStatus();

		expect(status.state).toBe("unsupported");
		expect(mocks.callByName).not.toHaveBeenCalled();
	});

	it("模块加载后才注入 window._wails 时仍选择 Wails 实现", async () => {
		mocks.callByName.mockResolvedValue(READY_RESPONSE);

		const { deskSetupSource } = await import("@/services");

		Reflect.set(window, "_wails", {});

		const status = await deskSetupSource.getDeployStatus();

		expect(status).toEqual(READY_RESPONSE);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetDeployStatus`);
	});

	it("存在 WebView 消息通道但尚无 window._wails 时选择 Wails 实现", async () => {
		Reflect.set(window, "webkit", {
			messageHandlers: {
				external: {},
			},
		});
		mocks.callByName.mockResolvedValue(READY_RESPONSE);

		try {
			const { deskSetupSource } = await import("@/services");
			const status = await deskSetupSource.getDeployStatus();

			expect(status).toEqual(READY_RESPONSE);
		} finally {
			Reflect.deleteProperty(window, "webkit");
		}
	});

	it("模拟实现下 openPermissionSettings 与 acknowledgeReauth 可正常调用", async () => {
		const { deskSetupSource } = await import("@/services");

		await deskSetupSource.openPermissionSettings({
			kind: "screen-recording",
		});
		await deskSetupSource.acknowledgeReauth();
		const status = await deskSetupSource.getPermissionStatus();

		expect(status.isReauthRequired).toBe(false);
		expect(mocks.callByName).not.toHaveBeenCalled();
	});
});

describe("wailsDeskSetupSource", () => {
	it("订阅后补读当前恢复错误，收到状态更新后清除", async () => {
		const unsubscribe = vi.fn();
		const handler = vi.fn();
		mocks.onEvent.mockReturnValue(unsubscribe);
		mocks.callByName.mockResolvedValueOnce({
			message: "系统拒绝后台激活",
		}).mockResolvedValueOnce({
			message: "",
		});
		const stop = wailsDeskSetupSource.watchRuntimeRecovery(handler);

		try {
			await vi.waitFor(() => expect(handler).toHaveBeenCalledWith({
				message: "系统拒绝后台激活",
			}));
			expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetRuntimeRecoveryStatus`);
			const [eventName, refresh] = mocks.onEvent.mock.calls[0];
			expect(eventName).toBe("setup:runtime-recovery-changed");

			refresh();
			await vi.waitFor(() => expect(handler).toHaveBeenLastCalledWith({
				message: "",
			}));
		} finally {
			stop();
		}

		expect(unsubscribe).toHaveBeenCalledOnce();
	});

	it("getDeployStatus 调用 GetDeployStatus 绑定且不带参数", async () => {
		mocks.callByName.mockResolvedValue({
			state: "outdated",
			appVersion: "1.1.0",
			serviceVersion: "1.0.0",
			message: "后台服务需要更新",
		});

		const status = await wailsDeskSetupSource.getDeployStatus();

		expect(status.state).toBe("outdated");
		expect(status.serviceVersion).toBe("1.0.0");
		expect(mocks.callByName).toHaveBeenCalledTimes(1);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetDeployStatus`);
	});

	it("deploy 调用 Deploy 绑定", async () => {
		mocks.callByName.mockResolvedValue(READY_RESPONSE);

		const status = await wailsDeskSetupSource.deploy();

		expect(status.state).toBe("ready");
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.Deploy`);
	});

	it("getPermissionStatus 调用 GetPermissionStatus 绑定", async () => {
		mocks.callByName.mockResolvedValue(buildPermissionStatus("granted", "missing"));

		const status = await wailsDeskSetupSource.getPermissionStatus();

		expect(status.input.status).toBe("missing");
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetPermissionStatus`);
	});

	it("openPermissionSettings 把请求对象传给 OpenPermissionSettings 绑定", async () => {
		mocks.callByName.mockResolvedValue(undefined);

		await wailsDeskSetupSource.openPermissionSettings({
			kind: "screen-recording",
		});

		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.OpenPermissionSettings`, {
			kind: "screen-recording",
		});
	});

	it("acknowledgeReauth 调用 AcknowledgeReauth 绑定，绑定无返回值时不返回内容", async () => {
		mocks.callByName.mockResolvedValue(undefined);

		const result = await wailsDeskSetupSource.acknowledgeReauth();

		expect(result).toBeUndefined();
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.AcknowledgeReauth`);
	});

	it("绑定调用失败时把错误原样抛给调用方", async () => {
		mocks.callByName.mockRejectedValue(new Error("已取消管理员授权"));

		await expect(wailsDeskSetupSource.deploy()).rejects.toThrow("已取消管理员授权");
	});
});

describe("mockDeskSetupSource", () => {
	it("默认是 unsupported 且两项权限无需授权", async () => {
		const deployStatus = await mockDeskSetupSource.getDeployStatus();
		const permissionStatus = await mockDeskSetupSource.getPermissionStatus();

		expect(deployStatus.state).toBe("unsupported");
		expect(permissionStatus.screenRecording.status).toBe("not-required");
		expect(permissionStatus.input.status).toBe("not-required");
	});
});

describe("createMockDeskSetupSource", () => {
	it("部署成功后状态从 not-deployed 变为 ready", async () => {
		const source = createMockDeskSetupSource({
			deployState: "not-deployed",
			permissions: {
				screenRecording: "missing",
				input: "missing",
				isReauthRequired: false,
			},
			isDeployCanceled: false,
		});

		expect((await source.getDeployStatus()).state).toBe("not-deployed");
		expect((await source.deploy()).state).toBe("ready");
		expect((await source.getDeployStatus()).state).toBe("ready");
	});

	it("模拟取消授权时部署抛出已取消管理员授权", async () => {
		const source = createMockDeskSetupSource({
			deployState: "not-deployed",
			permissions: {
				screenRecording: "missing",
				input: "missing",
				isReauthRequired: false,
			},
			isDeployCanceled: true,
		});

		await expect(source.deploy()).rejects.toThrow("已取消管理员授权");
		expect((await source.getDeployStatus()).state).toBe("not-deployed");
	});

	it("bundle-not-installed 部署后状态不变", async () => {
		const source = createMockDeskSetupSource({
			deployState: "bundle-not-installed",
			permissions: {
				screenRecording: "missing",
				input: "missing",
				isReauthRequired: false,
			},
			isDeployCanceled: false,
		});

		expect((await source.deploy()).state).toBe("bundle-not-installed");
	});

	it("打开系统设置后对应权限从 missing 变为 granted，另一项不变", async () => {
		const source = createMockDeskSetupSource({
			deployState: "ready",
			permissions: {
				screenRecording: "missing",
				input: "missing",
				isReauthRequired: false,
			},
			isDeployCanceled: false,
		});

		await source.openPermissionSettings({
			kind: "screen-recording",
		});

		const status = await source.getPermissionStatus();

		expect(status.screenRecording.status).toBe("granted");
		expect(status.input.status).toBe("missing");
	});

	it("确认重新授权后 isReauthRequired 变为 false", async () => {
		const source = createMockDeskSetupSource({
			deployState: "ready",
			permissions: {
				screenRecording: "missing",
				input: "missing",
				isReauthRequired: true,
			},
			isDeployCanceled: false,
		});

		expect((await source.getPermissionStatus()).isReauthRequired).toBe(true);
		await source.acknowledgeReauth();

		expect((await source.getPermissionStatus()).isReauthRequired).toBe(false);
	});
});
