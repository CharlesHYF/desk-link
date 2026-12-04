/**
 * 管理表单设计器的编辑状态与历史操作
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema, createFormSchema, moveNode, deleteNode } from "./schema";
import { createHistory } from "./history";
import { createField } from "./registry";
import { createNodeId, createFieldName } from "./id";
import { importFormSchema } from "./import";

import type { LowcodeDesignerOptions, LowcodeFormSchema, LowcodeField } from "@/types";
const DEFAULT_EDITOR_HEIGHT = 640;
let designerSequence = 0;

export type DesignerState = ReturnType<typeof createDesignerState>;
export function createDesignerState(initial: LowcodeDesignerOptions, notify: () => void) {
	designerSequence += 1;
	let options = initial;
	let schema = cloneSchema(options.value || options.defaultValue || createFormSchema());
	const history = createHistory(schema);
	const state = {
		ownerId: `lowcode_${designerSequence}`,
		selectedId: null as string | null,
		isPreview: false,
		isMaterialsOpen: false,
		isPropertiesOpen: false,
		isMaterialsCollapsed: false,
		isPropertiesCollapsed: false,
		isNarrow: false,
		device: "desktop",
		search: "",
		dialog: "",
		json: "",
		message: "",
		optionDragIndex: -1,
		get schema() {
			return schema;
		},
		get canUndo() {
			return history.canUndo;
		},
		get canRedo() {
			return history.canRedo;
		},
		get height() {
			return options.height || DEFAULT_EDITOR_HEIGHT;
		},
		refresh: notify,
		selectField(id: string | null): void {
			state.selectedId = id;
			options.onSelect?.(id);
			notify();
		},
		updateSchema(next: LowcodeFormSchema, record = true): void {
			schema = record ? history.push(next) : cloneSchema(next);
			if (state.selectedId && !schema.fields.some((field) => field.id === state.selectedId)) {
				state.selectedId = null;
				options.onSelect?.(null);
			}
			options.onChange?.(cloneSchema(schema));
			notify();
		},
		updateField(patch: Partial<LowcodeField>): void {
			const next = cloneSchema(schema);
			const field = next.fields.find((entry) => entry.id === state.selectedId);
			if (field) {
				Object.assign(field, patch);
				state.updateSchema(next);
			}
		},
		addField(type: string, index = schema.fields.length): void {
			const next = cloneSchema(schema);
			const field = createField(type, next.fields);
			next.fields.splice(index, 0, field);
			state.selectedId = field.id;
			options.onSelect?.(field.id);
			state.updateSchema(next);
		},
		operateField(action: string): void {
			const index = schema.fields.findIndex((field) => field.id === state.selectedId);
			if (index < 0) {
				return;
			}
			const next = cloneSchema(schema);
			if (action === "删除") {
				next.fields = deleteNode(next.fields, state.selectedId as string);
			}
			if (action === "上移" || action === "下移") {
				const destination = index + (action === "上移" ? -1 : 1);
				if (destination < 0 || destination >= next.fields.length) {
					return;
				}
				next.fields = moveNode(next.fields, state.selectedId as string, destination);
			}
			if (action === "复制") {
				const copied = cloneSchema(next.fields[index]);
				copied.id = createNodeId(next.fields, "field");
				copied.name = createFieldName(next.fields);
				next.fields.splice(index + 1, 0, copied);
				state.selectedId = copied.id;
				options.onSelect?.(copied.id);
			}
			if (action === "选中父级") {
				state.selectField(null);

				return;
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
			notify();
		},
		cancel(): void {
			state.closePanels();
			state.selectField(null);
		},
		confirmImport(): void {
			const result = importFormSchema(state.json);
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
				fields: [],
			});
		},
		update(next: LowcodeDesignerOptions): void {
			options = next;
			if (next.value && JSON.stringify(next.value) !== JSON.stringify(schema)) {
				schema = cloneSchema(next.value);
				history.reset(schema);
				state.selectedId = null;
				state.message = "";
				options.onSelect?.(null);
			}
			notify();
		},
		getValue(): LowcodeFormSchema {
			return cloneSchema(schema);
		},
	};

	return state;
}
