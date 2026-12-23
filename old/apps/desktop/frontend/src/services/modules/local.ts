/**
 * 本机 desk-link 服务的 ConnectRPC 客户端，经桌面应用的 /api/local 代理访问 LocalService
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import type {
	ConnectCodeDataSource,
	ConnectCodeInfo,
	ConnectionDirection,
	ConnectionEndReason,
	ConnectionLinkKind,
	ConnectionMethod,
	ConnectionRecordDataSource,
	ConnectionRecordFilterReqVO,
	ConnectionRecordRespVO,
	ConnectionResult,
	VerificationMode,
} from "@/types";

const LOCAL_SERVICE_PATH = "/api/local/desklink.v1.LocalService";

const CONNECT_REQUEST_VERIFY_TIMEOUT_MS = 2000;

const DIRECTION_FROM_WIRE: Record<string, ConnectionDirection> = {
	CONNECTION_DIRECTION_CONTROL: "control",
	CONNECTION_DIRECTION_CONTROLLED: "controlled",
};

const DIRECTION_TO_WIRE: Record<ConnectionDirection, string> = {
	control: "CONNECTION_DIRECTION_CONTROL",
	controlled: "CONNECTION_DIRECTION_CONTROLLED",
};

const METHOD_FROM_WIRE: Record<string, ConnectionMethod> = {
	CONNECTION_METHOD_SAME_ACCOUNT: "same-account",
	CONNECTION_METHOD_TEMPORARY_CODE: "temporary-code",
	CONNECTION_METHOD_FIXED_PASSWORD: "fixed-password",
};

const LINK_FROM_WIRE: Record<string, ConnectionLinkKind> = {
	CONNECTION_LINK_DIRECT: "direct",
	CONNECTION_LINK_RELAY: "relay",
	CONNECTION_LINK_LAN: "lan",
};

const RESULT_FROM_WIRE: Record<string, ConnectionResult> = {
	CONNECTION_RESULT_SUCCESS: "success",
	CONNECTION_RESULT_WRONG_PASSWORD: "wrong-password",
	CONNECTION_RESULT_REJECTED: "rejected",
	CONNECTION_RESULT_TIMEOUT: "timeout",
	CONNECTION_RESULT_PEER_UNAVAILABLE: "peer-unavailable",
	CONNECTION_RESULT_LOCKED: "locked",
};

const RESULT_TO_WIRE: Record<ConnectionResult, string> = {
	success: "CONNECTION_RESULT_SUCCESS",
	"wrong-password": "CONNECTION_RESULT_WRONG_PASSWORD",
	rejected: "CONNECTION_RESULT_REJECTED",
	timeout: "CONNECTION_RESULT_TIMEOUT",
	"peer-unavailable": "CONNECTION_RESULT_PEER_UNAVAILABLE",
	locked: "CONNECTION_RESULT_LOCKED",
};

const VERIFICATION_MODE_FROM_WIRE: Record<string, VerificationMode> = {
	VERIFICATION_MODE_TEMPORARY_CODE: "temporary-code",
	VERIFICATION_MODE_FIXED_PASSWORD: "fixed-password",
	VERIFICATION_MODE_ANY: "any",
};

const VERIFICATION_MODE_TO_WIRE: Record<VerificationMode, string> = {
	"temporary-code": "VERIFICATION_MODE_TEMPORARY_CODE",
	"fixed-password": "VERIFICATION_MODE_FIXED_PASSWORD",
	any: "VERIFICATION_MODE_ANY",
};

const END_REASON_FROM_WIRE: Record<string, ConnectionEndReason> = {
	CONNECTION_END_REASON_CONTROLLER_ENDED: "controller-ended",
	CONNECTION_END_REASON_HOST_LOCAL_ENDED: "host-local-ended",
	CONNECTION_END_REASON_NETWORK_LOST: "network-lost",
	CONNECTION_END_REASON_REMOTE_CONTROL_DISABLED: "remote-control-disabled",
};

interface ConnectErrorBody {
	code?: string;
	message?: string;
}

interface VerifyConnectRequestRespVO {
	isPending?: boolean;
}

interface RawConnectCodeInfo {
	deviceCode?: string;
	verificationMode?: string;
	temporaryCode?: string;
	hasFixedPassword?: boolean;
	isConfirmRequired?: boolean;
	isSuspended?: boolean;
	lanIps?: string[];
	certificateFingerprint?: string;
	isLanConnectAllowed?: boolean;
}

interface RawConnectionRecord {
	recordId?: string;
	startedAtUnixMs?: string | number;
	direction?: string;
	peerName?: string;
	method?: string;
	link?: string;
	regionName?: string;
	durationMs?: string | number;
	isInProgress?: boolean;
	result?: string;
	endReason?: string;
}

interface RawConnectionRecordList {
	records?: RawConnectionRecord[] | null;
}

/**
 * 读取失败响应里的 Connect 错误文案，无法解析时返回状态码描述
 * @param response 失败的响应
 */
async function readErrorMessage(response: Response): Promise<string> {
	try {
		const body = (await response.json()) as ConnectErrorBody;

		if (body.message) {
			return body.message;
		}
	} catch {
		return `本机服务返回 ${response.status}`;
	}

	return `本机服务返回 ${response.status}`;
}

/**
 * 调用 LocalService 的一元接口
 * @param method 接口名
 * @param body 请求体
 * @param signal 调用方提供的取消信号
 */
async function callUnary<T>(method: string, body: object = {}, signal?: AbortSignal): Promise<T> {
	const response = await fetch(`${LOCAL_SERVICE_PATH}/${method}`, {
		method: "POST",
		headers: {
			"Content-Type": "application/json",
			"Connect-Protocol-Version": "1",
		},
		body: JSON.stringify(body),
		signal,
	});

	if (!response.ok) {
		throw new Error(await readErrorMessage(response));
	}

	return (await response.json()) as T;
}

/**
 * 把原始连接码状态转换为界面使用的结构
 * @param raw 接口返回的 JSON
 */
function parseConnectCodeInfo(raw: RawConnectCodeInfo): ConnectCodeInfo {
	return {
		deviceCode: raw.deviceCode ?? "",
		verificationMode: VERIFICATION_MODE_FROM_WIRE[raw.verificationMode ?? ""] ?? "temporary-code",
		temporaryCode: raw.temporaryCode ?? "",
		hasFixedPassword: raw.hasFixedPassword ?? false,
		isConfirmRequired: raw.isConfirmRequired ?? false,
		isSuspended: raw.isSuspended ?? false,
		lanIps: raw.lanIps ?? [],
		certificateFingerprint: raw.certificateFingerprint ?? "",
		isLanConnectAllowed: raw.isLanConnectAllowed ?? false,
	};
}

/**
 * 把原始连接记录转换为界面使用的结构，int64 字段在 JSON 中是字符串，未识别的结果按对端不可用展示
 * @param raw 接口返回的一条记录
 */
function parseConnectionRecord(raw: RawConnectionRecord): ConnectionRecordRespVO {
	return {
		recordId: raw.recordId ?? "",
		startedAt: Number(raw.startedAtUnixMs ?? 0),
		direction: DIRECTION_FROM_WIRE[raw.direction ?? ""] ?? "control",
		peerName: raw.peerName ?? "",
		method: METHOD_FROM_WIRE[raw.method ?? ""] ?? "unknown",
		linkKind: LINK_FROM_WIRE[raw.link ?? ""] ?? "unknown",
		regionName: raw.regionName ?? "",
		durationMs: Number(raw.durationMs ?? 0),
		isInProgress: raw.isInProgress ?? false,
		result: RESULT_FROM_WIRE[raw.result ?? ""] ?? "peer-unavailable",
		endReason: END_REASON_FROM_WIRE[raw.endReason ?? ""] ?? "none",
	};
}

/**
 * 把界面筛选条件转换为接口请求体，选择全部时不带对应字段
 * @param filter 方向与结果筛选条件
 */
function buildListRecordsBody(filter: ConnectionRecordFilterReqVO): Record<string, string> {
	const body: Record<string, string> = {};

	if (filter.direction !== "all") {
		body.direction = DIRECTION_TO_WIRE[filter.direction];
	}

	if (filter.result !== "all") {
		body.result = RESULT_TO_WIRE[filter.result];
	}

	return body;
}

export const localConnectCodeDataSource: ConnectCodeDataSource = {
	async getConnectCodeInfo() {
		return parseConnectCodeInfo(await callUnary<RawConnectCodeInfo>("GetConnectCodeInfo"));
	},

	async refreshConnectCode() {
		const response = await callUnary<RawConnectCodeInfo>("RefreshConnectCode");

		return response.temporaryCode ?? "";
	},

	async setVerificationMode(mode) {
		await callUnary("SetVerificationMode", {
			mode: VERIFICATION_MODE_TO_WIRE[mode],
		});
	},

	async setFixedPassword(password) {
		await callUnary("SetFixedPassword", { password });
	},

	async clearFixedPassword() {
		await callUnary("ClearFixedPassword");
	},

	async setConfirmRequired(isRequired) {
		await callUnary("SetConnectConfirmRequired", { isRequired });
	},

	async resumeConnectCode() {
		await callUnary("ResumeConnectCode");
	},

	async verifyConnectRequest(requestId) {
		const controller = new AbortController();
		const timeout = setTimeout(() => controller.abort(), CONNECT_REQUEST_VERIFY_TIMEOUT_MS);

		try {
			const response = await callUnary<VerifyConnectRequestRespVO>("VerifyConnectRequest", { requestId }, controller.signal);

			return response.isPending === true;
		} finally {
			clearTimeout(timeout);
		}
	},

	async respondConnectRequest(requestId, isAllowed) {
		await callUnary("RespondConnectRequest", { requestId, isAllowed });
	},
};

export const localConnectionRecordDataSource: ConnectionRecordDataSource = {
	async listConnectionRecords(filter) {
		const response = await callUnary<RawConnectionRecordList>("ListConnectionRecords", buildListRecordsBody(filter));
		const records: ConnectionRecordRespVO[] = [];

		for (const rawRecord of response.records ?? []) {
			records.push(parseConnectionRecord(rawRecord));
		}

		return records;
	},

	async clearConnectionRecords() {
		await callUnary("ClearConnectionRecords");
	},

	async setLanConnectAllowed(isAllowed) {
		await callUnary("SetLANConnectAllowed", { isAllowed });
	},
};
