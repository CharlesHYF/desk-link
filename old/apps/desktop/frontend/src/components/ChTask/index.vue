<!--
AI 任务清单，展示每一步的执行状态与完成数量
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-fold"
		:class="{
			'is-open': isOpen,
		}"
	>
		<button
			type="button"
			class="ch-fold__head"
			:aria-expanded="isOpen"
			@click="isOpen = !isOpen"
		>
			<span
				class="ch-ai-icon"
				v-html="ICONS.list"
			>
			</span>

			<span>
				{{ title }}
			</span>

			<span
				class="ch-task__count"
			>
				{{ doneCount }}/{{ items.length }}
			</span>

			<span
				class="ch-fold__chev"
				v-html="ICONS.chev"
			>
			</span>
		</button>

		<div
			class="ch-fold__body"
		>
			<div
				class="ch-fold__inner"
			>
				<div
					class="ch-fold__content"
				>
					<ul
						class="ch-task__list"
					>
						<li
							v-for="(item, itemIndex) in items"
							:key="itemIndex"
							class="ch-task__item"
							:class="`is-${item.status}`"
							:style="{
								animationDelay: `${itemIndex * ITEM_STAGGER_MS}ms`,
							}"
						>
							<span
								class="ch-task__dot"
							>
								<span
									v-if="item.status === 'running'"
									class="ch-spinner"
								>
								</span>

								<span
									v-else-if="item.status === 'done'"
									class="ch-ai-icon"
									v-html="ICONS.check"
								>
								</span>
							</span>

							<span>
								{{ item.text }}
							</span>
						</li>
					</ul>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { ICONS } from "@/utils/icons";

import type { AiTaskItem } from "@/types";

interface TaskProps {
	title?: string;
	items?: AiTaskItem[];
	defaultOpen?: boolean;
}

const ITEM_STAGGER_MS = 40;

const props = withDefaults(defineProps<TaskProps>(), {
	title: "",
	items: () => [],
	defaultOpen: true,
});

const isOpen = ref(props.defaultOpen);

const doneCount = computed(() => {
	let count = 0;

	for (const item of props.items) {
		if (item.status === "done") {
			count++;
		}
	}

	return count;
});
</script>
