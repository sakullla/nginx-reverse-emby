<template>
  <span class="svc-status" data-testid="service-status-badge">
    <StatusPill
      :status="guidance.tone"
      :data-config-status="status"
      :label="label"
      :title="reasonTitle"
      :size="size"
    />
    <BaseBadge
      v-if="showCutoverBadge"
      :tone="cutoverBadgeTone"
      size="sm"
      dot
      :title="cutoverErrorTitle"
      data-testid="service-cutover-badge"
    >
      {{ cutoverBadgeLabel }}
    </BaseBadge>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, StatusPill } from '../../base'
import { useI18n } from '../../../i18n'
import { serviceHeadline } from './servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  size: {
    type: String,
    default: 'md',
    validator: (value) => ['sm', 'md'].includes(value)
  },
  showCutover: { type: Boolean, default: true }
})

const { t, locale } = useI18n()

const status = computed(() => String(props.service?.status || 'unknown').toLowerCase())

const guidance = computed(() => serviceHeadline(props.service, t, locale.value))
const label = computed(() => guidance.value.label)
const reasonTitle = computed(() => {
  const key = 'serviceCenter.status.' + status.value
  const state = t(key) === key ? status.value : t(key)
  return [guidance.value.text, t('serviceCenter.guide.originalStatus', { state })].filter(Boolean).join(' · ')
})

const showCutoverBadge = computed(() => props.showCutover && Boolean(props.service?.cutover) && status.value !== 'deleting')

const cutoverErrorTitle = computed(() => String(props.service?.cutover?.last_error || '').trim() || undefined)

const cutoverBadgeTone = computed(() => (cutoverErrorTitle.value ? 'danger' : 'info'))

const cutoverBadgeLabel = computed(() => {
  if (cutoverErrorTitle.value) return t('serviceCenter.guide.cutoverErrorTitle')
  return ['cutover', 'oldEntryOffline'].includes(guidance.value.key) && props.service.cutover.mode === 'parallel'
    ? t('serviceCenter.cutover.badgeParallel')
    : t('serviceCenter.cutover.badgeReplacing')
})
</script>

<style scoped>
.svc-status {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  min-width: 0;
  max-width: 100%;
  gap: var(--space-1-5);
}
.svc-status :deep(.status-pill__label) {
  text-overflow: clip;
  overflow-wrap: anywhere;
  white-space: normal;
  line-height: 1.4;
}
</style>
