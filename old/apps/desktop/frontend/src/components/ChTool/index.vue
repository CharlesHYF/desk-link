<!--
AI 工具调用卡片，展示调用状态、参数与结果
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-tool"
		:class="{
			'is-open': isOpen,
		}"
	>
		<button
			type="button"
			class="ch-tool__head"
			:aria-expanded="isOpen"
			@click="isOpen = !isOpen"
		>
			<span
				class="ch-tool__icon"
				v-html="ICONS.tool"
			>
			</span>

			<span
				class="ch-tool__name"
			>
				{{ name }}
			</span>

			<Transition
				name="ch-fade-scale"
				mode="out-in"
			>
				<span
					:key="status"
					class="ch-tool__status"
					:class="`is-${status}`"
				>
					<span
						v-if="status === 'running'"
						class="ch-spinner"
					>
					</span>

					<span
						v-else-if="status === 'completed'"
						class="ch-ai-icon"
						v-html="ICONS.check"
					>
					</span>

					<span
						v-else-if="status === 'error'"
						class="ch-ai-icon"
						v-html="ICONS.x"
					>
					</span>

					<span>
						{{ STATUS_LABELS[status] }}
					</span>
				</span>
			</Transition>

			<span
				class="ch-tool__chev"
				v-html="ICONS.chev"
			>
			</span>
		</button>

		<div
			class="ch-tool__body"
		>
			<div
				class="ch-tool__inner"
			>
				<div
					v-if="input !== null"
					class="ch-tool__sec"
				>
					<h6>
						参数
					</h6>

					<pre>{{ formatPayload(input) }}</pre>
				</div>

				<div
					v-if="error"
					class="ch-tool__sec is-error"
				>
					<h6>
						错误
					</h6>

					<pre>{{ error }}</pre>
				</div>

				<div
					v-else-if="output !== null"
					class="ch-tool__sec"
				>
					<h6>
						结果
					</h6>

					<pre>{{ formatPayload(output) }}</pre>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { ref } from "vue";

import { ICONS } from "@/utils/icons";

import type { AiToolStatus } from "@/types";

type ToolPayload = Record<string, unknown> | unknown[] | string | null;

interface ToolProps {
	name?: string;
	status?: AiToolStatus;
	input?: ToolPayload;
	output?: ToolPayload;
	error?: string;
	defaultOpen?: boolean;
}

const STATUS_LABELS: Record<AiToolStatus, string> = {
	pending: "等待中",
	running: "执行中",
	completed: "已完成",
	error: "出错",
};

const JSON_INDENT = 2;

const props = withDefaults(defineProps<ToolProps>(), {
	name: "",
	status: "pending",
	input: null,
	output: null,
	error: "",
});

const isOpen = ref(props.defaultOpen);

/**
 * 将参数或结果格式化为缩进 JSON 文本
 * @param payload 参数或结果
 */
function formatPayload(payload: ToolPayload): string {
	if (typeof payload === "string") {
		return payload;
	}

	return JSON.stringify(payload, null, JSON_INDENT);
}
</script>
