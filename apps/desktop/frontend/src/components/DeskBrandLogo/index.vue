<!--
DeskLink 横版标志，浅色与暗色主题各用一套字标配色
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<span
		class="brand-logo"
		role="img"
		aria-label="DeskLink"
	>
		<img
			class="brand-logo__img brand-logo__img--light"
			:src="logoLightUrl"
			alt=""
			draggable="false"
		/>

		<img
			class="brand-logo__img brand-logo__img--dark"
			:src="logoDarkUrl"
			alt=""
			draggable="false"
		/>
	</span>
</template>

<script setup lang="ts">
import logoDarkUrl from "@/assets/brand/desklink-logo-dark.svg";
import logoLightUrl from "@/assets/brand/desklink-logo.svg";
</script>

<style scoped>
.brand-logo {
	display: inline-flex;
	height: 28px;
}

.brand-logo__img {
	height: 100%;
	width: auto;
	user-select: none;
}

.brand-logo__img--dark {
	display: none;
}

:global([data-ch-theme="dark"] .brand-logo__img--light) {
	display: none;
}

:global([data-ch-theme="dark"] .brand-logo__img--dark) {
	display: block;
}
</style>
