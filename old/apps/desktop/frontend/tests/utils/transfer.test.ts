/**
 * 文件传输格式化函数的单元测试：字节数、速度、剩余时间与百分比的边界值
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { describe, expect, it } from "vitest";

import { calculatePercent, formatBytes, formatRemainingTime, formatSpeed } from "@/utils/transfer";

describe("formatBytes", () => {
	it.each([
		{
			bytes: 0,
			expected: "0 B",
		},

		{
			bytes: -5,
			expected: "0 B",
		},

		{
			bytes: Number.NaN,
			expected: "0 B",
		},

		{
			bytes: 1,
			expected: "1 B",
		},

		{
			bytes: 1023,
			expected: "1023 B",
		},

		{
			bytes: 1024,
			expected: "1.0 KB",
		},

		{
			bytes: 1536,
			expected: "1.5 KB",
		},

		{
			bytes: 1024 * 1024,
			expected: "1.0 MB",
		},

		{
			bytes: 4.2 * 1024 * 1024,
			expected: "4.2 MB",
		},

		{
			bytes: 1024 * 1024 * 1024,
			expected: "1.0 GB",
		},

		{
			bytes: 1024 ** 4 * 3,
			expected: "3.0 TB",
		},

		{
			bytes: 1024 ** 5,
			expected: "1024.0 TB",
		},
	])("$bytes 字节显示为 $expected", ({ bytes, expected }) => {
		expect(formatBytes(bytes)).toBe(expected);
	});
});

describe("formatSpeed", () => {
	it.each([
		{
			bytesPerSecond: 0,
			expected: "--",
		},

		{
			bytesPerSecond: -1,
			expected: "--",
		},

		{
			bytesPerSecond: Number.NaN,
			expected: "--",
		},

		{
			bytesPerSecond: 512,
			expected: "512 B/s",
		},

		{
			bytesPerSecond: 2 * 1024 * 1024,
			expected: "2.0 MB/s",
		},
	])("$bytesPerSecond 字节每秒显示为 $expected", ({ bytesPerSecond, expected }) => {
		expect(formatSpeed(bytesPerSecond)).toBe(expected);
	});
});

describe("formatRemainingTime", () => {
	it.each([
		{
			seconds: -1,
			expected: "--",
		},

		{
			seconds: Number.NaN,
			expected: "--",
		},

		{
			seconds: 0,
			expected: "0 秒",
		},

		{
			seconds: 1,
			expected: "1 秒",
		},

		{
			seconds: 0.2,
			expected: "1 秒",
		},

		{
			seconds: 59,
			expected: "59 秒",
		},

		{
			seconds: 60,
			expected: "1 分",
		},

		{
			seconds: 125,
			expected: "2 分 5 秒",
		},

		{
			seconds: 3599,
			expected: "59 分 59 秒",
		},

		{
			seconds: 3600,
			expected: "1 小时",
		},

		{
			seconds: 5400,
			expected: "1 小时 30 分",
		},
	])("$seconds 秒显示为 $expected", ({ seconds, expected }) => {
		expect(formatRemainingTime(seconds)).toBe(expected);
	});
});

describe("calculatePercent", () => {
	it.each([
		{
			sentBytes: 0,
			sizeBytes: 100,
			expected: 0,
		},

		{
			sentBytes: 50,
			sizeBytes: 0,
			expected: 0,
		},

		{
			sentBytes: 1,
			sizeBytes: 3,
			expected: 33,
		},

		{
			sentBytes: 100,
			sizeBytes: 100,
			expected: 100,
		},

		{
			sentBytes: 150,
			sizeBytes: 100,
			expected: 100,
		},

		{
			sentBytes: -5,
			sizeBytes: 100,
			expected: 0,
		},

		{
			sentBytes: Number.NaN,
			sizeBytes: 100,
			expected: 0,
		},
	])("已发送 $sentBytes 共 $sizeBytes 为 $expected%", ({ sentBytes, sizeBytes, expected }) => {
		expect(calculatePercent(sentBytes, sizeBytes)).toBe(expected);
	});
});
