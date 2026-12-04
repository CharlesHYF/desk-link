/**
 * 图示编辑的撤销重做历史，保存完整数据快照，最多保留 50 步
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramHistory } from "@/types";

export const HISTORY_LIMIT = 50;

// 同一合并键在该时间内的连续操作算一步，例如连续按方向键
export const HISTORY_MERGE_MS = 1000;

/**
 * 创建撤销重做历史：push 传入修改前的数据，undo、redo 传入当前数据并返回要恢复的数据
 */
export function createHistory<TSnapshot>(limit = HISTORY_LIMIT, now: () => number = Date.now): DiagramHistory<TSnapshot> {
	const undoStack: TSnapshot[] = [];
	const redoStack: TSnapshot[] = [];
	let lastMergeKey: string | null = null;
	let lastPushAt = 0;

	return {
		push(snapshot: TSnapshot, mergeKey: string | null = null): void {
			const time = now();
			const isMerged = mergeKey !== null && mergeKey === lastMergeKey && time - lastPushAt <= HISTORY_MERGE_MS && undoStack.length > 0;

			lastMergeKey = mergeKey;
			lastPushAt = time;
			redoStack.length = 0;

			if (isMerged) {
				return;
			}

			undoStack.push(snapshot);

			if (undoStack.length > limit) {
				undoStack.shift();
			}
		},

		undo(current: TSnapshot): TSnapshot | null {
			const previous = undoStack.pop();

			lastMergeKey = null;

			if (previous === undefined) {
				return null;
			}

			redoStack.push(current);

			return previous;
		},

		redo(current: TSnapshot): TSnapshot | null {
			const next = redoStack.pop();

			lastMergeKey = null;

			if (next === undefined) {
				return null;
			}

			undoStack.push(current);

			return next;
		},

		canUndo(): boolean {
			return undoStack.length > 0;
		},

		canRedo(): boolean {
			return redoStack.length > 0;
		},

		clear(): void {
			undoStack.length = 0;
			redoStack.length = 0;
			lastMergeKey = null;
		},
	};
}
