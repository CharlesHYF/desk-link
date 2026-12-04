<!--
支持搜索与父子联动的树形选择器
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		@keydown="removeLastTag"
		class="ch-tree-select"
		:class="{
			'is-open': isOpen,
			'is-disabled': disabled,
		}"
	>
		<label
			v-if="label"
			class="ch-tree-select__label-text"
		>
			{{ label }}
		</label>

		<div
			class="ch-tree-select__box"
		>
			<div
				role="button"
				:tabindex="disabled ? -1 : 0"
				class="ch-tree-select__trigger"
				:aria-disabled="disabled"
				:aria-label="label || triggerText"
				@keydown="toggleOnKey"
				:aria-expanded="isOpen"
				@click="toggleMenu"
			>
				<span
					v-if="multiple && displayNodes.length"
					ref="tagsRef"
					class="ch-tree-select__tags ch-select__tags"
				>
					<span
						v-for="node in displayNodes"
						:key="node.value"
						data-tree-tag=""
						class="ch-tag ch-tag--primary ch-select__tag"
					>
						<span
							class="ch-tree-select__tag-label"
						>
							{{ node.label }}
						</span>

						<ChTooltip
							:content="`移除${node.label}`"
						>
							<button
								type="button"
								class="ch-tag__close"
								:aria-label="`移除${node.label}`"
								:disabled="disabled || node.disabled"
								@click.stop="removeNode(node)"
							>
								<span
									v-html="ICONS.x"
								>
								</span>
							</button>
						</ChTooltip>
					</span>

					<span
						data-tree-overflow=""
					>
						<ChTooltip
							:content="hiddenLabels.join('、')"
						>
							<span
								class="ch-tag ch-tag--primary ch-select__tag"
								tabindex="0"
								:aria-label="`其余已选项：${hiddenLabels.join('、')}`"
							>
								+{{ hiddenLabels.length || displayNodes.length }}
							</span>
						</ChTooltip>
					</span>
				</span>

				<span
					v-else
					class="ch-tree-select__value"
					:class="{
						'is-placeholder': selectedLabels.length === 0,
					}"
				>
					{{ triggerText }}
				</span>

				<span
					class="ch-tree-select__arrow"
					v-html="ICONS.chev"
				>
				</span>
			</div>

			<Transition
				name="ch-dropdown"
			>
				<div
					v-if="isOpen"
					class="ch-tree-select__menu"
				>
					<input
						v-if="searchable"
						class="ch-tree-select__search"
						:value="query"
						:placeholder="searchPlaceholder"
						:aria-label="searchPlaceholder"
						@input="updateQuery(($event.target as HTMLInputElement).value)"
					/>

					<ul
						v-if="visiblePaths.size > 0"
						class="ch-tree-select__tree"
						role="tree"
					>
						<TreeSelectNode
							v-for="(node, nodeIndex) in options"
							:key="String(nodeIndex)"
							:node="node"
							:path="String(nodeIndex)"
							:depth="0"
						/>
					</ul>

					<div
						v-else
						class="ch-tree-select__empty"
					>
						{{ noMatchText }}
					</div>

					<button
						v-if="clearable && selectedLabels.length > 0"
						type="button"
						class="ch-tree-select__clear"
						@click="clearValue"
					>
						清空
					</button>
				</div>
			</Transition>
		</div>
	</div>
</template>

<script
	setup lang="ts"
>
import { computed, onBeforeUnmount, onMounted, provide, ref, watch } from "vue";

import ChTooltip from "@/components/ChTooltip/index.vue";
import TreeSelectNode from "@/components/ChTreeSelect/TreeSelectNode/index.vue";
import { useEscape } from "@/composables/useOverlay";
import { ICONS } from "@/utils/icons";

import type { TreeSelectKey, TreeSelectOption, TreeSelectState, TreeSelectValue } from "@/types";

interface TreeSelectProps {
	options?: TreeSelectOption[];
	value?: TreeSelectValue;
	defaultValue?: TreeSelectValue;
	label?: string;
	placeholder?: string;
	searchPlaceholder?: string;
	noMatchText?: string;
	displayStrategy?: "parent" | "child" | "all";
	multiple?: boolean;
	searchable?: boolean;
	disabled?: boolean;
	clearable?: boolean;
}

interface TreeSelectEntry {
	node: TreeSelectOption;
	path: string;
	descendantValues: TreeSelectKey[];
}

interface TreeSelectIndex {
	entries: TreeSelectEntry[];
	parentEntries: TreeSelectEntry[];
	nodesByValue: Map<TreeSelectKey, TreeSelectOption>;
}

const DEFAULT_OPEN_DEPTH = 1;

/**
 * 获取显示策略对应的节点，保留完整组件值
 */
function getDisplayNodes(
	nodes: TreeSelectOption[],
	values: Set<TreeSelectKey>,
	strategy: "parent" | "child" | "all",
): TreeSelectOption[] {
	const result: TreeSelectOption[] = [];

	function collectNodes(nodes: TreeSelectOption[], hasSelectedAncestor: boolean): void {
		for (const node of nodes) {
			const isSelected = values.has(node.value);
			const hasChildren = Boolean(node.children && node.children.length);
			const shouldDisplay =
				strategy === "all" || (strategy === "child" ? !hasChildren : !hasSelectedAncestor);

			if (isSelected && shouldDisplay) {
				result.push(node);
			}

			if (node.children) {
				collectNodes(node.children, hasSelectedAncestor || isSelected);
			}
		}
	}

	collectNodes(nodes, false);

	return result;
}

/**
 * 计算单行可容纳的标签数量
 */
function getVisibleTagCount(container: HTMLElement | null): number {
	if (!container) {
		return 0;
	}

	const tags = container.querySelectorAll<HTMLElement>("[data-tree-tag]");
	const overflow = container.querySelector<HTMLElement>("[data-tree-overflow]");

	if (!overflow) {
		return tags.length;
	}

	if (!container.clientWidth) {
		overflow.hidden = true;

		return tags.length;
	}

	for (const tag of tags) {
		tag.hidden = false;
	}

	overflow.hidden = false;

	const gap = parseFloat(getComputedStyle(container).columnGap) || 0;
	const widths: number[] = [];
	let totalWidth = 0;

	for (const tag of tags) {
		const width = tag.getBoundingClientRect().width;

		widths.push(width);
		totalWidth += width + gap;
	}

	let count = tags.length;

	if (totalWidth - gap > container.clientWidth) {
		count = 0;
		let usedWidth = overflow.getBoundingClientRect().width;

		for (const width of widths) {
			if (usedWidth + gap + width > container.clientWidth) {
				break;
			}

			usedWidth += gap + width;
			count += 1;
		}
	}

	for (const [index, tag] of tags.entries()) {
		tag.hidden = index >= count;
	}

	overflow.hidden = count === tags.length;

	return count;
}


const props = withDefaults(defineProps<TreeSelectProps>(), {
	options: () => [],
	value: undefined,
	defaultValue: undefined,
	label: "",
	placeholder: "请选择",
	searchPlaceholder: "搜索节点",
	noMatchText: "无匹配节点",
	displayStrategy: "parent",
	multiple: false,
	searchable: true,
	disabled: false,
	clearable: true,
});

const emit = defineEmits<{
	change: [value: TreeSelectValue];
	openChange: [open: boolean];
}>();

const tagsRef = ref<HTMLElement | null>(null);
const visibleTagCount = ref(0);
let tagObserver: ResizeObserver | undefined;
const rootRef = ref<HTMLElement | null>(null);
const isOpen = ref(false);
const query = ref("");
const innerValue = ref<TreeSelectValue>(props.defaultValue ?? (props.multiple ? [] : null));
const normalOpenPaths = ref(new Set<string>());
const searchOpenPaths = ref(new Set<string>());

const keyword = computed(() => query.value.trim().toLocaleLowerCase());
const isSearching = computed(() => keyword.value !== "");
const treeIndex = computed(() => buildTreeIndex(props.options));
const currentValue = computed(() => (props.value !== undefined ? props.value : innerValue.value));
const selectedValues = computed(() => new Set(normalizeValue(currentValue.value, props.multiple)));
const openPaths = computed(() =>
	isSearching.value ? searchOpenPaths.value : normalOpenPaths.value,
);

const visiblePaths = computed(() => {
	const paths = new Set<string>();

	if (!isSearching.value) {
		for (const entry of treeIndex.value.entries) {
			paths.add(entry.path);
		}

		return paths;
	}

	collectVisiblePaths(props.options, keyword.value, "", paths);

	return paths;
});

const selectionStates = computed(() => {
	const states = new Map<TreeSelectKey, TreeSelectState>();

	for (const entry of treeIndex.value.entries) {
		if (props.multiple) {
			states.set(entry.node.value, getSelectionState(entry, selectedValues.value));
		} else {
			states.set(
				entry.node.value,
				selectedValues.value.has(entry.node.value) ? "selected" : "none",
			);
		}
	}

	return states;
});

const selectedLabels = computed(() => {
	const labels: string[] = [];

	for (const selectedValue of selectedValues.value) {
		const node = treeIndex.value.nodesByValue.get(selectedValue);

		if (node) {
			labels.push(node.label);
		}
	}

	return labels;
});

const displayNodes = computed(() =>
	getDisplayNodes(props.options, selectedValues.value, props.displayStrategy),
);
const hiddenLabels = computed(() => {
	const labels: string[] = [];

	for (const node of displayNodes.value.slice(visibleTagCount.value)) {
		labels.push(node.label);
	}

	return labels;
});

watch(
	[displayNodes, tagsRef],
	() => {
		visibleTagCount.value = getVisibleTagCount(tagsRef.value);
		tagObserver?.disconnect();

		if (tagsRef.value && typeof ResizeObserver !== "undefined") {
			tagObserver = new ResizeObserver(() => {
				visibleTagCount.value = getVisibleTagCount(tagsRef.value);
			});
			tagObserver.observe(tagsRef.value);
		}
	},
	{ flush: "post" },
);

const triggerText = computed(() => {
	if (selectedLabels.value.length === 0) {
		return props.placeholder;
	}

	return props.multiple ? selectedLabels.value.join(", ") : selectedLabels.value[0];
});

watch(
	() => props.options,
	(nodes) => {
		const paths = new Set<string>();

		collectInitialOpenPaths(nodes, "", 0, paths);
		normalOpenPaths.value = paths;
	},
	{
		immediate: true,
	},
);

provide("chTreeSelect", {
	openPaths,
	visiblePaths,
	selectionStates,
	isMultiple: computed(() => props.multiple),
	togglePath,
	selectNode,
});

useEscape(() => isOpen.value, closeMenu);

onMounted(() => {
	document.addEventListener("pointerdown", closeOnOutside);
});

onBeforeUnmount(() => {
	document.removeEventListener("pointerdown", closeOnOutside);
	tagObserver?.disconnect();
});

/**
 * 组装子节点路径，路径由各层下标组成，例如 0.1.2
 * @param parentPath 父节点路径
 * @param index 当前层下标
 */
function buildPath(parentPath: string, index: number): string {
	return parentPath ? `${parentPath}.${index}` : String(index);
}

/**
 * 按单选或多选把组件值转换为节点值数组
 * @param value 组件值
 * @param multiple 是否多选
 */
function normalizeValue(value: TreeSelectValue | undefined, multiple: boolean): TreeSelectKey[] {
	if (multiple) {
		return Array.isArray(value) ? value : [];
	}

	if (value === null || value === undefined || Array.isArray(value)) {
		return [];
	}

	return [value];
}

/**
 * 收集节点的可选后代值，禁用节点本身跳过但继续向下查找
 * @param node 节点
 * @param result 结果数组
 */
function collectDescendantValues(node: TreeSelectOption, result: TreeSelectKey[]): void {
	if (!node.children) {
		return;
	}

	for (const child of node.children) {
		if (!child.disabled) {
			result.push(child.value);
		}

		collectDescendantValues(child, result);
	}
}

/**
 * 后序遍历组装节点索引，父节点排在后代之后，便于自底向上同步父节点选中状态
 * @param nodes 节点列表
 * @param parentPath 父节点路径
 * @param index 节点索引
 */
function collectEntries(
	nodes: TreeSelectOption[],
	parentPath: string,
	index: TreeSelectIndex,
): void {
	for (const [nodeIndex, node] of nodes.entries()) {
		const path = buildPath(parentPath, nodeIndex);
		const descendantValues: TreeSelectKey[] = [];

		if (node.children) {
			collectEntries(node.children, path, index);
		}

		collectDescendantValues(node, descendantValues);

		const entry: TreeSelectEntry = {
			node,
			path,
			descendantValues,
		};

		index.entries.push(entry);
		index.nodesByValue.set(node.value, node);

		if (descendantValues.length > 0 && !node.disabled) {
			index.parentEntries.push(entry);
		}
	}
}

/**
 * 组装整棵树的节点索引
 * @param nodes 节点列表
 */
function buildTreeIndex(nodes: TreeSelectOption[]): TreeSelectIndex {
	const index: TreeSelectIndex = {
		entries: [],
		parentEntries: [],
		nodesByValue: new Map(),
	};

	collectEntries(nodes, "", index);

	return index;
}

/**
 * 计算初始展开路径，节点 open 优先，未指定时只展开第一层
 * @param nodes 节点列表
 * @param parentPath 父节点路径
 * @param depth 层级
 * @param result 结果集合
 */
function collectInitialOpenPaths(
	nodes: TreeSelectOption[],
	parentPath: string,
	depth: number,
	result: Set<string>,
): void {
	for (const [index, node] of nodes.entries()) {
		const path = buildPath(parentPath, index);
		const hasChildren = Boolean(node.children && node.children.length > 0);
		const shouldOpen = node.open !== false && (node.open === true || depth < DEFAULT_OPEN_DEPTH);

		if (hasChildren && shouldOpen) {
			result.add(path);
		}

		if (node.children) {
			collectInitialOpenPaths(node.children, path, depth + 1, result);
		}
	}
}

/**
 * 收集搜索命中节点及其祖先的路径，返回当前层是否有可见节点
 * @param nodes 节点列表
 * @param searchText 小写搜索词
 * @param parentPath 父节点路径
 * @param result 结果集合
 */
function collectVisiblePaths(
	nodes: TreeSelectOption[],
	searchText: string,
	parentPath: string,
	result: Set<string>,
): boolean {
	let hasVisibleNode = false;

	for (const [index, node] of nodes.entries()) {
		const path = buildPath(parentPath, index);
		const isLabelMatched = node.label.toLocaleLowerCase().includes(searchText);
		const hasVisibleChild = node.children
			? collectVisiblePaths(node.children, searchText, path, result)
			: false;

		if (isLabelMatched || hasVisibleChild) {
			result.add(path);
			hasVisibleNode = true;
		}
	}

	return hasVisibleNode;
}

/**
 * 计算搜索时需要展开的路径，即全部可见节点的祖先
 * @param paths 可见节点路径
 */
function collectSearchOpenPaths(paths: Set<string>): Set<string> {
	const result = new Set<string>();

	for (const path of paths) {
		const segments = path.split(".");
		let ancestorPath = "";

		for (const segment of segments.slice(0, -1)) {
			ancestorPath = ancestorPath ? `${ancestorPath}.${segment}` : segment;
			result.add(ancestorPath);
		}
	}

	return result;
}

/**
 * 根据后代选中数量计算节点的选中、半选或未选状态
 * @param entry 节点索引项
 * @param values 已选值集合
 */
function getSelectionState(entry: TreeSelectEntry, values: Set<TreeSelectKey>): TreeSelectState {
	if (entry.descendantValues.length === 0) {
		return values.has(entry.node.value) ? "selected" : "none";
	}

	let selectedCount = 0;

	for (const descendantValue of entry.descendantValues) {
		if (values.has(descendantValue)) {
			selectedCount += 1;
		}
	}

	if (selectedCount === entry.descendantValues.length) {
		return "selected";
	}

	if (selectedCount > 0) {
		return "partial";
	}

	return values.has(entry.node.value) ? "selected" : "none";
}

/**
 * 自底向上同步父节点：可选后代全部选中时加入值，否则移出值
 * @param values 已选值集合
 * @param parentEntries 后序排列的父节点索引项
 */
function syncParentValues(values: Set<TreeSelectKey>, parentEntries: TreeSelectEntry[]): void {
	for (const entry of parentEntries) {
		let isAllSelected = true;

		for (const descendantValue of entry.descendantValues) {
			if (!values.has(descendantValue)) {
				isAllSelected = false;
				break;
			}
		}

		if (isAllSelected) {
			values.add(entry.node.value);
		} else {
			values.delete(entry.node.value);
		}
	}
}

/**
 * 更新内部值并派发 change
 * @param values 选中的节点值
 */
function emitChange(values: TreeSelectKey[]): void {
	const nextValue: TreeSelectValue = props.multiple ? values : (values[0] ?? null);

	innerValue.value = nextValue;
	emit("change", nextValue);
}

/**
 * 选择节点，多选时按当前状态全选或全清该节点及其可选后代
 * @param node 被点击的节点
 */
function selectNode(node: TreeSelectOption): void {
	if (node.disabled) {
		return;
	}

	if (!props.multiple) {
		emitChange([node.value]);
		closeMenu();

		return;
	}

	const relatedValues: TreeSelectKey[] = [node.value];
	const nextValues = new Set(selectedValues.value);
	const shouldSelect = selectionStates.value.get(node.value) !== "selected";

	collectDescendantValues(node, relatedValues);

	for (const relatedValue of relatedValues) {
		if (shouldSelect) {
			nextValues.add(relatedValue);
		} else {
			nextValues.delete(relatedValue);
		}
	}

	syncParentValues(nextValues, treeIndex.value.parentEntries);
	emitChange([...nextValues]);
}

/**
 * 移除标签及其可选后代，并同步祖先的选择状态
 */
function removeNode(node: TreeSelectOption): void {
	if (props.disabled || node.disabled) {
		return;
	}

	const values = new Set(selectedValues.value);
	const relatedValues: TreeSelectKey[] = [node.value];

	collectDescendantValues(node, relatedValues);

	for (const relatedValue of relatedValues) {
		values.delete(relatedValue);
	}

	syncParentValues(values, treeIndex.value.parentEntries);
	emitChange([...values]);
}

/**
 * 搜索词为空时通过退格键移除最后一个显示标签
 */
function removeLastTag(event: KeyboardEvent): void {
	if (
		event.key === "Backspace" &&
		props.multiple &&
		!query.value &&
		displayNodes.value.length &&
		!props.disabled
	) {
		event.preventDefault();
		removeNode(displayNodes.value[displayNodes.value.length - 1]);
	}
}

/**
 * 通过键盘切换选择菜单
 */
function toggleOnKey(event: KeyboardEvent): void {
	if (event.target === event.currentTarget && (event.key === "Enter" || event.key === " ")) {
		event.preventDefault();
		toggleMenu();
	}
}

/**
 * 切换节点展开状态，搜索中只修改搜索时的展开状态
 * @param path 节点路径
 */
function togglePath(path: string): void {
	const target = isSearching.value ? searchOpenPaths : normalOpenPaths;
	const nextPaths = new Set(target.value);

	if (nextPaths.has(path)) {
		nextPaths.delete(path);
	} else {
		nextPaths.add(path);
	}

	target.value = nextPaths;
}

/**
 * 更新搜索词并展开命中节点的祖先
 * @param nextQuery 输入的搜索词
 */
function updateQuery(nextQuery: string): void {
	const nextKeyword = nextQuery.trim().toLocaleLowerCase();
	const nextVisiblePaths = new Set<string>();

	query.value = nextQuery;

	if (nextKeyword === "") {
		return;
	}

	collectVisiblePaths(props.options, nextKeyword, "", nextVisiblePaths);
	searchOpenPaths.value = collectSearchOpenPaths(nextVisiblePaths);
}

/**
 * 关闭弹层并清空搜索词
 */
function closeMenu(): void {
	if (!isOpen.value) {
		return;
	}

	isOpen.value = false;
	query.value = "";
	emit("openChange", false);
}

/**
 * 切换弹层，禁用时不响应
 */
function toggleMenu(): void {
	if (props.disabled) {
		return;
	}

	if (isOpen.value) {
		closeMenu();

		return;
	}

	isOpen.value = true;
	emit("openChange", true);
}

/**
 * 点击组件外部时关闭弹层
 * @param event 指针事件
 */
function closeOnOutside(event: PointerEvent): void {
	if (rootRef.value && event.target instanceof Node && rootRef.value.contains(event.target)) {
		return;
	}

	closeMenu();
}

/**
 * 清空选中值
 */
function clearValue(): void {
	emitChange([]);
}
</script>
