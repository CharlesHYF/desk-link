<!--
设置项的一行：左侧标题与说明，右侧放控件
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="setting-row"
	>
		<div
			class="setting-row__text"
		>
			<div
				class="setting-row__title"
			>
				{{ title }}
			</div>

			<div
				v-if="desc"
				class="desk-faint"
			>
				{{ desc }}
			</div>
		</div>

		<div
			class="setting-row__control"
		>
			<slot>
			</slot>
		</div>
	</div>
</template>

<script setup lang="ts">
interface SettingRowProps {
	title: string;
	desc?: string;
}

withDefaults(defineProps<SettingRowProps>(), {
	desc: "",
});
</script>

<style scoped>
.setting-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: var(--desk-space-6);
	padding: var(--desk-settings-row-pad) 0;
	border-top: 1px solid var(--ch-border);
}

.ch-card__body > .setting-row:first-child {
	padding-top: 0;
	border-top: 0;
}

.ch-card__body > .setting-row:last-child,
.ch-card__body > .desk-expand:last-child .setting-row:last-child,
.ch-card__body > .setting-row:has(+ .desk-expand:last-child:not(.is-open)) {
	padding-bottom: 0;
}

.setting-row__text {
	display: grid;
	gap: var(--desk-space-1);
	min-width: 0;
}

.setting-row__title {
	font-weight: 500;
}

.setting-row__control {
	flex: none;
	display: flex;
	align-items: center;
	gap: var(--desk-space-2);
}
</style>
