/**
 * 原型路由表，按窗口布局区分主界面、全屏页和安装器
 * 创建日期：2026-12-04
 * 修改日期：2026-12-12
 */
import { createRouter, createWebHashHistory } from "vue-router";

import { deskStatus, prototypeState } from "@/store";

import type { RouteRecordRaw } from "vue-router";

declare module "vue-router" {
	interface RouteMeta {
		layout: "main" | "bare" | "installer" | "banner";
		title: string;
	}
}

export const ONBOARDING_COMPLETED_KEY = "desklink.onboarding.completed";

const ONBOARDING_GUARDED_PATHS = ["/", "/devices"];

const ROUTES: RouteRecordRaw[] = [
	{
		path: "/",
		redirect: "/devices",
	},

	{
		path: "/onboarding",
		name: "onboarding",
		component: () => import("@/views/Onboarding/index.vue"),
		meta: {
			layout: "bare",
			title: "首次启动",
		},
	},

	{
		path: "/devices",
		name: "devices",
		component: () => import("@/views/Devices/index.vue"),
		meta: {
			layout: "main",
			title: "设备",
		},
	},

	{
		path: "/connect-code",
		name: "connect-code",
		component: () => import("@/views/ConnectCode/index.vue"),
		meta: {
			layout: "main",
			title: "设备 ID 连接",
		},
	},

	{
		path: "/records",
		name: "records",
		component: () => import("@/views/Records/index.vue"),
		meta: {
			layout: "main",
			title: "连接记录",
		},
	},

	{
		path: "/stream/:deviceId",
		name: "stream",
		component: () => import("@/views/Stream/index.vue"),
		meta: {
			layout: "bare",
			title: "串流中",
		},
	},

	{
		path: "/settings/:section?",
		name: "settings",
		component: () => import("@/views/Settings/index.vue"),
		meta: {
			layout: "main",
			title: "设置",
		},
	},

	{
		path: "/control-banner",
		name: "control-banner",
		component: () => import("@/views/ControlBanner/index.vue"),
		meta: {
			layout: "banner",
			title: "被控提示",
		},
	},

	{
		path: "/installer",
		name: "installer",
		component: () => import("@/views/Installer/index.vue"),
		meta: {
			layout: "installer",
			title: "DeskLink 安装程序",
		},
	},

	{
		path: "/uninstaller",
		name: "uninstaller",
		component: () => import("@/views/Uninstaller/index.vue"),
		meta: {
			layout: "installer",
			title: "卸载 DeskLink",
		},
	},
];

export const router = createRouter({
	history: createWebHashHistory(),
	routes: ROUTES,
});

/**
 * 检查本地存储中是否有引导完成标记，本地存储不可用时视为已完成，避免循环跳转引导页
 */
function hasCompletedOnboarding(): boolean {
	try {
		return localStorage.getItem(ONBOARDING_COMPLETED_KEY) !== null;
	} catch {
		return true;
	}
}

router.beforeEach((to) => {
	if (!ONBOARDING_GUARDED_PATHS.includes(to.path)) {
		return true;
	}

	if (hasCompletedOnboarding() || deskStatus.nodeState === "running") {
		return true;
	}

	return "/onboarding";
});

router.afterEach((to, from) => {
	if (to.name !== from.name) {
		prototypeState.viewState = "success";
	}
});
