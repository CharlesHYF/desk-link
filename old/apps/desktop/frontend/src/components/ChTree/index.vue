<!--
树形组件，支持展开收起高度动画、选中高亮与方向键展开收起
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<ul
		class="ch-tree"
		role="tree"
	>
		<TreeNodeItem
			v-for="(node, nodeIndex) in data"
			:key="nodeIndex"
			:node="node"
			:path="String(nodeIndex)"
			:depth="0"
		/>
	</ul>
</template>

<script setup lang="ts">
import { provide, ref, watch } from "vue";

import TreeNodeItem from "@/components/ChTree/TreeNode/index.vue";

import type { TreeNode, TreeSelectPayload } from "@/types";

interface TreeProps {
	data?: TreeNode[];
}

const props = withDefaults(defineProps<TreeProps>(), {
	data: () => [],
});

const emit = defineEmits<{
	select: [payload: TreeSelectPayload];
}>();

const openPaths = ref<string[]>(collectInitialOpen(props.data));
const selectedPath = ref("");

watch(() => props.data, (nodes) => {
	openPaths.value = collectInitialOpen(nodes);
});

provide("chTree", {
	selectedPath,
	isOpen,
	toggleNode,
	setOpen,
	selectNode,
});

/**
 * 计算初始展开的节点，首层默认展开，open 为 false 时收起
 * @param nodes 节点列表
 * @param parentPath 父节点路径
 * @param depth 层级
 */
function collectInitialOpen(nodes: TreeNode[], parentPath: string = "", depth: number = 0): string[] {
	const paths: string[] = [];

	for (const [nodeIndex, node] of nodes.entries()) {
		const path = parentPath ? `${parentPath}.${nodeIndex}` : String(nodeIndex);
		const shouldOpen = node.open !== false && (node.open === true || depth < 1);

		if (shouldOpen && node.children && node.children.length) {
			paths.push(path);
		}

		if (node.children) {
			for (const childPath of collectInitialOpen(node.children, path, depth + 1)) {
				paths.push(childPath);
			}
		}
	}

	return paths;
}

/**
 * 判断节点是否展开
 * @param path 节点路径
 */
function isOpen(path: string): boolean {
	return openPaths.value.includes(path);
}

/**
 * 设置节点展开状态
 * @param path 节点路径
 * @param shouldOpen 是否展开
 */
function setOpen(path: string, shouldOpen: boolean): void {
	const nextPaths: string[] = [];

	for (const openPath of openPaths.value) {
		if (openPath !== path) {
			nextPaths.push(openPath);
		}
	}

	if (shouldOpen) {
		nextPaths.push(path);
	}

	openPaths.value = nextPaths;
}

/**
 * 切换节点展开状态
 * @param path 节点路径
 */
function toggleNode(path: string): void {
	setOpen(path, !isOpen(path));
}

/**
 * 选中节点并派发 select
 * @param path 节点路径
 * @param label 节点文本
 */
function selectNode(path: string, label: string): void {
	selectedPath.value = path;
	emit("select", {
		path,
		label,
	});
}
</script>
