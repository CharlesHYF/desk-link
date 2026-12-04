/**
 * 内容展示组件与演示数据使用的类型定义
 * 创建日期：2026-10-13
 * 修改日期：2026-10-14
 */

export interface TreeNode {
	label: string;
	meta?: string;
	icon?: string;
	open?: boolean;
	children?: TreeNode[];
}

export interface TreeSelectPayload {
	path: string;
	label: string;
}

export interface SortPayload {
	item: unknown;
	oldIndex: number;
	newIndex: number;
	isCrossGroup: boolean;
}

export interface TocEntry {
	id: string;
	text: string;
	level: string;
}

export interface HeatmapCell {
	date: string;
	count: number;
	level: number;
	column: number;
	row: number;
}

export interface PostBlock {
	tag: "h2" | "h3" | "p";
	text: string;
}

export interface ShowcaseAuthor {
	name: string;
	initial: string;
	color: string;
}

export interface ShowcaseCardPost {
	imageIndex: number;
	title: string;
	desc: string;
	author: ShowcaseAuthor;
	minutes: number;
}

export interface ShowcaseFeedPost {
	id: number;
	author: ShowcaseAuthor;
	time: string;
	text: string;
	imageIndexes: number[];
	likes: number;
	comments: number;
	isLiked: boolean;
}

export interface ShowcaseComment {
	id: number;
	author: ShowcaseAuthor;
	text: string;
	time: string;
	likes?: number;
	replies: ShowcaseComment[];
}

export interface ShowcaseKanbanCard {
	id: number;
	text: string;
	author: ShowcaseAuthor;
}

export interface ShowcaseKanbanColumn {
	title: string;
	tagType: "default" | "primary" | "success";
	cards: ShowcaseKanbanCard[];
}

export interface ShowcaseTask {
	id: number;
	text: string;
	day: string;
}

export interface ShowcasePlan {
	name: string;
	price: string;
	unit: string;
	features: string[];
	isPopular: boolean;
	action: string;
}

export interface ShowcaseTestimonial {
	text: string;
	author: ShowcaseAuthor;
	role: string;
}

export interface ShelfItem {
	id: string;
	title: string;
	subtitle?: string;
	color?: string;
	cover?: string;
}

export interface ShowcaseShelfItem extends ShelfItem {
	desc: string;
	chapters: number;
	updated: string;
	tags: string[];
}

export interface CardDeckItem {
	id: string;
	title: string;
	subtitle?: string;
	color?: string;
	icon?: string;
}

export interface ShowcaseDeckItem extends CardDeckItem {
	desc: string;
	owner: string;
	progress: number;
}
