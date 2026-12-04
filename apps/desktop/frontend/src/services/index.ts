/**
 * 界面数据源的唯一入口，桌面数据当前指向模拟数据，安装器在 Wails 窗口内使用真实服务
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import { isWailsEnvironment, wailsInstallerDataSource } from "@/services/modules/installer";
import { mockDeskDataSource, mockInstallerDataSource } from "@/services/modules/mock";

import type { DeskDataSource, InstallerDataSource } from "@/types";

export const deskDataSource: DeskDataSource = mockDeskDataSource;

export const installerDataSource: InstallerDataSource = isWailsEnvironment() ? wailsInstallerDataSource : mockInstallerDataSource;
