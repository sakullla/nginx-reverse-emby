<template>
  <BaseDrawer
    :model-value="Boolean(delivery)"
    :title="delivery ? t('settings.alerts.deliveryResult', { status: deliveryStatusLabel(delivery.status, t) }) : t('settings.alerts.detailDrawerTitle')"
    :subtitle="delivery ? formatDateTime(delivery.created_at, locale) : ''"
    size="md"
    data-testid="delivery-detail-drawer"
    @update:model-value="!$event && close()"
  >
    <div v-if="delivery" :key="delivery.id" class="delivery-detail">
      <h4 class="delivery-head">{{ title }}</h4>
      <p v-if="summary && summary !== title" class="delivery-summary">{{ summary }}</p>

      <section v-if="errorText" class="delivery-error">
        <div class="delivery-error__head">
          <span>{{ t('settings.alerts.detailError') }}</span>
          <BaseButton
            variant="ghost"
            size="sm"
            data-testid="delivery-copy-error-btn"
            @click="copyError"
          >
            <span aria-live="polite">{{ errorState === 'copied' ? t('settings.alerts.copied') : t('settings.alerts.copyError') }}</span>
          </BaseButton>
        </div>
        <pre>{{ errorText }}</pre>
      </section>

      <dl class="delivery-fields">
        <template v-if="delivery.rule_id || delivery.rule_name">
          <dt>{{ t('settings.alerts.detailRule') }}</dt>
          <dd class="delivery-channel" data-testid="delivery-detail-rule">
            <button
              v-if="linkedRule"
              type="button"
              data-testid="delivery-edit-rule-btn"
              :aria-label="t('settings.alerts.rules.editNamed', { name: linkedRule.name })"
              :disabled="retrying"
              @click="$emit('edit-rule', linkedRule)"
            >
              {{ linkedRule.name }}
              <span class="i-ph-pencil-simple" aria-hidden="true"></span>
            </button>
            <span v-else>
              {{ t('settings.alerts.detailRuleDeleted', { name: delivery.rule_name || delivery.rule_id }) }}
            </span>
          </dd>
        </template>
        <dt>{{ t('settings.alerts.detailChannel') }}</dt>
        <dd class="delivery-channel">
          <button
            v-if="linkedChannel"
            type="button"
            data-testid="delivery-edit-channel-btn"
            :aria-label="t('settings.alerts.editNamed', { name: linkedChannel.name })"
            :disabled="retrying"
            @click="$emit('edit-channel', linkedChannel)"
          >
            {{ linkedChannel.name }}
            <span class="i-ph-pencil-simple" aria-hidden="true"></span>
          </button>
          <span v-else>{{ delivery.channel_name || delivery.channel_id }}</span>
          <span>{{ channelTypeLabel(delivery.channel_type, t) }}</span>
        </dd>
        <template v-if="delivery.affected_services?.length">
          <dt>{{ t('settings.alerts.affectedServicesLabel') }}</dt>
          <dd class="delivery-services" data-testid="delivery-affected-services">
            <component
              :is="hasRouter ? RouterLink : 'a'"
              v-for="svc in delivery.affected_services"
              :key="svc.id"
              v-bind="hasRouter ? { to: deliveryServiceLink(svc.id, delivery) } : { href: deliveryServiceLink(svc.id, delivery) }"
              data-testid="delivery-detail-service-link"
              @click="close"
            >{{ svc.name || '#' + svc.id }} <span class="i-ph-arrow-right" aria-hidden="true"></span></component>
          </dd>
        </template>
      </dl>

      <details class="delivery-help">
        <summary>{{ t('settings.alerts.detailDrawerTitle') }}</summary>
        <dl class="delivery-fields">
          <dt>{{ t('settings.alerts.detailEvent') }}</dt>
          <dd>{{ eventLabel(delivery.event_type, t) }}</dd>
          <template v-if="target">
            <dt>{{ t(nodeName ? 'settings.alerts.detailNode' : 'settings.alerts.detailTarget') }}</dt>
            <dd>{{ target }}</dd>
          </template>
          <template v-if="delivery.severity">
            <dt>{{ t('settings.alerts.detailSeverity') }}</dt>
            <dd>{{ severityLabel }}</dd>
          </template>
          <template v-if="delivery.attempts != null">
            <dt>{{ t('settings.alerts.detailAttempts') }}</dt>
            <dd>{{ delivery.attempts }}</dd>
          </template>
        </dl>
      </details>

      <details v-if="troubleshooting || showMcp" class="delivery-help" data-testid="delivery-troubleshooting">
        <summary>
          {{ t('settings.alerts.troubleshootingTitle') }}
          <span v-if="troubleshooting"> · {{ troubleshooting.title }}</span>
        </summary>
        <p v-if="!troubleshooting">{{ t('settings.alerts.mcpShortcutDesc') }}</p>
        <template v-if="troubleshooting">
          <p>{{ troubleshooting.summary }}</p>
          <ol>
            <li v-for="step in troubleshooting.steps" :key="step">{{ step }}</li>
          </ol>
          <BaseButton
            v-if="troubleshooting.action"
            variant="secondary"
            size="sm"
            :to="hasRouter ? troubleshooting.action.to : null"
            :href="!hasRouter ? troubleshooting.action.to : ''"
            @click="close"
          >{{ troubleshooting.action.label }}</BaseButton>
          <BaseButton
            v-if="troubleshooting.docUrl"
            variant="ghost"
            size="sm"
            :href="troubleshooting.docUrl"
            target="_blank"
          >{{ t('ui.field.learnMore') }} ↗</BaseButton>
        </template>
        <BaseButton
          v-if="showMcp"
          variant="ghost"
          size="sm"
          :to="hasRouter ? { path: '/settings', query: { tab: 'mcp' } } : null"
          :href="!hasRouter ? '/settings?tab=mcp' : ''"
          data-testid="delivery-open-mcp-link"
          @click="close"
        >{{ t('settings.alerts.mcpShortcutBtn') }} →</BaseButton>
      </details>
    </div>

    <template #footer>
      <div class="delivery-footer">
        <p v-if="retryError" class="delivery-retry-error" role="alert">{{ retryError }}</p>
        <ManualCopy v-if="failedText" :text="failedText" />
        <BaseButton
          v-if="delivery"
          variant="ghost"
          data-testid="delivery-copy-detail-btn"
          @click="copyDetails"
        >
          <span aria-live="polite">{{ detailState === 'copied' ? t('settings.alerts.copied') : t('settings.alerts.copyDetail') }}</span>
        </BaseButton>
        <BaseButton
          v-if="delivery?.status === 'failed'"
          variant="primary"
          :loading="retrying"
          :disabled="busy"
          data-testid="delivery-detail-retry-btn"
          @click="$emit('retry', delivery)"
        >
          <span>{{ retrying ? t('settings.alerts.retryingBtn') : t('settings.alerts.retryBtn') }}</span>
        </BaseButton>
        <BaseButton v-else variant="secondary" @click="close">{{ t('common.close') }}</BaseButton>
      </div>
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, inject } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import ManualCopy from '../common/ManualCopy.vue'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { BaseButton, BaseDrawer } from '../base'
import { deliveryServiceLink } from '../service/detail/serviceContext.js'
import { getTroubleshootingGuide } from '../../utils/troubleshooting'
import {
  channelTypeLabel,
  deliveryMessage,
  deliveryNodeName,
  deliveryStatusLabel,
  deliveryTitle,
  eventLabel,
  formatDateTime
} from './alertModel'
import { useI18n } from '../../i18n'

const props = defineProps({
  delivery: { type: Object, default: null },
  channels: { type: Array, default: () => [] },
  rules: { type: Array, default: () => [] },
  retrying: Boolean,
  busy: Boolean,
  retryError: { type: String, default: '' }
})

const emit = defineEmits(['close', 'retry', 'edit-channel', 'edit-rule'])

const { locale, t } = useI18n()
const injectedRouter = inject(routerKey, null)
const hasRouter = Boolean(injectedRouter && typeof injectedRouter.resolve === 'function')

const linkedChannel = computed(() => {
  if (!props.delivery?.channel_id) return null
  return props.channels.find((ch) => ch.id === props.delivery.channel_id) || null
})

const linkedRule = computed(() => {
  if (!props.delivery?.rule_id) return null
  return props.rules.find((r) => r.id === props.delivery.rule_id) || null
})

const severityLabel = computed(() => {
  const severity = String(props.delivery?.severity || '').toLowerCase()
  return ['critical', 'warning', 'info'].includes(severity) ? t('settings.alerts.severity.' + severity) : severity
})

const showMcp = computed(() => props.delivery?.status === 'failed' || props.delivery?.event_type?.startsWith('mcp.'))
const troubleshooting = computed(() => {
  if (!props.delivery) return null
  return getTroubleshootingGuide(props.delivery, { t, locale: locale.value })
})

function close() {
  emit('close')
}

const nodeName = computed(() => deliveryNodeName(props.delivery))
const target = computed(() => nodeName.value ?? props.delivery?.target_id)
const title = computed(() => props.delivery ? deliveryTitle(props.delivery, t) : '')
const summary = computed(() => deliveryMessage(props.delivery, props.delivery?.summary))
const errorText = computed(() => deliveryMessage(props.delivery, props.delivery?.error_message))
const detailText = computed(() => {
  const item = props.delivery
  if (!item) return ''
  const detailPayload = {
    id: item.id,
    status: item.status,
    severity: item.severity || '',
    event_type: item.event_type,
    ...(nodeName.value === null ? { target_id: item.target_id || '' } : { agent_name: nodeName.value }),
    channel_id: item.channel_id,
    channel_name: item.channel_name,
    channel_type: item.channel_type,
    ...(item.rule_id ? { rule_id: item.rule_id } : {}),
    ...(item.rule_name ? { rule_name: item.rule_name } : {}),
    title: title.value,
    summary: summary.value,
    attempts: item.attempts,
    created_at: item.created_at,
    ...(item.affected_services?.length ? {
      affected_services: item.affected_services.map(({ id, name, kind }) => ({ id, name, kind }))
    } : {}),
    ...(errorText.value ? { error_message: errorText.value } : {})
  }
  return JSON.stringify(detailPayload, null, 2)
})

const { state: errorState, copy: copyDiagnostic, reset: resetError } = useCopyFeedback(errorText)
const { state: detailState, copy: copyReport, reset: resetDetails } = useCopyFeedback(detailText)
const failedText = computed(() => {
  if (detailState.value === 'error') return detailText.value
  if (errorState.value === 'error') return errorText.value
  return ''
})

function copyError() {
  resetDetails()
  copyDiagnostic()
}

function copyDetails() {
  resetError()
  copyReport()
}
</script>

<style scoped>
.delivery-detail {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  line-height: 1.55;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.delivery-head {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.delivery-error pre, .delivery-retry-error { color: var(--color-danger-text); }
.delivery-summary { color: var(--color-text-secondary); margin: calc(-1 * var(--space-2)) 0 0; }

.delivery-error__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}

.delivery-error pre {
  margin: var(--space-1) 0 0;
  max-height: 12rem;
  overflow: auto;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.delivery-fields {
  display: grid;
  grid-template-columns: minmax(4rem, 26%) minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-3);
  margin: var(--space-1) 0;
}

.delivery-fields dt { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.delivery-fields dd { margin: 0; }
.delivery-channel { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-1) var(--space-2); }
.delivery-channel > span:last-child { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.delivery-services { display: grid; gap: var(--space-2); }
.delivery-services a, .delivery-channel button {
  font: inherit;
  color: var(--color-primary);
  cursor: pointer;
  background: none;
  padding: 0;
  border: 0;
  text-decoration: none;
  text-align: start;
  overflow-wrap: anywhere;
}

.delivery-services a:hover, .delivery-channel button:hover { text-decoration: underline; }
.delivery-help { color: var(--color-text-secondary); }
.delivery-help + .delivery-help { margin-top: calc(-1 * var(--space-3)); }
.delivery-help[open] > summary, .delivery-help summary:hover { color: var(--color-primary); }
.delivery-help > dl { margin-block: var(--space-2) var(--space-4); }
.delivery-help summary { padding: var(--space-2) 0; font-weight: var(--font-medium); cursor: pointer; }
.delivery-help p { margin: var(--space-2) 0; }
.delivery-help ol { padding-inline-start: var(--space-5); }
.delivery-help li + li { margin-top: var(--space-2); }
.delivery-footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
  justify-content: space-between;
  width: 100%;
}

.delivery-retry-error { flex-basis: 100%; margin: 0; font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
