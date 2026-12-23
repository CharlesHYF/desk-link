/**
 * 连接进度遮罩的单元测试：四步进度、失败原因与重试、取消与关闭、成功跳转串流页
 * 创建日期：2026-12-06
 * 修改日期：2026-12-11
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import { cancelConnect, deskData, deskStatus, prototypeState, retryConnect } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import ConnectOverlay from "@/views/Devices/components/ConnectOverlay/index.vue";
import DevicesView from "@/views/Devices/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { ConnectStage, DeskDevice } from "@/types";

vi.mock("@/store", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/store")>();

	return {
		...actual,
		startDevicePolling: vi.fn(),
		stopDevicePolling: vi.fn(),
		connectDevice: vi.fn().mockResolvedValue(undefined),
		retryConnect: vi.fn().mockResolvedValue(undefined),
		cancelConnect: vi.fn().mockResolvedValue(undefined),
	};
});

const STAGE_KEYS: ConnectStage[] = [
	"network",
	"identity",
	"pairing",
	"streaming",
];

const STAGE_TITLES = [
	"检查网络",
	"验证身份",
	"配对",
	"启动画面",
];

let wrapper: VueWrapper | null = null;

/**
 * 组装测试用中继设备
 */
function buildDevice(): DeskDevice {
	return buildDeskDevice({
		deviceId: "home-nuc",
		name: "家里 NUC",
		dnsName: "home-nuc.tail.example.com",
		regionName: "香港",
		kind: "relay",
		latencyMs: 86,
	});
}

/**
 * 设置连接状态，与 store 处理连接结束事件一致，先写原因再写状态
 */
function setConnect(stage: ConnectStage, status: "idle" | "running" | "failed" | "success", reason = "", message = ""): void {
	deskStatus.connect.deviceId = "home-nuc";
	deskStatus.connect.stage = stage;
	deskStatus.connect.reason = reason;
	deskStatus.connect.message = message;
	deskStatus.connect.status = status;
}

/**
 * 读取四个步骤的状态类名
 */
function readStageStates(overlay: VueWrapper): string[] {
	const states: string[] = [];

	for (const stageKey of STAGE_KEYS) {
		const stageElement = overlay.find(`[data-stage="${stageKey}"]`);
		const stateClass = stageElement.classes().find((className) => className.startsWith("is-"));

		states.push(stateClass ?? "");
	}

	return states;
}

/**
 * 挂载连接遮罩
 */
function mountOverlay(device: DeskDevice | null = buildDevice()): VueWrapper {
	wrapper = mount(ConnectOverlay, {
		props: {
			device,
		},
		global: {
			plugins: [
				ChUI,
			],
			stubs: {
				teleport: true,
			},
		},
	});

	return wrapper;
}

beforeEach(() => {
	setConnect("network", "running");
});

describe("ConnectOverlay 遮住整个窗口", () => {
	it("遮罩挂到 body 上，侧边栏也被遮住，连接中不能切换页面", () => {
		wrapper = mount(ConnectOverlay, {
			props: {
				device: buildDevice(),
			},
			global: {
				plugins: [
					ChUI,
				],
			},
			attachTo: document.body,
		});

		const overlayElement = document.body.querySelector("[data-testid=\"connect-overlay\"]");
		const mountRoot = document.body.querySelector("[data-v-app]");

		expect(overlayElement).not.toBeNull();
		expect(mountRoot?.contains(overlayElement)).toBe(false);
	});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.mocked(retryConnect).mockClear();
	vi.mocked(cancelConnect).mockClear();
	setConnect("network", "idle");
});

describe("连接进度四步", () => {
	it("按检查网络、验证身份、配对、启动画面顺序显示四步", () => {
		const overlay = mountOverlay();
		const titles: string[] = [];

		for (const titleElement of overlay.findAll(".connect__stage-title")) {
			titles.push(titleElement.text());
		}

		expect(titles).toEqual(STAGE_TITLES);
	});

	it("步骤随后台推送的阶段推进", async () => {
		const overlay = mountOverlay();

		expect(readStageStates(overlay)).toEqual(["is-active", "is-pending", "is-pending", "is-pending"]);

		setConnect("identity", "running");
		await overlay.vm.$nextTick();
		expect(readStageStates(overlay)).toEqual(["is-done", "is-active", "is-pending", "is-pending"]);

		setConnect("pairing", "running");
		await overlay.vm.$nextTick();
		expect(readStageStates(overlay)).toEqual(["is-done", "is-done", "is-active", "is-pending"]);

		setConnect("streaming", "running");
		await overlay.vm.$nextTick();
		expect(readStageStates(overlay)).toEqual(["is-done", "is-done", "is-done", "is-active"]);
	});

	it("网络步骤完成后显示直连或中继文案", async () => {
		const overlay = mountOverlay();

		setConnect("identity", "running");
		await overlay.vm.$nextTick();

		expect(overlay.find("[data-stage=\"network\"]").text()).toContain("中继·香港 86 ms");
	});

	it("没有设备时不渲染遮罩", () => {
		const overlay = mountOverlay(null);

		expect(overlay.find("[data-testid=\"connect-overlay\"]").exists()).toBe(false);
	});
});

describe("连接失败", () => {
	it("在失败步骤标红并显示后台原因，其余步骤保持原状", async () => {
		const overlay = mountOverlay();

		setConnect("pairing", "failed", "pair-timeout", "自动配对超时，请重试；多次失败可导出诊断信息");
		await overlay.vm.$nextTick();

		expect(readStageStates(overlay)).toEqual(["is-done", "is-done", "is-failed", "is-pending"]);
		expect(overlay.find("[data-testid=\"connect-failure\"]").classes()).toContain("is-open");
		expect(overlay.find("[data-testid=\"connect-failure\"]").text()).toContain("自动配对超时，请重试；多次失败可导出诊断信息");
		expect(overlay.find("[data-action=\"cancel-connect\"]").text()).toBe("关闭");
	});

	it("后台没有给出原因时显示失败步骤的默认文案", async () => {
		const overlay = mountOverlay();

		setConnect("identity", "failed", "unknown", "");
		await overlay.vm.$nextTick();

		expect(overlay.find("[data-testid=\"connect-failure\"]").text()).toContain("身份验证失败");
	});

	it("后台没有给出原因时按失败步骤显示各自的默认文案", async () => {
		const expectedTexts: Record<string, string> = {
			network: "无法与对方建立网络连接，对方可能已离线或网络受限",
			identity: "身份验证失败，请确认两台设备登录了同一个 Tailscale 账号",
			pairing: "配对被拒绝，对方可能关闭了'允许本机被远程控制'",
			streaming: "串流服务没有响应，可在对方电脑上重启 DeskLink",
		};

		for (const stageKey of STAGE_KEYS) {
			setConnect(stageKey, "running");

			const overlay = mountOverlay();

			setConnect(stageKey, "failed", "unknown", "");
			await overlay.vm.$nextTick();

			expect(overlay.find("[data-testid=\"connect-failure\"]").text()).toContain(expectedTexts[stageKey]);
			expect(overlay.find(`[data-stage="${stageKey}"]`).classes()).toContain("is-failed");

			overlay.unmount();
			wrapper = null;
		}
	});

	it("没有设备时失败状态不展开提示", async () => {
		const overlay = mountOverlay(null);

		setConnect("pairing", "failed", "pair-timeout", "自动配对超时");
		await overlay.vm.$nextTick();

		expect(overlay.find("[data-testid=\"connect-overlay\"]").exists()).toBe(false);
		expect(overlay.emitted("close")).toBeUndefined();
	});

	it("原因在失败状态之后才写入时同步更新提示", async () => {
		const overlay = mountOverlay();

		deskStatus.connect.status = "failed";
		await overlay.vm.$nextTick();
		deskStatus.connect.message = "连接服务启动失败";
		await overlay.vm.$nextTick();

		expect(overlay.find("[data-testid=\"connect-failure\"]").text()).toContain("连接服务启动失败");
	});

	it("点击重试调用 retryConnect", async () => {
		const overlay = mountOverlay();

		setConnect("network", "failed", "offline", "家里 NUC 已离线");
		await overlay.vm.$nextTick();
		await overlay.find("[data-action=\"retry-connect\"]").trigger("click");

		expect(retryConnect).toHaveBeenCalledTimes(1);
	});

	it("重试开始后收起失败提示并从该步骤重新进行", async () => {
		const overlay = mountOverlay();

		setConnect("network", "failed", "offline", "家里 NUC 已离线");
		await overlay.vm.$nextTick();
		setConnect("network", "running");
		await overlay.vm.$nextTick();

		expect(overlay.find("[data-testid=\"connect-failure\"]").classes()).not.toContain("is-open");
		expect(readStageStates(overlay)).toEqual(["is-active", "is-pending", "is-pending", "is-pending"]);
		expect(overlay.find("[data-action=\"retry-connect\"]").exists()).toBe(false);
	});

	it("失败时点击关闭只关闭遮罩，不调用 cancelConnect", async () => {
		const overlay = mountOverlay();

		setConnect("pairing", "failed", "pair-timeout", "自动配对超时");
		await overlay.vm.$nextTick();
		await overlay.find("[data-action=\"cancel-connect\"]").trigger("click");
		await flushPromises();

		expect(cancelConnect).not.toHaveBeenCalled();
		expect(overlay.emitted("close")?.length).toBe(1);
	});
});

describe("取消连接", () => {
	it("进行中点击取消调用 cancelConnect 并关闭遮罩", async () => {
		const overlay = mountOverlay();

		expect(overlay.find("[data-action=\"cancel-connect\"]").text()).toBe("取消");

		await overlay.find("[data-action=\"cancel-connect\"]").trigger("click");
		await flushPromises();

		expect(cancelConnect).toHaveBeenCalledTimes(1);
		expect(overlay.emitted("close")?.length).toBe(1);
	});

	it("取消请求失败时仍关闭遮罩", async () => {
		vi.mocked(cancelConnect).mockRejectedValueOnce(new Error("服务未响应"));

		const overlay = mountOverlay();

		await overlay.find("[data-action=\"cancel-connect\"]").trigger("click");
		await flushPromises();

		expect(overlay.emitted("close")?.length).toBe(1);
	});

	it("后台推送 cancelled 时直接关闭且不显示失败", async () => {
		const overlay = mountOverlay();

		setConnect("identity", "idle", "cancelled", "");
		await overlay.vm.$nextTick();

		expect(overlay.emitted("close")?.length).toBe(1);
		expect(overlay.find("[data-testid=\"connect-failure\"]").classes()).not.toContain("is-open");
		expect(overlay.find("[data-testid=\"connect-failure\"]").text()).not.toContain("已取消");
		expect(readStageStates(overlay)).not.toContain("is-failed");
	});
});

describe("非取消的空闲状态", () => {
	it("状态回到 idle 但原因不是 cancelled 时保持打开", async () => {
		const overlay = mountOverlay();

		setConnect("identity", "idle", "offline", "");
		await overlay.vm.$nextTick();

		expect(overlay.emitted("close")).toBeUndefined();
		expect(overlay.emitted("connected")).toBeUndefined();
		expect(overlay.find("[data-testid=\"connect-failure\"]").classes()).not.toContain("is-open");
	});

	it("没有设备时收到 cancelled 不发出关闭事件", async () => {
		const overlay = mountOverlay(null);

		setConnect("identity", "idle", "cancelled", "");
		await overlay.vm.$nextTick();

		expect(overlay.emitted("close")).toBeUndefined();
	});
});

describe("连接成功", () => {
	beforeEach(() => {
		prototypeState.isSignedIn = true;
		prototypeState.streamLinkMode = "direct";
		deskData.devices = [
			buildDevice(),
		];
		deskStatus.isDevicesLoaded = true;
	});

	afterEach(() => {
		prototypeState.isSignedIn = false;
		deskData.devices = [];
		deskStatus.isDevicesLoaded = false;
	});

	it("遮罩在连接成功时通知页面", async () => {
		const device = buildDevice();
		const overlay = mountOverlay(device);

		setConnect("streaming", "success");
		await overlay.vm.$nextTick();

		expect(readStageStates(overlay)).toEqual(["is-done", "is-done", "is-done", "is-done"]);
		expect(overlay.emitted("connected")?.length).toBe(1);
		expect(overlay.emitted("connected")?.[0]).toEqual([device]);
	});

	it("没有设备时连接成功不通知页面", async () => {
		const overlay = mountOverlay(null);

		setConnect("streaming", "success");
		await overlay.vm.$nextTick();

		expect(overlay.emitted("connected")).toBeUndefined();
	});

	it("设备页在连接成功后跳转 /stream/:deviceId 并设置串流链路模式", async () => {
		const router = createRouter({
			history: createMemoryHistory(),
			routes: [
				{
					path: "/devices",
					component: DevicesView,
				},

				{
					path: "/onboarding",
					component: {
						template: "<div></div>",
					},
				},

				{
					path: "/stream/:deviceId",
					component: {
						template: "<div></div>",
					},
				},
			],
		});

		await router.push("/devices");
		await router.isReady();

		wrapper = mount(DevicesView, {
			global: {
				plugins: [
					ChUI,
					router,
				],
				stubs: {
					teleport: true,
				},
			},
		});
		await flushPromises();

		await wrapper.find("[data-action=\"connect\"]").trigger("click");
		expect(wrapper.find("[data-testid=\"connect-overlay\"]").exists()).toBe(true);
		expect(router.currentRoute.value.path).toBe("/devices");

		setConnect("streaming", "success");
		await flushPromises();

		expect(router.currentRoute.value.path).toBe("/stream/home-nuc");
		expect(prototypeState.streamLinkMode).toBe("relay");
	});
});
