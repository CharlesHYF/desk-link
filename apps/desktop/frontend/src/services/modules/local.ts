/**
 * 本机 desk-link 服务的 ConnectRPC 客户端，经桌面应用的 /api/local 代理访问 LocalService
 * 创建日期：2026-12-07
 * 修改日期：2026-12-08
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
	ConnectRequestEvent,
} from "@/types";

const LOCAL_SERVICE_PATH = "/api/local/desklink.v1.LocalService";

const CONNECT_STREAM_HEADER_BYTES = 5;

const CONNECT_END_STREAM_FLAG = 2;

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

interface RawConnectCodeInfo {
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

interface RawConnectRequest {
	requestId?: string;
	sourceHost?: string;
	expiresAtUnixMs?: string | number;
	isResolved?: boolean;
	isStateChanged?: boolean;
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
 */
async function callUnary<T>(method: string, body: object = {}): Promise<T> {
	const response = await fetch(`${LOCAL_SERVICE_PATH}/${method}`, {
		method: "POST",
		headers: {
			"Content-Type": "application/json",
			"Connect-Protocol-Version": "1",
		},
		body: JSON.stringify(body),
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

/**
 * 把原始确认请求转换为界面使用的结构，int64 字段在 JSON 中是字符串
 * @param raw 流中的一条 JSON 消息
 */
function parseConnectRequest(raw: RawConnectRequest): ConnectRequestEvent {
	return {
		requestId: raw.requestId ?? "",
		sourceHost: raw.sourceHost ?? "",
		expiresAtMs: Number(raw.expiresAtUnixMs ?? 0),
		isResolved: raw.isResolved ?? false,
		isStateChanged: raw.isStateChanged ?? false,
	};
}

/**
 * 读取并解析流中累积的完整帧，返回剩余未满一帧的字节
 * @param buffer 已接收的字节
 * @param onEvent 每解析出一条消息调用一次
 */
function drainFrames(buffer: Uint8Array, onEvent: (event: ConnectRequestEvent) => void): Uint8Array {
	let rest = buffer;
	const decoder = new TextDecoder();

	while (rest.length >= CONNECT_STREAM_HEADER_BYTES) {
		const view = new DataView(rest.buffer, rest.byteOffset, rest.byteLength);
		const flags = rest[0];
		const length = view.getUint32(1);

		if (rest.length < CONNECT_STREAM_HEADER_BYTES + length) {
			break;
		}

		const payload = rest.subarray(CONNECT_STREAM_HEADER_BYTES, CONNECT_STREAM_HEADER_BYTES + length);

		rest = rest.subarray(CONNECT_STREAM_HEADER_BYTES + length);

		if (flags === CONNECT_END_STREAM_FLAG) {
			continue;
		}

		onEvent(parseConnectRequest(JSON.parse(decoder.decode(payload)) as RawConnectRequest));
	}

	return rest;
}

/**
 * 订阅本机确认请求，直到 signal 取消或连接断开
 * @param onEvent 收到请求或请求结束事件
 * @param signal 取消订阅的信号
 */
async function watchConnectRequests(onEvent: (event: ConnectRequestEvent) => void, signal: AbortSignal): Promise<void> {
	const requestJson = new TextEncoder().encode("{}");
	const frame = new Uint8Array(CONNECT_STREAM_HEADER_BYTES + requestJson.length);

	new DataView(frame.buffer).setUint32(1, requestJson.length);
	frame.set(requestJson, CONNECT_STREAM_HEADER_BYTES);

	const response = await fetch(`${LOCAL_SERVICE_PATH}/WatchConnectRequests`, {
		method: "POST",
		headers: {
			"Content-Type": "application/connect+json",
			"Connect-Protocol-Version": "1",
		},
		body: frame,
		signal,
	});

	if (!response.ok || !response.body) {
		throw new Error(await readErrorMessage(response));
	}

	const reader = response.body.getReader();
	let pending: Uint8Array = new Uint8Array(0);

	for (;;) {
		const { done, value } = await reader.read();

		if (done) {
			return;
		}

		const merged = new Uint8Array(pending.length + value.length);

		merged.set(pending);
		merged.set(value, pending.length);
		pending = drainFrames(merged, onEvent);
	}
}

export const localConnectCodeDataSource: ConnectCodeDataSource = {
	async getConnectCodeInfo() {
		return parseConnectCodeInfo(await callUnary<RawConnectCodeInfo>("GetConnectCodeInfo"));
	},

	async refreshConnectCode() {
		const response = await callUnary<RawConnectCodeInfo>("RefreshConnectCode");

		return response.temporaryCode ?? "";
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

	async respondConnectRequest(requestId, isAllowed) {
		await callUnary("RespondConnectRequest", { requestId, isAllowed });
	},

	watchConnectRequests,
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
