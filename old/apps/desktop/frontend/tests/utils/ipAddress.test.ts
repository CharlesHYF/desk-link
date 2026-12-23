/**
 * IP 地址校验工具的单元测试：覆盖 IPv4、IPv6 合法与非法输入
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { describe, expect, it } from "vitest";

import { isValidIpAddress } from "@/utils/ipAddress";

const VALID_ADDRESSES = [
	"192.168.1.20",
	"0.0.0.0",
	"255.255.255.255",
	"fd00::1",
	"2001:db8::20",
	"::1",
	"::",
	"fe80::",
	"2001:0db8:0000:0000:0000:0000:0000:0001",
	"1:2:3:4:5:6:7:8",
	"1::8",
	"::ffff:192.168.1.20",
	"64:ff9b::192.0.2.33",
	"  fd00::1  ",
];

const INVALID_ADDRESSES = [
	"",
	"not-an-ip",
	"256.1.1.1",
	"192.168.1",
	"192.168.1.1.1",
	"fd00:::1",
	"fd00::1::2",
	"1:2:3:4:5:6:7",
	"1:2:3:4:5:6:7:8:9",
	"1:2:3:4:5:6:7::8",
	"12345::1",
	"g::1",
	":1:2:3:4:5:6:7",
	"1:2:3:4:5:6:7:",
	"fd00::1%en0",
	"1.2.3.4::1",
	"::1.2.3.4:1",
	"::256.1.1.1",
];

describe("isValidIpAddress", () => {
	it.each(VALID_ADDRESSES)("接受 %s", (address) => {
		expect(isValidIpAddress(address)).toBe(true);
	});

	it.each(INVALID_ADDRESSES)("拒绝 %s", (address) => {
		expect(isValidIpAddress(address)).toBe(false);
	});
});
