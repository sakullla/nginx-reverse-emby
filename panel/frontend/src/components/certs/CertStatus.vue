<template>
  <span class="cert-status" :title="row.expiry ? t('infra.certs.expiresAtLabel', { time: row.expiry.dateLabel }) : undefined">
    <span class="cert-status__row">
      <StatusPill :status="row.status" size="sm">
        <span v-if="row.state" class="visually-hidden">{{ row.state }} · </span>{{ row.label }}
      </StatusPill>
      <span v-if="row.validity" class="cert-status__validity" :data-tone="row.validityTone">{{ row.validity }}</span>
      <time v-if="row.expiryDay" class="cert-status__date" :datetime="row.cert.not_after">
        {{ t('infra.certs.expireDate', { date: row.expiryDay }) }}
      </time>
      <span v-else-if="row.status === 'active'" class="cert-status__date">{{ t('infra.certs.noExpiry') }}</span>
    </span>
    <span
      v-if="row.expiryProgress !== null && row.expiryProgress !== undefined"
      class="cert-status__track"
      :title="t('infra.certs.expiryScale')"
      aria-hidden="true"
    >
      <span
        class="cert-status__fill"
        :class="`cert-status__fill--${progressTone}`"
        :style="{ width: `${row.expiryProgress}%` }"
      />
    </span>
  </span>
</template>

<script setup>
import { computed } from 'vue'
import StatusPill from '../base/StatusPill.vue'
import { useI18n } from '../../i18n'

// State and remaining validity of one certificate (see presentCertificate).
const props = defineProps({
  row: { type: Object, required: true }
})
const { t } = useI18n()

const progressTone = computed(() => {
  if (props.row.status === 'danger') return 'danger'
  if (props.row.status === 'warning') return 'warning'
  return 'success'
})
</script>

<style scoped>
.cert-status {
  display: grid;
  width: 100%;
  gap: var(--space-1-5);
  min-width: 0;
  font-variant-numeric: tabular-nums;
}

.cert-status__row {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-2);
  min-width: 0;
}

.cert-status__date { font-size: var(--text-xs); color: var(--color-text-secondary); }
.cert-status__validity {
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.cert-status__validity[data-tone='danger'] { color: var(--color-danger-text); }
.cert-status__validity[data-tone='warning'] { color: var(--color-warning-text); }

.cert-status__track {
  display: block;
  width: min(100%, 14rem);
  height: 4px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}

.cert-status__fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}

.cert-status__fill--success { background: var(--color-success-solid); }
.cert-status__fill--warning { background: var(--color-warning-solid); }
.cert-status__fill--danger { background: var(--color-danger-solid); }
</style>
