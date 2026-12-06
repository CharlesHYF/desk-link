/**
 * 界面数据源的唯一入口，开发模式使用模拟数据，打包后的桌面应用连接本机服务
 * 创建日期：2026-12-04
 * 修改日期：2026-12-07
 */
import { createLocalDeskDataSource } from "@/services/modules/local";
import { mockDeskDataSource } from "@/services/modules/mock";

import type { DeskDataSource } from "@/types";

export const deskDataSource: DeskDataSource = import.meta.env.DEV ? mockDeskDataSource : createLocalDeskDataSource(mockDeskDataSource);
