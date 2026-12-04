<!--
按原型展示状态切换空、加载、成功、错误四种内容，并在切换时过渡
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<Transition
		name="desk-swap"
		mode="out-in"
	>
		<div
			v-if="currentState === 'loading'"
			key="loading"
			class="desk-state"
		>
			<slot
				name="loading"
			>
				<div
					class="desk-state__skeletons"
				>
					<ChSkeleton
						v-for="row in skeletonCount"
						:key="row"
						:rows="2"
						avatar
					/>
				</div>
			</slot>
		</div>

		<div
			v-else-if="currentState === 'empty'"
			key="empty"
			class="desk-state desk-state--center"
		>
			<slot
				name="empty"
			>
				<ChEmpty
					:title="emptyTitle"
					:description="emptyDescription"
				/>
			</slot>
		</div>

		<div
			v-else-if="currentState === 'error'"
			key="error"
			class="desk-state desk-state--center"
		>
			<slot
				name="error"
			>
				<ChEmpty
					:title="errorTitle"
					:description="errorDescription"
					:icon="ICONS.warning"
				>
					<ChButton
						variant="secondary"
						@click="retry"
					>
						重试
					</ChButton>
				</ChEmpty>
			</slot>
		</div>

		<div
			v-else
			key="success"
			class="desk-state"
		>
			<slot>
			</slot>
		</div>
	</Transition>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { prototypeState } from "@/store";
import { ICONS } from "@/utils/icons";

import type { ViewState } from "@/types";

interface StatePaneProps {
	state?: ViewState;
	emptyTitle?: string;
	emptyDescription?: string;
	errorTitle?: string;
	errorDescription?: string;
	skeletonCount?: number;
}

const props = withDefaults(defineProps<StatePaneProps>(), {
	state: undefined,
	emptyTitle: "这里还没有内容",
	emptyDescription: "",
	errorTitle: "加载失败",
	errorDescription: "本地服务没有响应，请稍后重试",
	skeletonCount: 3,
});

const emit = defineEmits<{
	retry: [];
}>();

const currentState = computed<ViewState>(() => props.state ?? prototypeState.viewState);

/**
 * 重试时回到成功状态，并通知父组件
 */
function retry(): void {
	prototypeState.viewState = "loading";
	emit("retry");
	setTimeout(() => {
		prototypeState.viewState = "success";
	}, 900);
}
</script>

<style scoped>

.desk-state--center {
	display: flex;
	align-items: center;
	justify-content: center;
	min-height: 280px;
}

.desk-state__skeletons {
	display: grid;
	gap: 20px;
	padding: 4px 0;
}
</style>
