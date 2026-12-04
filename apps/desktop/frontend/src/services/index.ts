/**
 * 界面数据源的唯一入口，当前指向模拟数据
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import { mockDeskDataSource } from "@/services/modules/mock";

import type { DeskDataSource } from "@/types";

export const deskDataSource: DeskDataSource = mockDeskDataSource;
