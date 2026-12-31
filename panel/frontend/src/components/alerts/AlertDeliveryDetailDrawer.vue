<template>
  <BaseDrawer
    ref="drawer"
    :model-value="Boolean(delivery)"
    :title="delivery ? t('settings.alerts.deliveryResult', { status: deliveryStatusLabel(delivery.status, t) }) : t('settings.alerts.detailDrawerTitle')"
    :subtitle="delivery ? t('settings.alerts.deliveryTime', { time: formatDateTime(delivery.created_at, locale) }) : ''"
    size="md"
    data-testid="delivery-detail-drawer"
    @update:model-value="!$event && close()"
  >
    <template #header-extra>
      <DrawerNavigation
        v-if="index >= 0 && items.length > 1"
        :label="t('settings.alerts.deliveryNav')"
        :index="index"
        :total="items.length"
        :disabled="busy"
        test-prefix="delivery-detail"
        @prev="inspect(index - 1)"
        @next="inspect(index + 1)"
      />
    </template>
    <div v-if="delivery" :key="delivery.id" class="delivery-detail">
      <div v-if="delivery.event_type || delivery.attempts != null" class="delivery-event">
        <span v-if="delivery.event_type">
          <span class="i-ph-bell" aria-hidden="true"></span>
          {{ eventLabel(delivery.event_type, t) }}
        </span>
        <span v-if="delivery.attempts != null">{{ t('settings.alerts.detailAttempts') }} · {{ delivery.attempts }}</span>
      </div>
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
        <p v-if="advice">{{ advice }}</p>
      </section>
      <p v-if="linkedChannel?.enabled === false && delivery.status === 'failed'" class="delivery-warning">
        {{ t('settings.alerts.deliveryDisabled') }}
      </p>

      <dl class="delivery-fields">
        <dt>{{ t('settings.alerts.deliveryEventTime') }}</dt>
        <dd>
          <time v-if="occurred" :datetime="occurred">{{ formatDateTime(occurred, locale) }}</time>
          <span v-else>{{ t('settings.alerts.deliveryEventUnknown') }}</span>
        </dd>
        <template v-if="backendNode !== null">
          <dt>{{ t('settings.alerts.deliveryEventNode') }}</dt>
          <dd data-testid="delivery-event-node">{{ backendNode || t('settings.alerts.deliveryEventNodeUnknown') }}</dd>
        </template>
        <template v-if="delivery.retry_of_delivery_id">
          <dt>{{ t('settings.alerts.deliveryOrigin') }}</dt>
          <dd>{{ t('settings.alerts.deliveryRetryOf', { id: delivery.retry_of_delivery_id }) }}</dd>
        </template>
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
        <template v-if="logLink">
          <dt>{{ t('settings.alerts.detailNode') }}</dt>
          <dd class="delivery-services">
            <component
              :is="hasRouter ? RouterLink : 'a'"
              v-bind="hasRouter ? { to: logLink } : { href: logLink }"
              data-testid="delivery-node-logs"
              @click="close"
            >{{ t('settings.alerts.deliveryNodeLogs') }} <span class="i-ph-arrow-right" aria-hidden="true"></span></component>
          </dd>
        </template>
        <template v-if="certificateLink">
          <dt>{{ t('settings.alerts.detailTarget') }}</dt>
          <dd class="delivery-services">
            <component :is="hasRouter ? RouterLink : 'a'" v-bind="linkTo(certificateLink)" data-testid="delivery-certificate" @click="close">
              {{ t('settings.alerts.incidents.certificate') }} #{{ delivery.target_id }} <span class="i-ph-arrow-right" aria-hidden="true"></span>
            </component>
          </dd>
        </template>
        <template v-if="delivery.affected_services?.length">
          <dt>{{ t('settings.alerts.affectedServicesLabel') }}</dt>
          <dd class="delivery-services" data-testid="delivery-affected-services">
            <div v-for="svc in delivery.affected_services" :key="svc.id" class="delivery-links">
              <component
                :is="hasRouter ? RouterLink : 'a'"
                v-bind="linkTo(incidentServiceLink(svc, delivery, incidentTime))"
                data-testid="delivery-detail-service-link"
                @click="close"
              >{{ svc.name || '#' + svc.id }} <span class="i-ph-arrow-right" aria-hidden="true"></span></component>
              <component
                v-if="incidentLogLink(delivery, svc, incidentTime)"
                :is="hasRouter ? RouterLink : 'a'"
                v-bind="linkTo(incidentLogLink(delivery, svc, incidentTime))"
                data-testid="delivery-detail-service-logs"
                @click="close"
              >{{ t(backendNode === '' ? 'settings.alerts.incidents.chooseNode' : 'settings.alerts.incidents.accessLogs') }} <span class="i-ph-arrow-right" aria-hidden="true"></span></component>
            </div>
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
        <p v-if="canRetry" class="delivery-note" :class="{ 'delivery-warning': muted }" data-testid="delivery-retry-note">
          {{ t(muted ? 'settings.alerts.deliveryRetryMuted' : 'settings.alerts.deliveryRetryInfo') }}
        </p>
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
          v-if="canRetry"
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
import { computed, inject, ref, watch } from 'vue'
import { RouterLink, routerKey } from 'vue-router'
import DrawerNavigation from '../common/DrawerNavigation.vue'
import ManualCopy from '../common/ManualCopy.vue'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { BaseButton, BaseDrawer } from '../base'
import { incidentBackendNode, incidentCertificateLink, incidentLogLink, incidentServiceLink, incidentTimestamp } from './incidentLinks.js'
import { getTroubleshootingGuide } from '../../utils/troubleshooting'
import {
  channelTypeLabel,
  deliveryAdvice,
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
  incidentTime: { type: Object, default: () => ({}) },
  channels: { type: Array, default: () => [] },
  rules: { type: Array, default: () => [] },
  items: { type: Array, default: () => [] },
  muted: Boolean,
  retrying: Boolean,
  busy: Boolean,
  retryError: { type: String, default: '' }
})

const emit = defineEmits(['close', 'inspect', 'retry', 'edit-channel', 'edit-rule'])

const { locale, t } = useI18n()
const injectedRouter = inject(routerKey, null)
const hasRouter = Boolean(injectedRouter && typeof injectedRouter.resolve === 'function')

const drawer = ref(null)
const index = computed(() => props.delivery ? props.items.findIndex(item => item.id === props.delivery.id) : -1)

function inspect(next) {
  if (!props.busy && props.items[next]) emit('inspect', props.items[next])
}

const linkedChannel = computed(() => {
  if (!props.delivery?.channel_id) return null
  return props.channels.find((ch) => ch.id === props.delivery.channel_id) || null
})

const canRetry = computed(() => props.delivery?.status === 'failed' && linkedChannel.value?.enabled !== false)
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
const occurred = computed(() => incidentTimestamp(props.delivery))
const linkTo = url => hasRouter ? { to: url } : { href: url }
const backendNode = computed(() => incidentBackendNode(props.delivery))
const logLink = computed(() => incidentLogLink(props.delivery, null, props.incidentTime))
const certificateLink = computed(() => incidentCertificateLink(props.delivery, props.incidentTime))
const target = computed(() => nodeName.value ?? props.delivery?.target_id)
const title = computed(() => props.delivery ? deliveryTitle(props.delivery, t) : '')
const summary = computed(() => deliveryMessage(props.delivery, props.delivery?.summary))
const errorText = computed(() => deliveryMessage(props.delivery, props.delivery?.error_message))
const advice = computed(() => deliveryAdvice(errorText.value, t))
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
    ...(backendNode.value ? { agent_id: backendNode.value } : {}),
    ...(item.occurred_at && occurred.value ? { occurred_at: item.occurred_at } : {}),
    ...(item.retry_of_delivery_id ? { retry_of_delivery_id: item.retry_of_delivery_id } : {}),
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

watch(() => props.delivery, () => {
  resetDetails()
  resetError()
  drawer.value?.resetBodyScroll?.()
}, { flush: 'post' })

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
.delivery-links { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-4); width: 100%; }
.delivery-links a { min-width: 0; max-width: 100%; overflow-wrap: anywhere; }
@media (max-width: 640px) {
  .delivery-links a { min-height: 2.75rem; }
}
.delivery-detail {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  line-height: 1.55;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
  overflow-wrap: break-word; word-break: normal;
}

.delivery-event, .delivery-event > span {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}
.delivery-event {
  justify-content: space-between;
  flex-wrap: wrap;
  margin-bottom: calc(-1 * var(--space-2));
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.delivery-error {
  min-width: 0;
  border: 1px solid var(--color-danger-border);
  background: var(--color-danger-soft);
  border-radius: var(--radius-md);
  padding: var(--space-2) var(--space-3) var(--space-3);
}
.delivery-error p {
  margin: var(--space-2) 0 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.delivery-note, .delivery-warning {
  flex-basis: 100%;
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.5;
}
.delivery-warning {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
  border-radius: var(--radius-sm);
  padding: var(--space-2) var(--space-3);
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
  overflow-wrap: break-word; word-break: normal;
}

.delivery-fields {
  display: grid;
  grid-template-columns: minmax(4rem, 26%) minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-3);
  margin: var(--space-1) 0;
}

.delivery-fields dt { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.delivery-fields dd { margin: 0; min-width: 0; }
.delivery-channel { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-1) var(--space-2); min-width: 0; }
.delivery-channel > span:last-child { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.delivery-services { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); min-width: 0; }
.delivery-services a, .delivery-channel button {
  min-width: 0;
  max-width: 100%;
  font: inherit;
  color: var(--color-primary);
  cursor: pointer;
  background: none;
  padding: 0;
  border: 0;
  text-decoration: none;
  text-align: start;
  overflow-wrap: break-word; word-break: normal;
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

.delivery-retry-error { flex-basis: 100%; min-width: 0; max-width: 100%; margin: 0; font-size: var(--text-sm); overflow-wrap: break-word; word-break: normal; }
</style>
