/**
 * DeskLink 界面入口，读取界面数据后安装组件库与路由并挂载应用
 * 创建日期：2026-10-13
 * 修改日期：2026-12-10
 */
import { createApp } from "vue";

import App from "@/App.vue";
import { ChUI } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import DeskPermissionList from "@/components/DeskPermissionList/index.vue";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import DeskStatePane from "@/components/DeskStatePane/index.vue";
import { router } from "@/router";
import { loadDeskData } from "@/store";
import "@/style/index.css";

/**
 * 等待首个路由解析后读取界面数据并挂载应用，读取失败时仍挂载并在控制台记录原因
 * 安装器与卸载器窗口没有桌面应用的后端接口，跳过读取界面数据
 */
async function mountApp(): Promise<void> {
	const app = createApp(App).use(ChUI).use(router).component("DeskStatePane", DeskStatePane).component("DeskBrandLogo", DeskBrandLogo).component("DeskPermissionList", DeskPermissionList).component("DeskQualityPicker", DeskQualityPicker);

	await router.isReady();

	if (router.currentRoute.value.meta.layout !== "installer") {
		try {
			await loadDeskData();
		} catch (error) {
			console.error("读取界面数据失败", error);
		}
	}

	app.mount("#app");
}

mountApp();
