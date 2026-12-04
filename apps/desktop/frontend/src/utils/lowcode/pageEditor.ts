/**
 * 管理页面搭建器的嵌套编辑与历史状态
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema, getNode, getParent, moveNode, deleteNode } from "./schema";
import { createHistory } from "./history";
import { deduplicateIds } from "./id";
import {
	createPageSchema,
	createPageNode,
	canContainPageNode,
	pageMaterialRegistry,
	importPageSchema,
	resizePageSlots,
} from "./page";
import type {
	LowcodePageOptions,
	LowcodePageSchema,
	LowcodePageNode,
	LowcodeFormSchema,
} from "@/types";
let pageSequence = 0;
export type PageDesignerState = ReturnType<typeof createPageDesignerState>;
export function createPageDesignerState(initial: LowcodePageOptions, notify: () => void) {
	let options = initial;
	let schema = cloneSchema(initial.value || initial.defaultValue || createPageSchema());
	const history = createHistory(schema);
	pageSequence += 1;
	const state = {
		ownerId: `page_${pageSequence}`,
		selectedId: null as string | null,
		isPreview: false,
		isMaterialsOpen: false,
		isPropertiesOpen: false,
		isMaterialsCollapsed: false,
		isPropertiesCollapsed: false,
		isNarrow: false,
		jsonLabel: "页面 JSON",
		title: "页面搭建器",
		filename: "page.json",
		device: "desktop",
		search: "",
		dialog: "",
		json: "",
		message: "",
		optionDragIndex: -1,
		formSchema: null as LowcodeFormSchema | null,
		get schema() {
			return schema;
		},
		get height() {
			return options.height || 640;
		},
		get canUndo() {
			return history.canUndo;
		},
		get canRedo() {
			return history.canRedo;
		},
		refresh: notify,
		selectField(id: string | null): void {
			state.selectedId = id;
			options.onSelect?.(id);
			notify();
		},
		updateSchema(next: LowcodePageSchema, record = true): void {
			schema = record ? history.push(next) : cloneSchema(next);
			if (state.selectedId && !getNode(schema.root.children || [], state.selectedId)) {
				state.selectedId = null;
				options.onSelect?.(null);
			}
			options.onChange?.(cloneSchema(schema));
			notify();
		},
		updateNode(patch: Partial<LowcodePageNode>): void {
			const next = cloneSchema(schema);
			const node = getNode([
				next.root
			], state.selectedId || "") as LowcodePageNode | null;
			if (!node) {
				return;
			}
			Object.assign(node, patch);
			if (node.type === "grid" || node.type === "tabs") {
				resizePageSlots(node, Number(node.props[node.type === "grid" ? "columns" : "count"]), [
					next.root,
				]);
			}
			state.updateSchema(next);
		},
		addField(type: string, index?: number, parentId?: string): void {
			const next = cloneSchema(schema);
			const parent = parentId ? getNode([
				next.root
			], parentId) : next.root;
			if (!parent || !canContainPageNode(parent, type)) {
				return;
			}
			const node = createPageNode(type, [
				next.root
			]);
			parent.children ||= [];
			parent.children.splice(index ?? parent.children.length, 0, node);
			state.selectedId = node.id;
			options.onSelect?.(node.id);
			state.updateSchema(next);
		},
		tree: {
			nodes() {
				return [
					schema.root
				];
			},
			getMaterial: pageMaterialRegistry.getMaterial,
			canPlace(type?: string, id?: string, parentId?: string): boolean {
				const parent = parentId ? getNode([
					schema.root
				], parentId) : schema.root;
				const node = id ? getNode([
					schema.root
				], id) : null;

				return Boolean(
					parent &&
					canContainPageNode(parent, type || node?.type || "") &&
					(!node || !getNode([
						node
					], parent.id)),
				);
			},
			move(id: string, index: number, parentId?: string): void {
				if (!state.tree.canPlace(undefined, id, parentId)) {
					return;
				}
				const roots = moveNode([
					schema.root
				], id, index, parentId || schema.root.id);
				state.updateSchema({
					...schema,
					root: roots[0]
				});
			},
		},
		operateField(action: string): void {
			const node = getNode(schema.root.children || [], state.selectedId || "");
			if (!node) {
				return;
			}
			if ([
				"grid-column",

				"tab-pane"
			].includes(node.type) && action !== "选中父级") {
				state.message = "请通过父级属性调整内容区数量";
				notify();

				return;
			}
			const parent = getParent([
				schema.root
			], node.id)!;
			const siblings = parent.children!;
			const index = siblings.findIndex((entry) => entry.id === node.id);
			if (action === "选中父级") {
				state.selectField(parent.id === schema.root.id ? null : parent.id);

				return;
			}
			if (action === "上移" || action === "下移") {
				const destination = index + (action === "上移" ? -1 : 1);
				if (destination >= 0 && destination < siblings.length) {
					state.tree.move(node.id, destination, parent.id);
				}

				return;
			}
			const next = cloneSchema(schema);
			if (action === "删除") {
				next.root.children = deleteNode(next.root.children || [], node.id);
			}
			if (action === "复制") {
				const copy = cloneSchema(node);
				const destination = getNode([
					next.root
				], parent.id)!;
				destination.children!.splice(index + 1, 0, copy);
				deduplicateIds([
					next.root
				]);
				state.selectedId = copy.id;
				options.onSelect?.(copy.id);
			}
			state.updateSchema(next);
		},
		undo(): void {
			state.updateSchema(history.undo(), false);
		},
		redo(): void {
			state.updateSchema(history.redo(), false);
		},
		openDialog(mode: string): void {
			state.dialog = mode;
			state.json = mode === "export" ? JSON.stringify(schema, null, 2) : "";
			notify();
		},
		closePanels(): void {
			state.dialog = "";
			state.isMaterialsOpen = false;
			state.isPropertiesOpen = false;
			state.formSchema = null;
			notify();
		},
		cancel(): void {
			state.closePanels();
			state.selectField(null);
		},
		confirmImport(): void {
			const result = importPageSchema(state.json);
			state.message = result.message;
			if (result.schema) {
				state.dialog = "";
				state.updateSchema(result.schema);
			}
			notify();
		},
		confirmClear(): void {
			state.dialog = "";
			state.updateSchema({
				...schema,
				root: {
				...schema.root,
				children: []
			}
			});
		},
		update(next: LowcodePageOptions): void {
			options = next;
			if (next.value && JSON.stringify(next.value) !== JSON.stringify(schema)) {
				schema = cloneSchema(next.value);
				history.reset(schema);
				state.selectedId = null;
				options.onSelect?.(null);
			}
			notify();
		},
		getValue(): LowcodePageSchema {
			return cloneSchema(schema);
		},
	};

	return state;
}
