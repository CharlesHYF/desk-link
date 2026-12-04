<!--
模拟的远端桌面画面，用于承载串流控制条
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="remote"
		:class="`remote--${os}`"
	>
		<Transition
			name="desk-fade"
			mode="out-in"
		>
			<div
				:key="monitorId"
				class="remote__screen"
				:class="{
					'is-secondary': monitorId !== 'm1',
				}"
			>
				<div
					class="remote__window remote__window--editor"
				>
					<div
						class="remote__window-bar"
					>
						<span>
						</span>

						<span>
						</span>

						<span>
						</span>
					</div>

					<div
						class="remote__lines"
					>
						<span
							v-for="line in 9"
							:key="line"
							class="remote__line"
							:class="`remote__line--${line % 4}`"
						>
						</span>
					</div>
				</div>

				<div
					class="remote__window remote__window--chart"
				>
					<div
						class="remote__window-bar"
					>
						<span>
						</span>

						<span>
						</span>

						<span>
						</span>
					</div>

					<div
						class="remote__bars"
					>
						<span
							v-for="bar in 7"
							:key="bar"
							class="remote__bar"
							:class="`remote__bar--${bar}`"
						>
						</span>
					</div>
				</div>

				<div
					class="remote__taskbar"
				>
					<span
						v-for="icon in 6"
						:key="icon"
						class="remote__task-icon"
					>
					</span>
				</div>
			</div>
		</Transition>
	</div>
</template>

<script setup lang="ts">
import type { DeviceOs } from "@/types";

interface RemoteDesktopProps {
	os: DeviceOs;
	monitorId: string;
}

defineProps<RemoteDesktopProps>();
</script>

<style scoped>
.remote {
	position: absolute;
	inset: 0;
	overflow: hidden;
	background: var(--desk-remote-c);
}

.remote__screen {
	position: absolute;
	inset: 0;
	background:
		radial-gradient(circle at 20% 20%, var(--desk-remote-a), transparent 55%),
		radial-gradient(circle at 80% 70%, var(--desk-remote-b), transparent 50%),
		var(--desk-remote-c);
}

.remote__screen.is-secondary {
	background:
		radial-gradient(circle at 70% 25%, var(--desk-remote-b), transparent 55%),
		radial-gradient(circle at 15% 80%, var(--desk-remote-a), transparent 45%),
		var(--desk-remote-c);
}

.remote__window {
	position: absolute;
	overflow: hidden;
	border-radius: 10px;
	background: var(--ch-surface);
	box-shadow: var(--ch-shadow-lg);
}

.remote__window--editor {
	top: 18%;
	left: 8%;
	width: 46%;
	height: 52%;
}

.remote__window--chart {
	top: 30%;
	right: 9%;
	width: 34%;
	height: 42%;
}

.is-secondary .remote__window--editor {
	left: 30%;
	width: 52%;
}

.is-secondary .remote__window--chart {
	display: none;
}

.remote__window-bar {
	display: flex;
	gap: 6px;
	padding: 10px 12px;
	background: var(--ch-surface-2);
}

.remote__window-bar span {
	width: 10px;
	height: 10px;
	border-radius: 50%;
	background: var(--ch-border-strong);
}

.remote__lines {
	display: grid;
	gap: 10px;
	padding: 16px;
}

.remote__line {
	height: 8px;
	border-radius: 4px;
	background: var(--ch-surface-3);
}

.remote__line--0 {
	width: 40%;
	background: var(--ch-primary-soft-hover);
}

.remote__line--1 {
	width: 85%;
}

.remote__line--2 {
	width: 70%;
}

.remote__line--3 {
	width: 55%;
}

.remote__bars {
	display: flex;
	align-items: flex-end;
	gap: 8%;
	height: calc(100% - 64px);
	padding: 16px 20px;
}

.remote__bar {
	flex: 1;
	border-radius: 4px 4px 0 0;
	background: var(--ch-chart-2);
}

.remote__bar--1 {
	height: 30%;
}

.remote__bar--2 {
	height: 55%;
}

.remote__bar--3 {
	height: 42%;
	background: var(--ch-primary);
}

.remote__bar--4 {
	height: 76%;
}

.remote__bar--5 {
	height: 60%;
	background: var(--ch-primary);
}

.remote__bar--6 {
	height: 88%;
}

.remote__bar--7 {
	height: 50%;
}

.remote__taskbar {
	position: absolute;
	bottom: 0;
	left: 0;
	right: 0;
	display: flex;
	justify-content: center;
	gap: 10px;
	padding: 8px;
	background: var(--desk-glass);
}

.remote--macos .remote__taskbar {
	left: 30%;
	right: 30%;
	bottom: 8px;
	border-radius: 14px;
}

.remote__task-icon {
	width: 28px;
	height: 28px;
	border-radius: 7px;
	background: var(--ch-surface-3);
}
</style>
