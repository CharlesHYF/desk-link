/**
 * 原型全局状态：页面展示状态、账号与被控开关、画质选择和模拟事件
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import { reactive, watch } from "vue";

import type { CodecChoice, LinkMode, QualityPreset, ResolutionKey, ViewState } from "@/types";

export interface PrototypeState {
	viewState: ViewState;
	isSignedIn: boolean;
	isAllowRemote: boolean;
	isBeingControlled: boolean;
	controllerName: string;
	connectCode: string;
	hasFixedPassword: boolean;
	qualityHostId: string;
	qualityMonitorId: string;
	qualityPreset: QualityPreset;
	resolution: ResolutionKey;
	frameRate: number;
	codec: CodecChoice;
	isHdrOn: boolean;
	bitrateMbps: number;
	isPrivacyOn: boolean;
	isClipboardSync: boolean;
	streamLinkMode: LinkMode;
	isUpdateDialogOpen: boolean;
	connectionLostNonce: number;
}

export const prototypeState = reactive<PrototypeState>({
	viewState: "success",
	isSignedIn: true,
	isAllowRemote: true,
	isBeingControlled: false,
	controllerName: "办公室台式机",
	connectCode: "",
	hasFixedPassword: false,
	qualityHostId: "office-pc",
	qualityMonitorId: "m1",
	qualityPreset: "balanced",
	resolution: "1440p",
	frameRate: 60,
	codec: "auto",
	isHdrOn: false,
	bitrateMbps: 30,
	isPrivacyOn: false,
	isClipboardSync: true,
	streamLinkMode: "direct",
	isUpdateDialogOpen: false,
	connectionLostNonce: 0,
});

/**
 * 生成一个新的 6 位临时连接码
 */
export function regenerateConnectCode(): string {
	let code = "";

	for (let index = 0; index < 6; index++) {
		code += String(Math.floor(Math.random() * 10));
	}

	prototypeState.connectCode = code;

	return code;
}

// 有人成功连上本机时临时连接码作废并换新，与产品文档一致
watch(() => prototypeState.isBeingControlled, (isControlled) => {
	if (isControlled) {
		regenerateConnectCode();
	}
});
