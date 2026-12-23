/**
 * 维护最多五十步的撤销重做记录
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema } from "./schema";
export const LOWCODE_HISTORY_LIMIT = 50;
export function createHistory<T>(initial: T) {
	const past: T[] = [];
	const future: T[] = [];
	let current = cloneSchema(initial);

	return {
		get canUndo() {
			return past.length > 0;
		},
		get canRedo() {
			return future.length > 0;
		},
		push(next: T): T {
			past.push(current);
			if (past.length > LOWCODE_HISTORY_LIMIT) {
				past.shift();
			}
			future.length = 0;
			current = cloneSchema(next);

			return cloneSchema(current);
		},
		undo(): T {
			if (past.length) {
				future.push(current);
				current = past.pop() as T;
			}

			return cloneSchema(current);
		},
		redo(): T {
			if (future.length) {
				past.push(current);
				current = future.pop() as T;
			}

			return cloneSchema(current);
		},
		reset(next: T): void {
			current = cloneSchema(next);
			past.length = 0;
			future.length = 0;
		},
	};
}
