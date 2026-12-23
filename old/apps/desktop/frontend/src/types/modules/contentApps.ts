/**
 * 评论、文件管理、排行榜、倒计时等应用级组件的数据类型
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export interface CommentItem {
	id: number;
	user: string;
	text: string;
	likes?: number;
	time?: string;
	to?: string;
	isLiked?: boolean;
	isOpen?: boolean;
	isNew?: boolean;
	replies?: CommentItem[];
}

export interface CommentSubmitPayload {
	comment: CommentItem;
	replyTo: number | null;
}

export interface FileNode {
	name: string;
	type?: "folder" | "file";
	size?: number;
	time?: string;
	children?: FileNode[];
}

export interface LeaderboardEntry {
	name: string;
	score: number;
}

export interface CountdownEntry {
	title: string;
	label: string;
	seconds: number;
	units?: string;
	isCompact?: boolean;
}

export type LoginProvider = "feishu" | "wechat" | "github" | "google";

export type LoginMethod = "pwd" | "sms" | "qr";

export interface LoginPayload {
	method: LoginMethod;
	account: string;
}
