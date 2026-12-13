/**
 * 设备 ID 直连动作的单元测试：状态写入、数据源调用与失败标记
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

import { codePeerState, connectByDeviceCode, deskStatus, retryConnect } from "@/store";

const fakeSource = vi.hoisted(() => ({
	connectByDeviceCode: vi.fn(),
	connectDevice: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		connectByDeviceCode: fakeSource.connectByDeviceCode,
		connectDevice: fakeSource.connectDevice,
	},
	installerDataSource: {},
	connectCodeDataSource: {},
}));

beforeEach(() => {
	fakeSource.connectByDeviceCode.mockReset().mockResolvedValue(undefined);
	fakeSource.connectDevice.mockReset().mockResolvedValue(undefined);
	deskStatus.connect.status = "idle";
	deskStatus.connect.deviceId = "";
	deskStatus.connect.message = "";
	codePeerState.device = null;
});

describe("connectByDeviceCode", () => {
	it("把去掉空格的设备 ID 与凭据交给数据源并进入连接中", async () => {
		await connectByDeviceCode({
			deviceCode: "541 995 352",
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});

		expect(fakeSource.connectByDeviceCode).toHaveBeenCalledWith({
			deviceCode: "541995352",
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});
		expect(deskStatus.connect.status).toBe("running");
		expect(deskStatus.connect.deviceId).toBe("541995352");
		expect(deskStatus.connect.deviceName).toBe("541 995 352");
		expect(deskStatus.connect.stage).toBe("network");
	});

	it("为串流页记录以设备 ID 为标识、分组设备 ID 为名称的对端设备", async () => {
		await connectByDeviceCode({
			deviceCode: "541995352",
			credential: "secret-pass1",
			peerFingerprint: "",
		});

		expect(codePeerState.device?.id).toBe("541995352");
		expect(codePeerState.device?.name).toBe("541 995 352");
	});

	it("数据源抛错时标记失败并保留原因", async () => {
		fakeSource.connectByDeviceCode.mockRejectedValue(new Error("已有连接正在进行"));

		await connectByDeviceCode({
			deviceCode: "541995352",
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});

		expect(deskStatus.connect.status).toBe("failed");
		expect(deskStatus.connect.message).toBe("已有连接正在进行");
	});

	it("重试不会用设备 ID 调用同账号设备连接", async () => {
		await connectByDeviceCode({
			deviceCode: "541995352",
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});
		await retryConnect();

		expect(fakeSource.connectDevice).not.toHaveBeenCalled();
	});
});
