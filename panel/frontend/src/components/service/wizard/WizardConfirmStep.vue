<template>
  <div class="wiz-step" data-testid="wizard-step-confirm">
    <div class="wiz-step__head">
      <div class="wiz-step__intro">
        <h2 class="wiz-step__title">{{ t('serviceWizard.confirmStep.heading') }}</h2>
        <p class="wiz-step__subtitle">{{ t('serviceWizard.confirmStep.subtitle') }}</p>
      </div>
      <BaseButton
        variant="secondary"
        size="sm"
        :loading="loading"
        data-testid="wizard-refresh-preview"
        @click="$emit('refresh')"
      >
        {{ t('serviceWizard.actions.refreshPreview') }}
      </BaseButton>
    </div>

    <BaseCallout
      v-if="loading"
      tone="info"
      :title="t('serviceWizard.confirmStep.loadingTitle')"
      data-testid="wizard-preview-loading"
    >
      {{ t('serviceWizard.confirmStep.loadingBody') }}
    </BaseCallout>

    <BaseCallout
      v-else-if="requestError"
      tone="danger"
      live
      :title="t('serviceWizard.confirmStep.networkErrorTitle')"
      data-testid="wizard-preview-request-error"
    >
      {{ requestError }}
    </BaseCallout>

    <BaseCallout
      v-else-if="preview && !preview.valid && preview.errors?.length"
      tone="danger"
      live
      :title="t('serviceWizard.confirmStep.errorTitle')"
      data-testid="wizard-preview-errors"
    >
      <ul class="wiz-error-list">
        <li
          v-for="(item, index) in preview.errors"
          :key="`${item.field}-${index}`"
          class="wiz-error-list__item"
        >
          <span class="wiz-error-list__text">
            <code v-if="item.field" class="wiz-error-list__field">{{ item.field }}</code>
            {{ item.message }}
          </span>
          <BaseButton
            v-if="item.field"
            variant="ghost"
            size="sm"
            :data-testid="`fix-error-${item.field}`"
            @click="$emit('jump-field', item.field)"
          >
            {{ t('serviceWizard.actions.fixField') }}
          </BaseButton>
        </li>
      </ul>
    </BaseCallout>

    <BaseCallout
      v-else-if="preview?.valid"
      tone="success"
      :title="t('serviceWizard.confirmStep.readyBannerTitle')"
      data-testid="wizard-preview-ready"
    >
      {{ t('serviceWizard.confirmStep.readyBannerBody') }}
    </BaseCallout>

    <div class="wiz-plan-grid">
      <div class="wiz-plan-card" data-testid="confirm-summary-card">
        <h3 class="wiz-plan-card__title">{{ t('serviceWizard.confirmStep.summaryTitle') }}</h3>
        <BaseKeyValue :items="summaryItems" :columns="2" dense />

        <div
          v-if="isHttpsWeb"
          class="wiz-redirect-control"
          data-testid="confirm-https-redirect-control"
        >
          <BaseSwitch
            :model-value="Boolean(input.entry?.redirect_http_to_https)"
            :disabled="loading"
            :label="t('serviceFields.webEntry.redirectLabel')"
            :description="t('serviceWizard.confirmStep.httpsRedirectDesc')"
            data-testid="confirm-redirect-http-switch"
            @update:model-value="handleToggleRedirect"
          />

          <BaseField
            v-if="input.entry?.redirect_http_to_https"
            :label="t('serviceFields.webEntry.redirectStatusLabel')"
            class="wiz-redirect-control__status"
          >
            <BaseSelect
              :model-value="redirectStatusValue"
              :options="redirectStatusOptions"
              :disabled="loading"
              :aria-label="t('serviceFields.webEntry.redirectStatusLabel')"
              name="confirm-redirect-http-status"
              data-testid="confirm-redirect-status-select"
              @update:model-value="handleChangeRedirectStatus"
            />
          </BaseField>
        </div>
      </div>

      <div v-if="plan?.path" class="wiz-plan-card" data-testid="confirm-path-card">
        <h3 class="wiz-plan-card__title">{{ t('serviceWizard.confirmStep.planPathTitle') }}</h3>
        <BaseKeyValue :items="pathItems" :columns="2" dense />

        <BaseCallout
          v-if="plan.path.determined === false"
          tone="warning"
          compact
          :title="t('serviceWizard.confirmStep.udpUndeterminedTitle')"
          data-testid="confirm-udp-warning"
        >
          {{ plan.path.reason || t('serviceWizard.confirmStep.udpUndeterminedBody') }}
        </BaseCallout>
      </div>

      <div v-if="plan" class="wiz-plan-card" data-testid="confirm-listener-card">
        <h3 class="wiz-plan-card__title">{{ t('serviceWizard.confirmStep.planListenerTitle') }}</h3>
        <BaseKeyValue v-if="plan.listener" :items="listenerItems" :columns="2" dense />
        <p v-else class="wiz-plan-card__note">{{ t('serviceWizard.confirmStep.noListenerNeeded') }}</p>
      </div>

      <div v-if="plan?.certificate" class="wiz-plan-card" data-testid="confirm-certificate-card">
        <h3 class="wiz-plan-card__title">{{ t('serviceWizard.confirmStep.planCertTitle') }}</h3>
        <BaseKeyValue :items="certificateItems" :columns="2" dense />
      </div>
    </div>

    <BaseCallout
      v-if="plan?.warnings?.length"
      tone="warning"
      :title="t('serviceWizard.confirmStep.warningsTitle')"
      data-testid="confirm-warnings"
    >
      <ul class="wiz-warning-list">
        <li v-for="(warning, idx) in plan.warnings" :key="`w-${idx}`">{{ warning }}</li>
      </ul>
    </BaseCallout>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseKeyValue, BaseSelect, BaseSwitch } from '../../base'
import { serviceEntryLabel } from '../../../api/serviceModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  input: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  preview: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  requestError: { type: String, default: '' }
})

const emit = defineEmits(['refresh', 'jump-field', 'update-redirect'])

const { t } = useI18n()

const plan = computed(() => props.preview?.plan || null)

const isHttpsWeb = computed(() => (
  props.input.kind === 'web' &&
  String(props.input.entry?.frontend_url || '').toLowerCase().startsWith('https://')
))

const redirectStatusValue = computed(() => (
  Number(props.input.entry?.redirect_http_status) === 308 ? 308 : 301
))

const redirectStatusOptions = computed(() => [
  { value: 301, label: t('serviceFields.webEntry.redirectStatus301') },
  { value: 308, label: t('serviceFields.webEntry.redirectStatus308') }
])

function handleToggleRedirect(enabled) {
  emit('update-redirect', {
    enabled: Boolean(enabled),
    status: redirectStatusValue.value
  })
}

function handleChangeRedirectStatus(status) {
  emit('update-redirect', {
    enabled: true,
    status: Number(status) === 308 ? 308 : 301
  })
}

function agentName(id) {
  if (!id) return ''
  const hit = (props.agents || []).find((item) => item.id === id)
  return hit ? `${hit.name || hit.id} (${hit.id})` : id
}

const backendsSummary = computed(() => {
  if (props.input.kind === 'port' && props.input.entry?.listen_mode === 'proxy') {
    return t('serviceWizard.confirmStep.backendsProxy')
  }
  const list = props.input.backends || []
  return list
    .map((item) => {
      if (item.kind === 'plugin_provider') {
        return `plugin:${item.plugin_provider?.instance_id || ''}/${item.plugin_provider?.provider_id || ''}`
      }
      return item.url || (item.host ? `${item.host}:${item.port}` : '')
    })
    .filter(Boolean)
    .join(', ')
})

const summaryItems = computed(() => {
  const items = [
    {
      key: 'kind',
      label: t('serviceWizard.confirmStep.kindLabel'),
      value: props.input.kind === 'web'
        ? t('serviceWizard.confirmStep.kindWeb')
        : t('serviceWizard.confirmStep.kindPort')
    },
    {
      key: 'entry',
      label: t('serviceWizard.confirmStep.entryLabel'),
      value: serviceEntryLabel(props.input),
      mono: true
    },
    {
      key: 'entryAgent',
      label: t('serviceWizard.confirmStep.entryNodeLabel'),
      value: agentName(props.input.entry_agent_id)
    },
    {
      key: 'serviceAgent',
      label: t('serviceWizard.confirmStep.serviceNodeLabel'),
      value: agentName(props.input.service_agent_id || props.input.entry_agent_id)
    },
    {
      key: 'backends',
      label: t('serviceWizard.confirmStep.backendsLabel'),
      value: backendsSummary.value,
      mono: true
    }
  ]
  if (props.input.name) {
    items.unshift({
      key: 'name',
      label: t('serviceWizard.confirmStep.nameLabel'),
      value: props.input.name
    })
  }
  return items
})

const pathItems = computed(() => {
  const p = plan.value?.path
  if (!p) return []
  const modeKey = `serviceWizard.confirmStep.pathModes.${p.mode || 'direct'}`
  return [
    {
      key: 'mode',
      label: t('serviceWizard.confirmStep.pathModeLabel'),
      value: t(modeKey)
    },
    {
      key: 'dial',
      label: t('serviceWizard.confirmStep.dialNodeLabel'),
      value: agentName(p.dial_agent_id || p.service_agent_id || p.entry_agent_id)
    },
    {
      key: 'summary',
      label: t('serviceWizard.confirmStep.pathSummaryLabel'),
      value: p.summary,
      mono: true
    }
  ]
})

const listenerItems = computed(() => {
  const listener = plan.value?.listener
  if (!listener) return []
  const actionKey = `serviceWizard.confirmStep.listenerActions.${listener.action}`
  const endpoint = listener.public_host
    ? `${listener.public_host}:${listener.listen_port || ''}`
    : String(listener.listen_port || '')
  return [
    {
      key: 'action',
      label: t('serviceWizard.confirmStep.listenerActionLabel'),
      value: t(actionKey)
    },
    {
      key: 'agent',
      label: t('serviceWizard.confirmStep.listenerAgentLabel'),
      value: agentName(listener.agent_id)
    },
    {
      key: 'endpoint',
      label: t('serviceWizard.confirmStep.listenerEndpointLabel'),
      value: endpoint,
      mono: true
    },
    {
      key: 'shared',
      label: t('serviceWizard.confirmStep.listenerSharedLabel'),
      value: listener.shared
        ? t('serviceWizard.confirmStep.listenerSharedYes')
        : t('serviceWizard.confirmStep.listenerSharedNo')
    }
  ]
})

const certificateItems = computed(() => {
  const cert = plan.value?.certificate
  if (!cert) return []
  const actionKey = `serviceWizard.confirmStep.certActions.${cert.action}`
  const items = [
    {
      key: 'action',
      label: t('serviceWizard.confirmStep.certActionLabel'),
      value: t(actionKey)
    },
    {
      key: 'domain',
      label: t('serviceWizard.confirmStep.certDomainLabel'),
      value: cert.domain,
      mono: true
    }
  ]
  if (cert.issuer_mode) {
    items.push({
      key: 'issuer',
      label: t('serviceWizard.confirmStep.certIssuerLabel'),
      value: cert.issuer_mode,
      mono: true
    })
  }
  if (cert.state) {
    items.push({
      key: 'state',
      label: t('serviceWizard.confirmStep.certStateLabel'),
      value: cert.state
    })
  }
  return items
})
</script>

<style scoped>
.wiz-step {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.wiz-step__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.wiz-step__intro {
  display: grid;
  gap: var(--space-1);
}

.wiz-step__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-step__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.wiz-plan-grid {
  display: grid;
  gap: var(--space-3-5);
  min-width: 0;
}

.wiz-plan-card {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  min-width: 0;
}

.wiz-plan-card__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-plan-card__note {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.wiz-redirect-control {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.wiz-redirect-control__status {
  max-width: 24rem;
}

.wiz-error-list,
.wiz-warning-list {
  margin: var(--space-1) 0 0;
  padding-left: var(--space-4);
  display: grid;
  gap: var(--space-1-5);
}

.wiz-error-list__item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.wiz-error-list__text {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
}

.wiz-error-list__field {
  padding: 1px var(--space-1-5);
  border-radius: var(--radius-sm);
  background: color-mix(in srgb, var(--color-danger) 14%, transparent);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}
</style>
