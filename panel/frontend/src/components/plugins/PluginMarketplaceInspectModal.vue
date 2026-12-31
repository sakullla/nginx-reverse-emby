<script setup>
import { computed } from 'vue'
import PluginMark from './PluginMark.vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import PluginPermissionReview from './PluginPermissionReview.vue'
import { formatVersionTag, marketplaceDetailHref, packageSizeLabel, sourceName } from '../../composables/useMarketplaceCatalog'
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
  tone: { type: String, default: 'neutral' },
  error: { type: String, default: '' },
  sourceLabel: { type: String, default: '' },
  purpose: { type: String, default: '' },
  category: { type: String, default: '' },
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
    :prevent-close="actionBusy"
    :title="title || t('plugins.marketplace.inspect.fallbackTitle')"
    size="md"
    fit-content-on-mobile
    show-footer
    data-test="marketplace-inspect-modal"
    @update:model-value="onVisible"
  >
    <div v-if="item && detail" class="marketplace-inspect">
      <div class="marketplace-inspect__identity">
        <PluginMark :item="item" />
        <div class="marketplace-inspect__meta">
          <BaseBadge v-if="status" :tone="tone" dot>{{ status }}</BaseBadge>
          <span class="marketplace-inspect__version" :class="{ 'is-warning': hasVersionDiff }" data-test="marketplace-inspect-version">{{ displayedVersion }}</span>
          <span v-if="resolvedPackageSize" data-test="marketplace-inspect-size">{{ resolvedPackageSize }}</span>
          <span v-if="category" data-test="marketplace-inspect-category">{{ category }}</span>
          <span class="marketplace-inspect__source" :class="{ 'is-warning': source.kind !== 'official' }">
            <span class="i-ph-git-branch" aria-hidden="true"></span>
            <span v-if="resolvedSourceName" data-test="marketplace-inspect-source-name">{{ resolvedSourceName }}</span>
            <template v-if="!resolvedSourceName || source.kind !== 'official'">{{ resolvedSourceName ? ' · ' : '' }}{{ sourceLabel }}</template>
          </span>
        </div>
      </div>
      <PluginPermissionReview
        in-modal
        :detail="detail"
        :prepared="detailPrepared"
        :source="source"
        :permissions="requiredPermissions"
        :purpose="purpose"
        :is-upgrade="isUpgrade"
        :disabled="actionBusy"
        :loading="detailLoading"
        :error="error"
        @inspect="onInspectPermissions"
      />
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
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </RouterLink>
        <BaseButton
          variant="primary"
          class="marketplace-inspect__action"
          data-test="marketplace-inspect-action"
          :loading="detailLoading"
          :disabled="actionBusy || detailLoading"
          @click.stop="onAction"
        >
          {{ resolvedActionLabel }}
        </BaseButton>
      </div>
    </template>
  </BaseModal>
</template>

<style scoped>
.marketplace-inspect {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
}

.marketplace-inspect__meta,
.marketplace-inspect__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.marketplace-inspect__meta {
  min-width: 0;
  gap: var(--space-1) var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  overflow-wrap: break-word; word-break: normal;
}
.marketplace-inspect__meta > * { min-width: 0; max-width: 100%; }

.marketplace-inspect__identity {
  display: grid;
  grid-template-columns: 2.875rem minmax(0, 1fr);
  align-items: center;
  gap: var(--space-3);
}
.marketplace-inspect__identity .plugin-mark { height: 2.875rem; }
.marketplace-inspect__source { flex-basis: 100%; }
.marketplace-inspect__source > span:first-child { margin-inline-end: var(--space-1); vertical-align: -0.1em; }
.marketplace-inspect__version { color: var(--color-text-primary); font-family: var(--font-mono); font-size: var(--text-xs); }
.is-warning { color: var(--color-warning-text); }

.marketplace-inspect__footer {
  width: 100%;
  justify-content: space-between;
}

.marketplace-inspect__action { margin-inline-start: auto; }

@media (max-width: 480px) {
  .marketplace-inspect__footer .btn { padding-inline: var(--space-2-5); }
  .marketplace-inspect__footer > a { padding-inline: 0; }
}
</style>
