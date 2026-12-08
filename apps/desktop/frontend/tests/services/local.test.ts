/**
 * 本机服务 ConnectRPC 客户端的单元测试，使用假的 fetch
 * 创建日期：2026-12-07
 * 修改日期：2026-12-08
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import { localConnectCodeDataSource, localConnectionRecordDataSource } from "@/services/modules/local";

import type { ConnectRequestEvent } from "@/types";

const BASE_PATH = "/api/local/desklink.v1.LocalService";

/**
 * 构造 Connect 流式帧
 * @param flags 帧标志
 * @param payload 帧内容
 */
function buildFrame(flags: number, payload: object): Uint8Array {
	const body = new TextEncoder().encode(JSON.stringify(payload));
	const frame = new Uint8Array(5 + body.length);

	frame[0] = flags;
	new DataView(frame.buffer).setUint32(1, body.length);
	frame.set(body, 5);

	return frame;
}

/**
 * 用给定的分块构造流式响应
 * @param chunks 依次推送的字节块
 */
function buildStreamResponse(chunks: Uint8Array[]): Response {
	const stream = new ReadableStream<Uint8Array>({
		start(controller) {
			for (const chunk of chunks) {
				controller.enqueue(chunk);
			}

			controller.close();
		},
	});

	return new Response(stream, { status: 200 });
}

describe("本机服务客户端", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it("读取连接码状态时 POST JSON 并转换字段", async () => {
		const fetchMock = vi.fn(async () => Response.json({
			temporaryCode: "123456",
			hasFixedPassword: true,
			isConfirmRequired: true,
			lanIps: ["192.168.1.5"],
			certificateFingerprint: "ABCD",
			isLanConnectAllowed: true,
		}));

		vi.stubGlobal("fetch", fetchMock);

		const info = await localConnectCodeDataSource.getConnectCodeInfo();

		expect(info).toEqual({
			temporaryCode: "123456",
			hasFixedPassword: true,
			isConfirmRequired: true,
			isSuspended: false,
			lanIps: ["192.168.1.5"],
			certificateFingerprint: "ABCD",
			isLanConnectAllowed: true,
		});

		const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];

		expect(url).toBe(`${BASE_PATH}/GetConnectCodeInfo`);
		expect(init.method).toBe("POST");
		expect((init.headers as Record<string, string>)["Connect-Protocol-Version"]).toBe("1");
	});

	it("刷新、设置、清除与确认开关调用对应接口并带上请求体", async () => {
		const fetchMock = vi.fn(async (url: string) => Response.json(url.endsWith("RefreshConnectCode") ? { temporaryCode: "777888" } : {}));

		vi.stubGlobal("fetch", fetchMock);

		const source = localConnectCodeDataSource;

		expect(await source.refreshConnectCode()).toBe("777888");
		await source.setFixedPassword("Passw0rdLong");
		await source.clearFixedPassword();
		await source.setConfirmRequired(false);
		await source.resumeConnectCode();
		await source.respondConnectRequest("req-1", true);

		const calls = fetchMock.mock.calls as unknown as [string, RequestInit][];

		const urls: string[] = [];

		for (const [url] of calls) {
			urls.push(url);
		}

		expect(urls).toEqual([
			`${BASE_PATH}/RefreshConnectCode`,
			`${BASE_PATH}/SetFixedPassword`,
			`${BASE_PATH}/ClearFixedPassword`,
			`${BASE_PATH}/SetConnectConfirmRequired`,
			`${BASE_PATH}/ResumeConnectCode`,
			`${BASE_PATH}/RespondConnectRequest`,
		]);
		expect(JSON.parse(String(calls[1][1].body))).toEqual({ password: "Passw0rdLong" });
		expect(JSON.parse(String(calls[3][1].body))).toEqual({ isRequired: false });
		expect(JSON.parse(String(calls[5][1].body))).toEqual({ requestId: "req-1", isAllowed: true });
	});

	it("接口失败时抛出服务返回的错误文案", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({ code: "invalid_argument", message: "固定密码需 8 到 64 位，且至少包含字母和数字" }, { status: 400 })));

		await expect(localConnectCodeDataSource.setFixedPassword("x")).rejects.toThrow("固定密码需 8 到 64 位");
	});

	it("响应不是 JSON 时抛出状态码描述", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => new Response("denied", { status: 401 })));

		await expect(localConnectCodeDataSource.refreshConnectCode()).rejects.toThrow("本机服务返回 401");
	});

	it("订阅确认请求时解析跨块的流式帧并忽略结束帧", async () => {
		const first = buildFrame(0, { requestId: "req-1", sourceHost: "192.168.1.8", expiresAtUnixMs: "1700000000000" });
		const second = buildFrame(0, { requestId: "req-1", isResolved: true });
		const third = buildFrame(0, { isStateChanged: true });
		const endFrame = buildFrame(2, {});
		const merged = new Uint8Array([...first, ...second, ...third, ...endFrame]);
		const fetchMock = vi.fn(async () => buildStreamResponse([merged.slice(0, 7), merged.slice(7)]));

		vi.stubGlobal("fetch", fetchMock);

		const events: ConnectRequestEvent[] = [];

		await localConnectCodeDataSource.watchConnectRequests((event) => events.push(event), new AbortController().signal);

		expect(events).toEqual([
			{ requestId: "req-1", sourceHost: "192.168.1.8", expiresAtMs: 1700000000000, isResolved: false, isStateChanged: false },
			{ requestId: "req-1", sourceHost: "", expiresAtMs: 0, isResolved: true, isStateChanged: false },
			{ requestId: "", sourceHost: "", expiresAtMs: 0, isResolved: false, isStateChanged: true },
		]);

		const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];

		expect(url).toBe(`${BASE_PATH}/WatchConnectRequests`);
		expect((init.headers as Record<string, string>)["Content-Type"]).toBe("application/connect+json");
		expect(init.body).toBeInstanceOf(Uint8Array);
	});

	it("订阅失败时抛出错误", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({ message: "本机服务未启动" }, { status: 503 })));

		await expect(localConnectCodeDataSource.watchConnectRequests(() => undefined, new AbortController().signal)).rejects.toThrow("本机服务未启动");
	});

	it("读取连接码状态时没有局域网字段按不允许处理", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({
			temporaryCode: "123456",
		})));

		const info = await localConnectCodeDataSource.getConnectCodeInfo();

		expect(info.isLanConnectAllowed).toBe(false);
	});
});

describe("连接记录与局域网开关", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it("查询记录时筛选条件转换为枚举名，响应转换为界面类型", async () => {
		const fetchMock = vi.fn(async () => Response.json({
			records: [
				{
					recordId: "rec-1",
					startedAtUnixMs: "1796692320000",
					direction: "CONNECTION_DIRECTION_CONTROLLED",
					peerName: "办公室台式机",
					method: "CONNECTION_METHOD_TEMPORARY_CODE",
					link: "CONNECTION_LINK_RELAY",
					regionName: "上海",
					durationMs: "5040000",
					result: "CONNECTION_RESULT_SUCCESS",
					endReason: "CONNECTION_END_REASON_NETWORK_LOST",
				},

				{
					recordId: "rec-2",
					startedAtUnixMs: "1796692000000",
					direction: "CONNECTION_DIRECTION_CONTROL",
					peerName: "192.168.1.8",
					method: "CONNECTION_METHOD_FIXED_PASSWORD",
					link: "CONNECTION_LINK_LAN",
					isInProgress: true,
					result: "CONNECTION_RESULT_WRONG_PASSWORD",
				},
			],
		}));

		vi.stubGlobal("fetch", fetchMock);

		const records = await localConnectionRecordDataSource.listConnectionRecords({
			direction: "controlled",
			result: "success",
		});

		const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];

		expect(url).toBe(`${BASE_PATH}/ListConnectionRecords`);
		expect(JSON.parse(String(init.body))).toEqual({
			direction: "CONNECTION_DIRECTION_CONTROLLED",
			result: "CONNECTION_RESULT_SUCCESS",
		});
		expect(records).toEqual([
			{
				recordId: "rec-1",
				startedAt: 1796692320000,
				direction: "controlled",
				peerName: "办公室台式机",
				method: "temporary-code",
				linkKind: "relay",
				regionName: "上海",
				durationMs: 5040000,
				isInProgress: false,
				result: "success",
				endReason: "network-lost",
			},

			{
				recordId: "rec-2",
				startedAt: 1796692000000,
				direction: "control",
				peerName: "192.168.1.8",
				method: "fixed-password",
				linkKind: "lan",
				regionName: "",
				durationMs: 0,
				isInProgress: true,
				result: "wrong-password",
				endReason: "none",
			},
		]);
	});

	it("方向与结果都选全部时请求体为空，没有记录时返回空数组", async () => {
		const fetchMock = vi.fn(async () => Response.json({}));

		vi.stubGlobal("fetch", fetchMock);

		const records = await localConnectionRecordDataSource.listConnectionRecords({
			direction: "all",
			result: "all",
		});

		const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];

		expect(JSON.parse(String(init.body))).toEqual({});
		expect(records).toEqual([]);
	});

	it("清空记录与设置局域网连接调用对应接口", async () => {
		const fetchMock = vi.fn(async () => Response.json({}));

		vi.stubGlobal("fetch", fetchMock);

		await localConnectionRecordDataSource.clearConnectionRecords();
		await localConnectionRecordDataSource.setLanConnectAllowed(false);

		const [clearUrl] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
		const [lanUrl, lanInit] = fetchMock.mock.calls[1] as unknown as [string, RequestInit];

		expect(clearUrl).toBe(`${BASE_PATH}/ClearConnectionRecords`);
		expect(lanUrl).toBe(`${BASE_PATH}/SetLANConnectAllowed`);
		expect(JSON.parse(String(lanInit.body))).toEqual({
			isAllowed: false,
		});
	});

	it("接口失败时抛出服务返回的错误文案", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({ message: "清空失败" }, { status: 500 })));

		await expect(localConnectionRecordDataSource.clearConnectionRecords()).rejects.toThrow("清空失败");
	});
});
