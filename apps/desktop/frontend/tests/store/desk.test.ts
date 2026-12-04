/**
 * 界面数据读取的单元测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import { describe, expect, it } from "vitest";

import { deskData, loadDeskData, prototypeState } from "@/store";

describe("loadDeskData", () => {
	it("读取数据源后填充界面数据并同步本机连接码", async () => {
		await loadDeskData();

		expect(deskData.devices.length).toBeGreaterThan(0);
		expect(deskData.account.email).not.toBe("");
		expect(prototypeState.connectCode).toBe(deskData.localMachine.connectCode);
		expect(prototypeState.hasFixedPassword).toBe(deskData.localMachine.hasFixedPassword);
	});

	it("每次读取得到的是数据副本，修改界面数据不影响数据源", async () => {
		await loadDeskData();
		const originalName = deskData.devices[0].name;
		deskData.devices[0].name = "已被修改";

		await loadDeskData();

		expect(deskData.devices[0].name).toBe(originalName);
	});
});
