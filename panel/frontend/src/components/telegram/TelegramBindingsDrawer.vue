<template>
  <BaseDrawer
    :model-value="Boolean(bot)"
    :title="t('telegramCenter.bindings.drawerTitle')"
    :subtitle="bot ? t('telegramCenter.bindings.drawerSubtitle', { name: bot.name }) : ''"
    size="lg"
    data-testid="telegram-bindings-drawer"
    @update:model-value="handleOpenUpdate"
  >
    <div v-if="bot" class="tg-bindings">
      <BaseCallout
        v-if="feedback"
        :tone="feedback.ok ? 'success' : 'danger'"
        compact
        live
        dismissible
        data-testid="telegram-bindings-feedback"
        @dismiss="feedback = null"
      >
        {{ feedback.message }}
      </BaseCallout>

      <!-- Section 1: One-Click Pairing Wizard -->
      <section class="tg-bindings__section" data-testid="telegram-pairing-section">
        <div class="tg-bindings__section-head">
          <div>
            <h4 class="tg-bindings__title">{{ t('telegramCenter.bindings.pairingTitle') }}</h4>
            <p class="tg-bindings__desc">{{ t('telegramCenter.bindings.pairingDesc') }}</p>
          </div>
          <div class="tg-bindings__head-actions">
            <BaseButton
              variant="ghost"
              size="sm"
              :loading="loading"
              data-testid="telegram-bindings-refresh-btn"
              @click="loadAll"
            >
              <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
              <span>{{ t('telegramCenter.bindings.refreshBtn') }}</span>
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              :loading="generatingCode"
              data-testid="telegram-generate-pairing-btn"
              @click="handleGenerateCode"
            >
              <span class="i-ph-key" aria-hidden="true"></span>
              <span>{{ generatingCode ? t('telegramCenter.bindings.generatingCodeBtn') : t('telegramCenter.bindings.generateCodeBtn') }}</span>
            </BaseButton>
          </div>
        </div>

        <!-- Active pending codes -->
        <div class="tg-pairing-box">
          <span class="tg-pairing-box__label">{{ t('telegramCenter.bindings.activeCodesTitle') }}</span>
          <div v-if="pendingCodes.length" class="tg-pairing-list">
            <div
              v-for="item in pendingCodes"
              :key="item.code"
              class="tg-pairing-code-card"
              data-testid="telegram-pairing-code-item"
            >
              <div class="tg-pairing-code-card__meta">
                <BaseBadge tone="primary" size="sm">{{ item.code }}</BaseBadge>
                <span class="tg-pairing-code-card__expiry">
                  {{ t('telegramCenter.bindings.codeExpiresAt', { time: formatTelegramDateTime(item.expires_at, locale) }) }}
                </span>
              </div>
              <CopyField
                :value="item.bind_command || `/bind ${item.code}`"
                :label="t('telegramCenter.bindings.bindCommandLabel')"
              />
            </div>
          </div>
          <p v-else class="tg-bindings__muted">{{ t('telegramCenter.bindings.noActiveCodes') }}</p>
        </div>

        <!-- Claimed requests waiting for approval -->
        <div class="tg-pairing-box" data-testid="telegram-claimed-pairings">
          <div class="tg-pairing-box__head">
            <span class="tg-pairing-box__label">{{ t('telegramCenter.bindings.pendingTitle') }}</span>
            <BaseBadge v-if="claimedCodes.length" tone="warning" size="sm">
              {{ claimedCodes.length }}
            </BaseBadge>
          </div>

          <div v-if="claimedCodes.length" class="tg-claimed-list">
            <article
              v-for="item in claimedCodes"
              :key="item.code"
              class="tg-claimed-card"
              data-testid="telegram-claimed-card"
              :data-code="item.code"
            >
              <div class="tg-claimed-card__header">
                <div class="tg-claimed-card__identity">
                  <strong class="tg-claimed-card__title">
                    {{ item.claimed_chat_title || item.claimed_username || item.claimed_chat_id }}
                  </strong>
                  <BaseBadge tone="neutral" size="sm">
                    {{ chatTypeLabel(item.claimed_chat_type) }}
                  </BaseBadge>
                </div>
                <span class="tg-claimed-card__sub">
                  {{
                    t('telegramCenter.bindings.pendingClaimedBy', {
                      user: item.claimed_username ? `@${item.claimed_username} (${item.claimed_user_id || '-'})` : (item.claimed_user_id || '-'),
                      chatId: item.claimed_chat_id || '-'
                    })
                  }}
                </span>
              </div>

              <div class="tg-claimed-card__controls">
                <BaseField :label="t('telegramCenter.bindings.pendingRoleLabel')">
                  <BaseSelect
                    :model-value="approvalDraftFor(item.code).role"
                    :options="roleOptions"
                    size="sm"
                    data-testid="telegram-approve-role-select"
                    @update:model-value="updateApprovalDraft(item.code, 'role', $event)"
                  />
                </BaseField>

                <BaseField
                  v-if="item.claimed_chat_type !== 'private'"
                  :label="t('telegramCenter.bindings.pendingAllowedUsersLabel')"
                  optional
                >
                  <BaseInput
                    :model-value="approvalDraftFor(item.code).allowed_user_ids_text"
                    size="sm"
                    mono
                    :placeholder="t('telegramCenter.bindings.pendingAllowedUsersPlaceholder')"
                    data-testid="telegram-approve-allowed-users"
                    @update:model-value="updateApprovalDraft(item.code, 'allowed_user_ids_text', $event)"
                  />
                </BaseField>
              </div>

              <div v-if="resourceGroups.length" class="tg-group-chips-field">
                <span class="tg-group-chips-field__label">{{ t('telegramCenter.bindings.pendingGroupsLabel') }}</span>
                <div class="tg-group-chips">
                  <label v-for="grp in resourceGroups" :key="grp.id" class="tg-group-chip">
                    <input
                      type="checkbox"
                      :checked="approvalDraftFor(item.code).resource_groups.includes(grp.id)"
                      @change="toggleApprovalGroup(item.code, grp.id)"
                    />
                    <span>{{ grp.name || grp.id }}</span>
                  </label>
                </div>
                <span class="tg-group-chips-field__hint">{{ t('telegramCenter.bindings.pendingGroupsHint') }}</span>
              </div>

              <div class="tg-claimed-card__actions">
                <BaseButton
                  variant="primary"
                  size="sm"
                  :loading="actingCode === item.code && actingKind === 'approve'"
                  :disabled="actingCode === item.code"
                  data-testid="telegram-approve-pairing-btn"
                  @click="handleApprove(item)"
                >
                  <span class="i-ph-check" aria-hidden="true"></span>
                  <span>{{ actingCode === item.code && actingKind === 'approve' ? t('telegramCenter.bindings.approvingBtn') : t('telegramCenter.bindings.approveBtn') }}</span>
                </BaseButton>
                <BaseButton
                  variant="ghost"
                  size="sm"
                  :loading="actingCode === item.code && actingKind === 'reject'"
                  :disabled="actingCode === item.code"
                  data-testid="telegram-reject-pairing-btn"
                  @click="handleReject(item)"
                >
                  <span class="i-ph-x" aria-hidden="true"></span>
                  <span>{{ actingCode === item.code && actingKind === 'reject' ? t('telegramCenter.bindings.rejectingBtn') : t('telegramCenter.bindings.rejectBtn') }}</span>
                </BaseButton>
              </div>
            </article>
          </div>
          <p v-else class="tg-bindings__muted">{{ t('telegramCenter.bindings.pendingEmpty') }}</p>
        </div>
      </section>

      <!-- Section 2: Authorized Chat Whitelist -->
      <section class="tg-bindings__section" data-testid="telegram-whitelist-section">
        <div class="tg-bindings__section-head">
          <div>
            <h4 class="tg-bindings__title">{{ t('telegramCenter.bindings.whitelistTitle') }}</h4>
            <p class="tg-bindings__desc">{{ t('telegramCenter.bindings.whitelistDesc') }}</p>
          </div>
          <BaseButton
            variant="secondary"
            size="sm"
            data-testid="telegram-manual-binding-toggle"
            @click="toggleManualForm"
          >
            <span :class="showManualForm ? 'i-ph-x' : 'i-ph-plus'" aria-hidden="true"></span>
            <span>{{ showManualForm ? t('telegramCenter.bindings.manualCancelBtn') : t('telegramCenter.bindings.manualAddBtn') }}</span>
          </BaseButton>
        </div>

        <!-- Manual Create / Edit Form -->
        <form
          v-if="showManualForm"
          class="tg-manual-form"
          data-testid="telegram-manual-binding-form"
          @submit.prevent="submitManualBinding"
        >
          <h5 class="tg-manual-form__title">
            {{ editingBinding ? t('telegramCenter.bindings.manualFormEditTitle') : t('telegramCenter.bindings.manualFormCreateTitle') }}
          </h5>

          <div class="tg-manual-form__grid">
            <BaseField :label="t('telegramCenter.bindings.chatIdLabel')" required>
              <BaseInput
                v-model="manualForm.chat_id"
                mono
                required
                :placeholder="t('telegramCenter.bindings.chatIdPlaceholder')"
                data-testid="telegram-binding-chat-id-input"
              />
            </BaseField>

            <BaseField :label="t('telegramCenter.bindings.chatTypeLabel')">
              <BaseSelect
                v-model="manualForm.chat_type"
                :options="chatTypeOptions"
                data-testid="telegram-binding-chat-type-select"
              />
            </BaseField>

            <BaseField :label="t('telegramCenter.bindings.chatTitleLabel')" optional>
              <BaseInput
                v-model="manualForm.chat_title"
                :placeholder="t('telegramCenter.bindings.chatTitlePlaceholder')"
                data-testid="telegram-binding-title-input"
              />
            </BaseField>

            <BaseField :label="t('telegramCenter.bindings.roleLabel')">
              <BaseSelect
                v-model="manualForm.role"
                :options="roleOptions"
                data-testid="telegram-binding-role-select"
              />
            </BaseField>
          </div>

          <BaseCallout tone="info" compact>
            {{ manualForm.role === 'operator' ? t('telegramCenter.bindings.roles.operatorDesc') : t('telegramCenter.bindings.roles.readonlyDesc') }}
          </BaseCallout>

          <BaseField
            v-if="manualForm.chat_type !== 'private'"
            :label="t('telegramCenter.bindings.allowedUsersLabel')"
            optional
          >
            <BaseInput
              v-model="manualForm.allowed_user_ids_text"
              mono
              :placeholder="t('telegramCenter.bindings.allowedUsersPlaceholder')"
              data-testid="telegram-binding-allowed-users-input"
            />
          </BaseField>

          <div v-if="resourceGroups.length" class="tg-group-chips-field">
            <span class="tg-group-chips-field__label">{{ t('telegramCenter.bindings.resourceGroupsLabel') }}</span>
            <div class="tg-group-chips">
              <label v-for="grp in resourceGroups" :key="grp.id" class="tg-group-chip">
                <input
                  v-model="manualForm.resource_groups"
                  type="checkbox"
                  :value="grp.id"
                />
                <span>{{ grp.name || grp.id }}</span>
              </label>
            </div>
            <span class="tg-group-chips-field__hint">{{ t('telegramCenter.bindings.pendingGroupsHint') }}</span>
          </div>

          <div class="tg-manual-form__bottom">
            <BaseSwitch
              v-model="manualForm.enabled"
              size="sm"
              :label="t('telegramCenter.bindings.bindingEnabledLabel')"
              data-testid="telegram-binding-enabled-switch"
            />
            <div class="tg-manual-form__actions">
              <BaseButton type="button" variant="ghost" size="sm" @click="closeManualForm">
                {{ t('common.cancel') }}
              </BaseButton>
              <BaseButton
                type="submit"
                variant="primary"
                size="sm"
                :loading="savingBinding"
                data-testid="telegram-binding-save-btn"
              >
                {{ savingBinding ? t('telegramCenter.bindings.savingBindingBtn') : t('telegramCenter.bindings.saveBindingBtn') }}
              </BaseButton>
            </div>
          </div>
        </form>

        <SkeletonList v-if="loading && !bindings.length" :count="2" />
        <div v-else-if="bindings.length" class="tg-whitelist-list">
          <article
            v-for="item in bindings"
            :key="item.id"
            class="tg-binding-row"
            :class="{ 'tg-binding-row--disabled': !item.enabled }"
            data-testid="telegram-binding-row"
            :data-binding-id="item.id"
          >
            <div class="tg-binding-row__main">
              <div class="tg-binding-row__head">
                <strong class="tg-binding-row__title">{{ item.chat_title || item.chat_id }}</strong>
                <BaseBadge tone="neutral" size="sm">{{ chatTypeLabel(item.chat_type) }}</BaseBadge>
                <BaseBadge :tone="item.role === 'operator' ? 'warning' : 'primary'" size="sm">
                  {{ item.role === 'operator' ? t('telegramCenter.bindings.roles.operator') : t('telegramCenter.bindings.roles.readonly') }}
                </BaseBadge>
                <BaseBadge :tone="item.enabled ? 'success' : 'neutral'" dot size="sm">
                  {{ item.enabled ? t('common.enabled') : t('common.disabled') }}
                </BaseBadge>
              </div>
              <div class="tg-binding-row__meta">
                <code>{{ item.chat_id }}</code>
                <span v-if="item.resource_groups?.length" class="tg-binding-row__groups">
                  {{ item.resource_groups.join(', ') }}
                </span>
                <span v-else class="tg-binding-row__groups">
                  {{ t('telegramCenter.bindings.allGroupsBadge') }}
                </span>
                <span v-if="item.allowed_user_ids?.length">
                  · {{ t('telegramCenter.bindings.allowedUsersCount', { count: item.allowed_user_ids.length }) }}
                </span>
              </div>
            </div>

            <div class="tg-binding-row__actions">
              <BaseButton
                variant="ghost"
                size="sm"
                data-testid="telegram-binding-edit-btn"
                @click="startEditBinding(item)"
              >
                <span class="i-ph-pencil-simple" aria-hidden="true"></span>
                <span>{{ t('telegramCenter.bindings.editBtn') }}</span>
              </BaseButton>
              <BaseButton
                variant="ghost"
                size="sm"
                class="tg-binding-row__delete"
                data-testid="telegram-binding-delete-btn"
                @click="deletingBinding = item"
              >
                <span class="i-ph-trash" aria-hidden="true"></span>
                <span>{{ t('telegramCenter.bindings.deleteBtn') }}</span>
              </BaseButton>
            </div>
          </article>
        </div>
        <EmptyState v-else :title="t('telegramCenter.bindings.whitelistEmpty')" description="" compact />
      </section>
    </div>

    <ConfirmDialog
      :model-value="Boolean(deletingBinding)"
      :title="t('telegramCenter.bindings.deleteConfirmTitle')"
      :message="t('telegramCenter.bindings.deleteConfirmMessage')"
      :confirm-text="t('telegramCenter.bindings.deleteConfirmBtn')"
      tone="danger"
      :loading="deletingInFlight"
      data-test="telegram-binding-delete-confirm"
      @confirm="executeDeleteBinding"
      @cancel="deletingBinding = null"
    />
  </BaseDrawer>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import {
  approveTelegramPairingCode,
  createTelegramBinding,
  createTelegramPairingCode,
  deleteTelegramBinding,
  fetchTelegramBindings,
  fetchTelegramPairingCodes,
  rejectTelegramPairingCode,
  updateTelegramBinding
} from '../../api/telegram'
import { fetchResourceGroups } from '../../api/access'
import {
  BaseBadge,
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSelect,
  BaseSwitch,
  ConfirmDialog,
  CopyField,
  EmptyState,
  SkeletonList
} from '../base'
import { useI18n } from '../../i18n'
import {
  buildBindingPayload,
  createBindingFormState,
  formatTelegramDateTime,
  parseUserIdList
} from './telegramModel'

const props = defineProps({
  bot: { type: Object, default: null }
})

const emit = defineEmits(['close', 'changed'])

const { locale, t } = useI18n()

const loading = ref(false)
const bindings = ref([])
const pairingCodes = ref([])
const resourceGroups = ref([])
const feedback = ref(null)
const generatingCode = ref(false)
const actingCode = ref('')
const actingKind = ref('')
const approvalDrafts = reactive({})

const showManualForm = ref(false)
const editingBinding = ref(null)
const savingBinding = ref(false)
const manualForm = reactive(createBindingFormState(null))

const deletingBinding = ref(null)
const deletingInFlight = ref(false)

const pendingCodes = computed(() => pairingCodes.value.filter((item) => item.status === 'pending'))
const claimedCodes = computed(() => pairingCodes.value.filter((item) => item.status === 'claimed'))

const roleOptions = computed(() => [
  { value: 'readonly', label: t('telegramCenter.bindings.roles.readonly') },
  { value: 'operator', label: t('telegramCenter.bindings.roles.operator') }
])

const chatTypeOptions = computed(() => [
  { value: 'private', label: t('telegramCenter.bindings.chatTypes.private') },
  { value: 'group', label: t('telegramCenter.bindings.chatTypes.group') },
  { value: 'supergroup', label: t('telegramCenter.bindings.chatTypes.supergroup') }
])

function chatTypeLabel(type) {
  const key = `telegramCenter.bindings.chatTypes.${type || 'private'}`
  const translated = t(key)
  return translated !== key ? translated : (type || 'private')
}

function approvalDraftFor(code) {
  if (!approvalDrafts[code]) {
    approvalDrafts[code] = {
      role: 'readonly',
      resource_groups: [],
      allowed_user_ids_text: ''
    }
  }
  return approvalDrafts[code]
}

function updateApprovalDraft(code, field, value) {
  const draft = approvalDraftFor(code)
  draft[field] = value
}

function toggleApprovalGroup(code, groupId) {
  const draft = approvalDraftFor(code)
  if (draft.resource_groups.includes(groupId)) {
    draft.resource_groups = draft.resource_groups.filter((g) => g !== groupId)
  } else {
    draft.resource_groups = [...draft.resource_groups, groupId]
  }
}

async function loadResourceGroupList() {
  try {
    const groups = await fetchResourceGroups()
    resourceGroups.value = Array.isArray(groups) ? groups : []
  } catch {
    resourceGroups.value = []
  }
}

async function loadAll() {
  if (!props.bot?.id) return
  loading.value = true
  try {
    const [bindingList, codeList] = await Promise.all([
      fetchTelegramBindings(props.bot.id),
      fetchTelegramPairingCodes(props.bot.id)
    ])
    bindings.value = bindingList
    pairingCodes.value = codeList
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    loading.value = false
  }
}

watch(
  () => props.bot?.id,
  (botId) => {
    feedback.value = null
    showManualForm.value = false
    editingBinding.value = null
    deletingBinding.value = null
    if (botId) {
      loadAll()
      loadResourceGroupList()
    } else {
      bindings.value = []
      pairingCodes.value = []
    }
  },
  { immediate: true }
)

function handleOpenUpdate(open) {
  if (!open) emit('close')
}

async function handleGenerateCode() {
  if (!props.bot?.id || generatingCode.value) return
  generatingCode.value = true
  feedback.value = null
  try {
    const code = await createTelegramPairingCode(props.bot.id)
    feedback.value = {
      ok: true,
      message: t('telegramCenter.bindings.feedbackCodeCreated', {
        cmd: code?.bind_command || `/bind ${code?.code || ''}`
      })
    }
    await loadAll()
    emit('changed')
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    generatingCode.value = false
  }
}

async function handleApprove(item) {
  if (!props.bot?.id || actingCode.value) return
  const draft = approvalDraftFor(item.code)
  actingCode.value = item.code
  actingKind.value = 'approve'
  feedback.value = null
  try {
    const payload = {
      role: draft.role || 'readonly',
      resource_groups: [...(draft.resource_groups || [])],
      allowed_user_ids: parseUserIdList(draft.allowed_user_ids_text),
      chat_title: item.claimed_chat_title || item.claimed_username || ''
    }
    await approveTelegramPairingCode(props.bot.id, item.code, payload)
    feedback.value = {
      ok: true,
      message: t('telegramCenter.bindings.feedbackApproved', {
        target: item.claimed_chat_title || item.claimed_username || item.claimed_chat_id
      })
    }
    await loadAll()
    emit('changed')
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    actingCode.value = ''
    actingKind.value = ''
  }
}

async function handleReject(item) {
  if (!props.bot?.id || actingCode.value) return
  actingCode.value = item.code
  actingKind.value = 'reject'
  feedback.value = null
  try {
    await rejectTelegramPairingCode(props.bot.id, item.code)
    feedback.value = { ok: true, message: t('telegramCenter.bindings.feedbackRejected') }
    await loadAll()
    emit('changed')
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    actingCode.value = ''
    actingKind.value = ''
  }
}

function toggleManualForm() {
  if (showManualForm.value) {
    closeManualForm()
  } else {
    editingBinding.value = null
    Object.assign(manualForm, createBindingFormState(null))
    showManualForm.value = true
  }
}

function closeManualForm() {
  showManualForm.value = false
  editingBinding.value = null
}

function startEditBinding(item) {
  editingBinding.value = item
  Object.assign(manualForm, createBindingFormState(item))
  showManualForm.value = true
}

async function submitManualBinding() {
  if (!props.bot?.id || savingBinding.value) return
  const { error, payload } = buildBindingPayload(manualForm, { t })
  if (error) {
    feedback.value = { ok: false, message: error }
    return
  }
  savingBinding.value = true
  feedback.value = null
  try {
    if (editingBinding.value) {
      await updateTelegramBinding(props.bot.id, editingBinding.value.id, payload)
    } else {
      await createTelegramBinding(props.bot.id, payload)
    }
    feedback.value = { ok: true, message: t('telegramCenter.bindings.feedbackSaved') }
    closeManualForm()
    await loadAll()
    emit('changed')
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    savingBinding.value = false
  }
}

async function executeDeleteBinding() {
  if (!props.bot?.id || !deletingBinding.value || deletingInFlight.value) return
  deletingInFlight.value = true
  feedback.value = null
  try {
    await deleteTelegramBinding(props.bot.id, deletingBinding.value.id)
    deletingBinding.value = null
    feedback.value = { ok: true, message: t('telegramCenter.bindings.feedbackDeleted') }
    await loadAll()
    emit('changed')
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    deletingInFlight.value = false
  }
}
</script>

<style scoped>
.tg-bindings {
  display: grid;
  gap: var(--space-5);
}

.tg-bindings__section {
  display: grid;
  gap: var(--space-3);
  padding-bottom: var(--space-5);
  border-bottom: 1px solid var(--color-border-subtle);
}

.tg-bindings__section:last-of-type {
  padding-bottom: 0;
  border-bottom: 0;
}

.tg-bindings__section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.tg-bindings__head-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.tg-bindings__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.tg-bindings__desc {
  margin: var(--space-1) 0 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.tg-bindings__muted {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-pairing-box {
  display: grid;
  gap: var(--space-2-5);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
}

.tg-pairing-box__head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.tg-pairing-box__label {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-secondary);
}

.tg-pairing-list,
.tg-claimed-list,
.tg-whitelist-list {
  display: grid;
  gap: var(--space-2-5);
}

.tg-pairing-code-card {
  display: grid;
  gap: var(--space-2);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
}

.tg-pairing-code-card__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.tg-pairing-code-card__expiry {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-claimed-card {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-warning-border);
}

.tg-claimed-card__header {
  display: grid;
  gap: var(--space-1);
}

.tg-claimed-card__identity {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.tg-claimed-card__title {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.tg-claimed-card__sub {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-claimed-card__controls,
.tg-manual-form__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
}

.tg-claimed-card__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.tg-group-chips-field {
  display: grid;
  gap: var(--space-1-5);
}

.tg-group-chips-field__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}

.tg-group-chips-field__hint {
  font-size: 0.72rem;
  color: var(--color-text-tertiary);
}

.tg-group-chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.tg-group-chip {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  padding: var(--space-1) var(--space-2-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  background: var(--color-bg-surface);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  cursor: pointer;
}

.tg-manual-form {
  display: grid;
  gap: var(--space-3);
  padding: var(--space-3-5);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-default);
}

.tg-manual-form__title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.tg-manual-form__bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  flex-wrap: wrap;
}

.tg-manual-form__actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.tg-binding-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-3);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  flex-wrap: wrap;
}

.tg-binding-row--disabled {
  opacity: 0.72;
  background: var(--color-bg-subtle);
}

.tg-binding-row__main {
  display: grid;
  gap: var(--space-1);
  min-width: 0;
  flex: 1;
}

.tg-binding-row__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.tg-binding-row__title {
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.tg-binding-row__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-binding-row__meta code {
  font-family: var(--font-mono);
  color: var(--color-text-secondary);
}

.tg-binding-row__actions {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.tg-binding-row__delete {
  color: var(--color-danger-text);
}

@media (max-width: 640px) {
  .tg-claimed-card__controls,
  .tg-manual-form__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
