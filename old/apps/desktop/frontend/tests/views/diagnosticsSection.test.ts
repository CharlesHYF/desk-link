/**
 * 设置页诊断导出区的单元测试：固定内容、导出进度、成功显示保存路径、取消不提示与失败提示原文
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import DiagnosticsSection from "@/views/Settings/components/DiagnosticsSection/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DiagnosticsExportRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	exportDiagnostics: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		exportDiagnostics: fakeSource.exportDiagnostics,
	},
	connectCodeDataSource: {},
	connectionRecordDataSource: {},
	installerDataSource: {},
	deskSetupSource: {},
	settingsDataSource: {},
	updateDataSource: {},
	qualityDataSource: {},
}));

const EXPORT_SELECTOR = "[data-action=\"export-diagnostics\"]";

const STATUS_SELECTOR = "[data-testid=\"diagnostics-status\"]";

let wrapper: VueWrapper | null = null;

/**
 * 挂载诊断导出区
 */
function mountSection(): VueWrapper {
	wrapper = mount(DiagnosticsSection, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	return wrapper;
}

beforeEach(() => {
	fakeSource.exportDiagnostics.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("诊断导出内容说明", () => {
	it("没有内容勾选项，说明压缩包只保存在本机且不会自动上传", () => {
		const section = mountSection();

		expect(section.findAll("input[type=\"checkbox\"]")).toHaveLength(0);
		expect(section.text()).toContain("导出的压缩包只保存在本机，不会自动上传");
	});
});

describe("诊断导出", () => {
	it("导出中显示进度并禁止重复导出，成功后显示实际保存路径", async () => {
		const successSpy = vi.spyOn(toast, "success");
		let resolveExport: (value: DiagnosticsExportRespVO) => void = () => undefined;

		fakeSource.exportDiagnostics.mockImplementation(() => new Promise<DiagnosticsExportRespVO>((resolve) => {
			resolveExport = resolve;
		}));

		const section = mountSection();

		await section.find(EXPORT_SELECTOR).trigger("click");
		await flushPromises();

		expect(section.find(".desk-expand").classes()).toContain("is-open");
		expect(section.find(STATUS_SELECTOR).text()).toBe("正在导出诊断包…");
		expect(section.find(".ch-progress").exists()).toBe(true);

		await section.find(EXPORT_SELECTOR).trigger("click");

		expect(fakeSource.exportDiagnostics).toHaveBeenCalledTimes(1);

		resolveExport({
			filePath: "/Users/demo/Desktop/desklink-diagnostics-20261208.zip",
			isCancelled: false,
		});
		await flushPromises();

		expect(section.find(STATUS_SELECTOR).text()).toBe("/Users/demo/Desktop/desklink-diagnostics-20261208.zip");
		expect(successSpy).toHaveBeenCalledTimes(1);
	});

	it("点完成后收起进度，可以再次导出", async () => {
		fakeSource.exportDiagnostics.mockResolvedValue({
			filePath: "/tmp/a.zip",
			isCancelled: false,
		});

		const section = mountSection();

		await section.find(EXPORT_SELECTOR).trigger("click");
		await flushPromises();
		await section.find("[data-action=\"finish-diagnostics\"]").trigger("click");

		expect(section.find(".desk-expand").classes()).not.toContain("is-open");
		expect(section.find("[data-action=\"finish-diagnostics\"]").exists()).toBe(false);
	});

	it("用户取消保存时回到空闲，不提示成功也不提示错误", async () => {
		const successSpy = vi.spyOn(toast, "success");
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.exportDiagnostics.mockResolvedValue({
			filePath: "",
			isCancelled: true,
		});

		const section = mountSection();

		await section.find(EXPORT_SELECTOR).trigger("click");
		await flushPromises();

		expect(section.find(".desk-expand").classes()).not.toContain("is-open");
		expect(successSpy).not.toHaveBeenCalled();
		expect(errorSpy).not.toHaveBeenCalled();
	});

	it("导出失败时提示错误原文并回到空闲，可以重试", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.exportDiagnostics.mockRejectedValueOnce(new Error("本机服务未运行，无法导出诊断包"));
		fakeSource.exportDiagnostics.mockResolvedValueOnce({
			filePath: "/tmp/b.zip",
			isCancelled: false,
		});

		const section = mountSection();

		await section.find(EXPORT_SELECTOR).trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("本机服务未运行，无法导出诊断包");
		expect(section.find(".desk-expand").classes()).not.toContain("is-open");

		await section.find(EXPORT_SELECTOR).trigger("click");
		await flushPromises();

		expect(section.find(STATUS_SELECTOR).text()).toBe("/tmp/b.zip");
	});
});
