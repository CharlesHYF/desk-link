<!--
树形选择器的单个节点，递归渲染可见子节点
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<li
		v-if="isVisible"
		class="ch-tree-select__node"
		:class="{
			'is-open': isOpen,
		}"
	>
		<div
			class="ch-tree-select__row"
			:style="{
				'--d': depth,
			}"
		>
			<button
				type="button"
				class="ch-tree-select__toggle"
				:aria-label="hasChildren ? `${isOpen ? '收起' : '展开'}${node.label}` : undefined"
				:aria-expanded="hasChildren ? isOpen : undefined"
				:disabled="!hasChildren"
				@click="context.togglePath(path)"
			>
				<span
					v-if="hasChildren"
					v-html="ICONS.right"
				>
				</span>

				<span
					v-else
					class="ch-tree-select__leaf"
				>
				</span>
			</button>

			<button
				type="button"
				class="ch-tree-select__option"
				:class="{
					'is-selected': selectionState === 'selected',
					'is-partial': selectionState === 'partial',
					'is-disabled': node.disabled,
				}"
				:disabled="node.disabled"
				@click="context.selectNode(node)"
			>
				<span
					v-if="context.isMultiple.value"
					class="ch-tree-select__check"
					aria-hidden="true"
					v-html="checkIcon"
				>
				</span>

				<span
					class="ch-tree-select__label"
				>
					{{ node.label }}
				</span>
			</button>
		</div>

		<div
			v-if="hasChildren"
			class="ch-tree-select__children"
			:inert="!isOpen"
		>
			<ul>
				<TreeSelectNode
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
import { computed, inject } from "vue";

import { ICONS } from "@/utils/icons";

import type { ComputedRef } from "vue";
import type { TreeSelectKey, TreeSelectOption, TreeSelectState } from "@/types";

interface TreeSelectContext {
	openPaths: ComputedRef<Set<string>>;
	visiblePaths: ComputedRef<Set<string>>;
	selectionStates: ComputedRef<Map<TreeSelectKey, TreeSelectState>>;
	isMultiple: ComputedRef<boolean>;
	togglePath: (path: string) => void;
	selectNode: (node: TreeSelectOption) => void;
}

interface TreeSelectNodeProps {
	node: TreeSelectOption;
	path: string;
	depth: number;
}

defineOptions({
	name: "TreeSelectNode",
});

const props = defineProps<TreeSelectNodeProps>();

const context = inject<TreeSelectContext>("chTreeSelect") as TreeSelectContext;

const hasChildren = computed(() => Boolean(props.node.children && props.node.children.length > 0));

const isVisible = computed(() => context.visiblePaths.value.has(props.path));

const isOpen = computed(() => hasChildren.value && context.openPaths.value.has(props.path));

const selectionState = computed(() => context.selectionStates.value.get(props.node.value) || "none");

const checkIcon = computed(() => {
	if (selectionState.value === "selected") {
		return ICONS.check;
	}

	if (selectionState.value === "partial") {
		return ICONS.minus;
	}

	return "";
});
</script>
