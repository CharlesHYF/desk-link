/**
 * AI 对话组件与演示数据使用的类型定义
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export type AiStatus = "ready" | "submitted" | "streaming";

export type AiToolStatus = "pending" | "running" | "completed" | "error";

export type AiTaskStatus = "pending" | "running" | "done";

export type AiFeedback = "up" | "down" | null;

export interface AiSnippet {
	uid: string;
	kind: "code" | "text";
	lang: string | null;
	text: string;
	lines: number;
	chars: number;
}

export interface AiAttachment {
	uid: string;
	name: string;
	size: number;
	type: string;
	url: string | null;
	raw?: File;
}

export interface AiSubmitPayload {
	text: string;
	files: AiAttachment[];
	snippets: AiSnippet[];
	tools: string[];
}

export interface AiSource {
	title: string;
	url: string;
}

export interface AiTaskItem {
	text: string;
	status: AiTaskStatus;
}

export interface AiToolCall {
	name: string;
	status: AiToolStatus;
	input: Record<string, unknown>;
	output: Record<string, unknown> | null;
}

export interface AiChatMessage {
	id: number;
	from: "user" | "assistant";
	text: string;
	snippets: AiSnippet[];
	question: string;
	isThinking: boolean;
	reasoning: string;
	tool: AiToolCall | null;
	isWaiting: boolean;
	branches: string[];
	branchIndex: number;
	isStreaming: boolean;
	isDone: boolean;
	sources: AiSource[];
	answerVariant: number;
}
