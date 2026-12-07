/**
 * 对端链路转设备、链路文案、设备排序与过滤的单元测试
 * 创建日期：2026-12-06
 * 修改日期：2026-12-07
 */
import { describe, expect, it } from "vitest";

import { buildCodePeerDevice, buildDeskDevice, buildLinkText, filterDeskDevices, sortDeskDevices } from "@/utils/deskDevice";

import type { DeskDevice, PeerLinkRespVO } from "@/types";

/**
 * 组装测试用对端链路，只覆盖用例关心的字段
 */
function buildPeerLink(overrides: Partial<PeerLinkRespVO>): PeerLinkRespVO {
	return {
		deviceId: "peer-1",
		name: "办公室台式机",
		dnsName: "office-pc.tail.example.com",
		regionName: "",
		kind: "direct",
		latencyMs: 12,
		...overrides,
	};
}

/**
 * 组装测试用设备，名称与在线状态可覆盖
 */
function buildDevice(overrides: Partial<DeskDevice>): DeskDevice {
	return {
		...buildDeskDevice(buildPeerLink({})),
		...overrides,
	};
}

describe("buildDeskDevice", () => {
	it("offline 转为离线设备", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "offline",
			latencyMs: 0,
		}));

		expect(device.isOnline).toBe(false);
		expect(device.lastSeen).toBe("离线");
		expect(device.isLinkKnown).toBe(true);
	});

	it("direct 转为直连在线设备", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "direct",
		}));

		expect(device.isOnline).toBe(true);
		expect(device.linkMode).toBe("direct");
		expect(device.latencyMs).toBe(12);
		expect(device.regionName).toBe("");
		expect(device.isLinkKnown).toBe(true);
	});

	it("relay 转为中继并带区域名", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "relay",
			regionName: "香港",
			latencyMs: 86,
		}));

		expect(device.isOnline).toBe(true);
		expect(device.linkMode).toBe("relay");
		expect(device.regionName).toBe("香港");
	});

	it("peer-relay 转为中继且区域名为对等中继", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "peer-relay",
			regionName: "不应使用",
		}));

		expect(device.linkMode).toBe("relay");
		expect(device.regionName).toBe("对等中继");
	});

	it("unknown 转为在线且链路未知", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "unknown",
		}));

		expect(device.isOnline).toBe(true);
		expect(device.isLinkKnown).toBe(false);
	});

	it("系统、显示器、编码器与唤醒使用默认值，标识与名称取自对端", () => {
		const device = buildDeskDevice(buildPeerLink({}));

		expect(device.id).toBe("peer-1");
		expect(device.name).toBe("办公室台式机");
		expect(device.dnsName).toBe("office-pc.tail.example.com");
		expect(device.os).toBe("unknown");
		expect(device.displays).toEqual([]);
		expect(device.canWake).toBe(false);
		expect(device.encoder.codecs).toEqual(["H.264"]);
	});

	it("每个设备的默认编码器互相独立", () => {
		const firstDevice = buildDeskDevice(buildPeerLink({}));
		const secondDevice = buildDeskDevice(buildPeerLink({}));

		firstDevice.encoder.codecs.push("HEVC");

		expect(secondDevice.encoder.codecs).toEqual(["H.264"]);
	});
});

describe("buildLinkText", () => {
	it("直连显示延迟", () => {
		expect(buildLinkText(buildDeskDevice(buildPeerLink({})))).toBe("直连 12 ms");
	});

	it("中继显示区域与延迟", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "relay",
			regionName: "香港",
			latencyMs: 86,
		}));

		expect(buildLinkText(device)).toBe("中继·香港 86 ms");
	});

	it("中继区域为空时省略区域", () => {
		const device = buildDeskDevice(buildPeerLink({
			kind: "relay",
			regionName: "",
			latencyMs: 86,
		}));

		expect(buildLinkText(device)).toBe("中继 86 ms");
	});

	it("链路未知显示检测中", () => {
		expect(buildLinkText(buildDeskDevice(buildPeerLink({
			kind: "unknown",
		})))).toBe("检测中");
	});

	it("离线优先于其他状态", () => {
		expect(buildLinkText(buildDeskDevice(buildPeerLink({
			kind: "offline",
		})))).toBe("离线");
	});
});

describe("sortDeskDevices", () => {
	it("在线在前，同组按设备名排序，且不修改原数组", () => {
		const devices = [
			buildDevice({
				id: "offline-a",
				name: "A 离线机",
				isOnline: false,
			}),

			buildDevice({
				id: "online-c",
				name: "C 在线机",
			}),

			buildDevice({
				id: "online-b",
				name: "B 在线机",
			}),

			buildDevice({
				id: "offline-0",
				name: "0 离线机",
				isOnline: false,
			}),
		];

		const sortedDevices = sortDeskDevices(devices);
		const sortedIds = [];

		for (const device of sortedDevices) {
			sortedIds.push(device.id);
		}

		expect(sortedIds).toEqual(["online-b", "online-c", "offline-0", "offline-a"]);
		expect(devices[0].id).toBe("offline-a");
	});

	it("空列表返回空数组", () => {
		expect(sortDeskDevices([])).toEqual([]);
	});
});

describe("filterDeskDevices", () => {
	const devices = [
		buildDevice({
			id: "a",
			name: "办公室 MacBook",
			dnsName: "mac-office.tail.example.com",
		}),

		buildDevice({
			id: "b",
			name: "家里台式机",
			dnsName: "home-PC.tail.example.com",
		}),
	];

	/**
	 * 取过滤结果的设备 ID 列表
	 */
	function getFilteredIds(keyword: string): string[] {
		const ids: string[] = [];

		for (const device of filterDeskDevices(devices, keyword)) {
			ids.push(device.id);
		}

		return ids;
	}

	it("按设备名不区分大小写匹配", () => {
		expect(getFilteredIds("macbook")).toEqual(["a"]);
	});

	it("按 dnsName 不区分大小写匹配", () => {
		expect(getFilteredIds("HOME-pc")).toEqual(["b"]);
	});

	it("关键字为空或只有空白时返回全部", () => {
		expect(getFilteredIds("")).toEqual(["a", "b"]);
		expect(getFilteredIds("   ")).toEqual(["a", "b"]);
	});

	it("没有匹配时返回空数组", () => {
		expect(getFilteredIds("不存在")).toEqual([]);
	});
});

describe("buildCodePeerDevice", () => {
	it("以 IP 作为设备 ID 与名称，链路未知时显示检测中", () => {
		const device = buildCodePeerDevice("192.168.1.41");

		expect(device.id).toBe("192.168.1.41");
		expect(device.name).toBe("192.168.1.41");
		expect(device.isOnline).toBe(true);
		expect(buildLinkText(device)).toBe("检测中");
	});
});
