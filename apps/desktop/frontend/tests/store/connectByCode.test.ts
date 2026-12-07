/**
 * 连接码直连动作的单元测试：状态写入、数据源调用与失败标记
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

import { codePeerState, connectByCode, deskStatus, retryConnect } from "@/store";

const fakeSource = vi.hoisted(() => ({
	connectByCode: vi.fn(),
	connectDevice: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		connectByCode: fakeSource.connectByCode,
		connectDevice: fakeSource.connectDevice,
	},
	installerDataSource: {},
	connectCodeDataSource: {},
}));

beforeEach(() => {
	fakeSource.connectByCode.mockReset().mockResolvedValue(undefined);
	fakeSource.connectDevice.mockReset().mockResolvedValue(undefined);
	deskStatus.connect.status = "idle";
	deskStatus.connect.deviceId = "";
	deskStatus.connect.message = "";
	codePeerState.device = null;
});

describe("connectByCode", () => {
	it("把 IP、认证方式与凭据交给数据源并进入连接中", async () => {
		await connectByCode({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
			peerFingerprint: "",
		});

		expect(fakeSource.connectByCode).toHaveBeenCalledWith({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
			peerFingerprint: "",
		});
		expect(deskStatus.connect.status).toBe("running");
		expect(deskStatus.connect.deviceId).toBe("192.168.1.41");
		expect(deskStatus.connect.stage).toBe("network");
	});

	it("为串流页记录以 IP 为 ID 的对端设备", async () => {
		await connectByCode({
			address: "192.168.1.41",
			method: "password",
			credential: "secret-pass1",
			peerFingerprint: "",
		});

		expect(codePeerState.device?.id).toBe("192.168.1.41");
		expect(codePeerState.device?.name).toBe("192.168.1.41");
	});

	it("数据源抛错时标记失败并保留原因", async () => {
		fakeSource.connectByCode.mockRejectedValue(new Error("已有连接正在进行"));

		await connectByCode({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
			peerFingerprint: "",
		});

		expect(deskStatus.connect.status).toBe("failed");
		expect(deskStatus.connect.message).toBe("已有连接正在进行");
	});

	it("重试不会用 IP 调用按设备 ID 的连接", async () => {
		await connectByCode({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
			peerFingerprint: "",
		});
		await retryConnect();

		expect(fakeSource.connectDevice).not.toHaveBeenCalled();
	});
});
