/**
 * 图示组件共用的状态与交互接入：受控数据、选择、撤销重做、画布控制器、样式面板、复制粘贴、适应画布、入场与手绘字体加载
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */
import { onBeforeUnmount, onMounted, onUpdated, ref, shallowRef, watch } from "vue";

import { mountDiagramConnectionMenu } from "@/utils/diagramConnectionUi";

import { useInView } from "@/composables/useMotion";
import { applyConnectionPorts, buildDiagramConnection, createDiagramController, createHistory, createStylePanel, getBoundsOfBoxes, GRID_SIZE, isSameIds, loadSketchFont, openTextEditor, snapToGrid } from "@/utils/diagram";

import type { Ref, ShallowRef } from "vue";
import type { DiagramConnectionDraft, DiagramBox, DiagramEdgeChange, DiagramEdgeDrawing, DiagramController, DiagramLook, DiagramPoint, DiagramStyleChange, DiagramStylePanel, DiagramStyleSchema, DiagramStyleSelection, DiagramTextEditorOptions } from "@/types";

export interface UseDiagramOptions<TData> {
	getData: () => TData | undefined;
	emptyData: TData;
	isEditable: () => boolean;
	getLook: () => DiagramLook;
	emitChange: (data: TData) => void;
	emitSelect: (ids: string[]) => void;
	getNodeBoxes: () => Record<string, DiagramBox>;
	getElementIds: (data: TData) => string[];
	getAnchorPoint?: (id: string) => DiagramPoint | null;
	onPreviewMove?: (offsets: Record<string, DiagramPoint>) => void;
	buildMovedData?: (data: TData, positions: Record<string, DiagramPoint>) => TData | null;
	getEdgeNodeBoxes?: () => Record<string, DiagramBox>;
	getEdgeDrawing?: (id: string) => DiagramEdgeDrawing | null;
	buildAdjustedData?: (data: TData, id: string, change: DiagramEdgeChange) => TData | null;
	buildConnectedData?: (data: TData, fromId: string, toId: string) => TData | null;
	buildDeletedData?: (data: TData, ids: string[]) => TData | null;
	onEditText?: (id: string) => void;
	getAllIds?: () => string[];
	buildClonedData?: (current: TData, source: DiagramClipboard<TData>, offset: DiagramPoint) => { data: TData; ids: string[] } | null;
	styleSchema?: DiagramStyleSchema;
	getStyleSelection?: (data: TData, ids: string[]) => DiagramStyleSelection;
	buildStyledData?: (data: TData, ids: string[], change: DiagramStyleChange) => TData | null;
}

/**
 * 组件内复制的内容：复制时的数据、选中 id 与节点框
 */
export interface DiagramClipboard<TData> {
	data: TData;
	ids: string[];
	boxes: Record<string, DiagramBox>;
}

export interface DiagramState<TData> {
	rootRef: Ref<HTMLElement | null>;
	data: ShallowRef<TData>;
	selection: ShallowRef<string[]>;
	isShown: Ref<boolean>;
	fontVersion: Ref<number>;
	setSelection: (ids: string[]) => void;
	commit: (next: TData, mergeKey?: string | null) => void;
	undo: () => void;
	redo: () => void;
	openEditor: (options: DiagramTextEditorOptions) => void;
	getController: () => DiagramController | null;
}

const HALF = 2;

/**
 * 过滤已不存在的选中 id
 * @param selection 当前选择
 * @param existing 现存元素 id
 */
function keepExistingIds(selection: string[], existing: string[]): string[] {
	const kept: string[] = [];

	for (const id of selection) {
		if (existing.includes(id)) {
			kept.push(id);
		}
	}

	return kept;
}

/**
 * 接入图示画布：数据受控且不修改传入对象，编辑完成后触发 change
 * @param options 数据读取、变更构造与事件回调
 */
export function useDiagram<TData>(options: UseDiagramOptions<TData>): DiagramState<TData> {
	const rootRef = ref<HTMLElement | null>(null);
	const initial = options.getData();
	const data = shallowRef<TData>(initial === undefined ? options.emptyData : initial);
	const selection = shallowRef<string[]>([]);
	const isShown = ref(false);
	const fontVersion = ref(0);
	const history = createHistory<TData>();
	let controller: DiagramController | null = null;
	let panel: DiagramStylePanel | null = null;
	let clipboard: DiagramClipboard<TData> | null = null;
	let lastEmitted: TData | null = null;
	let shouldFit = true;

	useInView(rootRef, () => {
		isShown.value = true;
	});

	/**
	 * 更新选择并通知外部
	 * @param ids 选中元素 id
	 */
	function setSelection(ids: string[]): void {
		if (isSameIds(ids, selection.value)) {
			return;
		}

		selection.value = ids;
		options.emitSelect(ids);
	}

	/**
	 * 写入新数据并触发变更事件，不记录历史
	 * @param next 新数据
	 */
	function applyData(next: TData): void {
		lastEmitted = next;
		data.value = next;
		options.emitChange(next);
		setSelection(keepExistingIds(selection.value, options.getElementIds(next)));
	}

	/**
	 * 提交一次编辑：记录修改前的数据用于撤销
	 * @param next 新数据
	 * @param mergeKey 连续操作的合并键
	 */
	function commit(next: TData, mergeKey: string | null = null): void {
		history.push(data.value, mergeKey);
		applyData(next);
	}

	/**
	 * 撤销上一步编辑
	 */
	function undo(): void {
		const previous = history.undo(data.value);

		if (previous !== null) {
			applyData(previous);
		}
	}

	/**
	 * 重做被撤销的编辑
	 */
	function redo(): void {
		const next = history.redo(data.value);

		if (next !== null) {
			applyData(next);
		}
	}

	/**
	 * 在画布上打开原地文字编辑框
	 * @param editorOptions 编辑框位置、初值与回调
	 */
	function openEditor(editorOptions: DiagramTextEditorOptions): void {
		if (!rootRef.value || !controller) {
			return;
		}

		openTextEditor(rootRef.value, controller, editorOptions);
	}

	/**
	 * 复制元素：Ctrl/Cmd+D 原位偏移一格，粘贴时放到可见区域中央，新元素成为选中项
	 * @param source 复制来源
	 * @param isPaste 是否粘贴
	 */
	function cloneInto(source: DiagramClipboard<TData>, isPaste: boolean): void {
		const build = options.buildClonedData;

		if (!build || !controller) {
			return;
		}

		let offset = {
			x: GRID_SIZE,
			y: GRID_SIZE,
		};

		if (isPaste) {
			const boxes: DiagramBox[] = [];

			for (const id of source.ids) {
				if (source.boxes[id]) {
					boxes.push(source.boxes[id]);
				}
			}

			const bounds = getBoundsOfBoxes(boxes);
			const center = controller.getWorldCenter();

			if (bounds) {
				offset = {
					x: snapToGrid(center.x - bounds.x - bounds.width / HALF),
					y: snapToGrid(center.y - bounds.y - bounds.height / HALF),
				};
			}
		}

		const result = build(data.value, source, offset);

		if (result) {
			commit(result.data);
			setSelection(result.ids);
		}
	}

	/**
	 * 需要时适应画布，否则重新写入视口
	 */
	function syncViewport(): void {
		if (!controller) {
			return;
		}

		if (shouldFit && Object.keys(options.getNodeBoxes()).length) {
			shouldFit = false;
			controller.fit();

			return;
		}

		controller.applyViewport();
	}

	/**
	 * 把当前选择与外观同步到样式面板，不可编辑时面板隐藏
	 */
	function syncPanel(): void {
		if (!panel || !options.getStyleSelection) {
			return;
		}

		const styleSelection = options.isEditable() ? options.getStyleSelection(data.value, selection.value) : {
			nodes: [],
			edges: [],
		};

		panel.update({
			...styleSelection,
			look: options.getLook(),
		});
	}

	watch(options.getData, (value) => {
		if (value === undefined || value === data.value) {
			return;
		}

		data.value = value;

		if (value !== lastEmitted) {
			history.clear();
			shouldFit = true;
		}
	});

	watch(options.isEditable, (isEditable) => {
		if (!isEditable && selection.value.length) {
			setSelection([]);
		}
	});

	watch(options.getLook, (look, _previous, onCleanup) => {
		if (look !== "sketch") {
			return;
		}

		let isActive = true;

		onCleanup(() => {
			isActive = false;
		});
		void loadSketchFont().then(() => {
			if (isActive) {
				fontVersion.value++;
			}
		});
	}, {
		immediate: true,
	});

	onMounted(() => {
		const root = rootRef.value;

		if (!root) {
			return;
		}

		controller = createDiagramController(root, {
			mountConnectionMenu: mountDiagramConnectionMenu,
			isEditable: options.isEditable,
			getNodeBoxes: options.getNodeBoxes,
			getSelection: () => selection.value,
			getAnchorPoint: (id: string) => (options.getAnchorPoint ? options.getAnchorPoint(id) : null),
			onSelect: setSelection,
			onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
				options.onPreviewMove?.(offsets);
			},
			onMove: (positions: Record<string, DiagramPoint>, mergeKey: string | null) => {
				const next = options.buildMovedData?.(data.value, positions);

				if (next) {
					commit(next, mergeKey);
				}
			},
			getEdgeNodeBoxes: () => options.getEdgeNodeBoxes?.() || options.getNodeBoxes(),
			getEdgeDrawing: (id: string) => options.getEdgeDrawing?.(id) || null,
			onEdgeChange: (id: string, change: DiagramEdgeChange) => {
				const next = options.buildAdjustedData?.(data.value, id, change);

				if (next) {
					commit(next);
				}
			},
			onConnect: (fromId: string, toId: string, ports?: DiagramEdgeChange, draft?: DiagramConnectionDraft) => {
				const build = options.buildConnectedData;
				const current = data.value;
				let next: TData | null = build?.(current, fromId, toId) || null;

				if (draft && build) {
					next = buildDiagramConnection(current, fromId, toId, ports, draft);
				} else if (next) {
					next = applyConnectionPorts(current, next, ports);
				}

				if (next) {
					commit(next);
				}
			},
			onDelete: (ids: string[]) => {
				const next = options.buildDeletedData?.(data.value, ids);

				if (next) {
					commit(next);
					setSelection([]);
				}
			},
			onUndo: undo,
			onRedo: redo,
			onEditText: (id: string) => {
				options.onEditText?.(id);
			},
			getAllIds: () => (options.getAllIds ? options.getAllIds() : []),
			onDuplicate: (ids: string[]) => {
				cloneInto({
					data: data.value,
					ids,
					boxes: options.getNodeBoxes(),
				}, false);
			},
			onCopy: (ids: string[]) => {
				clipboard = {
					data: data.value,
					ids,
					boxes: options.getNodeBoxes(),
				};
			},
			onPaste: () => {
				if (clipboard) {
					cloneInto(clipboard, true);
				}
			},
		});

		if (options.styleSchema) {
			panel = createStylePanel(root, options.styleSchema, (change: DiagramStyleChange) => {
				const build = options.buildStyledData;
				const next = build ? build(data.value, selection.value, change) : null;

				if (next) {
					commit(next);
				}
			});
		}

		syncViewport();
		syncPanel();
	});

	onUpdated(() => {
		syncViewport();
		syncPanel();
	});

	onBeforeUnmount(() => {
		if (controller) {
			controller.destroy();
			controller = null;
		}

		if (panel) {
			panel.destroy();
			panel = null;
		}
	});

	return {
		rootRef,
		data,
		selection,
		isShown,
		fontVersion,
		setSelection,
		commit,
		undo,
		redo,
		openEditor,
		getController: () => controller,
	};
}
