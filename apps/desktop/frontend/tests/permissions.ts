/**
 * 组装 Sunshine 权限界面测试所用的状态
 * 创建日期：2026-12-09
 * 修改日期：2026-12-09
 */
import type { PermissionItemRespVO, PermissionState, PermissionStatusRespVO } from "@/types";

function buildPermissionItem(status: PermissionState): PermissionItemRespVO {
	return {
		status,
		isRequired: status !== "not-required",
		isVerifiable: status !== "unknown",
		isRequestable: status === "missing" || status === "not-determined",
		settingsEntryName: "Sunshine",
	};
}

export function buildPermissionStatus(screenRecording: PermissionState, input: PermissionState, isReauthRequired = false): PermissionStatusRespVO {
	const isHostReady = (screenRecording === "granted" || screenRecording === "not-required")
		&& (input === "granted" || input === "not-required");

	return {
		screenRecording: buildPermissionItem(screenRecording),
		input: buildPermissionItem(input),
		checkStatus: isHostReady ? "ready" : "checking",
		isHostReady,
		isRestartRequired: false,
		isReauthRequired,
	};
}
