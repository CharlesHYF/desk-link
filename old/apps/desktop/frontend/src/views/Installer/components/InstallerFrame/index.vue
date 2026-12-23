<!--
Windows 安装向导的窗口框架：左侧品牌栏、右侧步骤内容与底部按钮栏
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="frame"
	>
		<aside
			class="frame__side"
		>
			<img
				class="frame__logo"
				:src="appIconUrl"
				alt=""
				draggable="false"
			/>

			<b>
				DeskLink
			</b>

			<span
				class="frame__version"
			>
				{{ version }} · Windows x64
			</span>

			<ol
				class="frame__steps"
			>
				<li
					v-for="(stepItem, index) in steps"
					:key="stepItem.title"
					class="frame__step"
					:class="{
						'is-active': index === current,
						'is-done': index < current,
					}"
				>
					{{ stepItem.title }}
				</li>
			</ol>
		</aside>

		<div
			class="frame__main"
		>
			<div
				class="frame__content"
			>
				<Transition
					:name="direction === 'next' ? 'desk-step-next' : 'desk-step-prev'"
					mode="out-in"
				>
					<div
						:key="current"
						class="frame__page"
					>
						<slot>
						</slot>
					</div>
				</Transition>
			</div>

			<footer
				class="frame__foot"
			>
				<slot
					name="footer"
				>
				</slot>
			</footer>
		</div>
	</div>
</template>

<script setup lang="ts">
import appIconUrl from "@/assets/brand/desklink-app-icon.svg";

interface InstallerFrameProps {
	steps: Array<{ title: string }>;
	current: number;
	direction: "next" | "prev";
	version?: string;
}

withDefaults(defineProps<InstallerFrameProps>(), {
	version: "",
});
</script>

<style scoped>
.frame {
	display: flex;
	height: 100%;
	background: var(--ch-surface);
}

.frame__side {
	flex: none;
	display: flex;
	flex-direction: column;
	gap: 4px;
	width: 188px;
	padding: 24px 20px;
	background: linear-gradient(160deg, var(--ch-primary), color-mix(in oklch, var(--ch-primary) 60%, var(--ch-chart-5)));
	color: var(--ch-on-primary);
	box-sizing: border-box;
}

.frame__logo {
	width: 56px;
	height: 56px;
	margin: -5px 0 4px -5px;
	user-select: none;
}

.frame__version {
	opacity: 0.75;
	font-size: 12px;
}

.frame__steps {
	display: grid;
	gap: 10px;
	margin: 28px 0 0;
	padding: 0;
	list-style: none;
}

.frame__step {
	position: relative;
	padding-left: 16px;
	opacity: 0.55;
	font-size: 13px;
	transition:
		opacity var(--desk-d) var(--desk-ease),
		transform var(--desk-d) var(--desk-ease);
}

.frame__step::before {
	content: "";
	position: absolute;
	top: 50%;
	left: 0;
	width: 6px;
	height: 6px;
	margin-top: -3px;
	border-radius: 50%;
	background: currentColor;
	transform: scale(0.6);
	transition: transform var(--desk-d-slow) var(--desk-spring);
}

.frame__step.is-done {
	opacity: 0.8;
}

.frame__step.is-active {
	opacity: 1;
	font-weight: 600;
	transform: translateX(2px);
}

.frame__step.is-active::before {
	transform: scale(1.3);
}

.frame__main {
	flex: 1;
	display: flex;
	flex-direction: column;
	min-width: 0;
}

.frame__content {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	overflow-x: hidden;
}

.frame__page {
	display: grid;
	gap: 14px;
	padding: 28px 28px 16px;
}

.frame__foot {
	display: flex;
	justify-content: flex-end;
	gap: 8px;
	padding: 12px 16px;
	border-top: 1px solid var(--ch-border);
	background: var(--ch-surface-2);
}
</style>
