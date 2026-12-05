<template>
  <div class="plugin-repositories-page">
    <header class="page-header">
      <div class="page-header__left">
        <RouterLink to="/plugins/marketplace" class="back-link">← 插件市场</RouterLink>
        <p class="repository-advanced-label">高级入口 · 来源管理</p>
        <h1 class="page-title">插件仓库</h1>
        <p class="page-subtitle">这里只管理市场和插件包从哪里来，不是安装或发布的起点。下一步：查看最近刷新是否成功，或新增仓库源；安装官方插件请先去市场。</p>
      </div>
      <div class="page-header__right">
        <RouterLink class="btn btn--secondary" to="/plugins/marketplace">去市场安装</RouterLink>
        <BaseButton variant="primary" @click="openCreate">新增仓库源</BaseButton>
      </div>
    </header>

    <PluginRepositoriesBrowser
      ref="browserRef"
      mode="page"
      :allow-preview="isMockPreview"
    />
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import BaseButton from '../../components/base/BaseButton.vue'
import PluginRepositoriesBrowser from '../../components/plugins/PluginRepositoriesBrowser.vue'

const route = useRoute()
const browserRef = ref(null)
// Preview demo sources are only populated through the explicit ?preview=1 entry;
// a real read failure surfaces an error block with retry instead of fake data.
const isMockPreview = computed(() => route?.query?.preview === '1')

function openCreate() {
  browserRef.value?.openCreate()
}
</script>

<style scoped>
.plugin-repositories-page {
  max-width: var(--page-max-width);
  margin: 0 auto;
}

.back-link {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-decoration: none;
}
.back-link:hover { color: var(--color-primary); }

.repository-advanced-label {
  margin: var(--space-2) 0 0;
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

@media (min-width: 1920px) { .plugin-repositories-page { max-width: 1600px; } }
</style>
