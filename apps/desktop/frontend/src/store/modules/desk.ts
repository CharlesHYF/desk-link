/**
 * 界面展示的设备、账号与本机数据，启动时从数据源读取一次
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { reactive } from "vue";

import { deskDataSource } from "@/services";
import { prototypeState } from "@/store/modules/prototype";

import type { ConnectCodeInfo, ConnectRequestEvent, DeskSnapshot } from "@/types";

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

export const connectRequestState = reactive<{ pending: ConnectRequestEvent | null }>({
	pending: null,
});

/**
 * 从数据源读取界面数据，并用本机信息初始化连接码与固定密码状态
 */
export async function loadDeskData(): Promise<void> {
	const snapshot = await deskDataSource.loadSnapshot();

	Object.assign(deskData, snapshot);
	prototypeState.connectCode = snapshot.localMachine.connectCode;
	prototypeState.hasFixedPassword = snapshot.localMachine.hasFixedPassword;
	await loadConnectCodeInfo();
}

/**
 * 把连接码状态同步到界面状态与本机信息
 * @param info 数据源返回的连接码状态
 */
function applyConnectCodeInfo(info: ConnectCodeInfo): void {
	prototypeState.connectCode = info.temporaryCode;
	prototypeState.hasFixedPassword = info.hasFixedPassword;
	prototypeState.isConfirmRequired = info.isConfirmRequired;
	prototypeState.isConnectCodeSuspended = info.isSuspended;
	deskData.localMachine.lanIp = info.lanIps[0] ?? "";
}

/**
 * 重新读取连接码状态
 */
export async function loadConnectCodeInfo(): Promise<void> {
	applyConnectCodeInfo(await deskDataSource.getConnectCodeInfo());
}

/**
 * 手动刷新临时连接码
 */
export async function refreshConnectCode(): Promise<void> {
	prototypeState.connectCode = await deskDataSource.refreshConnectCode();
}

/**
 * 设置或修改固定密码，失败时抛出带原因的错误
 * @param password 新密码
 */
export async function saveFixedPassword(password: string): Promise<void> {
	await deskDataSource.setFixedPassword(password);
	prototypeState.hasFixedPassword = true;
}

/**
 * 清除固定密码
 */
export async function clearFixedPassword(): Promise<void> {
	await deskDataSource.clearFixedPassword();
	prototypeState.hasFixedPassword = false;
}

/**
 * 设置临时码连接是否需要本机确认
 * @param isRequired 是否需要确认
 */
export async function saveConfirmRequired(isRequired: boolean): Promise<void> {
	await deskDataSource.setConfirmRequired(isRequired);
	prototypeState.isConfirmRequired = isRequired;
}

/**
 * 手动恢复被暂停的连接码连接，并读取最新的临时码
 */
export async function resumeConnectCode(): Promise<void> {
	await deskDataSource.resumeConnectCode();
	await loadConnectCodeInfo();
}

/**
 * 响应当前的本机确认请求并关闭弹窗
 * @param isAllowed 是否允许
 */
export async function respondConnectRequest(isAllowed: boolean): Promise<void> {
	const request = connectRequestState.pending;

	if (!request) {
		return;
	}

	connectRequestState.pending = null;
	await deskDataSource.respondConnectRequest(request.requestId, isAllowed);
}

/**
 * 订阅本机确认请求与连接码状态变化，请求结束或状态变化后同步刷新连接码状态，返回停止订阅的函数
 */
export function startWatchConnectRequests(): () => void {
	const controller = new AbortController();

	deskDataSource.watchConnectRequests((event) => {
		if (event.isStateChanged) {
			loadConnectCodeInfo().catch(() => undefined);

			return;
		}

		if (!event.isResolved) {
			connectRequestState.pending = event;

			return;
		}

		if (connectRequestState.pending?.requestId === event.requestId) {
			connectRequestState.pending = null;
		}

		loadConnectCodeInfo().catch(() => undefined);
	}, controller.signal).catch(() => undefined);

	return () => controller.abort();
}
