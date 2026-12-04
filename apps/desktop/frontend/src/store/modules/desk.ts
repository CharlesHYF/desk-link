/**
 * 界面展示的设备、账号与本机数据，启动时从数据源读取一次
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import { reactive } from "vue";

import { deskDataSource } from "@/services";
import { prototypeState } from "@/store/modules/prototype";

import type { DeskSnapshot } from "@/types";

export const deskData = reactive<DeskSnapshot>({
	account: {
		email: "",
		tailnetName: "",
	},
	localMachine: {
		name: "",
		os: "macos",
		lanIp: "",
		tailnetIp: "",
		connectCode: "",
		hasFixedPassword: false,
	},
	devices: [],
	connectionRecords: [],
	transfers: [],
	incomingFileNames: [],
	controller: {
		displayText: "",
		nativeResolution: "1080p",
		refreshHz: 60,
		hasHdrDisplay: false,
		decoderCodecs: [],
	},
	componentVersions: [],
	releaseNotes: [],
	installTasks: [],
	uninstallTasks: [],
});

/**
 * 从数据源读取界面数据，并用本机信息初始化连接码与固定密码状态
 */
export async function loadDeskData(): Promise<void> {
	const snapshot = await deskDataSource.loadSnapshot();

	Object.assign(deskData, snapshot);
	prototypeState.connectCode = snapshot.localMachine.connectCode;
	prototypeState.hasFixedPassword = snapshot.localMachine.hasFixedPassword;
}
