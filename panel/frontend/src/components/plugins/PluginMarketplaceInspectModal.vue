<script setup>
import { computed } from 'vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import PluginPackageSummary from './PluginPackageSummary.vue'
import PluginRiskNotices from './PluginRiskNotices.vue'
import { formatVersionTag, marketplaceDetailHref, packageSizeLabel, sourceName } from '../../composables/useMarketplaceCatalog'
import { describePluginPermission } from '../../utils/pluginPermissions'

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  item: { type: Object, default: null },
  detail: { type: Object, default: null },
  detailPrepared: { type: Boolean, default: false },
  source: { type: Object, default: () => ({}) },
  title: { type: String, default: '' },
  version: { type: String, default: '' },
  installedVersion: { type: String, default: '' },
  packageSize: { type: String, default: '' },
  detailHref: { type: String, default: '' },
  status: { type: String, default: '' },
  statusTone: { type: String, default: 'neutral' },
  sourceLabel: { type: String, default: '' },
  purpose: { type: String, default: '' },
  nextStep: { type: String, default: '' },
  isUpgrade: { type: Boolean, default: false },
  requiredPermissions: { type: Array, default: () => [] },
  actionBusy: { type: Boolean, default: false },
  detailLoading: { type: Boolean, default: false },
  actionLabel: { type: String, default: '安装' }
})

const emit = defineEmits(['update:modelValue', 'action'])

const resolvedDetailHref = computed(() => props.detailHref || marketplaceDetailHref(props.item))
const resolvedSourceName = computed(() => sourceName(props.source))
const resolvedPackageSize = computed(() => props.packageSize || packageSizeLabel(props.item))
const hasVersionDiff = computed(() => (
  props.isUpgrade && Boolean(props.installedVersion) && Boolean(props.version) && props.installedVersion !== props.version
))
const displayedVersion = computed(() => (
  hasVersionDiff.value
    ? `${formatVersionTag(props.installedVersion)} → ${formatVersionTag(props.version)}`
    : props.version
))

function onVisible(open) {
  emit('update:modelValue', open)
}

function onAction(event) {
  event?.stopPropagation?.()
  emit('action')
}
</script>

<template>
  <BaseModal
    :model-value="modelValue && !!item"
    :title="title || '插件详情'"
    :subtitle="[displayedVersion, status].filter(Boolean).join(' · ')"
    size="lg"
    fit-content-on-mobile
    show-footer
    data-test="marketplace-inspect-modal"
    @update:model-value="onVisible"
  >
    <div v-if="item && detail" class="marketplace-inspect">
      <section class="marketplace-primary">
        <p class="marketplace-primary__source">
          <BaseBadge :tone="source.kind === 'official' ? 'success' : 'warning'">
            {{ sourceLabel }}
          </BaseBadge>
          <span v-if="resolvedSourceName" class="marketplace-primary__source-name" data-test="marketplace-inspect-source-name">{{ resolvedSourceName }}</span>
          <BaseBadge :tone="statusTone" dot>{{ status }}</BaseBadge>
          <span
            data-test="marketplace-inspect-version"
            :class="{ 'marketplace-primary__version--upgrade': hasVersionDiff }"
          >{{ displayedVersion }}</span>
          <span v-if="resolvedPackageSize" class="marketplace-primary__size" data-test="marketplace-inspect-size">{{ resolvedPackageSize }}</span>
        </p>
        <p class="marketplace-primary__purpose">{{ purpose }}</p>
        <p class="marketplace-primary__next" data-test="marketplace-inspect-next">{{ nextStep }}</p>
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
    <template #footer>
      <div class="marketplace-inspect__footer">
        <RouterLink
          v-if="resolvedDetailHref"
          class="btn btn--ghost"
          :to="resolvedDetailHref"
          data-test="marketplace-inspect-detail-link"
          @click.stop="onVisible(false)"
        >
          独立详情页
        </RouterLink>
        <div class="marketplace-inspect__footer-actions">
          <BaseButton
            variant="secondary"
            data-test="marketplace-inspect-close"
            :disabled="actionBusy"
            @click.stop="onVisible(false)"
          >
            关闭
          </BaseButton>
          <BaseButton
            variant="primary"
            data-test="marketplace-inspect-action"
            :loading="detailLoading"
            :disabled="actionBusy || detailLoading"
            @click.stop="onAction"
          >
            {{ detailLoading ? '下载中…' : actionLabel }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseModal>
</template>

<style scoped>
.marketplace-inspect {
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

.marketplace-primary__source [data-test='marketplace-inspect-version'] {
  font-family: var(--font-mono);
  color: var(--color-text-muted);
}

.marketplace-primary__version--upgrade {
  color: var(--color-warning) !important;
  font-weight: 600;
}

.marketplace-primary__source-name {
  color: var(--color-text-secondary);
  font-weight: 500;
}

.marketplace-primary__size {
  color: var(--color-text-muted);
  font-family: var(--font-mono);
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

.marketplace-inspect__footer {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.6rem;
}

.marketplace-inspect__footer-actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-left: auto;
}

@media (max-width: 640px) {
  .marketplace-inspect__footer {
    flex-direction: column-reverse;
    align-items: stretch;
  }

  .marketplace-inspect__footer-actions {
    width: 100%;
    margin-left: 0;
  }

  .marketplace-inspect__footer-actions .btn,
  .marketplace-inspect__footer > .btn {
    flex: 1;
    min-height: 44px;
    justify-content: center;
  }
}
</style>
