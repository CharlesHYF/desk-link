<!--
文件管理器，支持网格与列表视图、面包屑导航、新建、重命名、删除、多选、拖拽移动、拖入上传与搜索
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-file-manager ch-fm"
	>
		<div
			class="ch-fm__toolbar"
		>
			<nav
				class="ch-fm__crumbs"
				aria-label="当前路径"
			>
				<template
					v-for="(folder, folderIndex) in pathNodes"
					:key="folder.id"
				>
					<span
						v-if="folderIndex > 0"
						class="ch-crumb__sep"
						v-html="ICONS.right"
					>
					</span>

					<button
						type="button"
						class="ch-fm__crumb"
						:class="{
							'is-cur': folderIndex === pathNodes.length - 1,
							'is-drop': dropTargetId === folder.id,
						}"
						@click="goToFolder(folderIndex)"
						@dragover.prevent="markDropTarget(folder.id)"
						@dragleave="clearDropTarget(folder.id)"
						@drop.prevent.stop="dropOnFolder($event, folder)"
					>
						{{ folder.name }}
					</button>
				</template>
			</nav>

			<label
				class="ch-fm__search"
			>
				<span
					v-html="ICONS.search"
				>
				</span>

				<input
					v-model="query"
					placeholder="搜索当前文件夹"
					aria-label="搜索当前文件夹"
				/>
			</label>

			<div
				class="ch-fm__view"
			>
				<button
					type="button"
					:class="{
						'is-on': viewMode === 'grid',
					}"
					aria-label="网格"
					@click="viewMode = 'grid'"
					v-html="ICONS.grid"
				>
				</button>

				<button
					type="button"
					:class="{
						'is-on': viewMode === 'list',
					}"
					aria-label="列表"
					@click="viewMode = 'list'"
					v-html="ICONS.list"
				>
				</button>
			</div>

			<button
				type="button"
				class="ch-btn ch-btn--secondary ch-btn--sm"
				@click="createFolder"
			>
				<span
					class="ch-btn__label"
				>
					新建文件夹
				</span>
			</button>

			<label
				class="ch-btn ch-btn--primary ch-btn--sm ch-fm__upload"
			>
				<span
					class="ch-btn__label"
				>
					上传
				</span>

				<input
					type="file"
					multiple
					class="ch-sr"
					@change="uploadFromInput"
				/>
			</label>
		</div>

		<div
			class="ch-fm__selbar"
			:class="{
				'is-on': selectedIds.length > 0,
			}"
		>
			<span>
				已选

				<b>
					{{ selectedIds.length }}
				</b>

				项
			</span>

			<button
				type="button"
				class="ch-btn ch-btn--ghost ch-btn--sm"
				@click="renameSelected"
			>
				<span
					class="ch-btn__label"
				>
					重命名
				</span>
			</button>

			<button
				type="button"
				class="ch-btn ch-btn--ghost ch-btn--sm ch-fm__danger"
				@click="deleteSelected"
			>
				<span
					class="ch-btn__label"
				>
					删除
				</span>
			</button>

			<button
				type="button"
				class="ch-btn ch-btn--ghost ch-btn--sm"
				@click="clearSelection"
			>
				<span
					class="ch-btn__label"
				>
					取消选择
				</span>
			</button>
		</div>

		<div
			:key="currentFolder.id"
			class="ch-fm__body"
			:class="[
				`is-${viewMode}`,
				slideDirection ? `is-${slideDirection}` : '',
				{
					'is-drop': dropTargetId === BODY_DROP_ID,
				},
			]"
			@click.self="clearSelection"
			@dragover.prevent="markDropTarget(BODY_DROP_ID)"
			@dragleave.self="clearDropTarget(BODY_DROP_ID)"
			@drop.prevent="dropOnBody"
		>
			<div
				v-for="(node, nodeIndex) in visibleNodes"
				:key="node.id"
				class="ch-fm__item"
				:class="{
					'is-sel': selectedIds.includes(node.id),
					'is-new': node.isNew,
					'is-out': removingIds.includes(node.id),
					'is-dragging': draggingIds.includes(node.id),
					'is-drop': dropTargetId === node.id,
				}"
				:style="{
					animationDelay: `${Math.min(nodeIndex, MAX_STAGGER_ITEMS) * ITEM_STAGGER_MS}ms`,
				}"
				draggable="true"
				tabindex="0"
				@click="selectNode($event, node)"
				@dblclick="openNode(node)"
				@keydown.enter="openNode(node)"
				@dragstart="startDrag($event, node)"
				@dragend="endDrag"
				@dragover.prevent.stop="markFolderDrop(node)"
				@drop.prevent.stop="dropOnNode($event, node)"
			>
				<span
					class="ch-fm__check"
					v-html="ICONS.check"
				>
				</span>

				<span
					v-if="node.type === 'folder'"
					class="ch-fm__ico is-folder"
				>
					<svg
						viewBox="0 0 24 24"
					>
						<path
							d="M3 7.5A2 2 0 015 5.5h4.4l2 2H19a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2z"
						>
						</path>
					</svg>
				</span>

				<span
					v-else
					class="ch-fm__ico ch-file__thumb"
					:class="`ch-ft--${getFileKind(node.name)}`"
				>
					{{ getExtensionLabel(node.name) }}
				</span>

				<span
					class="ch-fm__name"
					:title="node.name"
				>
					<input
						v-if="renamingId === node.id"
						:ref="setRenameInput"
						class="ch-fm__rename"
						:value="node.name"
						aria-label="重命名"
						@click.stop
						@keydown.enter.prevent="finishRename($event, node)"
						@keydown.esc.prevent="cancelRename"
						@blur="finishRename($event, node)"
					/>

					<template
						v-else
					>
						{{ node.name }}
					</template>
				</span>

				<span
					class="ch-fm__meta"
				>
					{{ getNodeMeta(node) }}
				</span>

				<span
					class="ch-fm__time"
				>
					{{ node.time || "-" }}
				</span>
			</div>

			<ChEmpty
				v-if="!visibleNodes.length"
				:title="query ? '没有匹配的文件' : '文件夹是空的'"
				:description="query ? '换个关键词试试' : '拖入文件或点击上传'"
			/>
		</div>

		<div
			class="ch-fm__hint"
		>
			单击选择 · ⌘/Ctrl 多选 · 双击打开 · 拖到文件夹或面包屑上移动 · 拖入本地文件上传
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import { toast } from "@/composables/useToast";
import ChEmpty from "@/components/ChEmpty/index.vue";
import { formatFileSize, getExtensionLabel, getFileKind } from "@/utils/file";
import { ICONS } from "@/utils/icons";

import type { ComponentPublicInstance } from "vue";
import type { FileNode } from "@/types";

interface ManagedNode {
	id: number;
	name: string;
	type: "folder" | "file";
	size?: number;
	time?: string;
	isNew?: boolean;
	children: ManagedNode[];
}

interface FileManagerProps {
	data?: FileNode[];
	root?: string;
}

const BODY_DROP_ID = -1;

const ITEM_STAGGER_MS = 25;

const MAX_STAGGER_ITEMS = 12;

const REMOVE_DELAY_MS = 240;

const ID_SEPARATOR = ",";

const props = withDefaults(defineProps<FileManagerProps>(), {
	data: () => [],
	root: "我的文件",
});

const emit = defineEmits<{
	open: [file: ManagedNode];
	move: [payload: { ids: number[]; to: string }];
	upload: [files: File[]];
}>();

let sequence = 0;
const rootNode = ref<ManagedNode>(buildRootNode());
const pathIds = ref<number[]>([rootNode.value.id]);
const viewMode = ref<"grid" | "list">("grid");
const selectedIds = ref<number[]>([]);
const removingIds = ref<number[]>([]);
const draggingIds = ref<number[]>([]);
const dropTargetId = ref<number | null>(null);
const query = ref("");
const renamingId = ref<number | null>(null);
const slideDirection = ref<"" | "next" | "prev">("");
let renameInput: HTMLInputElement | null = null;
let isRenameCancelled = false;
let draggedIdsFallback: number[] = [];

const pathNodes = computed<ManagedNode[]>(() => {
	const nodes: ManagedNode[] = [];

	for (const nodeId of pathIds.value) {
		const node = findNode(nodeId);

		if (node) {
			nodes.push(node);
		}
	}

	return nodes;
});

const currentFolder = computed<ManagedNode>(() => pathNodes.value[pathNodes.value.length - 1] ?? rootNode.value);

const visibleNodes = computed<ManagedNode[]>(() => {
	const keyword = query.value.trim().toLowerCase();
	const matched: ManagedNode[] = [];

	for (const node of currentFolder.value.children) {
		if (keyword && !node.name.toLowerCase().includes(keyword)) {
			continue;
		}

		matched.push(node);
	}

	return matched.sort((first, second) => {
		const folderOrder = Number(second.type === "folder") - Number(first.type === "folder");

		return folderOrder || first.name.localeCompare(second.name, "zh");
	});
});

watch(() => props.data, () => {
	rootNode.value = buildRootNode();
	pathIds.value = [rootNode.value.id];
	selectedIds.value = [];
});

/**
 * 为传入的文件树分配编号并转换为内部结构
 * @param source 文件节点
 */
function convertNode(source: FileNode): ManagedNode {
	sequence++;
	const node: ManagedNode = {
		id: sequence,
		name: source.name,
		type: source.type === "folder" ? "folder" : "file",
		size: source.size,
		time: source.time,
		children: [],
	};

	for (const child of source.children || []) {
		node.children.push(convertNode(child));
	}

	return node;
}

/**
 * 组装根文件夹
 */
function buildRootNode(): ManagedNode {
	return convertNode({
		name: props.root,
		type: "folder",
		children: props.data,
	});
}

/**
 * 按编号查找节点
 * @param nodeId 节点编号
 * @param parent 搜索起点
 */
function findNode(nodeId: number, parent: ManagedNode = rootNode.value): ManagedNode | null {
	if (parent.id === nodeId) {
		return parent;
	}

	for (const child of parent.children) {
		const found = findNode(nodeId, child);

		if (found) {
			return found;
		}
	}

	return null;
}

/**
 * 查找节点的父文件夹
 * @param nodeId 节点编号
 * @param parent 搜索起点
 */
function findParent(nodeId: number, parent: ManagedNode = rootNode.value): ManagedNode | null {
	for (const child of parent.children) {
		if (child.id === nodeId) {
			return parent;
		}

		const found = findParent(nodeId, child);

		if (found) {
			return found;
		}
	}

	return null;
}

/**
 * 生成节点的大小或子项数量说明
 * @param node 节点
 */
function getNodeMeta(node: ManagedNode): string {
	if (node.type === "folder") {
		return `${node.children.length} 项`;
	}

	return formatFileSize(node.size);
}

/**
 * 清空选择
 */
function clearSelection(): void {
	selectedIds.value = [];
}

/**
 * 单击选择，按住 Ctrl 或 Cmd 或点击勾选框时多选
 * @param event 鼠标事件
 * @param node 节点
 */
function selectNode(event: MouseEvent, node: ManagedNode): void {
	const target = event.target as HTMLElement;
	const isMulti = event.metaKey || event.ctrlKey || Boolean(target.closest(".ch-fm__check"));

	if (!isMulti) {
		selectedIds.value = [node.id];

		return;
	}

	if (selectedIds.value.includes(node.id)) {
		const remaining: number[] = [];

		for (const nodeId of selectedIds.value) {
			if (nodeId !== node.id) {
				remaining.push(nodeId);
			}
		}

		selectedIds.value = remaining;

		return;
	}

	selectedIds.value = [
		...selectedIds.value,
		node.id,
	];
}

/**
 * 打开文件夹或派发文件打开事件
 * @param node 节点
 */
function openNode(node: ManagedNode): void {
	if (node.type !== "folder") {
		emit("open", node);

		return;
	}

	pathIds.value = [
		...pathIds.value,
		node.id,
	];
	selectedIds.value = [];
	query.value = "";
	playSlide("next");
}

/**
 * 通过面包屑返回上级文件夹
 * @param folderIndex 面包屑序号
 */
function goToFolder(folderIndex: number): void {
	if (folderIndex >= pathIds.value.length - 1) {
		return;
	}

	pathIds.value = pathIds.value.slice(0, folderIndex + 1);
	selectedIds.value = [];
	playSlide("prev");
}

/**
 * 记录进入或返回文件夹的方向，容器按文件夹重新挂载时播放滑入动画
 * @param direction 方向
 */
function playSlide(direction: "next" | "prev"): void {
	slideDirection.value = direction;
}

/**
 * 记录重命名输入框，渲染后自动聚焦并全选
 * @param element 输入框
 */
function setRenameInput(element: Element | ComponentPublicInstance | null): void {
	renameInput = element instanceof HTMLInputElement ? element : null;
}

/**
 * 进入重命名状态
 * @param nodeId 节点编号
 */
function startRename(nodeId: number): void {
	renamingId.value = nodeId;
	isRenameCancelled = false;
	void nextTick(() => {
		if (renameInput) {
			renameInput.focus();
			renameInput.select();
		}
	});
}

/**
 * 重命名第一个选中项
 */
function renameSelected(): void {
	const firstId = selectedIds.value[0];

	if (firstId !== undefined) {
		startRename(firstId);
	}
}

/**
 * 取消重命名
 */
function cancelRename(): void {
	isRenameCancelled = true;
	renamingId.value = null;
}

/**
 * 提交重命名，空名称时保留原名
 * @param event 事件
 * @param node 节点
 */
function finishRename(event: Event, node: ManagedNode): void {
	if (renamingId.value !== node.id) {
		return;
	}

	const nextName = (event.target as HTMLInputElement).value.trim();

	if (!isRenameCancelled && nextName) {
		node.name = nextName;
	}

	renamingId.value = null;
}

/**
 * 在当前文件夹新建文件夹并进入重命名
 */
function createFolder(): void {
	sequence++;
	const folder: ManagedNode = {
		id: sequence,
		name: "新建文件夹",
		type: "folder",
		time: "刚刚",
		isNew: true,
		children: [],
	};
	currentFolder.value.children.push(folder);
	selectedIds.value = [folder.id];
	startRename(folder.id);
}

/**
 * 删除选中项，先播放退出动画
 */
function deleteSelected(): void {
	const ids = selectedIds.value.slice();

	if (!ids.length) {
		return;
	}

	removingIds.value = ids;
	setTimeout(() => {
		const remaining: ManagedNode[] = [];

		for (const node of currentFolder.value.children) {
			if (!ids.includes(node.id)) {
				remaining.push(node);
			}
		}

		currentFolder.value.children = remaining;
		removingIds.value = [];
		selectedIds.value = [];
		toast.success(`已删除 ${ids.length} 项`);
	}, REMOVE_DELAY_MS);
}

/**
 * 将本地文件添加到当前文件夹
 * @param files 文件列表
 */
function addFiles(files: File[]): void {
	if (!files.length) {
		return;
	}

	for (const file of files) {
		sequence++;
		currentFolder.value.children.push({
			id: sequence,
			name: file.name,
			type: "file",
			size: file.size,
			time: "刚刚",
			isNew: true,
			children: [],
		});
	}

	toast.success(`已上传 ${files.length} 个文件`);
	emit("upload", files);
}

/**
 * 通过文件选择框上传
 * @param event 变更事件
 */
function uploadFromInput(event: Event): void {
	const input = event.target as HTMLInputElement;
	addFiles(Array.from(input.files ?? []));
	input.value = "";
}

/**
 * 开始拖拽，未选中的项先单独选中
 * @param event 拖拽事件
 * @param node 节点
 */
function startDrag(event: DragEvent, node: ManagedNode): void {
	if (!selectedIds.value.includes(node.id)) {
		selectedIds.value = [node.id];
	}

	if (event.dataTransfer) {
		draggedIdsFallback = selectedIds.value.slice();
		event.dataTransfer.setData("text/plain", draggedIdsFallback.join(ID_SEPARATOR));
		event.dataTransfer.effectAllowed = "move";
		const source = event.currentTarget as HTMLElement;
		const dragImage = source.cloneNode(true) as HTMLElement;
		dragImage.classList.remove("is-dragging", "is-drop");
		dragImage.classList.add("ch-fm__drag-ghost");
		dragImage.style.width = `${source.getBoundingClientRect().width}px`;
		dragImage.style.height = `${source.getBoundingClientRect().height}px`;
		dragImage.style.position = "fixed";
		dragImage.style.top = "-1000px";
		dragImage.style.left = "-1000px";
		dragImage.style.pointerEvents = "none";
		document.body.appendChild(dragImage);
		event.dataTransfer.setDragImage(dragImage, 12, 12);
		requestAnimationFrame(() => {
			dragImage.remove();
		});
	}

	requestAnimationFrame(() => {
		draggingIds.value = selectedIds.value.slice();
	});
}

/**
 * 结束拖拽并清除高亮
 */
function endDrag(): void {
	draggingIds.value = [];
	dropTargetId.value = null;
	draggedIdsFallback = [];
}

/**
 * 高亮当前拖放目标
 * @param targetId 目标编号
 */
function markDropTarget(targetId: number): void {
	dropTargetId.value = targetId;
}

/**
 * 离开拖放目标时取消高亮
 * @param targetId 目标编号
 */
function clearDropTarget(targetId: number): void {
	if (dropTargetId.value === targetId) {
		dropTargetId.value = null;
	}
}

/**
 * 拖到文件夹项上时高亮，拖到文件上时高亮容器
 * @param node 节点
 */
function markFolderDrop(node: ManagedNode): void {
	markDropTarget(node.type === "folder" ? node.id : BODY_DROP_ID);
}

/**
 * 解析拖拽数据中的节点编号
 * @param event 拖拽事件
 */
function readDraggedIds(event: DragEvent): number[] {
	const raw = event.dataTransfer ? event.dataTransfer.getData("text/plain") : "";
	if (!raw && draggedIdsFallback.length) {
		const ids = draggedIdsFallback.slice();
		draggedIdsFallback = [];

		return ids;
	}
	const ids: number[] = [];

	for (const part of raw.split(ID_SEPARATOR)) {
		const nodeId = Number(part);

		if (nodeId) {
			ids.push(nodeId);
		}
	}

	return ids;
}

/**
 * 读取拖入的本地文件
 * @param event 拖拽事件
 */
function readDroppedFiles(event: DragEvent): File[] {
	return Array.from(event.dataTransfer ? event.dataTransfer.files : []);
}

/**
 * 将节点移动到目标文件夹，跳过移动到自身或子孙文件夹的情况
 * @param ids 节点编号
 * @param destination 目标文件夹
 */
function moveNodes(ids: number[], destination: ManagedNode): void {
	let movedCount = 0;

	for (const nodeId of ids) {
		const node = findNode(nodeId);
		const parent = findParent(nodeId);

		if (!node || !parent || node === destination || parent === destination || findNode(destination.id, node)) {
			continue;
		}

		const remaining: ManagedNode[] = [];

		for (const child of parent.children) {
			if (child.id !== nodeId) {
				remaining.push(child);
			}
		}

		parent.children = remaining;
		destination.children.push(node);
		movedCount++;
	}

	if (movedCount) {
		selectedIds.value = [];
		toast.success(`已移动 ${movedCount} 项到 ${destination.name}`);
		emit("move", {
			ids,
			to: destination.name,
		});
	}
}

/**
 * 处理拖放到文件夹或面包屑
 * @param event 拖拽事件
 * @param folder 目标文件夹
 */
function dropOnFolder(event: DragEvent, folder: ManagedNode): void {
	endDrag();
	const files = readDroppedFiles(event);

	if (files.length) {
		addFiles(files);

		return;
	}

	moveNodes(readDraggedIds(event), folder);
}

/**
 * 处理拖放到列表项，文件夹作为移动目标，文件则视为拖到容器
 * @param event 拖拽事件
 * @param node 节点
 */
function dropOnNode(event: DragEvent, node: ManagedNode): void {
	if (node.type === "folder") {
		dropOnFolder(event, node);

		return;
	}

	dropOnBody(event);
}

/**
 * 处理拖放到列表空白处，仅接收本地文件
 * @param event 拖拽事件
 */
function dropOnBody(event: DragEvent): void {
	endDrag();
	addFiles(readDroppedFiles(event));
}
</script>
