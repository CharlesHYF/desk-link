/**
 * 时序图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramEdgeStyle, DiagramNodeStyle } from "@/types/modules/diagram";

export type SequenceParticipantKind = "participant" | "actor" | "database";

export interface SequenceParticipant {
	id: string;
	name: string;
	kind?: SequenceParticipantKind;
	style?: DiagramNodeStyle;
}

export type SequenceMessageKind = "sync" | "async" | "reply";

export interface SequenceMessage {
	id: string;
	from: string;
	to: string;
	text: string;
	kind?: SequenceMessageKind;
	activate?: boolean;
	deactivate?: boolean;
	style?: DiagramEdgeStyle;
}

export type SequenceFragmentKind = "loop" | "alt" | "opt" | "par";

export interface SequenceFragmentBranch {
	condition: string;
	messageIds: string[];
}

export interface SequenceFragment {
	id: string;
	kind: SequenceFragmentKind;
	branches: SequenceFragmentBranch[];
}

export interface SequenceNote {
	id: string;
	text: string;
	after: string;
	over: string | string[];
}

export interface SequenceData {
	participants: SequenceParticipant[];
	messages: SequenceMessage[];
	fragments?: SequenceFragment[];
	notes?: SequenceNote[];
}
