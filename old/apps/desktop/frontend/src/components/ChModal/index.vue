<!--
对话框，挂载到 body，支持 Esc 与遮罩关闭，手机上自动变为底部弹出
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<Teleport
		to="body"
	>
		<Transition
			name="ch-modal"
		>
			<div
				v-if="modelValue"
				class="ch-modal"
				role="dialog"
				aria-modal="true"
			>
				<div
					class="ch-modal__overlay"
					@click="closeByOverlay"
				>
				</div>

				<div
					class="ch-modal__panel"
					:style="{
						'--w': width,
					}"
				>
					<header
						v-if="title || $slots.header || showClose"
						class="ch-modal__head"
					>
						<h3
							class="ch-modal__title"
						>
							<slot
								name="header"
							>
								{{ title }}
							</slot>
						</h3>

						<button
							v-if="showClose"
							type="button"
							class="ch-icon-btn"
							aria-label="关闭"
							@click="closeModal"
							v-html="ICONS.x"
						>
						</button>
					</header>

					<div
						class="ch-modal__body"
					>
						<slot>
						</slot>
					</div>

					<footer
						v-if="$slots.footer"
						class="ch-modal__foot"
					>
						<slot
							name="footer"
							:close="closeModal"
						>
						</slot>
					</footer>
				</div>
			</div>
		</Transition>
	</Teleport>
</template>

<script setup lang="ts">
import { useEscape, useScrollLock } from "@/composables/useOverlay";
import { ICONS } from "@/utils/icons";

interface ModalProps {
	modelValue?: boolean;
	title?: string;
	width?: string;
	closeOnOverlay?: boolean;
	showClose?: boolean;
}

const props = withDefaults(defineProps<ModalProps>(), {
	title: "",
	width: "440px",
	closeOnOverlay: true,
	showClose: true,
});

const emit = defineEmits<{
	"update:modelValue": [value: boolean];
	close: [];
}>();

useEscape(() => props.modelValue, closeModal);

useScrollLock(() => props.modelValue);

/**
 * 关闭对话框
 */
function closeModal(): void {
	emit("update:modelValue", false);
	emit("close");
}

/**
 * 点击遮罩时按配置关闭
 */
function closeByOverlay(): void {
	if (props.closeOnOverlay) {
		closeModal();
	}
}
</script>
