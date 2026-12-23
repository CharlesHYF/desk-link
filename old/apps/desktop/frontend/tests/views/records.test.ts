/**
 * 连接记录页的单元测试：表格列、时长规则、方向与结果筛选、清空二次确认、空状态与设备 ID 连接页最近连接
 * 创建日期：2026-12-08
 * 修改日期：2026-12-12
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import ChSelect from "@/components/ChSelect/index.vue";
import DeskStatePane from "@/components/DeskStatePane/index.vue";
import { recordsState } from "@/store";
import ConnectCodeView from "@/views/ConnectCode/index.vue";
import RecordsView from "@/views/Records/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { ConnectionRecordRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	listConnectionRecords: vi.fn(),
	clearConnectionRecords: vi.fn(),
}));

vi.mock("@/services", () => ({
	connectionRecordDataSource: {
		listConnectionRecords: fakeSource.listConnectionRecords,
		clearConnectionRecords: fakeSource.clearConnectionRecords,
	},
	deskDataSource: {},
	connectCodeDataSource: {},
	installerDataSource: {},
	deskSetupSource: {},
	settingsDataSource: {},
	updateDataSource: {},
	qualityDataSource: {},
}));

vi.mock("vue-router", () => ({
	useRouter: () => ({
		push: vi.fn(),
	}),
}));

const STARTED_AT = new Date(2026, 11, 8, 9, 5, 7).getTime();

let wrapper: VueWrapper | null = null;

/**
 * 组装测试用连接记录
 * @param overrides 需要覆盖的字段
 */
function buildRecord(overrides: Partial<ConnectionRecordRespVO>): ConnectionRecordRespVO {
	return {
		recordId: "rec-1",
		startedAt: STARTED_AT,
		direction: "controlled",
		peerName: "办公室台式机",
		method: "same-account",
		linkKind: "direct",
		regionName: "",
		durationMs: 5040000,
		isInProgress: false,
		result: "success",
		endReason: "controller-ended",
		...overrides,
	};
}

/**
 * 挂载连接记录页并等待首次读取完成
 */
async function mountRecords(): Promise<VueWrapper> {
	wrapper = mount(RecordsView, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
			components: {
				DeskStatePane,
			},
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 读取表格中第 rowIndex 行指定字段的文本
 * @param page 页面包装器
 * @param rowIndex 行号，从 0 开始
 * @param field 单元格 data-field 取值
 */
function readCell(page: VueWrapper, rowIndex: number, field: string): string {
	return page.findAll("[data-testid=\"record-row\"]")[rowIndex].find(`[data-field="${field}"]`).text();
}

beforeEach(() => {
	fakeSource.listConnectionRecords.mockReset().mockResolvedValue([buildRecord({})]);
	fakeSource.clearConnectionRecords.mockReset().mockResolvedValue(undefined);
	recordsState.records = [];
	recordsState.recentRecords = [];
	recordsState.errorMessage = "";
	recordsState.isLoading = false;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("连接记录表格", () => {
	it("挂载时不筛选读取，表格列依次为时间、方向、对端、方式、链路、时长、结果、断开原因", async () => {
		const page = await mountRecords();
		const headers = page.findAll("th");
		const headerTexts: string[] = [];

		for (const header of headers) {
			headerTexts.push(header.text());
		}

		expect(fakeSource.listConnectionRecords).toHaveBeenCalledWith({
			direction: "all",
			result: "all",
		});
		expect(headerTexts).toEqual(["时间", "方向", "对端", "方式", "链路", "时长", "结果", "断开原因"]);
		expect(readCell(page, 0, "startedAt")).toBe("2026-12-08 09:05:07");
		expect(readCell(page, 0, "direction")).toBe("被控");
		expect(readCell(page, 0, "peerName")).toBe("办公室台式机");
		expect(readCell(page, 0, "method")).toBe("同账号");
		expect(readCell(page, 0, "link")).toBe("直连");
		expect(readCell(page, 0, "duration")).toBe("1 小时 24 分");
		expect(readCell(page, 0, "result")).toBe("成功");
		expect(readCell(page, 0, "endReason")).toBe("控制端主动断开");
	});

	it("失败记录时长为空，进行中显示进行中，链路按类型显示", async () => {
		fakeSource.listConnectionRecords.mockResolvedValue([
			buildRecord({
				recordId: "failed",
				direction: "control",
				method: "temporary-code",
				linkKind: "relay",
				regionName: "上海",
				durationMs: 0,
				result: "wrong-password",
				endReason: "none",
			}),

			buildRecord({
				recordId: "running",
				linkKind: "lan",
				durationMs: 0,
				isInProgress: true,
				endReason: "none",
			}),

			buildRecord({
				recordId: "short",
				method: "fixed-password",
				durationMs: 45000,
			}),
		]);

		const page = await mountRecords();

		expect(readCell(page, 0, "duration")).toBe("");
		expect(readCell(page, 0, "link")).toBe("中继 · 上海");
		expect(readCell(page, 0, "result")).toBe("密码错误");
		expect(readCell(page, 0, "endReason")).toBe("");
		expect(readCell(page, 1, "duration")).toBe("进行中");
		expect(readCell(page, 1, "link")).toBe("局域网");
		expect(readCell(page, 2, "duration")).toBe("45 秒");
		expect(readCell(page, 2, "method")).toBe("固定密码");
	});

	it("分钟级时长显示分与秒", async () => {
		fakeSource.listConnectionRecords.mockResolvedValue([
			buildRecord({
				durationMs: 125000,
			}),
		]);

		const page = await mountRecords();

		expect(readCell(page, 0, "duration")).toBe("2 分 5 秒");
	});

	it("没有记录时显示空状态并禁用清空按钮", async () => {
		fakeSource.listConnectionRecords.mockResolvedValue([]);

		const page = await mountRecords();

		expect(page.find("[data-testid=\"records-table\"]").exists()).toBe(false);
		expect(page.text()).toContain("暂无连接记录");
		expect(page.find("[data-action=\"clear-records\"]").attributes("disabled")).toBeDefined();
	});

	it("读取失败时显示错误状态与原因", async () => {
		fakeSource.listConnectionRecords.mockRejectedValue(new Error("本机服务未启动"));

		const page = await mountRecords();

		expect(page.text()).toContain("连接记录读取失败");
		expect(page.text()).toContain("本机服务未启动");
	});
});

describe("连接记录筛选", () => {
	it("按方向筛选时以对应参数重新读取", async () => {
		const page = await mountRecords();
		const selects = page.findAllComponents(ChSelect);

		selects[0].vm.$emit("update:modelValue", "control");
		await flushPromises();

		expect(fakeSource.listConnectionRecords).toHaveBeenLastCalledWith({
			direction: "control",
			result: "all",
		});
	});

	it("按结果筛选时以对应参数重新读取，方向与结果可以组合", async () => {
		const page = await mountRecords();
		const selects = page.findAllComponents(ChSelect);

		selects[0].vm.$emit("update:modelValue", "controlled");
		await flushPromises();
		selects[1].vm.$emit("update:modelValue", "wrong-password");
		await flushPromises();

		expect(fakeSource.listConnectionRecords).toHaveBeenLastCalledWith({
			direction: "controlled",
			result: "wrong-password",
		});
		expect(fakeSource.listConnectionRecords).toHaveBeenCalledTimes(3);
	});

	it("筛选选项包含全部、方向两项与六种结果", async () => {
		const page = await mountRecords();
		const selects = page.findAllComponents(ChSelect);
		const directionValues: unknown[] = [];
		const resultValues: unknown[] = [];

		for (const option of selects[0].props("options") as Array<{ value: unknown }>) {
			directionValues.push(option.value);
		}

		for (const option of selects[1].props("options") as Array<{ value: unknown }>) {
			resultValues.push(option.value);
		}

		expect(directionValues).toEqual(["all", "control", "controlled"]);
		expect(resultValues).toEqual(["all", "success", "wrong-password", "rejected", "timeout", "peer-unavailable", "locked"]);
	});
});

describe("清空连接记录", () => {
	it("点清空记录先弹出确认，取消时不调用清空", async () => {
		const page = await mountRecords();

		await page.find("[data-action=\"clear-records\"]").trigger("click");
		await flushPromises();

		expect(document.body.textContent).toContain("将删除全部连接记录，此操作不能撤销");
		expect(fakeSource.clearConnectionRecords).not.toHaveBeenCalled();

		document.body.querySelector<HTMLButtonElement>("[data-action=\"cancel-clear-records\"]")?.click();
		await flushPromises();

		expect(fakeSource.clearConnectionRecords).not.toHaveBeenCalled();
		expect(page.find("[data-testid=\"records-table\"]").exists()).toBe(true);
	});

	it("确认后调用清空，列表变为空状态并提示", async () => {
		const successSpy = vi.spyOn(toast, "success");
		const page = await mountRecords();

		await page.find("[data-action=\"clear-records\"]").trigger("click");
		await flushPromises();
		document.body.querySelector<HTMLButtonElement>("[data-action=\"confirm-clear-records\"]")?.click();
		await flushPromises();

		expect(fakeSource.clearConnectionRecords).toHaveBeenCalledTimes(1);
		expect(successSpy).toHaveBeenCalledWith("已清空连接记录");
		expect(page.find("[data-testid=\"records-table\"]").exists()).toBe(false);
		expect(page.text()).toContain("暂无连接记录");
		expect(document.body.textContent).not.toContain("将删除全部连接记录");
	});

	it("清空失败时提示错误原文，保留列表与确认框", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.clearConnectionRecords.mockRejectedValue(new Error("清空失败：数据库被占用"));

		const page = await mountRecords();

		await page.find("[data-action=\"clear-records\"]").trigger("click");
		await flushPromises();
		document.body.querySelector<HTMLButtonElement>("[data-action=\"confirm-clear-records\"]")?.click();
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("清空失败：数据库被占用");
		expect(page.find("[data-testid=\"records-table\"]").exists()).toBe(true);
	});
});

describe("设备 ID 连接页最近连接", () => {
	it("读取本机控制成功的记录，只列出设备 ID 对端并去重，点击填入设备 ID", async () => {
		fakeSource.listConnectionRecords.mockResolvedValue([
			buildRecord({
				recordId: "a",
				direction: "control",
				peerName: "541 995 352",
			}),

			buildRecord({
				recordId: "b",
				direction: "control",
				peerName: "541 995 352",
			}),

			buildRecord({
				recordId: "c",
				direction: "control",
				peerName: "家里的 Mac Studio",
			}),
		]);

		wrapper = mount(ConnectCodeView, {
			attachTo: document.body,
			global: {
				plugins: [
					ChUI,
				],
				stubs: {
					DeskStatePane: {
						template: "<div><slot></slot></div>",
					},
				},
			},
		});
		await flushPromises();

		expect(fakeSource.listConnectionRecords).toHaveBeenCalledWith({
			direction: "control",
			result: "success",
		});

		const items = wrapper.findAll(".code-page__item");

		expect(items).toHaveLength(1);
		expect(items[0].text()).toContain("541 995 352");

		await items[0].trigger("click");

		expect((wrapper.find("[data-testid=\"device-input\"] input").element as HTMLInputElement).value).toBe("541 995 352");
	});
});
