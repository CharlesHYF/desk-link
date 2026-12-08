/**
 * 连接记录页的筛选选项与枚举展示文案
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import type {
	ConnectionDirection,
	ConnectionEndReason,
	ConnectionLinkKind,
	ConnectionMethod,
	ConnectionResult,
} from "@/types";

export const RECORD_DIRECTION_OPTIONS = [
	{
		label: "全部方向",
		value: "all",
	},

	{
		label: "控制其他设备",
		value: "control",
	},

	{
		label: "被其他设备控制",
		value: "controlled",
	},
];

export const RECORD_RESULT_OPTIONS = [
	{
		label: "全部结果",
		value: "all",
	},

	{
		label: "成功",
		value: "success",
	},

	{
		label: "密码错误",
		value: "wrong-password",
	},

	{
		label: "被拒绝",
		value: "rejected",
	},

	{
		label: "超时无响应",
		value: "timeout",
	},

	{
		label: "对端不可用",
		value: "peer-unavailable",
	},

	{
		label: "已锁定",
		value: "locked",
	},
];

export const CONNECTION_DIRECTION_TEXT: Record<ConnectionDirection, string> = {
	control: "控制",
	controlled: "被控",
};

export const CONNECTION_METHOD_TEXT: Record<ConnectionMethod, string> = {
	"same-account": "同账号",
	"temporary-code": "临时连接码",
	"fixed-password": "固定密码",
	unknown: "未知",
};

export const CONNECTION_LINK_TEXT: Record<ConnectionLinkKind, string> = {
	direct: "直连",
	relay: "中继",
	lan: "局域网",
	unknown: "未知",
};

export const CONNECTION_RESULT_TEXT: Record<ConnectionResult, string> = {
	success: "成功",
	"wrong-password": "密码错误",
	rejected: "被拒绝",
	timeout: "超时无响应",
	"peer-unavailable": "对端不可用",
	locked: "已锁定",
};

export const CONNECTION_END_REASON_TEXT: Record<ConnectionEndReason, string> = {
	"controller-ended": "控制端主动断开",
	"host-local-ended": "被控端本机断开",
	"network-lost": "网络中断",
	"remote-control-disabled": "已关闭被控",
	none: "",
};
