/**
 * 通过 Wails 绑定调用本机 setup 服务的部署与权限数据源
 * 创建日期：2026-12-04
 * 修改日期：2026-12-09
 */
import { WAILS_BINDING_PREFIX } from "@/constants";

import type {
	DeployStatusRespVO,
	DeskSetupSource,
	OpenPermissionSettingsReqVO,
	PermissionStatusRespVO,
	RuntimeRecoveryRespVO,
	UpdatePermissionCheckReqVO,
} from "@/types";

const RUNTIME_RECOVERY_POLL_MS = 2000;

/**
 * 按绑定全名调用 Wails 方法，运行时模块在首次调用时才加载，避免导入时写入 window._wails
 * @param methodName 方法名，不含包路径前缀
 * @param args 传给绑定方法的参数
 */
async function callBinding<TResult>(methodName: string, ...args: unknown[]): Promise<TResult> {
	const { Call } = await import("@wailsio/runtime");
	const result = await Call.ByName(`${WAILS_BINDING_PREFIX}.${methodName}`, ...args);

	return result as TResult;
}

export const wailsDeskSetupSource: DeskSetupSource = {
	getDeployStatus() {
		return callBinding<DeployStatusRespVO>("GetDeployStatus");
	},

	watchRuntimeRecovery(handler) {
		let isCancelled = false;
		let requestVersion = 0;
		let unsubscribe: (() => void) | null = null;
		let recoveryTimer: ReturnType<typeof setTimeout> | undefined;

		function refresh(): void {
			clearTimeout(recoveryTimer);
			const version = ++requestVersion;

			void callBinding<RuntimeRecoveryRespVO>("GetRuntimeRecoveryStatus").then((status) => {
				if (isCancelled || version !== requestVersion) {
					return;
				}

				handler(status);

				if (status.message !== "") {
					recoveryTimer = setTimeout(refresh, RUNTIME_RECOVERY_POLL_MS);
				}
			}).catch(() => undefined);
		}

		void import("@wailsio/runtime").then(({ Events }) => {
			if (isCancelled) {
				return;
			}

			unsubscribe = Events.On("setup:runtime-recovery-changed", refresh);
			refresh();
		});

		return () => {
			isCancelled = true;
			clearTimeout(recoveryTimer);
			unsubscribe?.();
		};
	},

	deploy() {
		return callBinding<DeployStatusRespVO>("Deploy");
	},

	getPermissionStatus() {
		return callBinding<PermissionStatusRespVO>("GetPermissionStatus");
	},

	async updatePermissionCheck(request: UpdatePermissionCheckReqVO) {
		await callBinding<void>("UpdatePermissionCheck", request);
	},

	async openPermissionSettings(request: OpenPermissionSettingsReqVO) {
		await callBinding<void>("OpenPermissionSettings", request);
	},

	async acknowledgeReauth() {
		await callBinding<void>("AcknowledgeReauth");
	},
};
