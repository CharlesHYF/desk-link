<!--
关于：版本、开源组件与卸载说明
创建日期：2026-12-04
修改日期：2026-12-04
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

		<ChCard
			title="卸载"
			:reveal="false"
		>
			<ChTabs
				v-model="uninstallOs"
				:items="OS_ITEMS"
				variant="pill"
			/>

			<Transition
				name="desk-swap"
				mode="out-in"
			>
				<p
					v-if="uninstallOs === 'macos'"
					key="macos"
					class="desk-muted about__uninstall"
					data-testid="mac-uninstall-note"
				>
					删除"应用程序"中的 DeskLink 即可卸载，后台服务与数据会自动清理。
				</p>

				<div
					v-else
					key="windows"
					class="about__uninstall"
				>
					<p
						class="desk-muted about__uninstall-text"
					>
						在 设置 > 应用 > 已安装的应用 中卸载 DeskLink，卸载程序会停止服务并询问是否保留用户数据。
					</p>

					<ChButton
						size="sm"
						variant="secondary"
						@click="router.push('/uninstaller')"
					>
						预览 Windows 卸载程序
					</ChButton>
				</div>
			</Transition>
		</ChCard>
	</div>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { useRouter } from "vue-router";

import appIconUrl from "@/assets/brand/desklink-app-icon.svg";
import { OS_OPTIONS } from "@/constants";

import type { OptionValue } from "@/types";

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

const OS_ITEMS = [...OS_OPTIONS];

const router = useRouter();

const uninstallOs = ref<OptionValue>("macos");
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

.about__uninstall {
	display: grid;
	justify-items: start;
	gap: var(--desk-space-3);
	margin: var(--desk-settings-row-pad) 0 0;
	line-height: 1.6;
}

.about__uninstall-text {
	margin: 0;
}
</style>
