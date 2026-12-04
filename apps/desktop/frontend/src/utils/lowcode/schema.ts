/**
 * 操作低代码节点树与表单结构
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */

import type { LowcodeNode, LowcodeFormSchema, LowcodeField } from "@/types";
export function cloneSchema<T>(value: T): T {
	return JSON.parse(JSON.stringify(value)) as T;
}
export function createFormSchema(): LowcodeFormSchema {
	return {
		version: 1,
		settings: {
			labelPosition: "top",
			size: "comfortable",
			submitText: "提交",
			showReset: true,
		},
		fields: [],
	};
}
export function getNode(nodes: LowcodeNode[], id: string): LowcodeNode | null {
	for (const node of nodes) {
		if (node.id === id) {
			return node;
		}
		const found = getNode(node.children || [], id);
		if (found) {
			return found;
		}
	}

	return null;
}
export function getParent(
	nodes: LowcodeNode[],
	id: string,
	parent: LowcodeNode | null = null,
): LowcodeNode | null {
	for (const node of nodes) {
		if (node.id === id) {
			return parent;
		}
		const found = getParent(node.children || [], id, node);
		if (found) {
			return found;
		}
	}

	return null;
}
export function getPath(nodes: LowcodeNode[], id: string): LowcodeNode[] {
	for (const node of nodes) {
		if (node.id === id) {
			return [node];
		}
		const path = getPath(node.children || [], id);
		if (path.length) {
			return [node, ...path];
		}
	}

	return [];
}
export function insertNode<T extends LowcodeNode>(nodes: T[], node: T, index = nodes.length): T[] {
	const next = cloneSchema(nodes);
	next.splice(index, 0, cloneSchema(node));

	return next;
}
export function deleteNode<T extends LowcodeNode>(nodes: T[], id: string): T[] {
	const next: T[] = [];
	for (const node of nodes) {
		if (node.id === id) {
			continue;
		}
		const copy = cloneSchema(node);
		if (copy.children) {
			copy.children = deleteNode(copy.children, id);
		}
		next.push(copy);
	}

	return next;
}
export function moveNode<T extends LowcodeNode>(
	nodes: T[],
	id: string,
	index: number,
	parentId?: string,
): T[] {
	const node = getNode(nodes, id);
	if (!node || (parentId && getNode([node], parentId))) {
		return cloneSchema(nodes);
	}
	const next = deleteNode(nodes, id);
	if (parentId) {
		const parent = getNode(next, parentId);
		if (!parent || !Array.isArray(parent.children)) {
			return cloneSchema(nodes);
		}
		parent.children.splice(index, 0, cloneSchema(node));
	} else {
		next.splice(index, 0, cloneSchema(node) as T);
	}

	return next;
}
export function getDuplicateNames(fields: LowcodeField[]): Set<string> {
	const names = new Set<string>();
	const duplicates = new Set<string>();
	for (const field of fields) {
		if (names.has(field.name)) {
			duplicates.add(field.name);
		}
		names.add(field.name);
	}

	return duplicates;
}
