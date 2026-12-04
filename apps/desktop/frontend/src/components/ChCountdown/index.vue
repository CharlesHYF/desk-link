<!--
倒计时，同页多个实例共享一个计时器，数字逐位滚动，临近结束变红
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-cd"
		:class="{
			'is-urgent': isUrgent,
			'is-done': isDone,
		}"
		role="timer"
	>
		<template
			v-for="(unit, unitIndex) in unitViews"
			:key="unit.code"
		>
			<i
				v-if="compact && unitIndex > 0"
				class="ch-cd__sep"
			>
				:
			</i>

			<span
				class="ch-cd__unit"
			>
				<span
					class="ch-cd__num"
				>
					<span
						v-for="(digit, digitIndex) in unit.digits"
						:key="digitIndex"
						class="ch-cd__digit"
					>
						<b
							v-if="digit.previous !== null"
							:key="`out-${digit.version}`"
							class="is-out"
						>
							{{ digit.previous }}
						</b>

						<b
							:key="`in-${digit.version}`"
							:class="{
								'is-in': digit.previous !== null,
							}"
						>
							{{ digit.current }}
						</b>
					</span>
				</span>

				<small>
					{{ unit.label }}
				</small>
			</span>
		</template>
	</span>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

import { padNumber } from "@/utils/date";
import { subscribeTicker } from "@/utils/ticker";

interface CountdownProps {
	seconds?: number | null;
	to?: string;
	units?: string;
	compact?: boolean;
	urgent?: number;
}

interface DigitState {
	current: string;
	previous: string | null;
	version: number;
}

interface UnitView {
	code: string;
	label: string;
	digits: DigitState[];
}

const MS_PER_SECOND = 1000;

const SECONDS_PER_MINUTE = 60;

const SECONDS_PER_HOUR = 3600;

const SECONDS_PER_DAY = 86400;

const UNIT_LABELS: Record<string, string> = {
	d: "天",
	h: "时",
	m: "分",
	s: "秒",
};

const props = withDefaults(defineProps<CountdownProps>(), {
	seconds: 60,
	to: "",
	units: "",
	urgent: 10,
});

const emit = defineEmits<{
	finish: [];
}>();

const unitViews = ref<UnitView[]>([]);
const isUrgent = ref(false);
const isDone = ref(false);
let endTime = 0;
let unsubscribe: (() => void) | null = null;

watch(() => [props.seconds, props.to, props.units], () => {
	resetCountdown();
	updateCountdown();
});

onMounted(() => {
	resetCountdown();
	updateCountdown();
	unsubscribe = subscribeTicker(updateCountdown);
});

onBeforeUnmount(() => {
	if (unsubscribe) {
		unsubscribe();
	}
});

/**
 * 根据秒数或目标时间重新计算结束时刻
 */
function resetCountdown(): void {
	if (props.to) {
		endTime = new Date(props.to).getTime();
	} else {
		endTime = Date.now() + Number(props.seconds ?? 0) * MS_PER_SECOND;
	}

	unitViews.value = [];
	isDone.value = false;
}

/**
 * 解析需要显示的时间单位，未指定时剩余超过一天才显示天
 * @param days 剩余天数
 */
function resolveUnitCodes(days: number): string[] {
	const codes: string[] = [];
	const source = props.units || (days ? "d,h,m,s" : "h,m,s");

	for (const code of source.split(",")) {
		const trimmed = code.trim();

		if (UNIT_LABELS[trimmed]) {
			codes.push(trimmed);
		}
	}

	return codes;
}

/**
 * 按逐位比较更新数字，变化的位记录旧值用于滚动动画
 * @param code 单位编码
 * @param text 新的数字文本
 * @param previousView 上一次的单位状态
 */
function buildUnitView(code: string, text: string, previousView: UnitView | undefined): UnitView {
	const digits: DigitState[] = [];

	for (const [index, char] of [...text].entries()) {
		const previousDigit = previousView ? previousView.digits[index] : undefined;

		if (!previousDigit) {
			digits.push({
				current: char,
				previous: null,
				version: 0,
			});
			continue;
		}

		if (previousDigit.current === char) {
			digits.push(previousDigit);
			continue;
		}

		digits.push({
			current: char,
			previous: previousDigit.current,
			version: previousDigit.version + 1,
		});
	}

	return {
		code,
		label: UNIT_LABELS[code],
		digits,
	};
}

/**
 * 计算剩余时间并刷新显示，到期时派发 finish
 */
function updateCountdown(): void {
	const remainMs = Math.max(0, endTime - Date.now());
	const totalSeconds = Math.floor(remainMs / MS_PER_SECOND);
	const days = Math.floor(totalSeconds / SECONDS_PER_DAY);
	const hours = Math.floor((totalSeconds % SECONDS_PER_DAY) / SECONDS_PER_HOUR);
	const minutes = Math.floor((totalSeconds % SECONDS_PER_HOUR) / SECONDS_PER_MINUTE);
	const seconds = totalSeconds % SECONDS_PER_MINUTE;
	const textByCode: Record<string, string> = {
		d: String(days),
		h: padNumber(hours),
		m: padNumber(minutes),
		s: padNumber(seconds),
	};
	const nextViews: UnitView[] = [];

	for (const code of resolveUnitCodes(days)) {
		const previousView = unitViews.value.find((view) => view.code === code);
		nextViews.push(buildUnitView(code, textByCode[code], previousView));
	}

	unitViews.value = nextViews;
	isUrgent.value = totalSeconds > 0 && totalSeconds <= props.urgent;

	if (!remainMs && !isDone.value) {
		isDone.value = true;
		emit("finish");
	}
}
</script>
