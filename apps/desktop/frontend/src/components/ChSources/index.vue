<!--
AI 引用来源列表，可折叠，按站点显示序号与域名
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-fold ch-sources"
		:class="{
			'is-open': isOpen,
		}"
	>
		<button
			type="button"
			class="ch-fold__head"
			:aria-expanded="isOpen"
			@click="isOpen = !isOpen"
		>
			<span
				class="ch-ai-icon"
				v-html="ICONS.globe"
			>
			</span>

			<span>
				引用了 {{ sources.length }} 个来源
			</span>

			<span
				class="ch-fold__chev"
				v-html="ICONS.chev"
			>
			</span>
		</button>

		<div
			class="ch-fold__body"
		>
			<div
				class="ch-fold__inner"
			>
				<div
					class="ch-fold__content"
				>
					<div
						class="ch-sources__list"
					>
						<a
							v-for="(source, sourceIndex) in sources"
							:key="source.url"
							class="ch-source"
							:href="source.url"
							target="_blank"
							rel="noopener noreferrer"
						>
							<span
								class="ch-source__fav"
								:style="{
									'--c': hashColor(getHostName(source.url)),
								}"
							>
								{{ sourceIndex + 1 }}
							</span>

							<span
								class="ch-source__t"
							>
								{{ source.title }}
							</span>

							<span
								class="ch-source__d"
							>
								{{ getHostName(source.url) }}
							</span>
						</a>
					</div>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { ref } from "vue";

import { hashColor } from "@/utils/color";
import { ICONS } from "@/utils/icons";

import type { AiSource } from "@/types";

interface SourcesProps {
	sources?: AiSource[];
	defaultOpen?: boolean;
}

const props = withDefaults(defineProps<SourcesProps>(), {
	sources: () => [],
});

const isOpen = ref(props.defaultOpen);

/**
 * 解析链接域名，去掉 www 前缀，解析失败时返回原文
 * @param url 链接地址
 */
function getHostName(url: string): string {
	try {
		return new URL(url).hostname.replace(/^www\./, "");
	} catch {
		return url;
	}
}
</script>
