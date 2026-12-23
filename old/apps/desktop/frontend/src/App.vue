<!--
应用根组件，渲染桌面窗口外壳
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<ShellView />
</template>

<script setup lang="ts">
import { useTheme } from "@/composables/useTheme";
import ShellView from "@/views/Shell/index.vue";

useTheme();
</script>
