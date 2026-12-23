<!--
消息提示容器，由 toast 函数按需挂载，悬停时暂停自动关闭
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-toasts"
		aria-live="polite"
	>
		<TransitionGroup
			name="ch-toast"
			appear
		>
			<div
				v-for="record in toastState.list"
				:key="record.id"
				class="ch-toast-item"
			>
				<div
					class="ch-toast-clip"
				>
					<div
						class="ch-toast"
						:class="`ch-toast--${record.type}`"
						@click="closeToast(record.id)"
						@mouseenter="pauseToast(record)"
						@mouseleave="resumeToast(record)"
					>
						<span
							class="ch-toast__icon"
							v-html="ICONS[record.type]"
						>
						</span>

						<span
							class="ch-toast__msg"
						>
							{{ record.message }}
						</span>

						<span
							v-if="record.duration > 0"
							class="ch-toast__timer"
							:style="{
								animationDuration: `${record.duration}ms`,
							}"
						>
						</span>
					</div>
				</div>
			</div>
		</TransitionGroup>
	</div>
</template>

<script setup lang="ts">
import { ICONS } from "@/utils/icons";
import { closeToast, pauseToast, resumeToast, toastState } from "@/utils/toastStore";
</script>
