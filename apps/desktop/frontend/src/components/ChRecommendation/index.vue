<!--
展示智能体操作建议、置信度与备选方案的建议卡片
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-recommendation"
		:class="[
			`is-${confidenceKey}`,
			{
				'is-accepted': isAccepted,
			},
		]"
	>
		<div
			class="ch-recommendation__title"
		>
			{{ title }}
		</div>

		<p
			class="ch-recommendation__content"
		>
			<template
				v-for="(segment, segmentIndex) in content"
				:key="segmentIndex"
			>
				<span
					v-if="segment.type === 'entity'"
					class="ch-recommendation__entity"
					:style="{
						'--entity-color': segment.color,
					}"
				>
					<span
						class="ch-recommendation__avatar"
						aria-hidden="true"
					>
						{{ segment.text.slice(0, 1).toUpperCase() }}
					</span>

					<span>
						{{ segment.text }}
					</span>
				</span>

				<span
					v-else-if="segment.type === 'value'"
					class="ch-recommendation__value"
				>
					{{ segment.text }}
				</span>

				<span
					v-else
				>
					{{ segment.text }}
				</span>
			</template>
		</p>

		<div
			v-if="hasAlternatives"
			class="ch-recommendation__alts"
			:class="{
				'is-open': isAlternativesVisible,
			}"
		>
			<div
				class="ch-recommendation__alts-inner"
			>
				<div
					class="ch-recommendation__alts-label"
				>
					其他方案
				</div>

				<button
					v-for="item in alternatives"
					:key="item.id"
					type="button"
					class="ch-recommendation__alt"
					:tabindex="isAlternativesVisible ? undefined : -1"
					@click="emit('selectAlternative', item)"
				>
					<span
						class="ch-recommendation__alt-title"
					>
						{{ item.title }}
					</span>

					<span
						v-if="item.status"
						class="ch-recommendation__alt-status"
						:class="`is-${item.statusType ?? 'muted'}`"
					>
						{{ item.status }}
					</span>
				</button>
			</div>
		</div>

		<div
			class="ch-recommendation__foot"
		>
			<div
				class="ch-recommendation__confidence"
			>
				<span
					class="ch-recommendation__bars"
					aria-hidden="true"
				>
					<span
						v-for="barIndex in CONFIDENCE_BAR_TOTAL"
						:key="barIndex"
						class="ch-recommendation__bar"
						:class="{
							'is-on': barIndex <= level.barCount,
						}"
						:style="{
							'--bar-index': barIndex - 1,
						}"
					>
					</span>
				</span>

				<span>
					{{ level.label }}
				</span>
			</div>

			<div
				class="ch-recommendation__actions"
			>
				<ChButton
					v-if="hasAlternatives"
					variant="secondary"
					size="sm"
					class="ch-recommendation__toggle"
					:class="{
						'is-active': isAlternativesVisible,
					}"
					:aria-expanded="isAlternativesVisible"
					:disabled="isAccepted || isLoading"
					@click="isAlternativesOpen = !isAlternativesOpen"
				>
					备选方案
				</ChButton>

				<ChButton
					size="sm"
					class="ch-recommendation__accept"
					:loading="isLoading"
					:success="isAccepted"
					:disabled="isAccepted"
					@click="acceptRecommendation"
				>
					{{ isAccepted ? "已接受" : "接受" }}
				</ChButton>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import ChButton from "@/components/ChButton/index.vue";

import type { RecommendationAlternative, RecommendationConfidence, RecommendationSegment, RecommendationStatus } from "@/types";

interface RecommendationProps {
	title?: string;
	content?: RecommendationSegment[];
	confidence?: RecommendationConfidence;
	alternatives?: RecommendationAlternative[];
	status?: RecommendationStatus;
}

interface ConfidenceLevel {
	label: string;
	barCount: number;
}

const CONFIDENCE_LEVELS: Record<RecommendationConfidence, ConfidenceLevel> = {
	high: {
		label: "高置信度",
		barCount: 3,
	},
	medium: {
		label: "中置信度",
		barCount: 2,
	},
	low: {
		label: "低置信度",
		barCount: 1,
	},
};

const CONFIDENCE_BAR_TOTAL = 3;

defineOptions({
	name: "ChRecommendation",
});

const props = withDefaults(defineProps<RecommendationProps>(), {
	title: "",
	content: () => [],
	confidence: "high",
	alternatives: () => [],
	status: undefined,
});

const emit = defineEmits<{
	accept: [];
	selectAlternative: [item: RecommendationAlternative];
}>();

const innerStatus = ref<RecommendationStatus>("pending");
const isAlternativesOpen = ref(false);

const currentStatus = computed<RecommendationStatus>(() => props.status ?? innerStatus.value);

const isAccepted = computed<boolean>(() => currentStatus.value === "accepted");

const isLoading = computed<boolean>(() => currentStatus.value === "loading");

const confidenceKey = computed<RecommendationConfidence>(() => parseConfidence(props.confidence));

const level = computed<ConfidenceLevel>(() => CONFIDENCE_LEVELS[confidenceKey.value]);

const hasAlternatives = computed<boolean>(() => props.alternatives.length > 0);

const isAlternativesVisible = computed<boolean>(() => isAlternativesOpen.value && hasAlternatives.value && !isAccepted.value);

/**
 * 校验置信度取值，不合法时按低置信度显示
 */
function parseConfidence(confidence: string | undefined): RecommendationConfidence {
	if (confidence === "high" || confidence === "medium" || confidence === "low") {
		return confidence;
	}

	return "low";
}

/**
 * 接受建议：未传 status 时直接进入已接受，传入时由外部控制加载与完成
 */
function acceptRecommendation(): void {
	if (currentStatus.value !== "pending") {
		return;
	}

	isAlternativesOpen.value = false;

	if (props.status === undefined) {
		innerStatus.value = "accepted";
	}

	emit("accept");
}
</script>
