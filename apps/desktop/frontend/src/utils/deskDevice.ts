/**
 * 把后台对端链路转换为界面设备，并提供设备排序、过滤与链路文案
 * 创建日期：2026-12-06
 * 修改日期：2026-12-12
 */
import { formatDeviceCode } from "@/utils/deviceCode";

import type { DeskDevice, EncoderCapability, PeerLinkRespVO } from "@/types";

const PEER_RELAY_REGION_NAME = "对等中继";

const DEFAULT_ENCODER: EncoderCapability = {
	name: "",
	codecs: ["H.264"],
	maxResolution: "1080p",
	maxFps: 60,
	supportsTenBit: false,
};

/**
 * 把一条对端链路转换为设备，后台未提供的系统与显示器信息使用默认值
 * @param peerLink 后台返回的对端链路
 */
export function buildDeskDevice(peerLink: PeerLinkRespVO): DeskDevice {
	const isOnline = peerLink.kind !== "offline";
	const isRelay = peerLink.kind === "relay" || peerLink.kind === "peer-relay";
	let regionName = "";

	if (peerLink.kind === "relay") {
		regionName = peerLink.regionName;
	} else if (peerLink.kind === "peer-relay") {
		regionName = PEER_RELAY_REGION_NAME;
	}

	return {
		id: peerLink.deviceId,
		name: peerLink.name,
		dnsName: peerLink.dnsName,
		os: "unknown",
		osVersion: "",
		isOnline,
		linkMode: isRelay ? "relay" : "direct",
		latencyMs: peerLink.latencyMs,
		lastSeen: isOnline ? "在线" : "离线",
		tailnetIp: "",
		kindText: "",
		displays: [],
		encoder: structuredClone(DEFAULT_ENCODER),
		regionName,
		isLinkKnown: peerLink.kind !== "unknown",
	};
}

/**
 * 把按设备 ID 直连的对方转换为设备，名称取 3-3-3 分组的设备 ID，链路类型未知时显示检测中
 * @param deviceCode 去掉空白后的对方设备 ID
 */
export function buildCodePeerDevice(deviceCode: string): DeskDevice {
	return buildDeskDevice({
		deviceId: deviceCode,
		name: formatDeviceCode(deviceCode),
		dnsName: "",
		kind: "unknown",
		regionName: "",
		latencyMs: 0,
	});
}

/**
 * 生成设备列表中的链路文案：直连 12 ms、中继·香港 86 ms、检测中、离线
 * @param device 界面设备
 */
export function buildLinkText(device: DeskDevice): string {
	if (!device.isOnline) {
		return "离线";
	}

	if (!device.isLinkKnown) {
		return "检测中";
	}

	if (device.linkMode === "direct") {
		return `直连 ${device.latencyMs} ms`;
	}

	if (device.regionName === "") {
		return `中继 ${device.latencyMs} ms`;
	}

	return `中继·${device.regionName} ${device.latencyMs} ms`;
}

/**
 * 返回排序后的新列表，在线设备在前，同组按设备名排序
 * @param devices 待排序的设备
 */
export function sortDeskDevices(devices: DeskDevice[]): DeskDevice[] {
	const sortedDevices = [...devices];

	sortedDevices.sort((left, right) => {
		if (left.isOnline !== right.isOnline) {
			return left.isOnline ? -1 : 1;
		}

		return left.name.localeCompare(right.name);
	});

	return sortedDevices;
}

/**
 * 按关键字过滤设备，匹配设备名或 DNS 名且不区分大小写，关键字为空时返回全部
 * @param devices 待过滤的设备
 * @param keyword 搜索关键字
 */
export function filterDeskDevices(devices: DeskDevice[], keyword: string): DeskDevice[] {
	const normalizedKeyword = keyword.trim().toLowerCase();

	if (normalizedKeyword === "") {
		return [...devices];
	}

	const matchedDevices: DeskDevice[] = [];

	for (const device of devices) {
		const isNameMatched = device.name.toLowerCase().includes(normalizedKeyword);
		const isDnsMatched = device.dnsName.toLowerCase().includes(normalizedKeyword);

		if (isNameMatched || isDnsMatched) {
			matchedDevices.push(device);
		}
	}

	return matchedDevices;
}
