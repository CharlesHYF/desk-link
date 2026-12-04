<!--
骨架屏，加载时显示头像与文本占位，加载完成后渐显内容
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<Transition
		name="ch-fade"
		mode="out-in"
	>
		<div
			v-if="loading"
			key="skeleton"
			class="ch-skeleton"
		>
			<span
				v-if="avatar"
				class="ch-sk ch-skeleton__avatar"
			>
			</span>

			<div
				class="ch-skeleton__lines"
			>
				<span
					v-if="title"
					class="ch-sk ch-skeleton__title"
				>
				</span>

				<span
					v-for="row in rows"
					:key="row"
					class="ch-sk ch-skeleton__line"
					:class="{
						'is-last': row === rows,
					}"
				>
				</span>
			</div>
		</div>

		<div
			v-else
			key="content"
		>
			<slot>
			</slot>
		</div>
	</Transition>
</template>

<script setup lang="ts">
interface SkeletonProps {
	loading?: boolean;
	rows?: number;
	avatar?: boolean;
	title?: boolean;
}

withDefaults(defineProps<SkeletonProps>(), {
	loading: true,
	rows: 3,
	title: true,
});
</script>
