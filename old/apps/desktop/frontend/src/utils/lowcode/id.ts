/**
 * 生成节点标识与唯一字段名
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */

import type { LowcodeNode, LowcodeField } from "@/types";
export function createNodeId(nodes: LowcodeNode[], prefix = "node"): string {
	const used = new Set<string>();
	function collectIds(entries: LowcodeNode[]): void {
		for (const entry of entries) {
			used.add(entry.id);
			collectIds(entry.children || []);
		}
	}
	collectIds(nodes);
	let sequence = 1;
	while (used.has(`${prefix}_${sequence}`)) {
		sequence += 1;
	}

	return `${prefix}_${sequence}`;
}
export function createFieldName(fields: LowcodeField[]): string {
	let sequence = 1;
	while (fields.some((field) => field.name === `field_${sequence}`)) {
		sequence += 1;
	}

	return `field_${sequence}`;
}
export function deduplicateIds(nodes: LowcodeNode[]): number {
	const used = new Set<string>();
	let count = 0;
	function visitNodes(entries: LowcodeNode[]): void {
		for (const entry of entries) {
			if (used.has(entry.id)) {
				entry.id = createNodeId(nodes);
				count += 1;
			}
			used.add(entry.id);
			visitNodes(entry.children || []);
		}
	}
	visitNodes(nodes);

	return count;
}
