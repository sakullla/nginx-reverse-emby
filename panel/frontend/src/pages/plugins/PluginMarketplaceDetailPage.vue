<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseBadge from '../../components/base/BaseBadge.vue'
import BaseButton from '../../components/base/BaseButton.vue'
import PluginMarketplaceConfirmModal from '../../components/plugins/PluginMarketplaceConfirmModal.vue'
import EmptyState from '../../components/base/EmptyState.vue'
import ErrorState from '../../components/base/ErrorState.vue'
import SkeletonList from '../../components/base/SkeletonList.vue'
import PluginPackageSummary from '../../components/plugins/PluginPackageSummary.vue'
import PluginRiskNotices from '../../components/plugins/PluginRiskNotices.vue'
import {
  resolveMarketplacePackage,
  useMarketplaceCatalog,
} from '../../composables/useMarketplaceCatalog'
import { describePluginPermission } from '../../utils/pluginPermissions'

const route = useRoute()
const catalog = useMarketplaceCatalog()
const {
  loading,
  error,
  actionBusy,
  detailLoading,
  catalogRefreshing,
  packages,
  selected,
  detail,
  detailPrepared,
  source,
  isUpgrade,
  requiredPermissions,
  pluginPurpose,
  nextStepHint,
  load,
  showCatalogItem,
  startCardAction,
  installedStatus,
  hasUpgradeVersionDiff,
  versionComparisonLabel,
  statusTone,
  cardActionLabel,
  pluginTitle,
  sourceKindLabel,
  sourceName,
  packageSizeLabel,
} = catalog

const missing = computed(() => !loading.value && !selected.value)
const detailSourceName = computed(() => sourceName(source.value))
const detailPackageSize = computed(() => packageSizeLabel(selected.value))
const detailVersionLabel = computed(() => (
  selected.value ? versionComparisonLabel(selected.value) : ''
))
const detailHasVersionDiff = computed(() => (
  selected.value ? hasUpgradeVersionDiff(selected.value) : false
))

// Manual entry to refresh the install status shown in the header without
// leaving the page; load({ silent: true }) silently reloads the catalog
// snapshot, which also re-reads the installed summaries behind the status.
function refreshStatus() {
  if (loading.value || catalogRefreshing.value || detailLoading.value || actionBusy.value) return
  load({ silent: true })
}

watch(
  () => [packages.value, String(route.params.pluginId || ''), route.query.source],
  () => {
    showCatalogItem(resolveMarketplacePackage(packages.value, route.params.pluginId, route.query.source))
  },
  { immediate: true }
)
</script>

<template>
  <div class="plugin-marketplace-detail-page">
    <SkeletonList
      v-if="loading"
      variant="rows"
      :count="4"
      label="正在读取市场目录…"
    />

    <ErrorState
      v-else-if="missing && error"
      title="读取失败"
      :message="error"
      @retry="load"
    >
      <template #action>
        <div class="plugin-marketplace-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load">重试</BaseButton>
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins/marketplace">返回插件市场</RouterLink>
        </div>
      </template>
    </ErrorState>

    <EmptyState
      v-else-if="missing"
      title="没有找到这个插件"
      description="市场目录里没有对应条目。下一步：返回市场重新选择，或到仓库检查来源是否刷新成功。"
    >
      <template #action>
        <div class="plugin-marketplace-detail-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="load">重试</BaseButton>
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins/marketplace">返回插件市场</RouterLink>
        </div>
      </template>
    </EmptyState>

    <template v-else-if="selected && detail">
      <header class="page-header">
        <div class="page-header__left">
          <RouterLink to="/plugins/marketplace" class="back-link">← 插件市场</RouterLink>
          <h1 class="page-title">{{ pluginTitle(selected) }}</h1>
          <p class="page-subtitle">
            <span
              :class="{ 'page-subtitle__version-diff': detailHasVersionDiff }"
              :data-test="detailHasVersionDiff ? 'marketplace-detail-version-diff' : undefined"
            >{{ detailVersionLabel || selected.plugin.version }}</span>
            <span> · {{ installedStatus(selected) }}</span>
            <span v-if="detailPackageSize" data-test="marketplace-detail-size"> · {{ detailPackageSize }}</span>
          </p>
        </div>
        <div class="page-header__right">
          <button
            type="button"
            class="btn btn--secondary"
            data-test="marketplace-detail-refresh"
            :disabled="loading || catalogRefreshing || detailLoading || actionBusy"
            @click="refreshStatus"
          >
            {{ catalogRefreshing ? '刷新中…' : '刷新状态' }}
          </button>
          <button
            type="button"
            class="btn btn--primary"
            data-test="marketplace-detail-action"
            :disabled="actionBusy || detailLoading"
            @click="startCardAction(selected)"
          >
            {{ detailLoading ? '下载中…' : cardActionLabel(selected) }}
          </button>
        </div>
      </header>

      <div class="plugin-marketplace-detail">
        <section class="marketplace-primary">
          <p class="marketplace-primary__source">
            <BaseBadge :tone="source.kind === 'official' ? 'success' : 'warning'">
              {{ sourceKindLabel(source.kind) }}
            </BaseBadge>
            <span v-if="detailSourceName" class="marketplace-primary__source-name" data-test="marketplace-detail-source-name">{{ detailSourceName }}</span>
            <BaseBadge :tone="statusTone(selected)" dot>{{ installedStatus(selected) }}</BaseBadge>
          </p>
          <p class="marketplace-primary__purpose">{{ pluginPurpose }}</p>
          <p class="marketplace-primary__next" data-test="marketplace-next-step">{{ nextStepHint }}</p>
          <p v-if="isUpgrade" class="upgrade-notice">升级将先验证候选版本；失败时保留当前已安装版本。</p>
        </section>
        <section class="permission-review">
          <h3>安装权限</h3>
          <p v-if="!detailPrepared">确认安装前会下载并校验插件包，再逐项展示需要授予的能力。</p>
          <p v-else-if="!requiredPermissions.length">此包未请求宿主能力。</p>
          <ul v-else class="permission-list">
            <li v-for="permission in requiredPermissions" :key="permission" class="permission-list__item">
              <strong>{{ describePluginPermission(permission) }}</strong>
              <code>{{ permission }}</code>
            </li>
          </ul>
        </section>
        <details class="marketplace-technical">
          <summary>来源、签名与运行限制</summary>
          <PluginRiskNotices :package-detail="detail" :source="source" />
          <PluginPackageSummary :detail="detail" :source="source" :show-identity="false" :collapsible="false" />
        </details>
      </div>
    </template>

    <PluginMarketplaceConfirmModal :catalog="catalog" />
  </div>
</template>

<style scoped>
.plugin-marketplace-detail-page {
  max-width: var(--page-max-width);
  margin: 0 auto;
}

.plugin-marketplace-detail-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.back-link {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  text-decoration: none;
}

.back-link:hover {
  color: var(--color-primary);
}

.plugin-marketplace-detail {
  min-width: 0;
  display: grid;
  align-content: start;
  gap: 1rem;
}

.marketplace-primary {
  display: grid;
  gap: 0.35rem;
}

.marketplace-primary p {
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--text-sm);
}

.marketplace-primary__source {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.marketplace-primary__source-name {
  color: var(--color-text-secondary);
  font-weight: 500;
}

.page-subtitle__version-diff {
  color: var(--color-warning);
  font-family: var(--font-mono);
  font-weight: 600;
}

.marketplace-primary__purpose {
  color: var(--color-text-secondary);
}

.marketplace-primary__next {
  color: var(--color-text-primary);
}

.marketplace-technical {
  border-top: 1px solid var(--color-border-subtle);
  padding-top: 0.5rem;
}

.marketplace-technical summary {
  padding: 0.6rem 0;
}

.marketplace-technical :deep(.plugin-risks) {
  margin: 0.6rem 0 1rem;
}


.marketplace-technical summary {
  cursor: pointer;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.permission-review {
  display: grid;
  gap: 0.4rem;
}

.permission-review h3 {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.permission-review p {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.65;
}


.permission-review h3,
.permission-review p {
  margin: 0;
}

.permission-list {
  display: grid;
  gap: var(--space-2);
  margin: 0;
  padding: 0;
  list-style: none;
}

.permission-list__item {
  display: grid;
  gap: 0.1rem;
  padding: 0.55rem 0.75rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.permission-list__item strong {
  font-weight: 500;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.permission-list code {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  overflow-wrap: anywhere;
}

.upgrade-notice {
  color: var(--color-warning);
}


.page-header__left {
  flex: 1 1 auto;
  min-width: 0;
}

@media (max-width: 640px) {
  .page-header__left {
    flex: none;
  }

  .page-header__right .btn {
    min-height: 44px;
  }

}
</style>
