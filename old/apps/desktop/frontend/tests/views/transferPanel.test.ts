/**
 * 文件传输面板的单元测试：选择并发送文件、取消、结果与后台文案、中继提示、拖放目标属性
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { deskData, deskTransferBatches, prototypeState } from "@/store";
import TransferPanel from "@/views/Stream/components/TransferPanel/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { TransferBatch, TransferItem } from "@/types";

const fakeSource = vi.hoisted(() => ({
	pickFilesToSend: vi.fn(),
	sendFiles: vi.fn(),
	cancelTransfer: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		pickFilesToSend: fakeSource.pickFilesToSend,
		sendFiles: fakeSource.sendFiles,
		cancelTransfer: fakeSource.cancelTransfer,
	},
	installerDataSource: {},
}));

const DEVICE_ID = "peer-1";

let wrapper: VueWrapper | null = null;

/**
 * 组装测试用批次
 * @param overrides 覆盖字段
 */
function buildBatch(overrides: Partial<TransferBatch>): TransferBatch {
	return {
		transferId: "t-1",
		deviceId: DEVICE_ID,
		status: "running",
		message: "",
		fileCount: 1,
		failedCount: 0,
		...overrides,
	};
}

/**
 * 组装测试用文件行
 * @param overrides 覆盖字段
 */
function buildRow(overrides: Partial<TransferItem>): TransferItem {
	return {
		transferId: "t-1",
		fileId: "f1",
		name: "报告.pdf",
		relativePath: "报告.pdf",
		sizeBytes: 2 * 1024 * 1024,
		sentBytes: 0,
		percent: 0,
		bytesPerSecond: 0,
		remainingSeconds: -1,
		status: "queued",
		message: "",
		...overrides,
	};
}

/**
 * 挂载传输面板
 */
function mountPanel(): VueWrapper {
	wrapper = mount(TransferPanel, {
		props: {
			deviceId: DEVICE_ID,
		},
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	return wrapper;
}

beforeEach(() => {
	fakeSource.pickFilesToSend.mockReset().mockResolvedValue([]);
	fakeSource.sendFiles.mockReset().mockResolvedValue("t-1");
	fakeSource.cancelTransfer.mockReset().mockResolvedValue(undefined);
	deskData.transfers = [];
	deskTransferBatches.splice(0, deskTransferBatches.length);
	prototypeState.streamLinkMode = "direct";
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("发送文件与文件夹", () => {
	it("点击发送文件先调用 pickFilesToSend(false)，再向当前设备 sendFiles", async () => {
		fakeSource.pickFilesToSend.mockResolvedValue([
			"/a/b.txt",
			"/a/c.txt",
		]);
		const page = mountPanel();

		await page.find("[data-action=\"send-files\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.pickFilesToSend).toHaveBeenCalledTimes(1);
		expect(fakeSource.pickFilesToSend).toHaveBeenCalledWith(false);
		expect(fakeSource.sendFiles).toHaveBeenCalledWith(DEVICE_ID, [
			"/a/b.txt",
			"/a/c.txt",
		]);
	});

	it("点击发送文件夹调用 pickFilesToSend(true) 后发送", async () => {
		fakeSource.pickFilesToSend.mockResolvedValue([
			"/a/资料",
		]);
		const page = mountPanel();

		await page.find("[data-action=\"send-folder\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.pickFilesToSend).toHaveBeenCalledWith(true);
		expect(fakeSource.sendFiles).toHaveBeenCalledWith(DEVICE_ID, [
			"/a/资料",
		]);
	});

	it("用户取消选择时不发送", async () => {
		fakeSource.pickFilesToSend.mockResolvedValue([]);
		const page = mountPanel();

		await page.find("[data-action=\"send-files\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.sendFiles).not.toHaveBeenCalled();
	});

	it("发送失败时提示后台原因", async () => {
		fakeSource.pickFilesToSend.mockResolvedValue([
			"/a/b.txt",
		]);
		fakeSource.sendFiles.mockRejectedValue(new Error("单次最多发送 1000 个文件，请分批发送"));
		const errorSpy = vi.spyOn(toast, "error");
		const page = mountPanel();

		await page.find("[data-action=\"send-files\"]").trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("发送失败：单次最多发送 1000 个文件，请分批发送");
	});

	it("已有批次进行中时发送按钮禁用", async () => {
		deskTransferBatches.push(buildBatch({}));
		const page = mountPanel();

		expect(page.find("[data-action=\"send-files\"]").attributes("disabled")).toBeDefined();
		expect(page.find("[data-action=\"send-folder\"]").attributes("disabled")).toBeDefined();
	});

	it("不再渲染浏览器上传与模拟收到文件", () => {
		const page = mountPanel();

		expect(page.text()).not.toContain("模拟收到文件");
		expect(page.find("[data-action=\"receive-file\"]").exists()).toBe(false);
		expect(page.find("input[type=\"file\"]").exists()).toBe(false);
	});

	it("拖放区带 Wails 文件拖放目标属性并显示发送位置提示", () => {
		const page = mountPanel();
		const dropArea = page.find("[data-testid=\"transfer-drop\"]");

		expect(dropArea.attributes("data-file-drop-target")).toBeDefined();
		expect(dropArea.text()).toContain("拖到这里发送到对方的 下载/DeskLink 文件夹");
	});
});

describe("传输列表", () => {
	it("进行中的文件显示名称、大小、百分比、速度、剩余时间与状态", () => {
		deskTransferBatches.push(buildBatch({}));
		deskData.transfers = [
			buildRow({
				sizeBytes: 2 * 1024 * 1024,
				sentBytes: 1024 * 1024,
				percent: 50,
				bytesPerSecond: 512 * 1024,
				remainingSeconds: 2,
				status: "running",
			}),
		];
		const page = mountPanel();
		const item = page.find("[data-testid=\"transfer-item\"]");

		expect(item.text()).toContain("报告.pdf");
		expect(item.text()).toContain("2.0 MB");
		expect(item.text()).toContain("50%");
		expect(item.text()).toContain("512.0 KB/s");
		expect(item.text()).toContain("剩余 2 秒");
		expect(item.text()).toContain("传输中");
	});

	it("进行中的批次显示取消按钮，点击后按批次编号调用 cancelTransfer", async () => {
		deskTransferBatches.push(buildBatch({
			transferId: "t-9",
		}));
		deskData.transfers = [
			buildRow({
				transferId: "t-9",
				status: "running",
			}),
		];
		const page = mountPanel();

		const cancelButton = page.find("[data-action=\"cancel-transfer\"]");

		expect(cancelButton.exists()).toBe(true);
		expect(cancelButton.text()).toBe("取消");

		await cancelButton.trigger("click");
		await flushPromises();

		expect(fakeSource.cancelTransfer).toHaveBeenCalledWith("t-9");
	});

	it("已结束的批次不显示取消按钮", () => {
		deskTransferBatches.push(buildBatch({
			status: "done",
		}));
		deskData.transfers = [
			buildRow({
				percent: 100,
				status: "done",
			}),
		];
		const page = mountPanel();

		expect(page.find("[data-action=\"cancel-transfer\"]").exists()).toBe(false);
		expect(page.text()).toContain("已完成");
	});

	it("取消失败时提示原因", async () => {
		deskTransferBatches.push(buildBatch({}));
		deskData.transfers = [
			buildRow({
				status: "running",
			}),
		];
		fakeSource.cancelTransfer.mockRejectedValue(new Error("本机服务未提供文件传输接口"));
		const errorSpy = vi.spyOn(toast, "error");
		const page = mountPanel();

		await page.find("[data-action=\"cancel-transfer\"]").trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("取消失败：本机服务未提供文件传输接口");
	});

	it("rejected 批次显示后台文案，不显示取消按钮", () => {
		deskTransferBatches.push(buildBatch({
			transferId: "local-1",
			status: "rejected",
			message: "对方磁盘剩余空间不足，已取消发送",
		}));
		deskData.transfers = [
			buildRow({
				transferId: "local-1",
				status: "failed",
				message: "对方磁盘剩余空间不足，已取消发送",
			}),
		];
		const page = mountPanel();

		expect(page.find("[data-testid=\"transfer-batch-message\"]").text()).toBe("对方磁盘剩余空间不足，已取消发送");
		expect(page.text()).toContain("已拒绝");
		expect(page.find("[data-action=\"cancel-transfer\"]").exists()).toBe(false);
	});

	it("失败文件显示后台 message", () => {
		deskTransferBatches.push(buildBatch({
			status: "failed",
			message: "1 个文件发送失败",
		}));
		deskData.transfers = [
			buildRow({
				status: "failed",
				message: "文件在发送过程中被修改",
			}),
		];
		const page = mountPanel();

		expect(page.text()).toContain("文件在发送过程中被修改");
		expect(page.text()).toContain("1 个文件发送失败");
	});

	it("一批文件超过显示上限时只显示前 50 个并提示剩余数量", () => {
		const rows: TransferItem[] = [];

		for (let index = 1; index <= 60; index++) {
			rows.push(buildRow({
				fileId: `f${index}`,
				name: `文件-${index}.txt`,
			}));
		}

		deskTransferBatches.push(buildBatch({
			fileCount: 60,
		}));
		deskData.transfers = rows;
		const page = mountPanel();

		expect(page.findAll("[data-testid=\"transfer-item\"]").length).toBe(50);
		expect(page.text()).toContain("另有 10 个文件未显示");
	});

	it("一批 100 个文件中第 60 个进行中时仍显示该行的速度与剩余时间", () => {
		const rows: TransferItem[] = [];

		for (let index = 1; index <= 100; index++) {
			if (index < 60) {
				rows.push(buildRow({
					fileId: `f${index}`,
					name: `file-${index}.txt`,
					percent: 100,
					status: "done",
				}));

				continue;
			}

			if (index === 60) {
				rows.push(buildRow({
					fileId: `f${index}`,
					name: `file-${index}.txt`,
					percent: 40,
					bytesPerSecond: 1000,
					remainingSeconds: 5,
					status: "running",
				}));

				continue;
			}

			rows.push(buildRow({
				fileId: `f${index}`,
				name: `file-${index}.txt`,
			}));
		}

		deskTransferBatches.push(buildBatch({
			fileCount: 100,
		}));
		deskData.transfers = rows;
		const page = mountPanel();
		const text = page.text();

		expect(text).toContain("file-60.txt");
		expect(text).toContain("40%");
		expect(text).toContain("1000 B/s");
		expect(text).toContain("剩余 5 秒");
		expect(page.findAll("[data-testid=\"transfer-item\"]").length).toBe(50);
		expect(text).toContain("另有 50 个文件未显示");
	});

	it("超过显示上限时失败文件的 message 仍可见，且可见行按批内原始顺序渲染", () => {
		const rows: TransferItem[] = [];

		for (let index = 1; index <= 60; index++) {
			if (index === 55) {
				rows.push(buildRow({
					fileId: `f${index}`,
					name: `file-${index}.txt`,
					status: "failed",
					message: "对方磁盘写入失败",
				}));

				continue;
			}

			rows.push(buildRow({
				fileId: `f${index}`,
				name: `file-${index}.txt`,
				percent: 100,
				status: "done",
			}));
		}

		deskTransferBatches.push(buildBatch({
			status: "failed",
			fileCount: 60,
		}));
		deskData.transfers = rows;
		const page = mountPanel();
		const names = page.findAll(".transfer__name");
		const visibleIndexes: number[] = [];

		for (const nameElement of names) {
			const matched = /file-(\d+)\.txt/.exec(nameElement.text());

			if (matched !== null) {
				visibleIndexes.push(Number(matched[1]));
			}
		}

		expect(page.text()).toContain("对方磁盘写入失败");
		expect(visibleIndexes.length).toBe(50);
		expect(visibleIndexes).toContain(55);
		expect(visibleIndexes).toEqual([...visibleIndexes].sort((first, second) => first - second));
		expect(page.text()).toContain("另有 10 个文件未显示");
	});

	it("文件数不超过上限时全部按原顺序显示且不提示剩余数量", () => {
		const rows: TransferItem[] = [];
		const statuses: TransferItem["status"][] = [
			"done",
			"running",
			"queued",
			"failed",
			"cancelled",
		];

		for (let index = 1; index <= 5; index++) {
			rows.push(buildRow({
				fileId: `f${index}`,
				name: `file-${index}.txt`,
				status: statuses[index - 1],
			}));
		}

		deskTransferBatches.push(buildBatch({
			fileCount: 5,
		}));
		deskData.transfers = rows;
		const page = mountPanel();
		const names = page.findAll(".transfer__name");
		const visibleNames: string[] = [];

		for (const nameElement of names) {
			visibleNames.push(nameElement.text());
		}

		expect(visibleNames).toEqual([
			"file-1.txt",
			"file-2.txt",
			"file-3.txt",
			"file-4.txt",
			"file-5.txt",
		]);
		expect(page.text()).not.toContain("个文件未显示");
	});
});

describe("中继提示", () => {
	it("中继连接时显示传输速度可能较慢", () => {
		prototypeState.streamLinkMode = "relay";
		const page = mountPanel();

		expect(page.find("[data-testid=\"transfer-relay-hint\"]").text()).toBe("当前为中继连接，传输速度可能较慢");
	});

	it("直连时不显示中继提示", () => {
		const page = mountPanel();

		expect(page.find("[data-testid=\"transfer-relay-hint\"]").exists()).toBe(false);
	});
});
