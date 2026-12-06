/**
 * 本机 desk-link 服务的 ConnectRPC 客户端，经桌面应用的 /api/local 代理访问 LocalService
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import type { ConnectCodeInfo, ConnectRequestEvent, DeskDataSource } from "@/types";

const LOCAL_SERVICE_PATH = "/api/local/desklink.v1.LocalService";

const CONNECT_STREAM_HEADER_BYTES = 5;

const CONNECT_END_STREAM_FLAG = 2;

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
	};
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

/**
 * 创建数据源：连接码相关方法访问本机服务，其余数据沿用 baseSource，本机卡片的 IP 与连接码用真实状态覆盖
 * @param baseSource 尚未接入真实接口的数据来源
 */
export function createLocalDeskDataSource(baseSource: DeskDataSource): DeskDataSource {
	return {
		...baseSource,

		async loadSnapshot() {
			const snapshot = await baseSource.loadSnapshot();
			const info = await this.getConnectCodeInfo();

			snapshot.localMachine.lanIp = info.lanIps[0] ?? "";
			snapshot.localMachine.connectCode = info.temporaryCode;
			snapshot.localMachine.hasFixedPassword = info.hasFixedPassword;

			return snapshot;
		},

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
}
