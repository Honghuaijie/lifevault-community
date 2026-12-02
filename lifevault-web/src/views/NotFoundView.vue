<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const isUnknownRoute = computed(() => route.name === 'not-found')
</script>

<template>
  <section class="rounded-2xl bg-white p-8 text-center shadow-sm">
    <h1 class="text-2xl font-semibold text-slate-900">
      {{ isUnknownRoute ? '页面不存在' : '页面正在建设中' }}
    </h1>
    <p class="mt-3 text-slate-500">
      {{ isUnknownRoute ? '请检查地址，或返回计划首页。' : '此功能将在后续任务中接入。' }}
    </p>
    <RouterLink class="mt-6 inline-flex rounded-lg bg-blue-600 px-4 py-2 text-white hover:bg-blue-700" to="/plans">
      返回计划
    </RouterLink>
  </section>
</template>
