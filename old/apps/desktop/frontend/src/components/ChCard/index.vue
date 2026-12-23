<!--
卡片容器，支持标题区、滚动入场、悬停抬升与跟随指针的光斑
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="cardRef"
		class="ch-card"
		:class="{
			'is-hoverable': hoverable,
			'is-spot': spotlight,
			'is-reveal': reveal,
			'is-in': isShown,
		}"
		@pointermove="trackSpotlight"
	>
		<header
			v-if="title || $slots.header || $slots.extra"
			class="ch-card__head"
		>
			<div>
				<div
					class="ch-card__title"
				>
					<slot
						name="header"
					>
						{{ title }}
					</slot>
				</div>

				<div
					v-if="subtitle"
					class="ch-card__sub"
				>
					{{ subtitle }}
				</div>
			</div>

			<div
				v-if="$slots.extra"
			>
				<slot
					name="extra"
				>
				</slot>
			</div>
		</header>

		<div
			class="ch-card__body"
		>
			<slot>
			</slot>
		</div>

		<slot
			name="footer"
		>
		</slot>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

import { getMotionSpeed } from "@/utils/dom";
import { takeRevealOrder } from "@/utils/reveal";

interface CardProps {
	title?: string;
	subtitle?: string;
	hoverable?: boolean;
	spotlight?: boolean;
	reveal?: boolean;
}

const REVEAL_STAGGER_MS = 60;

const REVEAL_FALLBACK_MS = 3000;

const REVEAL_ROOT_MARGIN = "0px 0px -30px 0px";

const props = withDefaults(defineProps<CardProps>(), {
	reveal: true,
});

const cardRef = ref<HTMLElement | null>(null);
const isShown = ref(!props.reveal);
let observer: IntersectionObserver | null = null;
let fallbackTimer: ReturnType<typeof setTimeout> | null = null;
let spotlightFrame = 0;

onMounted(() => {
	if (isShown.value) {
		return;
	}

	if (typeof IntersectionObserver === "undefined" || !cardRef.value) {
		isShown.value = true;

		return;
	}

	observer = new IntersectionObserver((entries) => {
		for (const entry of entries) {
			if (entry.isIntersecting) {
				revealCard();
			}
		}
	}, {
		rootMargin: REVEAL_ROOT_MARGIN,
	});
	observer.observe(cardRef.value);
	fallbackTimer = setTimeout(() => {
		isShown.value = true;
	}, REVEAL_FALLBACK_MS);
});

onBeforeUnmount(() => {
	if (observer) {
		observer.disconnect();
	}

	if (fallbackTimer !== null) {
		clearTimeout(fallbackTimer);
	}

	cancelAnimationFrame(spotlightFrame);
});

/**
 * 按进入视口的先后顺序错开入场时间
 */
function revealCard(): void {
	if (observer) {
		observer.disconnect();
		observer = null;
	}

	const delay = takeRevealOrder() * REVEAL_STAGGER_MS * getMotionSpeed();
	setTimeout(() => {
		isShown.value = true;
	}, delay);
}

/**
 * 记录指针位置供光斑定位，每帧最多更新一次
 * @param event 指针事件
 */
function trackSpotlight(event: PointerEvent): void {
	if (!props.spotlight || spotlightFrame) {
		return;
	}

	const pointerX = event.clientX;
	const pointerY = event.clientY;
	spotlightFrame = requestAnimationFrame(() => {
		spotlightFrame = 0;
		const card = cardRef.value;

		if (!card) {
			return;
		}

		const rect = card.getBoundingClientRect();
		card.style.setProperty("--mx", `${pointerX - rect.left}px`);
		card.style.setProperty("--my", `${pointerY - rect.top}px`);
	});
}
</script>

