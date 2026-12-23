/**
 * 分页页码列表与页数计算
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import type { PageItem } from "@/types";

const FIXED_EDGE_SLOTS = 5;

const SIBLING_SIDES = 2;

const SECOND_PAGE = 2;

/**
 * 计算总页数，至少为 1 页
 * @param total 数据总条数
 * @param pageSize 每页条数
 */
export function getPageCount(total: number, pageSize: number): number {
	if (pageSize <= 0) {
		return 1;
	}

	return Math.max(1, Math.ceil(total / pageSize));
}

/**
 * 将页码限制在 1 到总页数之间
 * @param page 目标页码
 * @param pageCount 总页数
 */
export function clampPage(page: number, pageCount: number): number {
	const rounded = Math.round(page) || 1;

	return Math.min(Math.max(1, pageCount), Math.max(1, rounded));
}

/**
 * 组装分页按钮列表，超出时以省略占位折叠中间页码
 * @param current 当前页
 * @param pageCount 总页数
 * @param siblingCount 当前页两侧保留的页码数
 */
export function buildPageList(current: number, pageCount: number, siblingCount: number = 1): PageItem[] {
	const pages: PageItem[] = [];

	if (pageCount <= FIXED_EDGE_SLOTS + siblingCount * SIBLING_SIDES) {
		for (let page = 1; page <= pageCount; page++) {
			pages.push(page);
		}

		return pages;
	}

	const leftEdge = Math.max(SECOND_PAGE, current - siblingCount);
	const rightEdge = Math.min(pageCount - 1, current + siblingCount);
	pages.push(1);

	if (leftEdge > SECOND_PAGE) {
		pages.push("prev-more");
	}

	for (let page = leftEdge; page <= rightEdge; page++) {
		pages.push(page);
	}

	if (rightEdge < pageCount - 1) {
		pages.push("next-more");
	}

	pages.push(pageCount);

	return pages;
}

/**
 * 计算修改每页条数后保持首条数据可见的页码
 * @param currentPage 当前页
 * @param oldSize 原每页条数
 * @param newSize 新每页条数
 * @param total 数据总条数
 */
export function getPageAfterResize(currentPage: number, oldSize: number, newSize: number, total: number): number {
	const firstIndex = (currentPage - 1) * oldSize;

	return clampPage(Math.floor(firstIndex / newSize) + 1, getPageCount(total, newSize));
}
