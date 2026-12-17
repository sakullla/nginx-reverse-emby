<template>
  <div class="wiz-step" data-testid="wizard-step-progress">
    <BaseCallout
      v-if="submitting"
      tone="info"
      :title="t('serviceWizard.progressStep.submittingTitle')"
      data-testid="wizard-submitting"
    >
      {{ t('serviceWizard.progressStep.submittingBody') }}
    </BaseCallout>

    <BaseCallout
      v-else-if="submitError"
      tone="danger"
      live
      :title="t('serviceWizard.progressStep.failedTitle')"
      data-testid="wizard-submit-failed"
    >
      {{ submitError }}
      <template #actions>
        <BaseButton variant="secondary" size="sm" @click="$emit('back-to-confirm')">
          {{ t('serviceWizard.progressStep.backToConfirm') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <template v-else-if="createdService">
      <BaseCallout
        :tone="bannerTone"
        :title="bannerTitle"
        data-testid="wizard-submit-result"
      >
        <p v-if="createdService.status_reason">{{ createdService.status_reason }}</p>
      </BaseCallout>

      <div class="wiz-result-card">
        <BaseKeyValue :items="resultItems" :columns="2" dense>
          <template #value-status>
            <StatusPill :status="createdService.status || 'pending'" />
          </template>
          <template #value-access>
            <CopyField :value="accessTarget" :label="t('serviceWizard.progressStep.accessUrlLabel')" inline />
          </template>
        </BaseKeyValue>
      </div>

      <div v-if="createdService.nodes?.length" class="wiz-result-card" data-testid="wizard-progress-nodes">
        <h3 class="wiz-result-card__title">{{ t('serviceWizard.progressStep.nodesTitle') }}</h3>
        <div class="wiz-node-list">
          <div v-for="node in createdService.nodes" :key="node.agent_id" class="wiz-node-row">
            <div class="wiz-node-row__info">
              <span class="wiz-node-row__name">{{ node.name || node.agent_id }}</span>
              <span class="wiz-node-row__roles">{{ (node.roles || []).join(' · ') }}</span>
            </div>
            <StatusPill :status="nodePillStatus(node.state)" :label="nodeStateLabel(node.state)" size="sm" />
          </div>
        </div>
      </div>

      <BaseCallout
        v-if="createdService.kind === 'port'"
        tone="info"
        compact
        :title="t('serviceWizard.progressStep.portVerifyTitle')"
        data-testid="wizard-port-verify-tip"
      >
        {{ t('serviceWizard.progressStep.portVerifyBody', { target: accessTarget }) }}
      </BaseCallout>

      <BaseCallout
        v-else-if="isHttpsEntry"
        tone="info"
        compact
        :title="t('serviceWizard.progressStep.certHintTitle')"
        data-testid="wizard-cert-tip"
      >
        {{ t('serviceWizard.progressStep.certHintBody') }}
      </BaseCallout>

      <div class="wiz-result-actions">
        <BaseButton
          variant="primary"
          data-testid="wizard-view-service"
          @click="$emit('view-service', createdService.id)"
        >
          {{ t('serviceWizard.actions.viewService') }}
        </BaseButton>
        <BaseButton variant="secondary" data-testid="wizard-create-another" @click="$emit('create-another')">
          {{ t('serviceWizard.actions.createAnother') }}
        </BaseButton>
        <BaseButton variant="ghost" data-testid="wizard-back-list" @click="$emit('back-to-list')">
          {{ t('serviceWizard.actions.backToList') }}
        </BaseButton>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseButton, BaseCallout, BaseKeyValue, CopyField, StatusPill } from '../../base'
import { serviceEntryLabel } from '../../../api/serviceModel'
import { useI18n } from '../../../i18n'

const props = defineProps({
  submitting: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  result: { type: Object, default: null },
  liveService: { type: Object, default: null }
})

defineEmits(['view-service', 'create-another', 'back-to-list', 'back-to-confirm'])

const { t } = useI18n()

const createdService = computed(() => props.liveService || props.result?.service || null)

const accessTarget = computed(() => serviceEntryLabel(createdService.value || {}))

const isHttpsEntry = computed(() => (
  createdService.value?.kind === 'web' &&
  String(createdService.value?.entry?.frontend_url || '').toLowerCase().startsWith('https://')
))

const bannerTone = computed(() => {
  const status = createdService.value?.status
  if (status === 'active') return 'success'
  if (status === 'blocked' || status === 'degraded') return 'warning'
  if (status === 'failed') return 'danger'
  return 'info'
})

const bannerTitle = computed(() => {
  const status = createdService.value?.status
  if (status === 'active') return t('serviceWizard.progressStep.activeTitle')
  if (status === 'blocked') return t('serviceWizard.progressStep.blockedTitle')
  if (status === 'degraded') return t('serviceWizard.progressStep.degradedTitle')
  if (status === 'failed') return t('serviceWizard.progressStep.failedTitle')
  return t('serviceWizard.progressStep.acceptedTitle')
})

const resultItems = computed(() => {
  const svc = createdService.value
  if (!svc) return []
  const items = [
    { key: 'id', label: t('serviceWizard.progressStep.serviceIdLabel'), value: `#${svc.id}`, mono: true },
    { key: 'status', label: t('serviceWizard.progressStep.statusLabel'), value: svc.status || 'pending' },
    { key: 'access', label: t('serviceWizard.progressStep.accessUrlLabel'), value: accessTarget.value, mono: true }
  ]
  const opId = props.result?.service_operation?.id || props.result?.operation?.id
  if (opId) {
    items.push({
      key: 'operation',
      label: t('serviceWizard.progressStep.operationLabel'),
      value: opId,
      mono: true
    })
  }
  return items
})

function nodePillStatus(state) {
  if (state === 'applied') return 'active'
  if (state === 'blocked') return 'blocked'
  if (state === 'failed') return 'failed'
  if (state === 'offline') return 'offline'
  return 'pending'
}

function nodeStateLabel(state) {
  if (state === 'applied') return t('serviceWizard.progressStep.nodeApplied')
  if (state === 'blocked') return t('serviceWizard.progressStep.nodeBlocked')
  if (state === 'failed') return t('serviceWizard.progressStep.nodeFailed')
  if (state === 'offline') return t('serviceWizard.progressStep.nodeOffline')
  return t('serviceWizard.progressStep.nodePending')
}
</script>

<style scoped>
.wiz-step {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.wiz-result-card {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  min-width: 0;
}

.wiz-result-card__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-node-list {
  display: grid;
  gap: var(--space-2);
}

.wiz-node-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.wiz-node-row__info {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--space-2);
  min-width: 0;
}

.wiz-node-row__name {
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  color: var(--color-text-primary);
}

.wiz-node-row__roles {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
}

.wiz-result-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2-5);
}
</style>
