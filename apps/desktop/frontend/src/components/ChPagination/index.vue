<!--
分页组件，支持总数、页码折叠快进、每页条数、跳转、背景、小尺寸与简洁模式
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<nav
		v-if="!(hideOnSinglePage && pageCount <= 1)"
		class="ch-pager"
		:class="{
			'is-small': small,
			'is-bg': background,
			'is-disabled': disabled,
		}"
		aria-label="分页"
	>
		<template
			v-for="part in layoutParts"
			:key="part"
		>
			<span
				v-if="part === 'total'"
				class="ch-pager__info"
			>
				共 {{ total }} 条
			</span>

			<button
				v-else-if="part === 'prev'"
				type="button"
				class="ch-pager__btn"
				:disabled="innerPage <= 1"
				aria-label="上一页"
				@click="goToPage(innerPage - 1)"
				v-html="ICONS.left"
			>
			</button>

			<button
				v-else-if="part === 'next'"
				type="button"
				class="ch-pager__btn"
				:disabled="innerPage >= pageCount"
				aria-label="下一页"
				@click="goToPage(innerPage + 1)"
				v-html="ICONS.right"
			>
			</button>

			<span
				v-else-if="part === 'pager' && isSimple"
				class="ch-pager__simple"
			>
				<input
					v-model="jumpText"
					class="ch-pager__input"
					inputmode="numeric"
					:placeholder="String(innerPage)"
					aria-label="页码"
					@keydown.enter="submitJump"
					@blur="submitJump"
				/>

				<span>
					/ {{ pageCount }}
				</span>
			</span>

			<div
				v-else-if="part === 'pager'"
				:ref="setPagesElement"
				class="ch-pager__pages"
			>
				<span
					class="ch-pager__ink"
					:class="{
						'is-ready': ink.isReady,
					}"
					:style="{
						width: `${ink.width}px`,
						transform: `translateX(${ink.offset}px)`,
					}"
				>
				</span>

				<template
					v-for="page in pageItems"
					:key="page"
				>
					<button
						v-if="typeof page === 'string'"
						type="button"
						class="ch-pager__btn ch-pager__more"
						:aria-label="page === 'prev-more' ? '向前 5 页' : '向后 5 页'"
						@click="goToPage(innerPage + (page === 'prev-more' ? -QUICK_JUMP_PAGES : QUICK_JUMP_PAGES))"
					>
						<span
							class="ch-pager__dots"
						>
							…
						</span>

						<span
							class="ch-pager__jump"
							v-html="page === 'prev-more' ? ICONS.dleft : ICONS.dright"
						>
						</span>
					</button>

					<button
						v-else
						type="button"
						class="ch-pager__btn"
						:class="{
							'is-active': page === innerPage,
						}"
						:aria-current="page === innerPage ? 'page' : undefined"
						@click="goToPage(page)"
					>
						{{ page }}
					</button>
				</template>
			</div>

			<div
				v-else-if="part === 'sizes'"
				class="ch-pager__sizes"
			>
				<ChSelect
					:model-value="innerSize"
					:options="sizeOptions"
					@update:model-value="changePageSize"
				/>
			</div>

			<span
				v-else-if="part === 'jumper'"
				class="ch-pager__jumper"
			>
				前往

				<input
					v-model="jumpText"
					class="ch-pager__input"
					inputmode="numeric"
					aria-label="跳转页码"
					@keydown.enter="submitJump"
					@blur="submitJump"
				/>

				页
			</span>
		</template>
	</nav>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from "vue";

import { useMediaQuery } from "@/composables/useMediaQuery";
import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS, MOBILE_MEDIA_QUERY } from "@/constants";
import ChSelect from "@/components/ChSelect/index.vue";
import { ICONS } from "@/utils/icons";
import { buildPageList, clampPage, getPageAfterResize, getPageCount } from "@/utils/pagination";

import type { ComponentPublicInstance } from "vue";
import type { OptionItem, OptionValue, RateLimitMode } from "@/types";

interface PaginationProps {
	modelValue?: number;
	total?: number;
	pageSize?: number;
	pageSizes?: number[];
	layout?: string;
	siblings?: number;
	simple?: boolean;
	small?: boolean;
	background?: boolean;
	disabled?: boolean;
	hideOnSinglePage?: boolean;
	responsive?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

interface PageChange {
	page: number;
	pageSize: number;
}

const QUICK_JUMP_PAGES = 5;

const SIMPLE_PARTS = ["prev", "pager", "next"];

const props = withDefaults(defineProps<PaginationProps>(), {
	modelValue: 1,
	total: 0,
	pageSize: 10,
	pageSizes: () => [10, 20, 50, 100],
	layout: "total, prev, pager, next",
	siblings: 1,
	responsive: true,
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [page: number];
	"update:pageSize": [size: number];
	change: [payload: PageChange];
	trigger: [page: number];
}>();

const { run, isPending } = useRateLimit(props);
const innerPage = useInnerValue(() => props.modelValue, 1, isPending);
const innerSize = ref(props.pageSize);
const isMobile = useMediaQuery(MOBILE_MEDIA_QUERY);
const jumpText = ref("");
const pagesRef = ref<HTMLElement | null>(null);
const ink = reactive({
	offset: 0,
	width: 0,
	isReady: false,
});

const pageCount = computed(() => getPageCount(props.total, innerSize.value));

const isSimple = computed(() => props.simple || (props.responsive && isMobile.value));

const layoutParts = computed(() => {
	const parts: string[] = [];

	for (const rawPart of props.layout.split(",")) {
		const part = rawPart.trim();

		if (!part || (isSimple.value && !SIMPLE_PARTS.includes(part))) {
			continue;
		}

		parts.push(part);
	}

	return parts;
});

const pageItems = computed(() => buildPageList(innerPage.value, pageCount.value, props.siblings));

const sizeOptions = computed<OptionItem[]>(() => {
	const options: OptionItem[] = [];

	for (const size of props.pageSizes) {
		options.push({
			label: `${size} 条/页`,
			value: size,
		});
	}

	return options;
});

watch(() => props.pageSize, (size) => {
	innerSize.value = size;
});

watch(pageCount, (count) => {
	if (innerPage.value > count) {
		goToPage(count);
	}
});

watch([innerPage, pageItems, isSimple, () => props.small], () => {
	void nextTick(measureInk);
});

onMounted(() => {
	void nextTick(measureInk);

	if (document.fonts) {
		void document.fonts.ready.then(measureInk);
	}
});

/**
 * 记录页码容器元素，容器位于布局循环内因此使用函数引用
 * @param element 页码容器
 */
function setPagesElement(element: Element | ComponentPublicInstance | null): void {
	pagesRef.value = element instanceof HTMLElement ? element : null;
}

/**
 * 测量当前页按钮并移动滑动指示
 */
function measureInk(): void {
	const container = pagesRef.value;
	const active = container ? container.querySelector<HTMLElement>(".is-active") : null;

	if (!active) {
		return;
	}

	ink.offset = active.offsetLeft;
	ink.width = active.offsetWidth;

	if (!ink.isReady) {
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				ink.isReady = true;
			});
		});
	}
}

/**
 * 按限流策略对外派发页码与每页条数
 */
function emitPageChange(): void {
	const page = innerPage.value;
	const pageSize = innerSize.value;
	run(() => {
		emit("update:modelValue", page);
		emit("change", {
			page,
			pageSize,
		});
	});
}

/**
 * 跳转到指定页，超出范围时取边界值
 * @param page 目标页码
 */
function goToPage(page: number): void {
	const target = clampPage(page, pageCount.value);

	if (target === innerPage.value) {
		return;
	}

	innerPage.value = target;
	emit("trigger", target);
	emitPageChange();
}

/**
 * 修改每页条数并保持当前首条数据可见
 * @param value 新的每页条数
 */
function changePageSize(value: OptionValue | OptionValue[] | null): void {
	const size = Number(value);

	if (!size) {
		return;
	}

	innerPage.value = getPageAfterResize(innerPage.value, innerSize.value, size, props.total);
	innerSize.value = size;
	emit("update:pageSize", size);
	emitPageChange();
}

/**
 * 提交跳转输入框中的页码
 */
function submitJump(): void {
	if (jumpText.value !== "") {
		goToPage(Number(jumpText.value));
	}

	jumpText.value = "";
}
</script>
