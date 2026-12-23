/**
 * 组件库对外共享的属性与数据结构类型
 * 创建日期：2026-10-13
 * 修改日期：2026-10-14
 */

export type RateLimitMode = "none" | "debounce" | "throttle";

export type OptionValue = string | number | boolean;

export interface OptionItem {
	label: string;
	value: OptionValue;
	desc?: string;
	disabled?: boolean;
	icon?: string;
}

export type OptionSource = OptionItem | string | number;

export interface MenuItem {
	label?: string;
	value?: string;
	kbd?: string;
	danger?: boolean;
	disabled?: boolean;
	divider?: boolean;
}

export interface HighlightPart {
	text: string;
	isMatch: boolean;
}

export type PageItem = number | "prev-more" | "next-more";

export type FileKind = "image" | "pdf" | "video" | "audio" | "text" | "doc" | "sheet" | "slide" | "zip" | "other";

export interface ScrollInfo {
	top: number;
	max: number;
}

export interface StepItem {
	title: string;
	desc?: string;
}

export interface NavItem {
	label: string;
	value: string;
	badge?: string | number;
	icon?: string;
	href?: string;
	desc?: string;
	children?: NavItem[];
	featured?: NavFeatured;
	cols?: number;
}

export interface NavFeatured {
	title: string;
	desc: string;
	image: string;
	href?: string;
}

export interface SideGroup {
	group: string;
	children: NavItem[];
}

export interface TableColumn {
	key: string;
	title: string;
	width?: string;
	align?: "left" | "center" | "right";
	sortable?: boolean;
	fixed?: "right";
	ellipsis?: boolean;
}

export type TableRow = Record<string, unknown>;

export interface UploadFile {
	uid: string;
	name: string;
	size: number;
	type: string;
	status: "uploading" | "done" | "error";
	percent: number;
	url: string | null;
	raw?: File;
}

export interface PreviewFile {
	name: string;
	size?: number;
	type?: string;
	url?: string | null;
	thumb?: string;
}

export interface PreviewImage {
	src: string;
	thumb?: string;
	title?: string;
}

export interface ChartSeries {
	key: string;
	name?: string;
	color?: string;
}

export type ChartDatum = Record<string, string | number>;

export interface DonutDatum {
	label: string;
	value: number;
	color?: string;
}

export interface DescriptionItem {
	label: string;
	value: string;
}

export interface TimelineItem {
	title: string;
	time: string;
	content: string;
	isActive?: boolean;
}

export interface StatisticItem {
	label: string;
	value: string;
	delta: string;
	isUp: boolean;
}

export interface ToastOptions {
	message: string;
	type?: ToastType;
	duration?: number;
}

export type ToastType = "info" | "success" | "warning" | "error";

export interface TourStep {
	target: string;
	title: string;
	content: string;
	placement?: "top" | "bottom" | "right";
}

export interface ListItem {
	id: number | string;
	title: string;
	desc: string;
}

export type ChCodeBlockView = "code" | "diff";

export interface CodeToken {
	text: string;
	// 高亮类名后缀，普通文本为 null
	tokenClass: string | null;
}

export type CodeDiffChange = "same" | "added" | "removed";

export interface CodeDiffLine {
	change: CodeDiffChange;
	text: string;
	// 删除行为原行号，其余为新行号
	lineNumber: number;
	// 行内变化片段的起止字符位置
	marks: Array<[number, number]>;
	// 该行在所属文本中的行下标，用于读取整段高亮结果
	sourceIndex: number;
}

export interface CodeDiffResult {
	lines: CodeDiffLine[];
	addedCount: number;
	removedCount: number;
}
