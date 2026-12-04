/**
 * 导航组件使用的类型定义
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export interface BreadcrumbItem {
	label: string;
	href?: string;
}

export type BreadcrumbSource = BreadcrumbItem | string;

export interface TabbarItem {
	label: string;
	value: string;
	icon?: string;
	badge?: string | number;
}

export interface SideProject {
	name: string;
	desc: string;
	percent: number;
	team: Array<{ name: string }>;
}

export interface InboxMessage {
	id: number;
	name: string;
	text: string;
	time: string;
}
