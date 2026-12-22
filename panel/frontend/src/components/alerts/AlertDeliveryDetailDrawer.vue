<template>
  <BaseDrawer
    :model-value="Boolean(delivery)"
    :title="t('settings.alerts.detailDrawerTitle')"
    :subtitle="delivery ? (delivery.title || eventLabel(delivery.event_type, t)) : ''"
    size="md"
    data-testid="delivery-detail-drawer"
    @update:model-value="handleOpenUpdate"
  >
    <div v-if="delivery" class="delivery-detail">
      <div class="delivery-detail__status-row">
        <BaseBadge :tone="deliveryStatusTone(delivery.status)" dot size="md">
          {{ deliveryStatusLabel(delivery.status, t) }}
        </BaseBadge>
        <BaseBadge tone="neutral" size="sm">
          {{ channelTypeLabel(delivery.channel_type, t) }}
        </BaseBadge>
        <BaseBadge v-if="delivery.severity" :tone="severityTone(delivery.severity)" size="sm">
          {{ delivery.severity.toUpperCase() }}
        </BaseBadge>
      </div>

      <dl class="delivery-detail__grid">
        <div class="delivery-detail__item">
          <dt>{{ t('settings.alerts.detailEvent') }}</dt>
          <dd>
            <span>{{ eventLabel(delivery.event_type, t) }}</span>
            <code class="delivery-detail__code">{{ delivery.event_type }}</code>
          </dd>
        </div>

        <div class="delivery-detail__item">
          <dt>{{ t('settings.alerts.detailChannel') }}</dt>
          <dd class="delivery-detail__channel-row">
            <span>{{ delivery.channel_name }}</span>
            <BaseButton
              v-if="linkedChannel"
              variant="ghost"
              size="sm"
              data-testid="delivery-edit-channel-btn"
              @click="$emit('edit-channel', linkedChannel)"
            >
              <span class="i-ph-pencil-simple" aria-hidden="true"></span>
              <span>{{ t('settings.alerts.detailEditChannel') }}</span>
            </BaseButton>
          </dd>
        </div>

        <div class="delivery-detail__item">
          <dt>{{ t('settings.alerts.detailAttempts') }}</dt>
          <dd>{{ t('settings.alerts.attemptsLabel', { count: delivery.attempts }) }}</dd>
        </div>

        <div class="delivery-detail__item">
          <dt>{{ t('settings.alerts.detailTime') }}</dt>
          <dd>{{ formatDateTime(delivery.created_at, locale) }}</dd>
        </div>

        <div v-if="delivery.target_id" class="delivery-detail__item delivery-detail__item--full">
          <dt>{{ t('settings.alerts.detailTarget') }}</dt>
          <dd><code class="delivery-detail__code">{{ delivery.target_id }}</code></dd>
        </div>
      </dl>

      <div v-if="delivery.title" class="delivery-detail__block">
        <span class="delivery-detail__block-label">{{ t('settings.alerts.detailTitle') }}</span>
        <p class="delivery-detail__block-text">{{ delivery.title }}</p>
      </div>

      <div v-if="delivery.summary" class="delivery-detail__block">
        <span class="delivery-detail__block-label">{{ t('settings.alerts.detailSummary') }}</span>
        <p class="delivery-detail__block-text">{{ delivery.summary }}</p>
      </div>

      <div class="delivery-detail__block" data-testid="delivery-affected-services">
        <span class="delivery-detail__block-label">{{ t('settings.alerts.affectedServicesLabel') }}</span>
        <div v-if="delivery.affected_services?.length" class="delivery-detail__services">
          <component
            :is="hasRouter ? RouterLink : 'a'"
            v-for="svc in delivery.affected_services"
            :key="svc.id"
            v-bind="hasRouter ? { to: deliveryServiceLink(svc.id, delivery) } : { href: deliveryServiceLink(svc.id, delivery) }"
            class="delivery-detail__service-card"
            data-testid="delivery-detail-service-link"
            @click="close"
          >
            <span class="delivery-detail__service-kind">{{ serviceKindLabel(svc.kind) }}</span>
            <span class="delivery-detail__service-name">{{ svc.name || `#${svc.id}` }}</span>
            <span v-if="svc.entry_agent_id" class="delivery-detail__service-node">{{ svc.entry_agent_id }}</span>
            <span class="i-ph-arrow-right delivery-detail__service-arrow" aria-hidden="true"></span>
          </component>
        </div>
        <p v-else class="delivery-detail__muted">{{ t('settings.alerts.affectedServicesEmpty') }}</p>
      </div>

      <div v-if="delivery.error_message" class="delivery-detail__error-box">
        <div class="delivery-detail__error-head">
          <span class="delivery-detail__error-label">{{ t('settings.alerts.detailError') }}</span>
          <BaseButton
            variant="secondary"
            size="sm"
            data-testid="delivery-copy-error-btn"
            @click="copyText(delivery.error_message, 'error')"
          >
            {{ copiedKind === 'error' ? t('settings.alerts.copied') : t('settings.alerts.copyError') }}
          </BaseButton>
        </div>
        <pre class="delivery-detail__error-pre">{{ delivery.error_message }}</pre>
      </div>

      <BaseCallout
        v-if="troubleshooting"
        :tone="troubleshooting.severity === 'danger' ? 'danger' : 'warning'"
        :title="`${t('settings.alerts.troubleshootingTitle')}: ${troubleshooting.title}`"
        data-testid="delivery-troubleshooting"
      >
        <p>{{ troubleshooting.summary }}</p>
        <ol class="delivery-detail__troubleshoot-steps">
          <li v-for="(step, idx) in troubleshooting.steps" :key="idx">{{ step }}</li>
        </ol>
        <template #actions>
          <BaseButton
            v-if="troubleshooting.action"
            variant="secondary"
            size="sm"
            :to="hasRouter ? troubleshooting.action.to : null"
            :href="!hasRouter ? troubleshooting.action.to : ''"
            @click="close"
          >
            {{ troubleshooting.action.label }}
          </BaseButton>
          <BaseButton
            variant="ghost"
            size="sm"
            :href="troubleshooting.docUrl"
            target="_blank"
          >
            {{ t('ui.field.learnMore') }} ↗
          </BaseButton>
        </template>
      </BaseCallout>

      <!-- Lightweight shortcut to AI & MCP Center -->
      <div class="delivery-detail__mcp-card" data-testid="delivery-open-mcp-link">
        <div class="delivery-detail__mcp-copy">
          <strong class="delivery-detail__mcp-title">
            <span class="i-ph-sparkle" aria-hidden="true"></span>
            <span>{{ t('settings.alerts.mcpShortcutTitle') }}</span>
          </strong>
          <p class="delivery-detail__mcp-desc">{{ t('settings.alerts.mcpShortcutDesc') }}</p>
        </div>
        <BaseButton
          variant="secondary"
          size="sm"
          :to="hasRouter ? { path: '/settings', query: { tab: 'mcp' } } : null"
          :href="!hasRouter ? '/settings?tab=mcp' : ''"
          @click="close"
        >
          {{ t('settings.alerts.mcpShortcutBtn') }}
        </BaseButton>
      </div>
    </div>

    <template #footer>
      <div class="delivery-detail__footer">
        <BaseButton
          v-if="delivery?.status === 'failed'"
          variant="secondary"
          :loading="retrying"
          data-testid="delivery-detail-retry-btn"
          @click="$emit('retry', delivery)"
        >
          <span class="i-ph-arrow-counter-clockwise" aria-hidden="true"></span>
          <span>{{ retrying ? t('settings.alerts.retryingBtn') : t('settings.alerts.retryBtn') }}</span>
        </BaseButton>
        <div class="delivery-detail__footer-right">
          <BaseButton
            v-if="delivery"
            variant="secondary"
            data-testid="delivery-copy-detail-btn"
            @click="copyDeliveryDetails(delivery)"
          >
            {{ copiedKind === 'detail' ? t('settings.alerts.copied') : t('settings.alerts.copyDetail') }}
          </BaseButton>
          <BaseButton variant="primary" @click="close">
            {{ t('common.close') }}
          </BaseButton>
        </div>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, inject, onUnmounted, ref, watch } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import { BaseBadge, BaseButton, BaseCallout, BaseDrawer } from '../base'
import { deliveryServiceLink } from '../service/detail/serviceContext.js'
import { getTroubleshootingGuide } from '../../utils/troubleshooting'
import {
  channelTypeLabel,
  deliveryStatusLabel,
  deliveryStatusTone,
  eventLabel,
  formatDateTime
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  delivery: { type: Object, default: null },
  channels: { type: Array, default: () => [] },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['close', 'retry', 'edit-channel', 'copy-error'])

const { locale, t } = useI18n()
const injectedRouter = inject(routerKey, null)
const hasRouter = Boolean(injectedRouter && typeof injectedRouter.resolve === 'function')

const copiedKind = ref('')
let copiedResetTimer = null

watch(
  () => props.delivery,
  () => {
    copiedKind.value = ''
  }
)

const linkedChannel = computed(() => {
  if (!props.delivery?.channel_id) return null
  return props.channels.find((ch) => ch.id === props.delivery.channel_id) || null
})

const troubleshooting = computed(() => {
  if (!props.delivery) return null
  return getTroubleshootingGuide(props.delivery, { t, locale: locale.value })
})

function severityTone(severity) {
  const s = String(severity || '').toLowerCase()
  if (s === 'critical' || s === 'error') return 'danger'
  if (s === 'warning') return 'warning'
  return 'primary'
}

function serviceKindLabel(kind) {
  return kind === 'port' ? t('settings.alerts.serviceKindPort') : t('settings.alerts.serviceKindWeb')
}

function close() {
  copiedKind.value = ''
  emit('close')
}

function handleOpenUpdate(open) {
  if (!open) close()
}

async function copyText(text, kind) {
  const value = String(text ?? '')
  if (!value) return
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(value)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = value
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      document.body.removeChild(textarea)
    }
    copiedKind.value = kind
    if (copiedResetTimer) clearTimeout(copiedResetTimer)
    copiedResetTimer = setTimeout(() => {
      copiedKind.value = ''
      copiedResetTimer = null
    }, 1800)
  } catch {
    emit('copy-error', t('settings.alerts.copyFailed'))
  }
}

function copyDeliveryDetails(item) {
  const detailPayload = {
    id: item.id,
    status: item.status,
    severity: item.severity || '',
    event_type: item.event_type,
    target_id: item.target_id || '',
    channel_id: item.channel_id,
    channel_name: item.channel_name,
    channel_type: item.channel_type,
    title: item.title || '',
    summary: item.summary || '',
    attempts: item.attempts,
    created_at: item.created_at,
    ...(item.affected_services?.length ? { affected_services: item.affected_services } : {}),
    ...(item.error_message ? { error_message: item.error_message } : {})
  }
  return copyText(JSON.stringify(detailPayload, null, 2), 'detail')
}

onUnmounted(() => {
  if (copiedResetTimer) {
    clearTimeout(copiedResetTimer)
    copiedResetTimer = null
  }
})
</script>

<style scoped>
.delivery-detail {
  display: grid;
  gap: var(--space-4);
}

.delivery-detail__status-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.delivery-detail__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  margin: 0;
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.delivery-detail__item {
  display: grid;
  gap: 4px;
  min-width: 0;
}

.delivery-detail__item--full {
  grid-column: 1 / -1;
}

.delivery-detail__item dt {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.delivery-detail__item dd {
  margin: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.delivery-detail__channel-row {
  justify-content: space-between;
}

.delivery-detail__code {
  padding: 1px var(--space-1-5);
  border-radius: var(--radius-sm);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.delivery-detail__block {
  display: grid;
  gap: var(--space-1-5);
}

.delivery-detail__block-label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.delivery-detail__block-text {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.delivery-detail__muted {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.delivery-detail__services {
  display: grid;
  gap: var(--space-1-5);
}

.delivery-detail__service-card {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  text-decoration: none;
  font-size: var(--text-xs);
  transition: border-color var(--duration-fast) var(--ease-default),
    background var(--duration-fast) var(--ease-default);
}

.delivery-detail__service-card:hover {
  border-color: var(--color-primary);
  background: var(--color-bg-hover);
}

.delivery-detail__service-kind {
  padding: 1px var(--space-1-5);
  border-radius: var(--radius-sm);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
}

.delivery-detail__service-name {
  font-weight: var(--font-medium);
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.delivery-detail__service-node {
  font-family: var(--font-mono);
  color: var(--color-text-tertiary);
}

.delivery-detail__service-arrow {
  color: var(--color-text-muted);
}

.delivery-detail__error-box {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius-lg);
  background: var(--color-danger-50);
}

.delivery-detail__error-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.delivery-detail__error-label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-danger-text);
}

.delivery-detail__error-pre {
  margin: 0;
  padding: var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  white-space: pre-wrap;
  word-break: break-word;
  overflow-x: auto;
}

.delivery-detail__troubleshoot-steps {
  margin: var(--space-1-5) 0 0;
  padding-left: var(--space-4);
  display: grid;
  gap: var(--space-1);
}

.delivery-detail__mcp-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  flex-wrap: wrap;
}

.delivery-detail__mcp-copy {
  display: grid;
  gap: 2px;
  flex: 1 1 14rem;
  min-width: 0;
}

.delivery-detail__mcp-title {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.delivery-detail__mcp-desc {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.delivery-detail__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
  flex-wrap: wrap;
}

.delivery-detail__footer-right {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  margin-left: auto;
}

@media (max-width: 560px) {
  .delivery-detail__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
