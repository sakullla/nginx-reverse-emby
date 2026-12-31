<template>
  <BaseModal
    :model-value="Boolean(agent)"
    :title="t('agents.edit.title')"
    size="md"
    :show-footer="true"
    :before-close="guardBeforeClose"
    :prevent-close="saving"
    :data-test="`${testidPrefix}-modal`"
    @update:model-value="onModalChange"
    @confirm="confirm"
  >
    <div class="agent-edit" :data-testid="`${testidPrefix}-modal-body`">
      <div v-if="agent" class="agent-edit__identity">
        <AgentPlatformMark :agent="agent" />
        <div class="agent-edit__identity-main">
          <strong>{{ agent.name || agent.id }}</strong>
          <span v-if="platform || version">{{ [platform, version].filter(Boolean).join(' · ') }}</span>
        </div>
        <CopyField v-if="agent.name && agent.name !== agent.id" :value="agent.id" :label="t('agents.edit.nodeId')" inline />
      </div>
      <div class="agent-edit__field">
        <label class="agent-edit__label" :for="ids.name">{{ t('agents.edit.nameLabel') }}</label>
        <input
          :id="ids.name"
          ref="nameInputRef"
          v-model="name"
          class="input-base"
          :class="{ 'input-error': Boolean(errors.name) }"
          :data-testid="`${testidPrefix}-name`"
          :placeholder="t('agents.edit.namePlaceholder')"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? `${ids.name}-error` : undefined"
          @input="errors.name = ''"
          :disabled="saving"
          autocomplete="off"
          @keydown.enter="onEnter"
        />
        <FieldError v-if="errors.name" :id="`${ids.name}-error`" :data-testid="`${testidPrefix}-name-error`">
          {{ errors.name }}
        </FieldError>
      </div>

      <div v-if="!isLocal" class="agent-edit__field">
        <label class="agent-edit__label" :for="ids.tags">{{ t('agents.edit.tagsLabel') }}</label>
        <BaseTagsInput
          :id="ids.tags"
          v-model="tags"
          :key="agent?.id"
          class="agent-edit__tags"
          :disabled="saving"
          :aria-label="t('agents.edit.tagsLabel')"
          :data-testid="`${testidPrefix}-tags`"
          :input-test-id="`${testidPrefix}-tag-input`"
          :placeholder="t('agents.edit.tagsPlaceholder')"
        />
      </div>

      <div v-if="!isLocal" class="agent-edit__section-title">
        <span class="i-ph-plugs-connected" aria-hidden="true"></span>
        {{ t('agents.edit.connections') }}
      </div>
      <div v-if="agent && !isLocal" class="agent-edit__field">
        <label class="agent-edit__label" :for="ids.download">{{ t('agents.edit.downloadLabel') }}</label>
        <RelayListenerPicker
          :id="ids.download"
          :key="agent.id"
          v-model="downloadRelayId"
          kind="agent_download_relay"
          :download-for-agent="agent.id"
          :empty-value="0"
          :clearable="downloadRelayId > 0"
          :aria-label="t('agents.edit.downloadLabel')"
          :aria-describedby="`${ids.download}-hint`"
          :search-placeholder="t('agents.edit.downloadSearch')"
          :data-testid="`${testidPrefix}-download-relay`"
          :disabled="saving"
        />
        <FieldHint :id="`${ids.download}-hint`" :text="downloadHint" :show="downloadRelayId > 0" role="status" />
      </div>

      <div v-if="!isLocal" class="agent-edit__field">
        <label class="agent-edit__label" :for="ids.outbound">{{ t('agents.edit.outboundLabel') }}</label>
        <div class="agent-edit__proxy">
          <input
            :id="ids.outbound"
            ref="outboundInputRef"
            v-model="outboundProxy"
            class="input-base agent-edit__mono"
            :class="{ 'input-error': Boolean(errors.outbound_proxy_url) }"
            :type="privateProxy && !proxyVisible ? 'password' : 'text'"
            :disabled="saving"
            :data-testid="`${testidPrefix}-outbound`"
            :placeholder="t('agents.edit.outboundPlaceholder')"
            :aria-invalid="errors.outbound_proxy_url ? 'true' : undefined"
            :aria-describedby="errors.outbound_proxy_url ? `${ids.outbound}-hint ${ids.outbound}-error` : `${ids.outbound}-hint`"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            dir="ltr"
            @input="errors.outbound_proxy_url = ''"
            @keydown.enter="onEnter"
          />
          <button
            v-if="privateProxy"
            type="button"
            :aria-label="t(proxyVisible ? 'agents.edit.hideProxy' : 'agents.edit.showProxy')"
            :aria-controls="ids.outbound"
            :data-testid="`${testidPrefix}-show-proxy`"
            :disabled="saving"
            @click="proxyVisible = !proxyVisible"
          >
            <span :class="proxyVisible ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
          </button>
        </div>
        <FieldError
          v-if="errors.outbound_proxy_url"
          :id="`${ids.outbound}-error`"
          :data-testid="`${testidPrefix}-outbound-error`"
        >
          {{ errors.outbound_proxy_url }}
        </FieldError>
        <FieldHint :id="`${ids.outbound}-hint`" :text="t('agents.edit.outboundHint')" />
      </div>

      <BaseSwitch
        v-if="agent?.version_lock_supported && !isLocal"
        v-model="versionLocked"
        :label="t('agents.edit.lockVersion')"
        :description="versionHint"
        class="agent-edit__lock"
        :class="{ 'is-warning': unlocking || (initialVersion && agent.package_sync_status === 'unavailable') }"
        :disabled="saving || (!initialVersion && !initialDigest)"
        :data-testid="`${testidPrefix}-version-lock`"
      />
    </div>

    <template #footer>
      <span v-if="isDirty && !saving" class="agent-edit__dirty">{{ t('agents.edit.changed') }}</span>
      <BaseButton
        variant="secondary"
        :data-testid="`${testidPrefix}-cancel`"
        :disabled="saving"
        @click="requestClose"
      >
        {{ t('agents.edit.cancel') }}
      </BaseButton>
      <BaseButton
        variant="primary"
        :data-testid="`${testidPrefix}-save`"
        :loading="saving"
        :disabled="saving"
        @click="confirm"
      >
        {{ saving ? t('agents.edit.saving') : t(unlocking ? 'agents.edit.unlockSave' : 'agents.edit.save') }}
      </BaseButton>
    </template>
  </BaseModal>

  <ConfirmDialog
    v-model="confirmOpen"
    :title="t('agents.edit.discardTitle')"
    :message="t('agents.edit.discardBody')"
    :confirm-text="t('agents.detail.traffic.discard')"
    :cancel-text="t('agents.detail.traffic.keepEditing')"
    tone="warning"
    :data-test="`${testidPrefix}-unsaved-confirm`"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<script setup>
// Shared node edit modal used by the nodes list
// and node detail pages. The modal is open while `agent` is set; it closes by
// emitting `close`. Dirty drafts are guarded by the unsaved-changes dialog.
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from '../../i18n/index.js'
import { useUpdateAgent } from '../../hooks/useAgents'
import { useDirtySnapshot } from '../../composables/useUnsavedGuard'
import { usePageDraftGuard } from '../../composables/usePageDraftGuard'
import { useOptionalRouter } from '../../composables/useOptionalRouter'
import AgentPlatformMark from './AgentPlatformMark.vue'
import { agentPlatform, agentVersionLabel } from './agentPresentation'
import BaseTagsInput from '../base/BaseTagsInput.vue'
import CopyField from '../base/CopyField.vue'
import { buildOutboundProxyPayload } from '../../pages/outboundProxyURL.js'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
import FieldHint from '../base/FieldHint.vue'
import RelayListenerPicker from '../pickers/RelayListenerPicker.vue'
import { validateOutboundProxyInput } from './agentEdit.js'
import { packageDigest } from './agentUpgrade.js'

const props = defineProps({
  agent: { type: Object, default: null },
  // Prefix for data-testid / data-test hooks (e.g. 'agents-edit', 'detail-edit').
  testidPrefix: { type: String, default: 'agent-edit' },
})

const emit = defineEmits(['close', 'saved'])

const { t } = useI18n()
const updateAgent = useUpdateAgent()
const uid = useId()
const ids = {
  name: `${props.testidPrefix}-name-${uid}`,
  download: `${props.testidPrefix}-download-${uid}`,
  outbound: `${props.testidPrefix}-outbound-${uid}`,
  tags: `${props.testidPrefix}-tags-${uid}`,
}

const name = ref('')
const downloadRelayId = ref(0)
let initialRelayId = 0
const outboundProxy = ref('')
const tags = ref([])
const proxyVisible = ref(false)
const privateProxy = computed(() => /:\/\/[^/?#]*@/.test(outboundProxy.value))
const platform = computed(() => props.agent ? agentPlatform(props.agent) : '')
const version = computed(() => props.agent ? agentVersionLabel(props.agent, t) : '')
let originalName = ''
let originalProxy = ''
let originalTags = []
const errors = ref({ name: '', outbound_proxy_url: '' })
const nameInputRef = ref(null)
const outboundInputRef = ref(null)
const initialVersion = ref('')
const initialDigest = ref('')
const versionLocked = ref(false)
const unlocking = computed(() => Boolean(initialVersion.value) && !versionLocked.value)
const versionHint = computed(() => {
  if (unlocking.value) return t('agents.edit.unlockHint')
  if (initialVersion.value && props.agent?.package_sync_status === 'unavailable') {
    const version = initialVersion.value.startsWith('sha256:') ? initialVersion.value.slice(7, 15) : initialVersion.value
    return t('agents.edit.unavailableVersion', { version })
  }
  if (initialVersion.value && !initialVersion.value.startsWith('sha256:')) {
    return t('agents.edit.namedVersion', { version: initialVersion.value })
  }
  const digest = initialVersion.value ? packageDigest(initialVersion.value.slice(7)) : initialDigest.value
  if (!digest) return t('agents.edit.missingDigest')
  return t(versionLocked.value ? 'agents.edit.lockedHint' : 'agents.edit.followHint', { id: digest.slice(0, 8) })
})

const isLocal = computed(() => Boolean(props.agent?.is_local))
const downloadHint = computed(() => {
  if (!downloadRelayId.value) return t('agents.edit.downloadHint')
  return props.agent?.capabilities?.includes('panel_download_relay_v1')
    ? t('agents.edit.downloadActive') : t('agents.edit.downloadUpgrade')
})
const saving = computed(() => Boolean(updateAgent.isPending?.value))

const { isDirty, markClean } = useDirtySnapshot(() => ({
  name: name.value,
  versionLocked: versionLocked.value,
  download_relay_listener_id: downloadRelayId.value,
  outbound_proxy_url: outboundProxy.value,
  tags: [...tags.value],
}))

const {
  confirmOpen,
  requestLeave,
  confirmLeave,
  cancelLeave,
  reset: resetGuard,
  guardBeforeClose,
} = usePageDraftGuard({
  router: useOptionalRouter(),
  saving,
  keepsDraft: (to, from) => to.path === from.path,
  isDirty: () => Boolean(props.agent) && isDirty.value,
})

function seed(agent) {
  name.value = agent?.name || ''
  initialVersion.value = agent?.version_lock_supported && !agent.is_local ? String(agent.desired_version || '').trim() : ''
  initialDigest.value = packageDigest(agent?.runtime_package_sha256)
  versionLocked.value = Boolean(initialVersion.value)
  initialRelayId = agent?.is_local ? 0 : Number(agent?.download_relay_listener_id) || 0
  downloadRelayId.value = initialRelayId
  outboundProxy.value = agent && !agent.is_local ? agent.outbound_proxy_url || '' : ''
  tags.value = agent && !agent.is_local && Array.isArray(agent.tags) ? [...agent.tags] : []
  originalName = name.value
  originalTags = [...tags.value]
  originalProxy = outboundProxy.value
  proxyVisible.value = false
  errors.value = { name: '', outbound_proxy_url: '' }
  markClean()
  resetGuard()
}

// Re-seed only when a different node is opened, never on background refreshes.
watch(() => props.agent?.id ?? null, (id) => {
  seed(id == null ? null : props.agent)
}, { immediate: true })

function close() {
  resetGuard()
  errors.value = { name: '', outbound_proxy_url: '' }
  emit('close')
}

function onModalChange(open) {
  if (!open) close()
}

async function requestClose() {
  if (saving.value) return
  if (await requestLeave()) close()
}

function onEnter(event) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  confirm()
}

async function confirm() {
  const agent = props.agent
  if (!agent || saving.value) return
  const nextErrors = { name: '', outbound_proxy_url: '' }
  const trimmedName = name.value.trim()
  if (!trimmedName) nextErrors.name = t('agents.edit.nameRequired')

  let proxyPayload = null
  if (!agent.is_local && outboundProxy.value.trim() !== originalProxy.trim()) {
    const formatError = validateOutboundProxyInput(outboundProxy.value, t)
    if (formatError) {
      nextErrors.outbound_proxy_url = formatError
    } else {
      try {
        proxyPayload = buildOutboundProxyPayload(originalProxy, outboundProxy.value)
      } catch {
        nextErrors.outbound_proxy_url = t('agents.edit.outboundRedacted')
      }
    }
  }

  errors.value = nextErrors
  if (nextErrors.name || nextErrors.outbound_proxy_url) {
    nextTick(() => {
      if (nextErrors.name) nameInputRef.value?.focus?.()
      else outboundInputRef.value?.focus?.()
    })
    return
  }

  const payload = {}
  if (trimmedName !== originalName.trim()) payload.name = trimmedName
  if (!agent.is_local) {
    if (downloadRelayId.value !== initialRelayId) payload.download_relay_listener_id = downloadRelayId.value
    if (agent.version_lock_supported && versionLocked.value !== Boolean(initialVersion.value)) {
      payload.expected_desired_version = initialVersion.value
      payload.desired_version = versionLocked.value ? `sha256:${initialDigest.value}` : ''
    }
    if (proxyPayload) Object.assign(payload, proxyPayload)
    if (JSON.stringify(tags.value) !== JSON.stringify(originalTags)) payload.tags = [...tags.value]
  }

  if (Object.keys(payload).length) {
    try {
      await updateAgent.mutateAsync({ agentId: agent.id, payload })
    } catch {
      // The mutation hook reports the error; keep the draft open for a retry.
      return
    }
    if (props.agent?.id !== agent.id) return
    emit('saved', payload)
  }
  close()
}
</script>

<style scoped>
.agent-edit {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-4);
  overflow-wrap: break-word;
  word-break: normal;
}
.agent-edit__identity {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  font-size: var(--text-sm);
}
.agent-edit__identity-main {
  display: grid;
  min-width: 0;
  gap: 2px;
  line-height: 1.35;
  flex: 1;
}
.agent-edit__identity-main strong { font-weight: var(--font-semibold); }
.agent-edit__identity-main span {
  color: var(--color-text-secondary);
  font: var(--text-xs)/1.5 var(--font-mono);
}
.agent-edit__identity :deep(.copy-field) { max-width: 45%; }
.agent-edit__identity :deep(.copy-field__value) { color: var(--color-text-secondary); }
.agent-edit__section-title {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-4);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  line-height: 1.4;
}
.agent-edit__section-title span { color: var(--color-primary); font-size: var(--text-lg); }
.agent-edit__field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-1-5);
}
.agent-edit__label {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}
.agent-edit__field :deep(.input-base),
.agent-edit__field :deep(.base-tags),
.agent-edit__field :deep(.resource-picker__trigger) {
  min-height: 2.625rem;
  background: var(--color-bg-surface);
}
.agent-edit__mono { font-family: var(--font-mono); font-size: var(--text-sm); }
.agent-edit__proxy { position: relative; }
.agent-edit__proxy input { width: 100%; }
.agent-edit__proxy input:has(+ button) { padding-inline-end: 2.875rem; }
.agent-edit__proxy button {
  position: absolute;
  inset: 2px 2px 2px auto;
  display: grid;
  place-items: center;
  width: 2.375rem;
  color: var(--color-text-secondary);
  border: 0;
  border-radius: var(--radius-control);
  background: transparent;
  font-size: var(--text-lg);
  cursor: pointer;
}
.agent-edit__proxy button:hover { color: var(--color-primary); background: var(--color-bg-hover); }
.agent-edit__lock {
  justify-content: space-between;
  flex-direction: row-reverse;
  align-items: center;
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}
.agent-edit__lock.is-warning { background: var(--color-warning-soft); }
.agent-edit__lock.is-warning :deep(.base-switch__description) { color: var(--color-warning-text); }
.agent-edit__dirty {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-right: auto;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.agent-edit__dirty::before {
  content: '';
  width: 0.4375rem;
  height: 0.4375rem;
  background: var(--color-warning-mark);
  border-radius: var(--radius-full);
}
@media (max-width: 640px) {
  .agent-edit__dirty { display: none; }
  .agent-edit { gap: var(--space-3); }
  .agent-edit__field .input-base { font-size: 1rem; }
}
</style>
