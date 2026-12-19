<template>
  <div class="composer-result" data-testid="wizard-step-progress">
    <div v-if="submitting" class="composer-result__hero" role="status" data-testid="wizard-submitting">
      <span class="composer-result__spinner" aria-hidden="true"></span>
      <div class="composer-result__hero-text">
        <h2 class="composer-result__title">{{ t('serviceWizard.progressStep.submittingTitle') }}</h2>
        <p class="composer-result__desc">{{ t('serviceWizard.progressStep.submittingBody') }}</p>
      </div>
    </div>

    <BaseCallout
      v-else-if="submitError"
      tone="danger"
      live
      :title="t('serviceWizard.progressStep.failedTitle')"
      data-testid="wizard-submit-failed"
    >
      {{ submitError }}
      <template #actions>
        <BaseButton variant="secondary" size="sm" data-testid="wizard-back-to-form" @click="$emit('back-to-confirm')">
          {{ t('serviceWizard.progressStep.backToConfirm') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <template v-else-if="createdService">
      <div class="composer-result__hero" :class="`composer-result__hero--${bannerTone}`" data-testid="wizard-submit-result">
        <span class="composer-result__hero-icon" :class="heroIcon" aria-hidden="true"></span>
        <div class="composer-result__hero-text">
          <h2 class="composer-result__title">{{ bannerTitle }}</h2>
          <p v-if="createdService.status_reason" class="composer-result__desc">{{ createdService.status_reason }}</p>
          <p v-else-if="settling" class="composer-result__desc">{{ t('serviceWizard.progressStep.pollingHint') }}</p>
        </div>
        <StatusPill :status="createdService.status || 'pending'" :label="statusLabel" />
      </div>

      <div class="composer-result__access-card">
        <span class="composer-result__label">{{ t('serviceWizard.progressStep.accessUrlLabel') }}</span>
        <div class="composer-result__access">
          <CopyField :value="accessTarget" :label="t('serviceWizard.progressStep.accessUrlLabel')" inline />
          <a
            v-if="openHref"
            class="composer-result__open"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            data-testid="wizard-open-entry"
          >
            {{ t('serviceCenter.actions.open') }}
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </div>
      </div>

      <div class="composer-result__block" data-testid="wizard-next-steps">
        <h3 class="composer-result__subtitle">{{ t('serviceWizard.progressStep.nextStepsTitle') }}</h3>
        <div v-if="verifyCommand" class="composer-result__verify">
          <span class="composer-result__label">{{ t('serviceWizard.progressStep.verifyCommandLabel') }}</span>
          <CopyField
            :value="verifyCommand"
            :label="t('serviceWizard.progressStep.verifyCommandLabel')"
            mono
            data-testid="wizard-verify-command"
          />
        </div>
        <p
          v-if="createdService.kind === 'port'"
          class="composer-result__tip"
          data-testid="wizard-port-verify-tip"
        >
          <span class="i-ph-shield-check" aria-hidden="true"></span>
          {{ t('serviceWizard.progressStep.portVerifyBody', { target: accessTarget }) }}
        </p>
        <template v-else>
          <p class="composer-result__tip" data-testid="wizard-firewall-tip">
            <span class="i-ph-shield-check" aria-hidden="true"></span>
            {{ t('serviceWizard.progressStep.firewallWebBody') }}
          </p>
          <p v-if="isHttpsEntry" class="composer-result__tip" data-testid="wizard-cert-tip">
            <span class="i-ph-lock-simple" aria-hidden="true"></span>
            {{ t('serviceWizard.progressStep.certHintBody') }}
          </p>
        </template>
      </div>

      <!-- Engineering dispatch details collapsed by default -->
      <div class="composer-result__details">
        <button
          type="button"
          class="composer-result__details-toggle"
          :aria-expanded="detailsOpen ? 'true' : 'false'"
          data-testid="result-details-toggle"
          @click="detailsOpen = !detailsOpen"
        >
          <span>{{ detailsOpen ? t('serviceWizard.workbench.result.detailsHide') : t('serviceWizard.workbench.result.detailsToggle') }}</span>
          <span
            class="composer-result__details-chevron"
            :class="{ 'composer-result__details-chevron--open': detailsOpen }"
            aria-hidden="true"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
              <polyline points="6 9 12 15 18 9" />
            </svg>
          </span>
        </button>

        <div v-show="detailsOpen" class="composer-result__details-body" data-testid="result-details-panel">
          <dl class="composer-result__facts">
            <div class="composer-result__fact">
              <dt>{{ t('serviceWizard.progressStep.serviceIdLabel') }}</dt>
              <dd class="composer-result__mono">#{{ createdService.id }}</dd>
            </div>
            <div v-if="operationId" class="composer-result__fact">
              <dt>{{ t('serviceWizard.progressStep.operationLabel') }}</dt>
              <dd class="composer-result__mono">{{ operationId }}</dd>
            </div>
          </dl>

          <div v-if="createdService.nodes?.length" class="composer-result__block" data-testid="wizard-progress-nodes">
            <h4 class="composer-result__sublabel">{{ t('serviceWizard.progressStep.nodesTitle') }}</h4>
            <ul class="composer-result__nodes">
              <li v-for="node in createdService.nodes" :key="node.agent_id" class="composer-result__node">
                <span class="composer-result__node-name">{{ node.name || node.agent_id }}</span>
                <span class="composer-result__node-roles">{{ (node.roles || []).map(roleLabel).join(' · ') }}</span>
                <StatusPill :status="nodePillStatus(node.state)" :label="nodeStateLabel(node.state)" size="sm" />
              </li>
            </ul>
          </div>
        </div>
      </div>

      <div class="composer-result__actions">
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
        <BaseButton
          v-if="inDrawer"
          variant="ghost"
          data-testid="wizard-done-btn"
          @click="$emit('done')"
        >
          {{ t('serviceWizard.workbench.result.done') }}
        </BaseButton>
        <BaseButton
          v-else
          variant="ghost"
          data-testid="wizard-back-list"
          @click="$emit('back-to-list')"
        >
          {{ t('serviceWizard.actions.backToList') }}
        </BaseButton>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { BaseButton, BaseCallout, CopyField, StatusPill } from '../../base'
import { serviceEntryLabel } from '../../../api/serviceModel'
import { safeHttpHref, serviceConnectivityCommand } from '../list/servicePresenter.js'
import { useI18n } from '../../../i18n'

const props = defineProps({
  submitting: { type: Boolean, default: false },
  submitError: { type: String, default: '' },
  result: { type: Object, default: null },
  liveService: { type: Object, default: null },
  agents: { type: Array, default: () => [] },
  inDrawer: { type: Boolean, default: false }
})

defineEmits(['view-service', 'create-another', 'back-to-list', 'back-to-confirm', 'done'])

const { t } = useI18n()

const createdService = computed(() => props.liveService || props.result?.service || null)
const detailsOpen = ref(false)

watch(
  () => createdService.value?.status,
  (status) => {
    if (status === 'failed' || status === 'blocked') {
      detailsOpen.value = true
    }
  },
  { immediate: true }
)

const accessTarget = computed(() => serviceEntryLabel(createdService.value || {}))
const openHref = computed(() => (createdService.value?.kind === 'web' ? safeHttpHref(createdService.value?.entry?.frontend_url) : ''))
const verifyCommand = computed(() => serviceConnectivityCommand(createdService.value || {}, props.agents))
const operationId = computed(() => props.result?.service_operation?.id || props.result?.operation?.id || '')
const settling = computed(() => ['pending', 'deleting'].includes(createdService.value?.status || 'pending'))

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

const heroIcon = computed(() => {
  if (bannerTone.value === 'success') return 'i-ph-check-circle-fill'
  if (bannerTone.value === 'danger') return 'i-ph-x-circle-fill'
  if (bannerTone.value === 'warning') return 'i-ph-warning-circle-fill'
  return 'i-ph-hourglass-medium'
})

const bannerTitle = computed(() => {
  const status = createdService.value?.status
  if (status === 'active') return t('serviceWizard.progressStep.activeTitle')
  if (status === 'blocked') return t('serviceWizard.progressStep.blockedTitle')
  if (status === 'degraded') return t('serviceWizard.progressStep.degradedTitle')
  if (status === 'failed') return t('serviceWizard.progressStep.failedTitle')
  return t('serviceWizard.progressStep.acceptedTitle')
})

const statusLabel = computed(() => {
  const status = createdService.value?.status || 'pending'
  const key = `serviceCenter.status.${status}`
  const translated = t(key)
  return translated === key ? status : translated
})

function roleLabel(role) {
  const key = `serviceCenter.nodeRoles.${role}`
  const translated = t(key)
  return translated === key ? role : translated
}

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
.composer-result {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.composer-result__hero {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-4);
  border-radius: var(--radius-lg);
  background: var(--color-info-50);
}

.composer-result__hero--success { background: var(--color-success-50); }
.composer-result__hero--warning { background: var(--color-warning-50); }
.composer-result__hero--danger { background: var(--color-danger-50); }

.composer-result__hero-icon {
  flex-shrink: 0;
  width: 2rem;
  height: 2rem;
  color: var(--color-info-text);
}

.composer-result__hero--success .composer-result__hero-icon { color: var(--color-success-text); }
.composer-result__hero--warning .composer-result__hero-icon { color: var(--color-warning-text); }
.composer-result__hero--danger .composer-result__hero-icon { color: var(--color-danger-text); }

.composer-result__hero-text {
  display: grid;
  flex: 1 1 auto;
  gap: 2px;
  min-width: 0;
}

.composer-result__title {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
}

.composer-result__desc {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.composer-result__spinner {
  flex-shrink: 0;
  width: 1.5rem;
  height: 1.5rem;
  border: 2px solid var(--color-border-default);
  border-top-color: var(--color-primary);
  border-radius: var(--radius-full);
  animation: composer-result-spin 0.8s linear infinite;
}

.composer-result__access-card {
  display: grid;
  gap: var(--space-1-5);
  padding: var(--space-3-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.composer-result__facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3) var(--space-4);
  margin: 0;
}

.composer-result__fact {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.composer-result__fact dt,
.composer-result__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.composer-result__fact dd {
  min-width: 0;
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
}

.composer-result__access {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
}

.composer-result__open {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.composer-result__open:hover {
  text-decoration: underline;
}

.composer-result__mono {
  font-family: var(--font-mono);
}

.composer-result__block {
  display: grid;
  gap: var(--space-2-5);
  min-width: 0;
}

.composer-result__subtitle {
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.composer-result__sublabel {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
}

.composer-result__details {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-2-5) var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.composer-result__details-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-secondary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  cursor: pointer;
}

.composer-result__details-toggle:hover {
  color: var(--color-text-primary);
}

.composer-result__details-chevron {
  display: inline-flex;
  transition: transform var(--duration-fast) var(--ease-default);
}

.composer-result__details-chevron--open {
  transform: rotate(180deg);
}

.composer-result__details-body {
  display: grid;
  gap: var(--space-3);
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
}

.composer-result__nodes {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
}

.composer-result__node {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) 0;
}

.composer-result__node + .composer-result__node {
  border-top: 1px solid var(--color-border-subtle);
}

.composer-result__node-name {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.composer-result__node-roles {
  flex: 1 1 auto;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.composer-result__verify {
  display: grid;
  gap: var(--space-1);
}

.composer-result__tip {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.composer-result__tip > span {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
  margin-top: 0.2rem;
  color: var(--color-text-tertiary);
}

.composer-result__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2-5);
}

@keyframes composer-result-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .composer-result__spinner {
    animation: none;
  }
}

@media (max-width: 640px) {
  .composer-result__facts {
    grid-template-columns: minmax(0, 1fr);
  }

  .composer-result__hero {
    flex-wrap: wrap;
  }
}
</style>
