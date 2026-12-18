<template>
  <div class="composer-summary" data-testid="composer-summary">
    <div class="composer-summary__head">
      <h2 class="composer-summary__title">{{ t('serviceWizard.composer.summaryTitle') }}</h2>
      <BaseButton
        variant="ghost"
        size="sm"
        :loading="loading"
        :disabled="!ready || loading"
        data-testid="wizard-refresh-preview"
        @click="$emit('refresh')"
      >
        <span class="composer-summary__refresh-icon i-ph-arrows-clockwise" aria-hidden="true"></span>
        {{ t('serviceWizard.actions.refreshPreview') }}
      </BaseButton>
    </div>

    <!-- Preview state -->
    <div class="composer-summary__state" aria-live="polite">
      <div v-if="missing.length" class="composer-summary__status composer-summary__status--muted" data-testid="composer-incomplete">
        <span class="composer-summary__status-title">{{ t('serviceWizard.composer.incompleteTitle') }}</span>
        <ul class="composer-summary__issues">
          <li v-for="item in missing" :key="item.field">
            <button
              type="button"
              class="composer-summary__issue-link"
              :data-testid="`composer-missing-${item.field}`"
              @click="$emit('jump-field', item.field)"
            >
              <span class="i-ph-circle-dashed" aria-hidden="true"></span>
              {{ item.label }}
            </button>
          </li>
        </ul>
      </div>

      <div v-else-if="localIssues.length" class="composer-summary__status composer-summary__status--danger" data-testid="composer-local-errors">
        <span class="composer-summary__status-title">{{ t('serviceWizard.composer.fixTitle') }}</span>
        <ul class="composer-summary__issues">
          <li v-for="item in localIssues" :key="item.field">
            <button
              type="button"
              class="composer-summary__issue-link composer-summary__issue-link--danger"
              :data-testid="`fix-error-${item.field}`"
              @click="$emit('jump-field', item.field)"
            >
              <span class="i-ph-warning-circle" aria-hidden="true"></span>
              {{ item.message }}
            </button>
          </li>
        </ul>
      </div>

      <div v-else-if="loading" class="composer-summary__status" data-testid="wizard-preview-loading">
        <span class="composer-summary__spinner" aria-hidden="true"></span>
        <span class="composer-summary__status-title">{{ t('serviceWizard.confirmStep.loadingTitle') }}</span>
      </div>

      <div
        v-else-if="requestError"
        class="composer-summary__status composer-summary__status--danger"
        role="alert"
        data-testid="wizard-preview-request-error"
      >
        <span class="composer-summary__status-title">{{ t('serviceWizard.confirmStep.networkErrorTitle') }}</span>
        <p class="composer-summary__status-body">{{ requestError }}</p>
      </div>

      <div
        v-else-if="preview && !preview.valid"
        class="composer-summary__status composer-summary__status--danger"
        data-testid="wizard-preview-errors"
      >
        <span class="composer-summary__status-title">{{ t('serviceWizard.confirmStep.errorTitle') }}</span>
        <ul class="composer-summary__issues">
          <li v-for="(item, index) in preview.errors || []" :key="`${item.field}-${index}`">
            <button
              v-if="item.field"
              type="button"
              class="composer-summary__issue-link composer-summary__issue-link--danger"
              :data-testid="`fix-error-${item.field}`"
              @click="$emit('jump-field', item.field)"
            >
              <span class="i-ph-warning-circle" aria-hidden="true"></span>
              {{ item.message }}
            </button>
            <span v-else class="composer-summary__issue-text">{{ item.message }}</span>
          </li>
        </ul>
      </div>

      <div v-else-if="preview?.valid" class="composer-summary__status composer-summary__status--success" data-testid="wizard-preview-ready">
        <span class="composer-summary__status-icon i-ph-check-circle-fill" aria-hidden="true"></span>
        <span class="composer-summary__status-title">{{ t('serviceWizard.confirmStep.readyBannerTitle') }}</span>
      </div>
    </div>

    <!-- What will be published -->
    <dl class="composer-summary__list" data-testid="confirm-summary-card">
      <div class="composer-summary__row">
        <dt>{{ t('serviceWizard.composer.summary.address') }}</dt>
        <dd class="composer-summary__mono" data-testid="composer-summary-address">{{ addressText || '—' }}</dd>
      </div>
      <div class="composer-summary__row">
        <dt>{{ t('serviceWizard.composer.summary.backend') }}</dt>
        <dd class="composer-summary__mono">{{ backendsSummary || '—' }}</dd>
      </div>
      <div class="composer-summary__row" data-testid="confirm-path-card">
        <dt>{{ t('serviceWizard.composer.summary.route') }}</dt>
        <dd>
          <span class="composer-summary__route">
            <BaseBadge :tone="pathTone" size="sm" data-testid="composer-path-mode">{{ pathModeLabel }}</BaseBadge>
            <span>{{ routeText }}</span>
          </span>
          <span v-if="plan?.path?.summary" class="composer-summary__sub composer-summary__mono">{{ plan.path.summary }}</span>
          <span v-if="dialAgentText" class="composer-summary__sub">{{ t('serviceWizard.confirmStep.dialNodeLabel') }}: {{ dialAgentText }}</span>
        </dd>
      </div>
      <div v-if="plan" class="composer-summary__row" data-testid="confirm-listener-card">
        <dt>{{ t('serviceWizard.confirmStep.planListenerTitle') }}</dt>
        <dd>
          <template v-if="plan.listener">
            <span>{{ listenerActionLabel }}</span>
            <span class="composer-summary__sub composer-summary__mono">{{ listenerEndpoint }}</span>
            <span class="composer-summary__sub">
              {{ agentName(plan.listener.agent_id) }} ·
              {{ plan.listener.shared ? t('serviceWizard.confirmStep.listenerSharedYes') : t('serviceWizard.confirmStep.listenerSharedNo') }}
            </span>
          </template>
          <span v-else class="composer-summary__sub">{{ t('serviceWizard.confirmStep.noListenerNeeded') }}</span>
        </dd>
      </div>
      <div v-if="plan?.certificate" class="composer-summary__row" data-testid="confirm-certificate-card">
        <dt>{{ t('serviceWizard.confirmStep.planCertTitle') }}</dt>
        <dd>
          <span>{{ certActionLabel }}</span>
          <span class="composer-summary__sub composer-summary__mono">{{ plan.certificate.domain }}</span>
          <span v-if="plan.certificate.issuer_mode" class="composer-summary__sub composer-summary__mono">{{ plan.certificate.issuer_mode }}</span>
        </dd>
      </div>
      <div v-else-if="!plan && isHttpsWeb" class="composer-summary__row">
        <dt>{{ t('serviceWizard.confirmStep.planCertTitle') }}</dt>
        <dd class="composer-summary__sub">{{ t('serviceWizard.composer.summary.certPending') }}</dd>
      </div>
    </dl>

    <div v-if="plan?.path?.determined === false" class="composer-summary__note composer-summary__note--warning" data-testid="confirm-udp-warning">
      <strong>{{ t('serviceWizard.confirmStep.udpUndeterminedTitle') }}</strong>
      <span>{{ plan.path.reason || t('serviceWizard.confirmStep.udpUndeterminedBody') }}</span>
    </div>

    <div v-if="plan?.warnings?.length" class="composer-summary__note composer-summary__note--warning" data-testid="confirm-warnings">
      <strong>{{ t('serviceWizard.confirmStep.warningsTitle') }}</strong>
      <ul class="composer-summary__warnings">
        <li v-for="(warning, idx) in plan.warnings" :key="`w-${idx}`">{{ warning }}</li>
      </ul>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseButton } from '../../base'
import { serviceEntryLabel } from '../../../api/serviceModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  input: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  preview: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  requestError: { type: String, default: '' },
  missing: { type: Array, default: () => [] },
  localErrors: { type: Object, default: () => ({}) },
  ready: { type: Boolean, default: false }
})

defineEmits(['refresh', 'jump-field'])

const { t } = useI18n()

const plan = computed(() => props.preview?.plan || null)

const localIssues = computed(() => Object.entries(props.localErrors || {})
  .filter(([, message]) => Boolean(message))
  .map(([field, message]) => ({ field, message })))

const isHttpsWeb = computed(() => (
  props.input.kind === 'web' &&
  String(props.input.entry?.frontend_url || '').toLowerCase().startsWith('https://')
))

function agentName(id) {
  if (!id) return ''
  const hit = (props.agents || []).find((item) => item.id === id)
  return hit ? (hit.name || hit.id) : id
}

const addressText = computed(() => {
  if (props.input.kind === 'web') return String(props.input.entry?.frontend_url || '')
  return props.input.entry?.listen_port ? serviceEntryLabel(props.input) : ''
})

const backendsSummary = computed(() => {
  if (props.input.kind === 'port' && props.input.entry?.listen_mode === 'proxy') {
    return t('serviceWizard.confirmStep.backendsProxy')
  }
  return (props.input.backends || [])
    .map((item) => {
      if (item.kind === 'plugin_provider') {
        return `plugin:${item.plugin_provider?.instance_id || ''}/${item.plugin_provider?.provider_id || ''}`
      }
      return item.url || (item.host ? `${item.host}:${item.port}` : '')
    })
    .filter(Boolean)
    .join(', ')
})

const entryId = computed(() => plan.value?.path?.entry_agent_id || props.input.entry_agent_id || '')
const serviceId = computed(() => plan.value?.path?.service_agent_id || props.input.service_agent_id || entryId.value)

const resolvedMode = computed(() => {
  if (plan.value?.path?.mode) return plan.value.path.mode
  const requested = props.input.routing?.path_mode || 'auto'
  if (requested !== 'auto') return requested
  return serviceId.value && serviceId.value !== entryId.value ? 'relay' : 'direct'
})

const pathModeLabel = computed(() => {
  const mode = resolvedMode.value
  if (mode === 'relay' || mode === 'custom') return t('serviceWizard.composer.summary.relay')
  return t('serviceWizard.composer.summary.direct')
})

const pathTone = computed(() => (resolvedMode.value === 'direct' ? 'success' : 'primary'))

const routeText = computed(() => {
  const entry = agentName(entryId.value)
  if (!entry) return t('serviceWizard.composer.nodesNone')
  const service = agentName(serviceId.value)
  if (service && serviceId.value !== entryId.value) {
    return t('serviceWizard.composer.summary.routeRelay', { entry, service })
  }
  return t('serviceWizard.composer.summary.routeDirect', { entry })
})

const dialAgentText = computed(() => {
  const dial = plan.value?.path?.dial_agent_id
  return dial ? agentName(dial) : ''
})

const listenerActionLabel = computed(() => {
  const action = plan.value?.listener?.action
  if (!action) return ''
  const key = `serviceWizard.confirmStep.listenerActions.${action}`
  const translated = t(key)
  return translated === key ? action : translated
})

const listenerEndpoint = computed(() => {
  const listener = plan.value?.listener
  if (!listener) return ''
  return listener.public_host
    ? `${listener.public_host}:${listener.listen_port || ''}`
    : String(listener.listen_port || '')
})

const certActionLabel = computed(() => {
  const action = plan.value?.certificate?.action
  if (!action) return ''
  const key = `serviceWizard.confirmStep.certActions.${action}`
  const translated = t(key)
  return translated === key ? action : translated
})
</script>

<style scoped>
.composer-summary {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.composer-summary__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.composer-summary__title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}

.composer-summary__refresh-icon {
  width: 0.875rem;
  height: 0.875rem;
}

.composer-summary__status {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.composer-summary__status > .composer-summary__status-title:first-child {
  grid-column: 1 / -1;
}

.composer-summary__status--success {
  background: var(--color-success-50);
  color: var(--color-success-text);
}

.composer-summary__status--danger {
  background: var(--color-danger-50);
}

.composer-summary__status-title {
  font-weight: var(--font-semibold);
}

.composer-summary__status--danger .composer-summary__status-title {
  color: var(--color-danger-text);
}

.composer-summary__status-icon {
  width: 1.125rem;
  height: 1.125rem;
}

.composer-summary__status-body {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.composer-summary__spinner {
  width: 1rem;
  height: 1rem;
  border: 2px solid var(--color-border-default);
  border-top-color: var(--color-primary);
  border-radius: var(--radius-full);
  animation: composer-spin 0.8s linear infinite;
}

.composer-summary__issues {
  grid-column: 1 / -1;
  display: grid;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.composer-summary__issue-link {
  display: inline-flex;
  align-items: flex-start;
  gap: var(--space-1-5);
  max-width: 100%;
  padding: var(--space-1) var(--space-1-5);
  margin-left: calc(var(--space-1-5) * -1);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-sm);
  text-align: left;
  overflow-wrap: anywhere;
  cursor: pointer;
}

.composer-summary__issue-link > span {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  margin-top: 0.125rem;
}

.composer-summary__issue-link:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
  text-decoration: underline;
}

.composer-summary__issue-link--danger {
  color: var(--color-danger-text);
}

.composer-summary__issue-link:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.composer-summary__issue-text {
  color: var(--color-danger-text);
  overflow-wrap: anywhere;
}

.composer-summary__list {
  display: grid;
  gap: var(--space-3);
  margin: 0;
}

.composer-summary__row {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.composer-summary__row dt {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.composer-summary__row dd {
  display: grid;
  gap: 2px;
  min-width: 0;
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.composer-summary__route {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.composer-summary__sub {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.composer-summary__mono {
  font-family: var(--font-mono);
}

.composer-summary__note {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  font-size: var(--text-xs);
  line-height: 1.5;
}

.composer-summary__note--warning {
  background: var(--color-warning-50);
  color: var(--color-text-primary);
}

.composer-summary__warnings {
  margin: 0;
  padding-left: var(--space-4);
}

@keyframes composer-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .composer-summary__spinner {
    animation: none;
  }
}
</style>
