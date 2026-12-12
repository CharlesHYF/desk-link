<!--
关于：版本与开源组件
创建日期：2026-12-04
修改日期：2026-12-11
-->
<template>
	<div
		class="about"
	>
		<ChCard
			:reveal="false"
		>
			<div
				class="about__brand"
			>
				<img
					class="about__logo"
					:src="appIconUrl"
					alt="DeskLink 应用图标"
					draggable="false"
				/>

				<div>
					<b
						class="about__name"
					>
						DeskLink
					</b>

					<div
						class="desk-faint"
					>
						版本 1.0.0（Windows 与 macOS）
					</div>
				</div>
			</div>

			<ChDescriptions
				class="about__licenses"
				:items="LICENSE_ITEMS"
				:columns="1"
				bordered
			/>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import appIconUrl from "@/assets/brand/desklink-app-icon.svg";

const LICENSE_ITEMS = [
	{
		label: "Tailscale",
		value: "BSD-3-Clause，内置组网",
	},

	{
		label: "Sunshine",
		value: "GPL-3.0，被控端串流",
	},

	{
		label: "Moonlight",
		value: "GPL-3.0，控制端串流",
	},
];
</script>

<style scoped>
.about {
	display: grid;
	gap: var(--desk-space-4);
}

.about__brand {
	display: flex;
	align-items: center;
	gap: var(--desk-space-3);
}

.about__logo {
	width: 64px;
	height: 64px;
	margin: -6px;
	user-select: none;
}

.about__name {
	font-size: 18px;
}

.about__licenses {
	margin-top: var(--desk-space-4);
}
</style>
