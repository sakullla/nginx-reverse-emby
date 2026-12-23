<script setup>
import { computed } from 'vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseCallout from '../base/BaseCallout.vue'
import BaseModal from '../base/BaseModal.vue'
import PluginPackageSummary from './PluginPackageSummary.vue'
import PluginRiskNotices from './PluginRiskNotices.vue'
import { formatVersionTag, marketplaceDetailHref, packageSizeLabel, sourceName } from '../../composables/useMarketplaceCatalog'
import { describePluginPermission } from '../../utils/pluginPermissions'
import { useI18n } from '../../i18n'

const { t } = useI18n()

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
  actionLabel: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'action', 'inspect-permissions'])

const resolvedDetailHref = computed(() => props.detailHref || marketplaceDetailHref(props.item))
const resolvedSourceName = computed(() => sourceName(props.source))
const resolvedPackageSize = computed(() => props.packageSize || packageSizeLabel(props.item))
const resolvedActionLabel = computed(() => props.actionLabel || t('plugins.common.install'))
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

function onInspectPermissions(event) {
  event?.stopPropagation?.()
  emit('inspect-permissions')
}
</script>

<template>
  <BaseModal
    :model-value="modelValue && !!item"
    :title="title || t('plugins.marketplace.inspect.fallbackTitle')"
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
            class="marketplace-primary__version"
            data-test="marketplace-inspect-version"
            :class="{ 'marketplace-primary__version--upgrade': hasVersionDiff }"
          >{{ displayedVersion }}</span>
          <span v-if="resolvedPackageSize" class="marketplace-primary__size" data-test="marketplace-inspect-size">{{ resolvedPackageSize }}</span>
        </p>
        <p class="marketplace-primary__purpose">{{ purpose }}</p>
        <BaseCallout tone="info" compact class="marketplace-primary__next-callout">
          <span class="marketplace-primary__next" data-test="marketplace-inspect-next">{{ nextStep }}</span>
        </BaseCallout>
        <BaseCallout v-if="isUpgrade" tone="warning" compact>
          <span class="upgrade-notice">{{ t('plugins.marketplace.detail.upgradeNotice') }}</span>
        </BaseCallout>
      </section>
      <section class="permission-review">
        <div class="permission-review__head">
          <h3>{{ t('plugins.marketplace.detail.permissionsTitle') }}</h3>
          <BaseBadge v-if="detailPrepared && requiredPermissions.length" tone="warning" size="sm">
            {{ t('plugins.marketplace.detail.permissionsCount', { count: requiredPermissions.length }) }}
          </BaseBadge>
          <BaseButton
            v-else-if="!detailPrepared"
            variant="secondary"
            size="sm"
            data-test="marketplace-inspect-permissions"
            :loading="detailLoading"
            :disabled="actionBusy || detailLoading"
            @click="onInspectPermissions"
          >
            {{ detailLoading ? t('plugins.marketplace.detail.permissionsInspecting') : t('plugins.marketplace.detail.permissionsInspectBtn') }}
          </BaseButton>
        </div>
        <p v-if="!detailPrepared">{{ t('plugins.marketplace.detail.permissionsUnprepared') }}</p>
        <p v-else-if="!requiredPermissions.length">{{ t('plugins.marketplace.detail.permissionsNone') }}</p>
        <ul v-else class="permission-list">
          <li v-for="permission in requiredPermissions" :key="permission" class="permission-list__item">
            <strong>{{ describePluginPermission(permission) }}</strong>
            <code>{{ permission }}</code>
          </li>
        </ul>
      </section>
      <details class="marketplace-technical">
        <summary>{{ t('plugins.marketplace.detail.technicalSummary') }}</summary>
        <div class="marketplace-technical__body">
          <PluginRiskNotices :package-detail="detail" :source="source" />
          <PluginPackageSummary :detail="detail" :source="source" :show-identity="false" :collapsible="false" />
        </div>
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
          {{ t('plugins.marketplace.inspect.standalonePage') }}
        </RouterLink>
        <div class="marketplace-inspect__footer-actions">
          <BaseButton
            variant="secondary"
            data-test="marketplace-inspect-close"
            :disabled="actionBusy"
            @click.stop="onVisible(false)"
          >
            {{ t('plugins.common.close') }}
          </BaseButton>
          <BaseButton
            variant="primary"
            data-test="marketplace-inspect-action"
            :loading="detailLoading"
            :disabled="actionBusy || detailLoading"
            @click.stop="onAction"
          >
            {{ detailLoading ? t('plugins.common.downloading') : resolvedActionLabel }}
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
  gap: var(--space-4);
}

.marketplace-primary {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
}

.marketplace-primary p {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.marketplace-primary__source {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.marketplace-primary__version {
  font-family: var(--font-mono);
  color: var(--color-text-secondary);
  padding: 0.1rem 0.45rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
}

.marketplace-primary__version--upgrade {
  color: var(--color-warning) !important;
  border-color: color-mix(in srgb, var(--color-warning) 35%, transparent);
  font-weight: 600;
}

.marketplace-primary__source-name {
  color: var(--color-text-secondary);
  font-weight: var(--font-medium);
}

.marketplace-primary__size {
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
}

.marketplace-primary__purpose {
  color: var(--color-text-primary);
}

.marketplace-primary__next {
  color: var(--color-text-primary);
}

.permission-review {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
}

.permission-review__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.permission-review h3 {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.permission-review p {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.6;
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
  padding: 0.6rem 0.8rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.permission-list__item strong {
  font-weight: var(--font-medium);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.permission-list code {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
  overflow-wrap: anywhere;
}

.marketplace-technical {
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  overflow: hidden;
}

.marketplace-technical summary {
  padding: var(--space-3-5, 0.875rem) var(--space-4);
  cursor: pointer;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.marketplace-technical[open] summary {
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
}

.marketplace-technical__body {
  display: grid;
  gap: var(--space-3-5, 0.875rem);
  padding: var(--space-4);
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
