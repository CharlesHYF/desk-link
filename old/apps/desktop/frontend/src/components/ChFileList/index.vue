<!--
附件列表，点击附件打开预览，可直接下载
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-files"
		:class="`is-${layout}`"
	>
		<div
			v-for="(file, fileIndex) in files"
			:key="file.url || file.name"
			class="ch-file is-clickable"
			:class="`ch-ft--${getKind(file)}`"
			:style="{
				animationDelay: `${fileIndex * ITEM_STAGGER_MS}ms`,
			}"
			tabindex="0"
			role="button"
			@click="openPreview(fileIndex)"
			@keydown.enter="openPreview(fileIndex)"
		>
			<span
				class="ch-file__thumb"
			>
				<img
					v-if="getKind(file) === 'image' && file.url"
					:src="file.thumb || file.url"
					alt=""
				/>

				<template
					v-else
				>
					{{ getExtensionLabel(file.name) }}
				</template>
			</span>

			<div
				class="ch-file__meta"
			>
				<div
					class="ch-file__name"
				>
					{{ file.name }}
				</div>

				<div
					class="ch-file__sub"
				>
					<span>
						{{ FILE_KIND_LABELS[getKind(file)] }}
					</span>

					<span>
						{{ formatFileSize(file.size) }}
					</span>
				</div>
			</div>

			<div
				class="ch-file__actions"
			>
				<a
					v-if="downloadable && file.url"
					class="ch-icon-btn"
					:href="file.url || ''"
					:download="file.name"
					aria-label="下载"
					@click.stop
					v-html="ICONS.download"
				>
				</a>
			</div>
		</div>

		<ChFilePreview
			v-model="isPreviewOpen"
			v-model:index="previewIndex"
			:files="files"
		/>
	</div>
</template>

<script setup lang="ts">
import { ref } from "vue";

import ChFilePreview from "@/components/ChFilePreview/index.vue";
import { FILE_KIND_LABELS, formatFileSize, getExtensionLabel, getFileKind } from "@/utils/file";
import { ICONS } from "@/utils/icons";

import type { FileKind, PreviewFile } from "@/types";

interface FileListProps {
	files?: PreviewFile[];
	layout?: "grid" | "list";
	downloadable?: boolean;
}

const ITEM_STAGGER_MS = 45;

const props = withDefaults(defineProps<FileListProps>(), {
	files: () => [],
	layout: "grid",
	downloadable: true,
});

const emit = defineEmits<{
	preview: [file: PreviewFile];
}>();

const isPreviewOpen = ref(false);
const previewIndex = ref(0);

/**
 * 判断附件类别
 * @param file 附件
 */
function getKind(file: PreviewFile): FileKind {
	return getFileKind(file.name, file.type || "");
}

/**
 * 打开指定附件的预览
 * @param fileIndex 附件序号
 */
function openPreview(fileIndex: number): void {
	previewIndex.value = fileIndex;
	isPreviewOpen.value = true;
	emit("preview", props.files[fileIndex]);
}
</script>
