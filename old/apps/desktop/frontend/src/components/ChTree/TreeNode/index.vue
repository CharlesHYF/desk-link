<!--
树形组件的单个节点，递归渲染子节点
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<li
		class="ch-tree__node"
		:class="{
			'is-open': isOpen,
		}"
	>
		<button
			type="button"
			class="ch-tree__row"
			:class="{
				'is-sel': context.selectedPath.value === path,
			}"
			:style="{
				'--d': depth,
			}"
			:aria-expanded="hasChildren ? isOpen : undefined"
			@click="selectNode"
			@keydown="handleKeydown"
		>
			<span
				v-if="hasChildren"
				class="ch-tree__caret"
				v-html="ICONS.right"
			>
			</span>

			<span
				v-else
				class="ch-tree__caret is-leaf"
			>
			</span>

			<span
				class="ch-tree__icon"
				v-html="nodeIcon"
			>
			</span>

			<span
				class="ch-tree__label"
			>
				{{ node.label }}
			</span>

			<small
				v-if="node.meta"
			>
				{{ node.meta }}
			</small>
		</button>

		<div
			v-if="hasChildren"
			class="ch-tree__kids"
		>
			<ul>
				<TreeNode
					v-for="(child, childIndex) in node.children"
					:key="`${path}.${childIndex}`"
					:node="child"
					:path="`${path}.${childIndex}`"
					:depth="depth + 1"
				/>
			</ul>
		</div>
	</li>
</template>

<script setup lang="ts">
import { computed, inject, ref } from "vue";

import { ICONS } from "@/utils/icons";

import type { Ref } from "vue";
import type { TreeNode } from "@/types";

interface TreeContext {
	selectedPath: Ref<string>;
	isOpen: (path: string) => boolean;
	toggleNode: (path: string) => void;
	setOpen: (path: string, isOpen: boolean) => void;
	selectNode: (path: string, label: string) => void;
}

interface TreeNodeProps {
	node?: TreeNode;
	path?: string;
	depth?: number;
}

defineOptions({
	name: "TreeNode",
});

const props = withDefaults(defineProps<TreeNodeProps>(), {
	node: () => ({
		label: "",
	}),
	path: "0",
	depth: 0,
});

const context = inject<TreeContext>("chTree", {
	selectedPath: ref(""),
	isOpen: () => false,
	toggleNode: () => undefined,
	setOpen: () => undefined,
	selectNode: () => undefined,
});

const hasChildren = computed(() => Boolean(props.node.children && props.node.children.length));

const isOpen = computed(() => context.isOpen(props.path));

const nodeIcon = computed(() => {
	if (props.node.icon) {
		return props.node.icon;
	}

	return hasChildren.value ? ICONS.folder : ICONS.file;
});

/**
 * 点击行时展开或收起子节点并选中当前节点
 */
function selectNode(): void {
	if (hasChildren.value) {
		context.toggleNode(props.path);
	}

	context.selectNode(props.path, props.node.label);
}

/**
 * 左右方向键收起或展开子节点
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (!hasChildren.value) {
		return;
	}

	if (event.key === "ArrowRight") {
		event.preventDefault();
		context.setOpen(props.path, true);

		return;
	}

	if (event.key === "ArrowLeft") {
		event.preventDefault();
		context.setOpen(props.path, false);
	}
}
</script>
