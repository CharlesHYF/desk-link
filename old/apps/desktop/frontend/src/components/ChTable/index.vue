<!--
数据表格，支持排序、多选、展开行、固定操作列、分页与加载空错误状态
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-table-wrap"
		:class="{
			'is-loading': loading,
			'has-more-right': hasMoreRight && scrollX,
		}"
	>
		<div
			ref="scrollRef"
			class="ch-table-scroll"
			:class="{
				'is-noscroll': !scrollX,
				'has-max': Boolean(maxHeight),
			}"
			:style="{
				maxHeight: maxHeight || undefined,
			}"
			@scroll="checkScroll"
		>
			<table
				class="ch-table"
				:class="{
					'ch-table--responsive': responsive,
					'is-stripe': stripe,
					'is-bordered': bordered,
					'is-sm': size === 'sm',
				}"
				:style="{
					minWidth: scrollX && minWidth ? minWidth : undefined,
				}"
			>
				<colgroup>
					<col
						v-if="expandable"
						class="ch-table__col-expander"
					/>

					<col
						v-if="selectable"
						class="ch-table__col-check"
					/>

					<col
						v-for="column in columns"
						:key="column.key"
						:style="{
							width: column.width || undefined,
						}"
					/>
				</colgroup>

				<thead>
					<tr>
						<th
							v-if="expandable"
							class="is-expander"
						>
						</th>

						<th
							v-if="selectable"
							class="is-check"
						>
							<ChCheckbox
								:model-value="isAllSelected"
								:indeterminate="isSomeSelected"
								:disabled="!pageRows.length"
								aria-label="全选"
								@update:model-value="toggleAll"
							/>
						</th>

						<th
							v-for="column in columns"
							:key="column.key"
							:class="getColumnClasses(column)"
						>
							<button
								v-if="column.sortable"
								type="button"
								class="ch-th-sort"
								:class="{
									'is-sorted': sortState.key === column.key,
								}"
								@click="toggleSort(column)"
							>
								<span>
									{{ column.title }}
								</span>

								<span
									class="ch-sort-icon"
									:class="sortState.key === column.key && sortState.order ? `is-${sortState.order}` : ''"
									v-html="ICONS.sort"
								>
								</span>
							</button>

							<template
								v-else
							>
								{{ column.title }}
							</template>
						</th>
					</tr>
				</thead>

				<TransitionGroup
					tag="tbody"
					name="ch-row"
				>
					<template
						v-if="viewState === 'skeleton'"
					>
						<tr
							v-for="skeletonRow in skeletonCount"
							:key="`skeleton-${skeletonRow}`"
							class="ch-table__sk-row"
						>
							<td
								v-if="expandable"
								class="is-expander"
							>
							</td>

							<td
								v-if="selectable"
								class="is-check"
							>
							</td>

							<td
								v-for="(column, columnIndex) in columns"
								:key="column.key"
								:class="getColumnClasses(column)"
							>
								<span
									class="ch-sk ch-table__sk"
									:style="{
										width: getSkeletonWidth(skeletonRow, columnIndex),
									}"
								>
								</span>
							</td>
						</tr>
					</template>

					<tr
						v-else-if="viewState === 'error'"
						key="state-error"
						class="ch-table__state-row"
					>
						<td
							:colspan="columnCount"
						>
							<div
								class="ch-table__state is-error"
							>
								<span
									v-html="ICONS.alert"
								>
								</span>

								<b>
									数据加载失败
								</b>

								<span>
									{{ error }}
								</span>

								<ChButton
									size="sm"
									variant="secondary"
									@click="emit('retry')"
								>
									重试
								</ChButton>
							</div>
						</td>
					</tr>

					<tr
						v-else-if="viewState === 'empty'"
						key="state-empty"
						class="ch-table__state-row"
					>
						<td
							:colspan="columnCount"
						>
							<slot
								name="empty"
							>
								<div
									class="ch-table__state"
								>
									<span
										v-html="ICONS.empty"
									>
									</span>

									<span>
										{{ emptyText }}
									</span>
								</div>
							</slot>
						</td>
					</tr>

					<template
						v-else
					>
						<template
							v-for="(row, rowIndex) in pageRows"
							:key="getRowKey(row)"
						>
							<tr
								:class="{
									'is-selected': isRowSelected(row),
									'is-disabled': !canSelectRow(row),
								}"
								:style="{
									animationDelay: `${rowIndex * ROW_STAGGER_MS}ms`,
								}"
								@click="emit('row-click', row)"
							>
								<td
									v-if="expandable"
									class="is-expander"
									@click.stop
								>
									<button
										type="button"
										class="ch-table__expand-btn"
										:class="{
											'is-open': isRowExpanded(row),
										}"
										:aria-expanded="isRowExpanded(row)"
										aria-label="展开详情"
										@click="toggleExpand(row)"
										v-html="ICONS.right"
									>
									</button>
								</td>

								<td
									v-if="selectable"
									class="is-check"
									@click.stop
								>
									<ChCheckbox
										:model-value="isRowSelected(row)"
										:disabled="!canSelectRow(row)"
										aria-label="选择行"
										@update:model-value="toggleRow(row)"
									/>
								</td>

								<td
									v-for="(column, columnIndex) in columns"
									:key="column.key"
									:data-label="column.title"
									:class="[
										getColumnClasses(column),
										{
											'is-primary': columnIndex === 0,
										},
									]"
									:title="column.ellipsis ? formatCell(row[column.key]) : undefined"
								>
									<span
										v-if="column.ellipsis"
										class="ch-table__ellipsis"
									>
										<slot
											:name="`cell-${column.key}`"
											:row="row"
											:value="row[column.key]"
											:index="rowIndex"
										>
											{{ formatCell(row[column.key]) }}
										</slot>
									</span>

									<slot
										v-else
										:name="`cell-${column.key}`"
										:row="row"
										:value="row[column.key]"
										:index="rowIndex"
									>
										{{ formatCell(row[column.key]) }}
									</slot>
								</td>
							</tr>

							<tr
								v-if="expandable"
								class="ch-table__expand"
								:class="{
									'is-open': isRowExpanded(row),
								}"
							>
								<td
									:colspan="columnCount"
								>
									<div
										class="ch-table__expand-body"
									>
										<div
											class="ch-table__expand-inner"
										>
											<div
												class="ch-table__expand-content"
											>
												<slot
													name="expand"
													:row="row"
												>
												</slot>
											</div>
										</div>
									</div>
								</td>
							</tr>
						</template>
					</template>
				</TransitionGroup>
			</table>
		</div>

		<Transition
			name="ch-fade"
		>
			<div
				v-if="loading && pageRows.length"
				class="ch-table__loading"
			>
				<span
					class="ch-spinner"
				>
				</span>
			</div>
		</Transition>

		<div
			v-if="hasFooter"
			class="ch-table__foot"
		>
			<Transition
				name="ch-slide-down"
				mode="out-in"
			>
				<div
					v-if="selectable && selectedKeys.length"
					key="selected"
					class="ch-table__sel"
				>
					<span>
						已选

						<b>
							{{ selectedKeys.length }}
						</b>

						项
					</span>

					<slot
						name="bulk"
						:selected="selectedKeys"
						:clear="clearSelection"
					>
					</slot>
				</div>

				<div
					v-else
					key="total"
					class="ch-table__total"
				>
					共 {{ sortedRows.length }} 条
				</div>
			</Transition>

			<ChPagination
				v-if="pageSize && sortedRows.length && !error"
				v-model="currentPage"
				v-model:page-size="currentPageSize"
				class="ch-table__pager"
				:total="sortedRows.length"
				:page-sizes="pageSizes"
				:layout="paginationLayout"
			/>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import ChButton from "@/components/ChButton/index.vue";
import ChCheckbox from "@/components/ChCheckbox/index.vue";
import ChPagination from "@/components/ChPagination/index.vue";
import { ICONS } from "@/utils/icons";

import type { SortState, TableColumn, TableRow } from "@/types";

type RowKey = string | number;

interface TableProps {
	columns?: TableColumn[];
	data?: TableRow[];
	rowKey?: string;
	selectable?: boolean;
	rowSelectable?: (row: TableRow) => boolean;
	selected?: RowKey[];
	expandable?: boolean;
	loading?: boolean;
	error?: string;
	pageSize?: number;
	pageSizes?: number[];
	paginationLayout?: string;
	emptyText?: string;
	maxHeight?: string;
	minWidth?: string;
	scrollX?: boolean;
	stripe?: boolean;
	bordered?: boolean;
	size?: "sm" | "md";
	responsive?: boolean;
}

const ROW_STAGGER_MS = 32;

const DEFAULT_PAGE_SIZE = 10;

const MAX_SKELETON_ROWS = 6;

const DEFAULT_SKELETON_ROWS = 5;

const SKELETON_MIN_PERCENT = 38;

const SKELETON_RANGE_PERCENT = 45;

const SKELETON_ROW_FACTOR = 7;

const SKELETON_COLUMN_FACTOR = 13;

const SCROLL_TOLERANCE = 2;

const SCROLL_RECHECK_MS = 500;

const props = withDefaults(defineProps<TableProps>(), {
	columns: () => [],
	data: () => [],
	rowKey: "id",
	rowSelectable: undefined,
	selected: undefined,
	error: "",
	pageSize: 0,
	pageSizes: () => [5, 10, 20],
	paginationLayout: "prev, pager, next, sizes",
	emptyText: "暂无数据",
	maxHeight: "",
	minWidth: "",
	scrollX: true,
	size: "md",
	responsive: true,
});

const emit = defineEmits<{
	"update:selected": [keys: RowKey[]];
	"sort-change": [state: SortState];
	"row-click": [row: TableRow];
	retry: [];
}>();

const sortState = reactive<SortState>({
	key: null,
	order: null,
});
const currentPage = ref(1);
const currentPageSize = ref(props.pageSize || DEFAULT_PAGE_SIZE);
const selectedKeys = ref<RowKey[]>(props.selected ? [...props.selected] : []);
const expandedKeys = ref<RowKey[]>([]);
const scrollRef = ref<HTMLElement | null>(null);
const hasMoreRight = ref(false);
let resizeObserver: ResizeObserver | null = null;
let recheckTimer: ReturnType<typeof setTimeout> | null = null;

const sortedRows = computed<TableRow[]>(() => {
	const sortKey = sortState.key;

	if (!sortKey) {
		return props.data;
	}

	const direction = sortState.order === "asc" ? 1 : -1;

	return [...props.data].sort((left, right) => compareCells(left[sortKey], right[sortKey]) * direction);
});

const pageCount = computed(() => {
	if (!props.pageSize) {
		return 1;
	}

	return Math.max(1, Math.ceil(sortedRows.value.length / currentPageSize.value));
});

const pageRows = computed<TableRow[]>(() => {
	if (!props.pageSize) {
		return sortedRows.value;
	}

	const start = (currentPage.value - 1) * currentPageSize.value;

	return sortedRows.value.slice(start, start + currentPageSize.value);
});

const selectableRows = computed<TableRow[]>(() => {
	const rows: TableRow[] = [];

	for (const row of pageRows.value) {
		if (canSelectRow(row)) {
			rows.push(row);
		}
	}

	return rows;
});

const isAllSelected = computed(() => {
	if (!selectableRows.value.length) {
		return false;
	}

	for (const row of selectableRows.value) {
		if (!isRowSelected(row)) {
			return false;
		}
	}

	return true;
});

const isSomeSelected = computed(() => {
	return !isAllSelected.value && selectableRows.value.some((row) => isRowSelected(row));
});

const columnCount = computed(() => {
	let count = props.columns.length;

	if (props.selectable) {
		count++;
	}

	if (props.expandable) {
		count++;
	}

	return count;
});

const viewState = computed<"skeleton" | "error" | "empty" | "rows">(() => {
	if (props.loading && !pageRows.value.length) {
		return "skeleton";
	}

	if (props.error) {
		return "error";
	}

	if (!pageRows.value.length) {
		return "empty";
	}

	return "rows";
});

const skeletonCount = computed(() => {
	if (props.pageSize) {
		return Math.min(currentPageSize.value, MAX_SKELETON_ROWS);
	}

	return DEFAULT_SKELETON_ROWS;
});

const hasFooter = computed(() => (Boolean(props.pageSize) && sortedRows.value.length > 0) || props.selectable);

watch(() => props.pageSize, (size) => {
	if (size) {
		currentPageSize.value = size;
	}
});

watch(() => props.selected, (keys) => {
	if (keys) {
		selectedKeys.value = [...keys];
	}
});

watch(pageCount, (count) => {
	if (currentPage.value > count) {
		currentPage.value = count;
	}
});

watch([pageRows, () => props.scrollX], () => {
	void nextTick(checkScroll);
});

onMounted(() => {
	void nextTick(checkScroll);

	if (typeof ResizeObserver !== "undefined" && scrollRef.value) {
		resizeObserver = new ResizeObserver(checkScroll);
		resizeObserver.observe(scrollRef.value);
		const table = scrollRef.value.firstElementChild;

		if (table) {
			resizeObserver.observe(table);
		}
	}

	recheckTimer = setTimeout(checkScroll, SCROLL_RECHECK_MS);
});

onBeforeUnmount(() => {
	if (resizeObserver) {
		resizeObserver.disconnect();
	}

	if (recheckTimer !== null) {
		clearTimeout(recheckTimer);
	}
});

/**
 * 比较两个单元格的值，数字按大小，其余按中文排序
 * @param left 左侧值
 * @param right 右侧值
 */
function compareCells(left: unknown, right: unknown): number {
	if (typeof left === "number" && typeof right === "number") {
		return left - right;
	}

	return String(left ?? "").localeCompare(String(right ?? ""), "zh");
}

/**
 * 将单元格值转换为展示文本
 * @param value 单元格值
 */
function formatCell(value: unknown): string {
	if (value === null || value === undefined) {
		return "";
	}

	return String(value);
}

/**
 * 读取行主键
 * @param row 行数据
 */
function getRowKey(row: TableRow): RowKey {
	const key = row[props.rowKey];

	if (typeof key === "number" || typeof key === "string") {
		return key;
	}

	return String(key);
}

/**
 * 判断行是否允许勾选
 * @param row 行数据
 */
function canSelectRow(row: TableRow): boolean {
	return !props.rowSelectable || props.rowSelectable(row);
}

/**
 * 判断行是否已勾选
 * @param row 行数据
 */
function isRowSelected(row: TableRow): boolean {
	return selectedKeys.value.includes(getRowKey(row));
}

/**
 * 判断行是否已展开
 * @param row 行数据
 */
function isRowExpanded(row: TableRow): boolean {
	return expandedKeys.value.includes(getRowKey(row));
}

/**
 * 组装列的对齐、固定与省略类名
 * @param column 列配置
 */
function getColumnClasses(column: TableColumn): string[] {
	const classes: string[] = [];

	if (column.align) {
		classes.push(`is-${column.align}`);
	}

	if (column.fixed === "right") {
		classes.push("is-fixed-right");
	}

	if (column.ellipsis) {
		classes.push("is-ellipsis");
	}

	return classes;
}

/**
 * 计算骨架条宽度，按行列序号稳定变化
 * @param rowNumber 行序号
 * @param columnIndex 列序号
 */
function getSkeletonWidth(rowNumber: number, columnIndex: number): string {
	const offset = (rowNumber * SKELETON_ROW_FACTOR + columnIndex * SKELETON_COLUMN_FACTOR) % SKELETON_RANGE_PERCENT;

	return `${SKELETON_MIN_PERCENT + offset}%`;
}

/**
 * 检查右侧是否还能横向滚动，用于显示固定列阴影
 */
function checkScroll(): void {
	const scroller = scrollRef.value;

	if (!scroller) {
		return;
	}

	hasMoreRight.value = scroller.scrollWidth - scroller.scrollLeft - scroller.clientWidth > SCROLL_TOLERANCE;
}

/**
 * 按升序、降序、取消的顺序切换排序
 * @param column 列配置
 */
function toggleSort(column: TableColumn): void {
	let nextOrder: SortState["order"] = "asc";

	if (sortState.key === column.key) {
		nextOrder = sortState.order === "asc" ? "desc" : null;
	}

	sortState.key = nextOrder ? column.key : null;
	sortState.order = nextOrder;
	emit("sort-change", {
		key: sortState.key,
		order: sortState.order,
	});
}

/**
 * 更新勾选的行主键并派发事件
 * @param keys 新的主键列表
 */
function updateSelection(keys: RowKey[]): void {
	selectedKeys.value = keys;
	emit("update:selected", keys);
}

/**
 * 切换单行勾选
 * @param row 行数据
 */
function toggleRow(row: TableRow): void {
	if (!canSelectRow(row)) {
		return;
	}

	const rowKey = getRowKey(row);

	if (!isRowSelected(row)) {
		updateSelection([...selectedKeys.value, rowKey]);

		return;
	}

	const keys: RowKey[] = [];

	for (const key of selectedKeys.value) {
		if (key !== rowKey) {
			keys.push(key);
		}
	}

	updateSelection(keys);
}

/**
 * 切换当前页全部可选行的勾选
 */
function toggleAll(): void {
	const pageKeys: RowKey[] = [];

	for (const row of selectableRows.value) {
		pageKeys.push(getRowKey(row));
	}

	if (isAllSelected.value) {
		const keys: RowKey[] = [];

		for (const key of selectedKeys.value) {
			if (!pageKeys.includes(key)) {
				keys.push(key);
			}
		}

		updateSelection(keys);

		return;
	}

	const keys = [...selectedKeys.value];

	for (const key of pageKeys) {
		if (!keys.includes(key)) {
			keys.push(key);
		}
	}

	updateSelection(keys);
}

/**
 * 清空勾选
 */
function clearSelection(): void {
	updateSelection([]);
}

/**
 * 切换行展开状态
 * @param row 行数据
 */
function toggleExpand(row: TableRow): void {
	const rowKey = getRowKey(row);

	if (!isRowExpanded(row)) {
		expandedKeys.value = [...expandedKeys.value, rowKey];

		return;
	}

	const keys: RowKey[] = [];

	for (const key of expandedKeys.value) {
		if (key !== rowKey) {
			keys.push(key);
		}
	}

	expandedKeys.value = keys;
}
</script>
