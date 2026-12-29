<template>
  <span class="svc-status" data-testid="service-status-badge">
    <StatusPill
      :status="pillStatus"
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
import { serviceGuidance, serviceHasNeedsUpgrade } from './servicePresenter.js'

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
const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))

const pillStatus = computed(() => {
  if (needsUpgrade.value && status.value !== 'deleting' && status.value !== 'disabled') return 'blocked'
  return status.value
})

const label = computed(() => {
  if (pillStatus.value === 'blocked') return needsUpgrade.value ? t('serviceCenter.status.blocked') : t('serviceCenter.guide.offlineTitle')
  const key = `serviceCenter.status.${pillStatus.value}`
  const translated = t(key)
  return translated === key ? pillStatus.value : translated
})

const guidance = computed(() => serviceGuidance(props.service, t, locale.value))
const reasonTitle = computed(() => guidance.value.text)

const showCutoverBadge = computed(() => props.showCutover && Boolean(props.service?.cutover) && status.value !== 'deleting')

const cutoverErrorTitle = computed(() => String(props.service?.cutover?.last_error || '').trim() || undefined)

const cutoverBadgeTone = computed(() => (cutoverErrorTitle.value ? 'danger' : 'primary'))

const cutoverBadgeLabel = computed(() => {
  return guidance.value.key === 'cutover'
    ? t('serviceCenter.cutover.badgeParallel')
    : t('serviceCenter.cutover.badgeReplacing')
})
</script>

<style scoped>
.svc-status {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}
</style>
