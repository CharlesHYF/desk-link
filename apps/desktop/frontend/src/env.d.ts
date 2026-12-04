/**
 * 声明全局属性与 Vite 客户端类型
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
/// <reference types="vite/client" />

import type { ToastApi } from "@/composables/useToast";

declare module "vue" {
	interface ComponentCustomProperties {
		$toast: ToastApi;
	}
}

export {};
