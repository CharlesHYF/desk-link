/**
 * 界面数据源与部署权限数据源的唯一入口，Wails 中调用本机绑定，其余环境使用模拟数据
 * 创建日期：2026-12-04
 * 修改日期：2026-12-06
 */
import { mockDeskDataSource, mockDeskSetupSource } from "@/services/modules/mock";
import { wailsDeskSetupSource } from "@/services/modules/wails";

import type { DeskDataSource, DeskSetupSource } from "@/types";

const isWailsRuntime = typeof window !== "undefined" && "_wails" in window;

export const deskDataSource: DeskDataSource = mockDeskDataSource;

export const deskSetupSource: DeskSetupSource = isWailsRuntime ? wailsDeskSetupSource : mockDeskSetupSource;
