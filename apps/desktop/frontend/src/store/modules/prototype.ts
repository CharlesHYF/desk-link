/**
 * 原型全局状态：页面展示状态、账号与被控开关、画质页选中设备和模拟事件
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { reactive } from "vue";

import type { LinkMode, ViewState } from "@/types";

export interface PrototypeState {
	viewState: ViewState;
	isSignedIn: boolean;
	isAllowRemote: boolean;
	isBeingControlled: boolean;
	controllerName: string;
	connectCode: string;
	hasFixedPassword: boolean;
	isConfirmRequired: boolean;
	isConnectCodeSuspended: boolean;
	qualityHostId: string;
	qualityMonitorId: string;
	isPrivacyOn: boolean;
	isClipboardSync: boolean;
	streamLinkMode: LinkMode;
	isUpdateDialogOpen: boolean;
}

export const prototypeState = reactive<PrototypeState>({
	viewState: "success",
	isSignedIn: false,
	isAllowRemote: true,
	isBeingControlled: false,
	controllerName: "",
	connectCode: "",
	hasFixedPassword: false,
	isConfirmRequired: true,
	isConnectCodeSuspended: false,
	qualityHostId: "office-pc",
	qualityMonitorId: "m1",
	isPrivacyOn: false,
	isClipboardSync: true,
	streamLinkMode: "direct",
	isUpdateDialogOpen: false,
});
