<!--
设置页：左侧分区导航，右侧按分区切换内容
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="settings"
	>
		<ChSidebar
			class="settings__nav"
			:model-value="section"
			:items="SETTINGS_NAV_GROUPS"
			width="200px"
			toggle-position="top"
			@select="openSection"
		>
			<template
				#header
			>
				<b>
					设置
				</b>
			</template>
		</ChSidebar>

		<div
			class="settings__body"
		>
			<Transition
				name="desk-route"
				mode="out-in"
			>
				<section
					:key="section"
					class="settings__section"
				>
					<h2
						class="settings__title"
					>
						{{ sectionTitle }}
					</h2>

					<DeskStatePane
						:state="paneState"
						:skeleton-count="3"
						error-title="设置读取失败"
						error-description="配置文件可能已损坏，重试会从备份恢复"
					>
						<component
							:is="SECTION_COMPONENTS[section]"
						/>
					</DeskStatePane>
				</section>
			</Transition>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useRoute, useRouter } from "vue-router";

import { SETTINGS_NAV_GROUPS } from "@/constants";
import { prototypeState } from "@/store";
import AboutSection from "@/views/Settings/components/AboutSection/index.vue";
import ClipboardSection from "@/views/Settings/components/ClipboardSection/index.vue";
import DiagnosticsSection from "@/views/Settings/components/DiagnosticsSection/index.vue";
import GeneralSection from "@/views/Settings/components/GeneralSection/index.vue";
import HostSection from "@/views/Settings/components/HostSection/index.vue";
import NetworkSection from "@/views/Settings/components/NetworkSection/index.vue";
import PrivacySection from "@/views/Settings/components/PrivacySection/index.vue";
import QualitySection from "@/views/Settings/components/QualitySection/index.vue";
import UpdateSection from "@/views/Settings/components/UpdateSection/index.vue";
import WakeSection from "@/views/Settings/components/WakeSection/index.vue";

import type { NavItem, ViewState } from "@/types";
import type { Component } from "vue";

const SECTION_COMPONENTS: Record<string, Component> = {
	general: GeneralSection,
	network: NetworkSection,
	host: HostSection,
	quality: QualitySection,
	privacy: PrivacySection,
	clipboard: ClipboardSection,
	wake: WakeSection,
	update: UpdateSection,
	diagnostics: DiagnosticsSection,
	about: AboutSection,
};

const route = useRoute();

const router = useRouter();

const section = computed(() => {
	const value = String(route.params.section ?? "general");

	return value in SECTION_COMPONENTS ? value : "general";
});

const sectionTitle = computed(() => {
	for (const group of SETTINGS_NAV_GROUPS) {
		for (const item of group.children) {
			if (item.value === section.value) {
				return item.label;
			}
		}
	}

	return "";
});

const paneState = computed<ViewState>(() => (prototypeState.viewState === "empty" ? "success" : prototypeState.viewState));

/**
 * 切换设置分区
 * @param item 分区导航项
 */
function openSection(item: NavItem): void {
	router.push(`/settings/${item.value}`);
}
</script>

<style scoped>
.settings {
	display: flex;
	height: 100%;
}

.settings__nav {
	background: var(--ch-bg);
}

.settings__body {
	flex: 1;
	min-width: 0;
	overflow-y: auto;
	overflow-x: hidden;
}

.settings__section {
	max-width: 680px;
	padding: var(--desk-space-6) var(--desk-space-8) var(--desk-space-8);
}

.settings__section :deep(.ch-card__head) {
	padding: var(--desk-settings-card-pad) var(--desk-settings-card-pad) 0;
}

.settings__section :deep(.ch-card__body) {
	padding: var(--desk-settings-card-pad);
}

.settings__section :deep(.ch-card__head + .ch-card__body) {
	padding-top: var(--desk-space-4);
}

.settings__section :deep(.ch-card__body .ch-alert__box) {
	padding: var(--desk-settings-row-pad) var(--desk-space-4);
}

.settings__title {
	margin: 0 0 var(--desk-space-4);
	font-size: 20px;
}
</style>
