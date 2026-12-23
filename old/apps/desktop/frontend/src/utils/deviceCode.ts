/**
 * 设备 ID 的规范化、分组显示与复制分享文案
 * 创建日期：2026-12-12
 * 修改日期：2026-12-12
 */
import type { VerificationMode } from "@/types";

const DEVICE_CODE_PATTERN = /^[1-9]\d{8}$/;

const WHITESPACE_PATTERN = /\s+/g;

/**
 * 去掉设备 ID 里的全部空白
 * @param deviceCode 用户输入或接口返回的设备 ID
 */
export function normalizeDeviceCode(deviceCode: string): string {
	return deviceCode.replace(WHITESPACE_PATTERN, "");
}

/**
 * 判断去掉空白后是否为首位不为 0 的 9 位数字
 * @param deviceCode 用户输入的设备 ID
 */
export function isCompleteDeviceCode(deviceCode: string): boolean {
	return DEVICE_CODE_PATTERN.test(normalizeDeviceCode(deviceCode));
}

/**
 * 把 9 位设备 ID 按 3-3-3 分组显示，格式不对时原样返回
 * @param deviceCode 设备 ID
 */
export function formatDeviceCode(deviceCode: string): string {
	const normalized = normalizeDeviceCode(deviceCode);

	if (!DEVICE_CODE_PATTERN.test(normalized)) {
		return deviceCode;
	}

	return `${normalized.slice(0, 3)} ${normalized.slice(3, 6)} ${normalized.slice(6)}`;
}

/**
 * 组装复制并分享的文案，仅使用固定密码时只包含设备 ID
 * @param deviceCode 本机设备 ID
 * @param verifyCode 当前临时验证码
 * @param mode 本机验证方式
 */
export function buildShareText(deviceCode: string, verifyCode: string, mode: VerificationMode): string {
	const deviceText = `DeskLink 设备 ID：${formatDeviceCode(deviceCode)}`;

	if (mode === "fixed-password") {
		return deviceText;
	}

	return `${deviceText}，验证码：${verifyCode}`;
}
