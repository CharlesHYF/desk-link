/**
 * 本机服务 ConnectRPC 客户端的单元测试，使用假的 fetch
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import { localConnectCodeDataSource, localConnectionRecordDataSource } from "@/services/modules/local";

const BASE_PATH = "/api/local/desklink.v1.LocalService";

describe("本机服务客户端", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
		vi.useRealTimers();
	});

	it("本机核验超时会取消读取", async () => {
		vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });

		const fetchMock = vi.fn((_url: string, init: RequestInit) => new Promise<Response>((_resolve, reject) => {
			init.signal?.addEventListener("abort", () => reject(new DOMException("核验已取消", "AbortError")), { once: true });
		}));

		vi.stubGlobal("fetch", fetchMock);

		const result = expect(localConnectCodeDataSource.verifyConnectRequest("ab01")).rejects.toThrow("核验已取消");

		await vi.advanceTimersByTimeAsync(2000);
		await result;
		expect(fetchMock.mock.calls[0][1].signal?.aborted).toBe(true);
	});

	it("读取验证码状态时 POST JSON 并转换字段", async () => {
		const fetchMock = vi.fn(async () => Response.json({
			deviceCode: "541995352",
			verificationMode: "VERIFICATION_MODE_ANY",
			temporaryCode: "PC4WKYFT",
			hasFixedPassword: true,
			isConfirmRequired: true,
			lanIps: ["192.168.1.5"],
			certificateFingerprint: "ABCD",
			isLanConnectAllowed: true,
		}));

		vi.stubGlobal("fetch", fetchMock);

		const info = await localConnectCodeDataSource.getConnectCodeInfo();

		expect(info).toEqual({
			deviceCode: "541995352",
			verificationMode: "any",
			temporaryCode: "PC4WKYFT",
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

	it("通过本机代理核验指定确认请求，响应省略布尔字段时视为已结束", async () => {
		const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>()
			.mockResolvedValueOnce(Response.json({ isPending: true }))
			.mockResolvedValueOnce(Response.json({}));

		vi.stubGlobal("fetch", fetchMock);

		await expect(localConnectCodeDataSource.verifyConnectRequest("ab01")).resolves.toBe(true);
		await expect(localConnectCodeDataSource.verifyConnectRequest("ab01")).resolves.toBe(false);
		expect(fetchMock).toHaveBeenCalledTimes(2);

		for (const [url, init] of fetchMock.mock.calls) {
			expect(url).toBe(`${BASE_PATH}/VerifyConnectRequest`);
			expect(init.method).toBe("POST");
			expect(JSON.parse(String(init.body))).toEqual({ requestId: "ab01" });
		}
	});

	it("响应不是 JSON 时抛出状态码描述", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => new Response("denied", { status: 401 })));

		await expect(localConnectCodeDataSource.refreshConnectCode()).rejects.toThrow("本机服务返回 401");
	});

	it("读取验证码状态时没有局域网字段按不允许处理，没有验证方式按仅临时验证码处理", async () => {
		vi.stubGlobal("fetch", vi.fn(async () => Response.json({
			temporaryCode: "PC4WKYFT",
		})));

		const info = await localConnectCodeDataSource.getConnectCodeInfo();

		expect(info.isLanConnectAllowed).toBe(false);
		expect(info.verificationMode).toBe("temporary-code");
		expect(info.deviceCode).toBe("");
	});

	it("设置验证方式时把界面取值转换为枚举名", async () => {
		const fetchMock = vi.fn(async () => Response.json({}));

		vi.stubGlobal("fetch", fetchMock);

		await localConnectCodeDataSource.setVerificationMode("fixed-password");

		const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];

		expect(url).toBe(`${BASE_PATH}/SetVerificationMode`);
		expect(JSON.parse(String(init.body))).toEqual({
			mode: "VERIFICATION_MODE_FIXED_PASSWORD",
		});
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
