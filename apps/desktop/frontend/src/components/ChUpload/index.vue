<!--
文件上传，支持拖拽区、按钮与图片墙三种形态，带类型、大小与数量校验及进度和重试
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-upload"
		:class="[
			`ch-upload--${type}`,
			{
				'is-disabled': disabled,
			},
		]"
	>
		<input
			ref="inputRef"
			type="file"
			class="ch-sr"
			tabindex="-1"
			:accept="acceptValue"
			:multiple="multiple"
			@change="handleInputChange"
		/>

		<div
			v-if="type === 'drag'"
			class="ch-upload__zone"
			:class="{
				'is-drag': isDragOver,
			}"
			role="button"
			tabindex="0"
			@click="openPicker"
			@keydown.enter.prevent="openPicker"
			@keydown.space.prevent="openPicker"
			@dragenter.prevent="enterDrag"
			@dragover.prevent
			@dragleave.prevent="leaveDrag"
			@drop.prevent="dropFiles"
		>
			<span
				class="ch-upload__icon"
				v-html="ICONS.upload"
			>
			</span>

			<div
				class="ch-upload__title"
			>
				<slot
					name="title"
				>
					<span>
						拖拽文件到此处，或
					</span>

					{{ " " }}

					<em>
						点击选择
					</em>
				</slot>
			</div>

			<div
				v-if="hint"
				class="ch-upload__hint"
			>
				{{ hint }}
			</div>
		</div>

		<div
			v-else-if="type === 'button'"
			class="ch-upload__btnrow"
		>
			<ChButton
				variant="secondary"
				:disabled="disabled"
				@click="openPicker"
			>
				<span
					class="ch-upload__btn-icon"
					v-html="ICONS.upload"
				>
				</span>

				{{ buttonLabel }}
			</ChButton>

			<span
				v-if="hint"
				class="ch-upload__hint"
			>
				{{ hint }}
			</span>
		</div>

		<TransitionGroup
			v-if="type !== 'picture'"
			tag="div"
			name="ch-list"
			class="ch-upload__list"
		>
			<div
				v-for="file in fileList"
				:key="file.uid"
				class="ch-list-item"
			>
				<div
					class="ch-list-clip"
				>
					<div
						class="ch-file"
						:class="[
							`ch-ft--${getKind(file)}`,
							`is-${file.status}`,
						]"
					>
						<span
							class="ch-file__thumb"
						>
							<img
								v-if="file.url && getKind(file) === 'image'"
								:src="file.url"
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
									{{ formatFileSize(file.size) }}
								</span>

								<Transition
									name="ch-slide-down"
									mode="out-in"
								>
									<span
										:key="file.status"
										:class="`is-${file.status}`"
									>
										{{ getStatusText(file) }}
									</span>
								</Transition>
							</div>
						</div>

						<div
							class="ch-file__actions"
						>
							<Transition
								name="ch-fade-scale"
								mode="out-in"
							>
								<span
									v-if="file.status === 'done'"
									key="done"
									class="ch-file__ok"
									v-html="ICONS.success"
								>
								</span>

								<button
									v-else-if="file.status === 'error'"
									key="retry"
									type="button"
									class="ch-icon-btn"
									aria-label="重试"
									@click="startUpload(file)"
									v-html="ICONS.retry"
								>
								</button>
							</Transition>

							<button
								v-if="file.status === 'done' && file.url"
								type="button"
								class="ch-icon-btn"
								aria-label="预览"
								@click="emit('preview', file)"
								v-html="ICONS.eye"
							>
							</button>

							<button
								type="button"
								class="ch-icon-btn"
								aria-label="删除"
								@click="removeFile(file)"
								v-html="ICONS.trash"
							>
							</button>
						</div>

						<span
							class="ch-file__bar"
							:style="{
								'--p': file.percent / FULL_PERCENT,
							}"
						>
						</span>
					</div>
				</div>
			</div>
		</TransitionGroup>

		<template
			v-else
		>
			<TransitionGroup
				tag="div"
				name="ch-pic"
				class="ch-pics"
				@before-leave="pinLeavingElement"
			>
				<div
					v-for="file in fileList"
					:key="file.uid"
					class="ch-pic"
					:class="`is-${file.status}`"
				>
					<img
						v-if="file.url"
						:src="file.url"
						:alt="file.name"
					/>

					<div
						v-if="file.status !== 'done'"
						class="ch-pic__progress"
					>
						<template
							v-if="file.status === 'error'"
						>
							上传失败
						</template>

						<template
							v-else
						>
							{{ Math.round(file.percent) }}%

							<span
								class="ch-file__bar"
								:style="{
									'--p': file.percent / FULL_PERCENT,
								}"
							>
							</span>
						</template>
					</div>

					<div
						class="ch-pic__mask"
					>
						<button
							v-if="file.status === 'error'"
							type="button"
							aria-label="重试"
							@click="startUpload(file)"
							v-html="ICONS.retry"
						>
						</button>

						<button
							v-if="file.status === 'done'"
							type="button"
							aria-label="预览"
							@click="emit('preview', file)"
							v-html="ICONS.eye"
						>
						</button>

						<button
							type="button"
							aria-label="删除"
							@click="removeFile(file)"
							v-html="ICONS.trash"
						>
						</button>
					</div>
				</div>

				<div
					v-if="!maxCount || fileList.length < maxCount"
					key="add"
					class="ch-pic__add"
					:class="{
						'is-drag': isDragOver,
					}"
					role="button"
					tabindex="0"
					@click="openPicker"
					@keydown.enter.prevent="openPicker"
					@dragenter.prevent="enterDrag"
					@dragover.prevent
					@dragleave.prevent="leaveDrag"
					@drop.prevent="dropFiles"
				>
					<span
						class="ch-upload__btn-icon"
						v-html="ICONS.plus"
					>
					</span>

					{{ buttonLabel }}
				</div>
			</TransitionGroup>

			<div
				v-if="hint"
				class="ch-upload__hint"
			>
				{{ hint }}
			</div>
		</template>
	</div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";

import ChButton from "@/components/ChButton/index.vue";
import { formatFileSize, getExtensionLabel, getFileKind, isPreviewable, simulateUpload } from "@/utils/file";
import { ICONS } from "@/utils/icons";
import { createUid } from "@/utils/uid";

import type { FileKind, UploadErrorReason, UploadFile } from "@/types";

interface UploadProps {
	modelValue?: UploadFile[];
	type?: "drag" | "button" | "picture";
	accept?: string;
	multiple?: boolean;
	maxSize?: number;
	maxCount?: number;
	disabled?: boolean;
	request?: (file: File, onProgress: (percent: number) => void) => Promise<string | void>;
	hint?: string;
	buttonText?: string;
}

const FULL_PERCENT = 100;

const props = withDefaults(defineProps<UploadProps>(), {
	modelValue: undefined,
	type: "drag",
	accept: "",
	multiple: true,
	maxSize: 0,
	maxCount: 0,
	request: undefined,
	hint: "",
	buttonText: "",
});

const emit = defineEmits<{
	"update:modelValue": [files: UploadFile[]];
	change: [files: UploadFile[]];
	preview: [file: UploadFile];
	remove: [file: UploadFile];
	error: [payload: { file: File; reason: UploadErrorReason }];
}>();

const fileList = ref<UploadFile[]>(props.modelValue ? props.modelValue.slice() : []);
const inputRef = ref<HTMLInputElement | null>(null);
const isDragOver = ref(false);
let dragDepth = 0;

const acceptValue = computed(() => {
	if (props.accept) {
		return props.accept;
	}

	return props.type === "picture" ? "image/*" : undefined;
});

const buttonLabel = computed(() => {
	if (props.buttonText) {
		return props.buttonText;
	}

	return props.type === "picture" ? "上传图片" : "选择文件";
});

watch(() => props.modelValue, (files) => {
	if (files && files !== fileList.value && files.length !== fileList.value.length) {
		fileList.value = files.slice();
	}
});

/**
 * 判断文件类别
 * @param file 上传项
 */
function getKind(file: UploadFile): FileKind {
	return getFileKind(file.name, file.type);
}

/**
 * 获取上传状态文案
 * @param file 上传项
 */
function getStatusText(file: UploadFile): string {
	if (file.status === "uploading") {
		return `${Math.round(file.percent)}%`;
	}

	return file.status === "done" ? "已完成" : "上传失败";
}

/**
 * 对外同步文件列表
 */
function syncFiles(): void {
	emit("update:modelValue", fileList.value);
	emit("change", fileList.value);
}

/**
 * 校验文件类型是否符合 accept
 * @param file 原生文件
 */
function isAcceptedType(file: File): boolean {
	const accept = acceptValue.value;

	if (!accept) {
		return true;
	}

	const extension = `.${(file.name.split(".").pop() || "").toLowerCase()}`;

	for (const rawRule of accept.split(",")) {
		const rule = rawRule.trim().toLowerCase();

		if (rule === extension || rule === file.type) {
			return true;
		}

		if (rule.endsWith("/*") && (file.type || "").startsWith(rule.slice(0, -1))) {
			return true;
		}
	}

	return false;
}

/**
 * 开始或重试上传，未提供请求函数时模拟进度
 * @param file 上传项
 */
async function startUpload(file: UploadFile): Promise<void> {
	const target = fileList.value.find((item) => item.uid === file.uid);

	if (!target) {
		return;
	}

	target.status = "uploading";
	target.percent = 0;
	const updateProgress = (percent: number): void => {
		target.percent = percent;
	};

	try {
		let resultUrl: string | void = undefined;

		if (props.request && target.raw) {
			resultUrl = await props.request(target.raw, updateProgress);
		} else {
			await simulateUpload(updateProgress);
		}

		target.status = "done";
		target.percent = FULL_PERCENT;

		if (typeof resultUrl === "string") {
			target.url = resultUrl;
		}
	} catch {
		target.status = "error";
	}

	syncFiles();
}

/**
 * 校验并加入新选择的文件
 * @param files 原生文件列表
 */
function addFiles(files: File[]): void {
	if (props.disabled) {
		return;
	}

	for (const file of files) {
		if (props.maxCount && fileList.value.length >= props.maxCount) {
			emit("error", {
				file,
				reason: "count",
			});
			break;
		}

		if (!isAcceptedType(file)) {
			emit("error", {
				file,
				reason: "type",
			});
			continue;
		}

		if (props.maxSize && file.size > props.maxSize) {
			emit("error", {
				file,
				reason: "size",
			});
			continue;
		}

		const kind = getFileKind(file.name, file.type);
		const record: UploadFile = {
			uid: createUid("upload"),
			name: file.name,
			size: file.size,
			type: file.type,
			status: "uploading",
			percent: 0,
			url: isPreviewable(kind) ? URL.createObjectURL(file) : null,
			raw: file,
		};
		fileList.value.push(record);
		void startUpload(record);
	}

	syncFiles();
}

/**
 * 打开系统文件选择框
 */
function openPicker(): void {
	if (!props.disabled && inputRef.value) {
		inputRef.value.click();
	}
}

/**
 * 处理文件选择框的结果并清空以便重复选择同一文件
 * @param event 变更事件
 */
function handleInputChange(event: Event): void {
	const input = event.target as HTMLInputElement;
	addFiles(Array.from(input.files || []));
	input.value = "";
}

/**
 * 拖入区域时高亮
 */
function enterDrag(): void {
	dragDepth++;
	isDragOver.value = true;
}

/**
 * 拖出区域时取消高亮，嵌套元素按层级计数
 */
function leaveDrag(): void {
	dragDepth--;

	if (dragDepth <= 0) {
		dragDepth = 0;
		isDragOver.value = false;
	}
}

/**
 * 接收拖放的文件
 * @param event 拖放事件
 */
function dropFiles(event: DragEvent): void {
	dragDepth = 0;
	isDragOver.value = false;
	const transfer = event.dataTransfer;
	addFiles(transfer ? Array.from(transfer.files) : []);
}

/**
 * 删除上传项
 * @param file 上传项
 */
function removeFile(file: UploadFile): void {
	const remaining: UploadFile[] = [];

	for (const item of fileList.value) {
		if (item.uid !== file.uid) {
			remaining.push(item);
		}
	}

	fileList.value = remaining;
	emit("remove", file);
	syncFiles();
}

/**
 * 离场的图片固定在原位置，让其余图片平滑补位
 * @param element 离场元素
 */
function pinLeavingElement(element: Element): void {
	const target = element as HTMLElement;
	target.style.left = `${target.offsetLeft}px`;
	target.style.top = `${target.offsetTop}px`;
	target.style.width = `${target.offsetWidth}px`;
	target.style.height = `${target.offsetHeight}px`;
}
</script>
