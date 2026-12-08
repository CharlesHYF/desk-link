/**
 * 文件传输的字节数、速度、剩余时间与百分比格式化
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
const BYTE_UNITS = [
	"B",
	"KB",
	"MB",
	"GB",
	"TB",
];

const BYTES_PER_UNIT = 1024;

const SECONDS_PER_MINUTE = 60;

const SECONDS_PER_HOUR = 3600;

const UNKNOWN_TEXT = "--";

/**
 * 把字节数格式化为带单位的文本，小于 1 KB 显示整数字节，其余保留一位小数
 * @param bytes 字节数，负数与非数字按 0 处理
 */
export function formatBytes(bytes: number): string {
	if (!Number.isFinite(bytes) || bytes <= 0) {
		return "0 B";
	}

	let value = bytes;
	let unitIndex = 0;

	while (value >= BYTES_PER_UNIT && unitIndex < BYTE_UNITS.length - 1) {
		value /= BYTES_PER_UNIT;
		unitIndex += 1;
	}

	if (unitIndex === 0) {
		return `${Math.floor(value)} B`;
	}

	return `${value.toFixed(1)} ${BYTE_UNITS[unitIndex]}`;
}

/**
 * 把每秒字节数格式化为速度文本，速度为 0 或未知时显示 --
 * @param bytesPerSecond 每秒传输的字节数
 */
export function formatSpeed(bytesPerSecond: number): string {
	if (!Number.isFinite(bytesPerSecond) || bytesPerSecond <= 0) {
		return UNKNOWN_TEXT;
	}

	return `${formatBytes(bytesPerSecond)}/s`;
}

/**
 * 把剩余秒数格式化为中文时长，负数表示无法估算，显示 --
 * @param seconds 剩余秒数，-1 表示无法估算
 */
export function formatRemainingTime(seconds: number): string {
	if (!Number.isFinite(seconds) || seconds < 0) {
		return UNKNOWN_TEXT;
	}

	const totalSeconds = Math.ceil(seconds);

	if (totalSeconds < SECONDS_PER_MINUTE) {
		return `${totalSeconds} 秒`;
	}

	if (totalSeconds < SECONDS_PER_HOUR) {
		const minutes = Math.floor(totalSeconds / SECONDS_PER_MINUTE);
		const restSeconds = totalSeconds % SECONDS_PER_MINUTE;

		return restSeconds === 0 ? `${minutes} 分` : `${minutes} 分 ${restSeconds} 秒`;
	}

	const hours = Math.floor(totalSeconds / SECONDS_PER_HOUR);
	const restMinutes = Math.floor(totalSeconds % SECONDS_PER_HOUR / SECONDS_PER_MINUTE);

	return restMinutes === 0 ? `${hours} 小时` : `${hours} 小时 ${restMinutes} 分`;
}

/**
 * 计算已发送字节占总字节的整数百分比，总字节为 0 时按 0 处理，结果限制在 0 到 100
 * @param sentBytes 已发送字节数
 * @param sizeBytes 文件总字节数
 */
export function calculatePercent(sentBytes: number, sizeBytes: number): number {
	if (!Number.isFinite(sentBytes) || !Number.isFinite(sizeBytes) || sizeBytes <= 0 || sentBytes <= 0) {
		return 0;
	}

	return Math.min(100, Math.floor(sentBytes * 100 / sizeBytes));
}
