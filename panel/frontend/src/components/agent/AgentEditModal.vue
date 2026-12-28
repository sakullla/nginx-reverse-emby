<template>
  <BaseModal
    :model-value="Boolean(agent)"
    :title="t('agents.edit.title')"
    :subtitle="agent?.name || agent?.id || ''"
    size="md"
    :show-footer="true"
    :before-close="guardBeforeClose"
    :prevent-close="saving"
    :data-test="`${testidPrefix}-modal`"
    @update:model-value="onModalChange"
    @confirm="confirm"
  >
    <div class="agent-edit" :data-testid="`${testidPrefix}-modal-body`">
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
          @keyup.enter="confirm"
        />
        <FieldError v-if="errors.name" :id="`${ids.name}-error`" :data-testid="`${testidPrefix}-name-error`">
          {{ errors.name }}
        </FieldError>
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
        <span :id="`${ids.download}-hint`" class="agent-edit__hint" role="status">
          {{ downloadHint }}
        </span>
      </div>

      <div v-if="!isLocal" class="agent-edit__field">
        <label class="agent-edit__label" :for="ids.outbound">{{ t('agents.edit.outboundLabel') }}</label>
        <input
          :id="ids.outbound"
          ref="outboundInputRef"
          v-model="outboundProxy"
          class="input-base agent-edit__mono"
          :class="{ 'input-error': Boolean(errors.outbound_proxy_url) }"
          :data-testid="`${testidPrefix}-outbound`"
          :placeholder="t('agents.edit.outboundPlaceholder')"
          :aria-invalid="errors.outbound_proxy_url ? 'true' : undefined"
          :aria-describedby="errors.outbound_proxy_url ? `${ids.outbound}-error` : `${ids.outbound}-hint`"
          @input="errors.outbound_proxy_url = ''"
          @keyup.enter="confirm"
        />
        <FieldError
          v-if="errors.outbound_proxy_url"
          :id="`${ids.outbound}-error`"
          :data-testid="`${testidPrefix}-outbound-error`"
        >
          {{ errors.outbound_proxy_url }}
        </FieldError>
        <span v-else :id="`${ids.outbound}-hint`" class="agent-edit__hint">{{ t('agents.edit.outboundHint') }}</span>
      </div>

      <div v-if="!isLocal" class="agent-edit__field">
        <label class="agent-edit__label" :for="ids.tags">{{ t('agents.edit.tagsLabel') }}</label>
        <div class="agent-edit__tags" :data-testid="`${testidPrefix}-tags`">
          <span v-for="(tag, index) in tags" :key="tag" class="agent-edit__tag">
            {{ tag }}
            <button
              type="button"
              class="agent-edit__tag-remove"
              :aria-label="t('agents.edit.removeTagAria', { tag })"
              @click="removeTag(index)"
            >
              <span class="i-ph-x" aria-hidden="true"></span>
            </button>
          </span>
          <input
            :id="ids.tags"
            v-model="tagInput"
            class="agent-edit__tag-input"
            :data-testid="`${testidPrefix}-tag-input`"
            :placeholder="t('agents.edit.tagsPlaceholder')"
            @keydown.enter.prevent="addTag"
          />
        </div>
      </div>
      <BaseSwitch
        v-if="agent?.version_lock_supported && !isLocal"
        v-model="versionLocked"
        :label="t('agents.edit.lockVersion')"
        :description="versionHint"
        :disabled="saving || (!initialVersion && !initialDigest)"
        :data-testid="`${testidPrefix}-version-lock`"
      />
    </div>

    <template #footer>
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
    :title="confirmTitle"
    :message="confirmMessage"
    :confirm-text="confirmText"
    :cancel-text="cancelText"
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
import { useDirtySnapshot, useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { buildOutboundProxyPayload } from '../../pages/outboundProxyURL.js'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import BaseSwitch from '../base/BaseSwitch.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import FieldError from '../base/FieldError.vue'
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
const tagInput = ref('')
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
  tag_input: tagInput.value,
}))

const {
  confirmOpen,
  confirmTitle,
  confirmMessage,
  confirmText,
  cancelText,
  requestLeave,
  confirmLeave,
  cancelLeave,
  reset: resetGuard,
  guardBeforeClose,
} = useUnsavedGuard({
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
  tagInput.value = ''
  errors.value = { name: '', outbound_proxy_url: '' }
  markClean()
  resetGuard()
}

// Re-seed only when a different node is opened, never on background refreshes.
watch(() => props.agent?.id ?? null, (id) => {
  if (id != null) seed(props.agent)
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

function addTag() {
  const tag = tagInput.value.trim()
  if (tag && !tags.value.includes(tag)) tags.value.push(tag)
  tagInput.value = ''
}

function removeTag(index) {
  tags.value.splice(index, 1)
}

async function confirm() {
  const agent = props.agent
  if (!agent || saving.value) return
  const nextErrors = { name: '', outbound_proxy_url: '' }
  const trimmedName = name.value.trim()
  if (!trimmedName) nextErrors.name = t('agents.edit.nameRequired')

  let proxyPayload = null
  if (!agent.is_local) {
    const formatError = validateOutboundProxyInput(outboundProxy.value, t)
    if (formatError) {
      nextErrors.outbound_proxy_url = formatError
    } else {
      try {
        proxyPayload = buildOutboundProxyPayload(agent.outbound_proxy_url, outboundProxy.value)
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
  if (trimmedName !== agent.name) payload.name = trimmedName
  if (!agent.is_local) {
    if (downloadRelayId.value !== initialRelayId) payload.download_relay_listener_id = downloadRelayId.value
    if (agent.version_lock_supported && versionLocked.value !== Boolean(initialVersion.value)) {
      payload.expected_desired_version = initialVersion.value
      payload.desired_version = versionLocked.value ? `sha256:${initialDigest.value}` : ''
    }
    if (proxyPayload && outboundProxy.value.trim() !== (agent.outbound_proxy_url || '').trim()) Object.assign(payload, proxyPayload)
    addTag()
    const currentTags = Array.isArray(agent.tags) ? agent.tags : []
    if (JSON.stringify(tags.value) !== JSON.stringify(currentTags)) payload.tags = [...tags.value]
  }

  if (Object.keys(payload).length) {
    try {
      await updateAgent.mutateAsync({ agentId: agent.id, payload })
    } catch {
      // The mutation hook reports the error; keep the draft open for a retry.
      return
    }
    emit('saved', payload)
  }
  close()
}
</script>

<style scoped>
.agent-edit {
  display: grid;
  gap: var(--space-4-5);
}

.agent-edit__field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-1-5);
}

.agent-edit__label {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.agent-edit__mono {
  font-family: var(--font-mono);
}

.agent-edit__hint {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.agent-edit__tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-height: var(--control-height-md);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-control);
  background: var(--color-bg-surface);
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.agent-edit__tags:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}

.agent-edit__tag {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  height: 1.5rem;
  padding: 0 var(--space-1) 0 var(--space-2);
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.agent-edit__tag-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.125rem;
  height: 1.125rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-full);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.agent-edit__tag-remove:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.agent-edit__tag-remove:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.agent-edit__tag-input {
  flex: 1;
  min-width: 8rem;
  padding: var(--space-1) 0;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-sm);
}
</style>
