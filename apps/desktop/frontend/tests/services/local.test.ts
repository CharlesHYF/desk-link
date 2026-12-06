/**
 * 本机服务 ConnectRPC 客户端的单元测试，使用假的 fetch
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import { createLocalDeskDataSource } from "@/services/modules/local";

import type { ConnectRequestEvent, DeskDataSource, DeskSnapshot } from "@/types";

const BASE_PATH = "/api/local/desklink.v1.LocalService";

const baseSource: DeskDataSource = {
	async loadSnapshot() {
		return {
			localMachine: {
				name: "mock",
				os: "macos",
				lanIp: "1.1.1.1",
				tailnetIp: "",
				connectCode: "000000",
				hasFixedPassword: false,
			},
		} as DeskSnapshot;
	},
	async getConnectCodeInfo() {
		throw new Error("不应调用模拟数据源");
	},
	async refreshConnectCode() {
		throw new Error("不应调用模拟数据源");
	},
	async setFixedPassword() {},
	async clearFixedPassword() {},
	async setConfirmRequired() {},
	async resumeConnectCode() {},
	async respondConnectRequest() {},
	async watchConnectRequests() {},
};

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
		}));

		vi.stubGlobal("fetch", fetchMock);

		const info = await createLocalDeskDataSource(baseSource).getConnectCodeInfo();

		expect(info).toEqual({
			temporaryCode: "123456",
			hasFixedPassword: true,
			isConfirmRequired: true,
			isSuspended: false,
			lanIps: ["192.168.1.5"],
		});

		const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];

		expect(url).toBe(`${BASE_PATH}/GetConnectCodeInfo`);
		expect(init.method).toBe("POST");
		expect((init.headers as Record<string, string>)["Connect-Protocol-Version"]).toBe("1");
	});

	it("加载快照时用真实状态覆盖本机卡片的 IP 与连接码", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({
			temporaryCode: "999000",
			hasFixedPassword: true,
			lanIps: ["10.0.0.9", "10.0.0.10"],
		})));

		const snapshot = await createLocalDeskDataSource(baseSource).loadSnapshot();

		expect(snapshot.localMachine.lanIp).toBe("10.0.0.9");
		expect(snapshot.localMachine.connectCode).toBe("999000");
		expect(snapshot.localMachine.hasFixedPassword).toBe(true);
		expect(snapshot.localMachine.name).toBe("mock");
	});

	it("本机卡片的局域网 IP 取接口返回的第一个地址", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({
			temporaryCode: "999000",
			lanIps: ["192.168.8.167", "fd2d:94e5:7429:0:c84:595c:7e43:813b", "240e:3b5:d07d:9f0:1c94:eecb:e312:b5ee"],
		})));

		const snapshot = await createLocalDeskDataSource(baseSource).loadSnapshot();

		expect(snapshot.localMachine.lanIp).toBe("192.168.8.167");
	});

	it("刷新、设置、清除与确认开关调用对应接口并带上请求体", async () => {
		const fetchMock = vi.fn(async (url: string) => Response.json(url.endsWith("RefreshConnectCode") ? { temporaryCode: "777888" } : {}));

		vi.stubGlobal("fetch", fetchMock);

		const source = createLocalDeskDataSource(baseSource);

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

		await expect(createLocalDeskDataSource(baseSource).setFixedPassword("x")).rejects.toThrow("固定密码需 8 到 64 位");
	});

	it("响应不是 JSON 时抛出状态码描述", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => new Response("denied", { status: 401 })));

		await expect(createLocalDeskDataSource(baseSource).refreshConnectCode()).rejects.toThrow("本机服务返回 401");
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

		await createLocalDeskDataSource(baseSource).watchConnectRequests((event) => events.push(event), new AbortController().signal);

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

		await expect(createLocalDeskDataSource(baseSource).watchConnectRequests(() => undefined, new AbortController().signal)).rejects.toThrow("本机服务未启动");
	});
});
