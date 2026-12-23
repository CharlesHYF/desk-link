<!--
智能体屏幕的画面内容，按地址显示图片、静音循环视频或示意浏览器窗口
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-agent-screen__media"
	>
		<video
			v-if="mediaKind === 'video'"
			class="ch-agent-screen__video"
			:src="src"
			muted
			loop
			autoplay
			playsinline
		>
		</video>

		<img
			v-else-if="mediaKind === 'image'"
			class="ch-agent-screen__image"
			:src="src"
			alt=""
			draggable="false"
		>

		<div
			v-else
			class="ch-agent-screen__faux"
		>
			<div
				class="ch-agent-screen__faux-window"
			>
				<div
					class="ch-agent-screen__faux-bar"
				>
					<span
						class="ch-agent-screen__faux-dot"
					>
					</span>

					<span
						class="ch-agent-screen__faux-dot"
					>
					</span>

					<span
						class="ch-agent-screen__faux-dot"
					>
					</span>

					<span
						class="ch-agent-screen__faux-url"
					>
					</span>
				</div>

				<div
					class="ch-agent-screen__faux-body"
				>
					<span
						v-for="lineKey in FAUX_LINE_KEYS"
						:key="lineKey"
						class="ch-agent-screen__faux-line"
					>
					</span>

					<div
						class="ch-agent-screen__faux-tiles"
					>
						<span
							v-for="tileKey in FAUX_TILE_KEYS"
							:key="tileKey"
							class="ch-agent-screen__faux-tile"
						>
						</span>
					</div>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import type { AgentScreenMediaKind } from "@/types";

interface AgentScreenMediaProps {
	src?: string;
}

const VIDEO_EXTENSION_PATTERN = /\.(mp4|webm|mov|m4v)$/i;

const URL_SUFFIX_PATTERN = /[?#]/;

const FAUX_LINE_KEYS = [
	"heading",

	"first",

	"second",

	"third",
];

const FAUX_TILE_KEYS = [
	"left",

	"middle",

	"right",
];

const props = withDefaults(defineProps<AgentScreenMediaProps>(), {
	src: "",
});

// 根据地址扩展名判断画面种类，未提供地址时为示意窗口
const mediaKind = computed<AgentScreenMediaKind>(() => {
	if (!props.src) {
		return "faux";
	}

	const path = props.src.split(URL_SUFFIX_PATTERN)[0];

	return VIDEO_EXTENSION_PATTERN.test(path) ? "video" : "image";
});
</script>
