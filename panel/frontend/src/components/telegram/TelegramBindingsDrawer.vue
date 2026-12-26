<template>
  <BaseDrawer
    :model-value="Boolean(bot)"
    :title="t('telegramCenter.bindings.drawerTitle')"
    :subtitle="bot ? t('telegramCenter.bindings.drawerSubtitle', { name: bot.name }) : ''"
    size="md"
    :prevent-close="mutating"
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

      <section class="tg-bindings__section" data-testid="telegram-pairing-section">
        <div class="tg-bindings__section-head">
          <h3 class="tg-bindings__title">
            {{ claimedCodes.length ? t('telegramCenter.bindings.pendingTitle') + ' · ' + claimedCodes.length : t('telegramCenter.bindings.pairingTitle') }}
          </h3>
          <div class="tg-bindings__head-actions">
            <BaseButton
              variant="ghost"
              size="sm"
              :loading="loading"
              :aria-label="t('telegramCenter.bindings.refreshBtn')"
              :title="t('telegramCenter.bindings.refreshBtn')"
              data-testid="telegram-bindings-refresh-btn"
              :disabled="mutating"
              @click="loadAll()"
            >
              <span v-if="!loading" class="i-ph-arrows-clockwise" aria-hidden="true"></span>
            </BaseButton>
            <BaseButton
              variant="primary"
              size="sm"
              :loading="generatingCode"
              :disabled="mutating || loading || atLimit || Boolean(loadError)"
              data-testid="telegram-generate-pairing-btn"
              @click="handleGenerateCode"
            >
              <span class="i-ph-key" aria-hidden="true"></span>
              <span>{{ generatingCode ? t('telegramCenter.bindings.generatingCodeBtn') : t('telegramCenter.bindings.generateCodeBtn') }}</span>
            </BaseButton>
          </div>
        </div>

        <p v-if="loadError" class="tg-bindings__error" role="alert" data-testid="telegram-bindings-error">
          {{ loadError }}
          <BaseButton size="sm" variant="ghost" :disabled="mutating || loading" @click="loadAll()">{{ t('common.retry') }}</BaseButton>
        </p>
        <p v-else-if="atLimit" class="tg-bindings__muted">{{ t('telegramCenter.bindings.codeLimit') }}</p>
        <p v-else-if="!claimedCodes.length && !pendingCodes.length && !loading" class="tg-bindings__desc">
          {{ t('telegramCenter.bindings.pairingDesc') }}
        </p>
        <p v-if="expired" class="tg-bindings__muted" role="status">{{ t('telegramCenter.bindings.expired') }}</p>
        <div v-if="claimedCodes.length" class="tg-pairing-box" data-testid="telegram-claimed-pairings">
          <div class="tg-claimed-list">
            <article
              v-for="item in claimedCodes"
              :key="claimKey(item)"
              class="tg-claimed-card"
              data-testid="telegram-claimed-card"
            >
              <div class="tg-claimed-card__header">
                <div class="tg-claimed-card__identity">
                  <strong class="tg-claimed-card__title">
                    {{ item.claimed_chat_title || item.claimed_username || item.claimed_chat_id }}
                  </strong>
                  <span class="tg-bindings__muted">
                    {{ chatTypeLabel(item.claimed_chat_type) }}
                  </span>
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

              <BaseCallout v-if="!validOperators([item.claimed_user_id || ''])" tone="warning" compact>
                {{ t('telegramCenter.bindings.missingClaimant') }}
              </BaseCallout>
              <TelegramPermissions
                v-else
                v-model:role="approvalDrafts[item.code].role"
                v-model:users="approvalDrafts[item.code].allowed_user_ids"
                v-model:pending="approvalDrafts[item.code].pending"
                :group="item.claimed_chat_type !== 'private'"
                :claimant="item.claimed_user_id"
                test-prefix="telegram-approve"
              />
              <div class="tg-claimed-card__actions">
                <BaseButton
                  variant="primary"
                  size="sm"
                  :loading="actingCode === item.code && actingKind === 'approve'"
                  :disabled="mutating || loading || Boolean(loadError) || !canApprove(item)"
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
                  :disabled="mutating || loading || Boolean(loadError)"
                  data-testid="telegram-reject-pairing-btn"
                  @click="handleReject(item)"
                >
                  <span class="i-ph-x" aria-hidden="true"></span>
                  <span>{{ actingCode === item.code && actingKind === 'reject' ? t('telegramCenter.bindings.rejectingBtn') : t('telegramCenter.bindings.rejectBtn') }}</span>
                </BaseButton>
              </div>
            </article>
          </div>
        </div>
        <div v-if="pendingCodes.length" ref="codeList" class="tg-pairing-box">
          <p class="tg-bindings__desc">{{ t('telegramCenter.bindings.pairingDesc') }}</p>
          <div class="tg-pairing-list">
            <div
              v-for="item in pendingCodes"
              :key="item.code"
              class="tg-pairing-code-card"
              data-testid="telegram-pairing-code-item"
            >
              <div class="tg-pairing-code-card__meta">
                <span class="tg-pairing-code-card__expiry">
                  {{ t('telegramCenter.bindings.codeExpiresAt', { time: formatTelegramDateTime(item.expires_at, locale) }) }}
                </span>
              </div>
              <CopyField
                :value="item.bind_command || `/bind ${item.code}`"
                :label="t('telegramCenter.bindings.bindCommandLabel')"
                @error="feedback = { ok: false, message: t('telegramCenter.bindings.copyFailed') }"
              />
            </div>
          </div>
        </div>
      </section>

      <section class="tg-bindings__section" data-testid="telegram-whitelist-section">
        <div class="tg-bindings__section-head">
          <h3 class="tg-bindings__title">{{ t('telegramCenter.bindings.whitelistTitle') }}</h3>
          <BaseButton
            variant="ghost"
            size="sm"
            :aria-expanded="showManualForm"
            data-testid="telegram-manual-binding-toggle"
            :disabled="mutating"
            @click="toggleManualForm"
          >
            <span :class="showManualForm ? 'i-ph-x' : 'i-ph-plus'" aria-hidden="true"></span>
            <span>{{ showManualForm ? t('telegramCenter.bindings.manualCancelBtn') : t('telegramCenter.bindings.manualAddBtn') }}</span>
          </BaseButton>
        </div>

        <form
          v-if="showManualForm"
          ref="manualFormEl"
          class="tg-manual-form"
          novalidate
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
                :disabled="Boolean(editingBinding)"
                @update:model-value="suggestChatType"
                mono
                required
                :placeholder="t('telegramCenter.bindings.chatIdPlaceholder')"
                data-testid="telegram-binding-chat-id-input"
              />
            </BaseField>

            <BaseField :label="t('telegramCenter.bindings.chatTypeLabel')">
              <BaseSelect
                v-model="manualForm.chat_type"
                :disabled="Boolean(editingBinding)"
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

          </div>

          <TelegramPermissions
            :key="editingBinding?.id || 'manual'"
            v-model:role="manualForm.role"
            v-model:users="manualForm.allowed_user_ids"
            v-model:pending="manualForm.pending"
            :group="manualForm.chat_type !== 'private'"
            test-prefix="telegram-binding"
          />

          <p v-if="manualError" class="tg-bindings__error" role="alert">{{ manualError }}</p>
          <div class="tg-manual-form__bottom">
            <BaseSwitch
              v-model="manualForm.enabled"
              size="sm"
              :label="t('telegramCenter.bindings.bindingEnabledLabel')"
              data-testid="telegram-binding-enabled-switch"
            />
            <div class="tg-manual-form__actions">
              <BaseButton type="button" variant="ghost" size="sm" :disabled="mutating" @click="closeManualForm">
                {{ t('common.cancel') }}
              </BaseButton>
              <BaseButton
                type="submit"
                variant="primary"
                size="sm"
                :loading="savingBinding"
                :disabled="mutating || manualForm.pending"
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
                <span class="tg-bindings__muted" :class="{ 'tg-binding-row__operator': item.role === 'operator' }">
                  {{ t(item.role === 'operator' ? 'telegramCenter.bindings.roles.operator' : 'telegramCenter.bindings.roles.readonly') }}
                </span>
                <span v-if="!item.enabled" class="tg-bindings__muted">{{ t('common.disabled') }}</span>
              </div>
              <div class="tg-binding-row__meta">
                <span>{{ chatTypeLabel(item.chat_type) }}</span>
                <code v-if="item.chat_title">{{ item.chat_id }}</code>
                <span v-if="item.chat_type !== 'private' && item.role === 'operator'">
                  {{ t('telegramCenter.bindings.allowedUsersCount', { count: item.allowed_user_ids?.length || 0 }) }}
                </span>
              </div>
            </div>

            <div class="tg-binding-row__actions">
              <BaseButton
                variant="ghost"
                size="sm"
                data-testid="telegram-binding-edit-btn"
                :disabled="mutating"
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
                :disabled="mutating"
                @click="openDelete(item)"
              >
                <span class="i-ph-trash" aria-hidden="true"></span>
                <span>{{ t('telegramCenter.bindings.deleteBtn') }}</span>
              </BaseButton>
            </div>
          </article>
        </div>
        <p v-else-if="!showManualForm && !loadError" class="tg-bindings__muted">{{ t('telegramCenter.bindings.whitelistEmpty') }}</p>
      </section>
    </div>

    <ConfirmDialog
      :error="deleteError"
      :model-value="Boolean(deletingBinding)"
      :title="t('telegramCenter.bindings.deleteConfirmTitle')"
      :message="t('telegramCenter.bindings.deleteConfirmMessage', { name: deletingBinding?.chat_title || deletingBinding?.chat_id })"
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
import { computed, nextTick, reactive, ref, watch } from 'vue'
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
import TelegramPermissions from './TelegramPermissions.vue'
import {
  BaseButton,
  BaseCallout,
  BaseDrawer,
  BaseField,
  BaseInput,
  BaseSelect,
  BaseSwitch,
  ConfirmDialog,
  CopyField,
  SkeletonList
} from '../base'
import { useI18n } from '../../i18n'
import {
  buildBindingPayload,
  createBindingFormState,
  formatTelegramDateTime,
  validOperators
} from './telegramModel'

const props = defineProps({
  bot: { type: Object, default: null }
})

const emit = defineEmits(['close', 'changed'])

const { locale, t } = useI18n()

const loading = ref(false)
const bindings = ref([])
const pairingCodes = ref([])
const feedback = ref(null)
const generatingCode = ref(false)
const actingCode = ref('')
const actingKind = ref('')
const approvalDrafts = reactive(Object.create(null))
const expired = ref(false)
const loadError = ref('')
const manualError = ref('')
const deleteError = ref('')
const manualFormEl = ref(null)
const codeList = ref(null)
const atLimit = computed(() => pairingCodes.value.length >= 5)

const showManualForm = ref(false)
const editingBinding = ref(null)
const savingBinding = ref(false)
const manualForm = reactive(createBindingFormState(null))

const deletingBinding = ref(null)
const deletingInFlight = ref(false)

const pendingCodes = computed(() => pairingCodes.value.filter((item) => item.status === 'pending'))
const claimedCodes = computed(() => pairingCodes.value.filter((item) => item.status === 'claimed'))

const mutating = computed(() => Boolean(generatingCode.value || actingCode.value || savingBinding.value || deletingInFlight.value))

function suggestChatType(value) {
  const id = value.trim()
  manualForm.chat_type = id.startsWith('-100') ? 'supergroup' : id.startsWith('-') ? 'group' : 'private'
}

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

function canApprove(item) {
  const draft = approvalDrafts[item.code]
  return draft && !draft.pending && validOperators([item.claimed_user_id || '']) &&
    (draft.role !== 'operator' || item.claimed_chat_type === 'private' || validOperators(draft.allowed_user_ids))
}

function claimKey(item) {
  return JSON.stringify([item.code, item.claimed_chat_id, item.claimed_chat_type, item.claimed_user_id])
}

function updateCodes(list) {
  const previous = [...pendingCodes.value, ...claimedCodes.value]
  const active = list.filter((item) => ['pending', 'claimed'].includes(item.status) && Date.parse(item.expires_at) > Date.now())
  expired.value ||= previous.some((old) => Date.parse(old.expires_at) <= Date.now() ||
    list.some((item) => item.code === old.code && item.status === 'expired'))
  for (const code of Object.keys(approvalDrafts)) {
    const claim = active.find(item => item.code === code && item.status === 'claimed')
    if (!claim || approvalDrafts[code].identity !== claimKey(claim)) delete approvalDrafts[code]
  }
  for (const item of active) {
    if (item.status !== 'claimed') continue
    approvalDrafts[item.code] ||= {
      identity: claimKey(item),
      role: 'readonly',
      allowed_user_ids: item.claimed_user_id ? [item.claimed_user_id] : [],
      pending: false
    }
  }
  pairingCodes.value = active
}

let sequence = 0
let polling = false

async function loadAll(background = false) {
  const botId = props.bot?.id
  if (!botId) return
  const request = ++sequence
  if (background) polling = true
  else loading.value = true
  try {
    const [bindingList, codeList] = await Promise.all([
      background ? bindings.value : fetchTelegramBindings(botId),
      fetchTelegramPairingCodes(botId)
    ])
    if (request !== sequence) return
    loadError.value = ''
    bindings.value = bindingList
    const previous = claimedCodes.value.length
    updateCodes(codeList)
    if (background && previous !== claimedCodes.value.length) emit('changed')
  } catch (err) {
    if (request === sequence) loadError.value = err?.message || t('telegramCenter.feedback.actionFailed')
  } finally {
    if (background) polling = false
    else if (request === sequence) loading.value = false
  }
}

watch(
  () => props.bot?.id,
  (botId, _, onCleanup) => {
    feedback.value = null
    expired.value = false
    manualError.value = ''
    loadError.value = ''
    deleteError.value = ''
    showManualForm.value = false
    editingBinding.value = null
    deletingBinding.value = null
    bindings.value = []
    pairingCodes.value = []
    for (const code of Object.keys(approvalDrafts)) delete approvalDrafts[code]
    if (!botId) return
    loadAll()
    const timer = setInterval(() => {
      if (!pairingCodes.value.length || mutating.value || loading.value) return
      const previousClaimCount = claimedCodes.value.length
      updateCodes(pairingCodes.value)
      if (previousClaimCount !== claimedCodes.value.length) emit('changed')
      if (!polling && !document.hidden && pairingCodes.value.length) loadAll(true)
    }, 3000)
    onCleanup(() => {
      sequence++
      clearInterval(timer)
    })
  },
  { immediate: true }
)

function handleOpenUpdate(open) {
  if (!open && !mutating.value) emit('close')
}

async function handleGenerateCode() {
  if (!props.bot?.id || mutating.value || loading.value || loadError.value || atLimit.value) return
  generatingCode.value = true
  feedback.value = null
  try {
    const code = await createTelegramPairingCode(props.bot.id)
    expired.value = false
    if (code?.code) updateCodes([code, ...pairingCodes.value.filter((item) => item.code !== code.code)])
    await loadAll()
    await nextTick()
    codeList.value?.scrollIntoView?.({ block: 'nearest' })
    emit('changed')
  } catch (err) {
    feedback.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    generatingCode.value = false
  }
}

async function handleApprove(item) {
  if (!props.bot?.id || mutating.value || loading.value || loadError.value || !canApprove(item)) return
  if (Date.parse(item.expires_at) <= Date.now()) {
    updateCodes(pairingCodes.value)
    return
  }
  const draft = approvalDrafts[item.code]
  actingCode.value = item.code
  actingKind.value = 'approve'
  feedback.value = null
  try {
    const payload = {
      role: draft.role || 'readonly',
      ...(draft.role === 'operator' && item.claimed_chat_type !== 'private' ? { allowed_user_ids: [...draft.allowed_user_ids] } : {}),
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
  if (!props.bot?.id || mutating.value || loading.value || loadError.value) return
  if (Date.parse(item.expires_at) <= Date.now()) {
    updateCodes(pairingCodes.value)
    return
  }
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

function focusManualForm() {
  manualError.value = ''
  nextTick(() => {
    manualFormEl.value?.scrollIntoView?.({ block: 'nearest' })
    manualFormEl.value?.querySelector('input:not(:disabled)')?.focus({ preventScroll: true })
  })
}

function toggleManualForm() {
  if (showManualForm.value) {
    closeManualForm()
  } else {
    editingBinding.value = null
    Object.assign(manualForm, createBindingFormState(null))
    showManualForm.value = true
    focusManualForm()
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
  focusManualForm()
}

async function submitManualBinding() {
  if (!props.bot?.id || mutating.value || manualForm.pending) return
  const { error, payload } = buildBindingPayload(manualForm, { t })
  if (error) {
    manualError.value = error
    if (error === t('telegramCenter.bindings.chatIdRequired')) manualFormEl.value?.querySelector('input')?.focus()
    return
  }
  manualError.value = ''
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
    manualError.value = err?.message || t('telegramCenter.feedback.actionFailed')
  } finally {
    savingBinding.value = false
  }
}

function openDelete(item) {
  deleteError.value = ''
  deletingBinding.value = item
}

async function executeDeleteBinding() {
  if (!props.bot?.id || !deletingBinding.value || mutating.value) return
  deleteError.value = ''
  deletingInFlight.value = true
  feedback.value = null
  try {
    await deleteTelegramBinding(props.bot.id, deletingBinding.value.id)
    deletingBinding.value = null
    feedback.value = { ok: true, message: t('telegramCenter.bindings.feedbackDeleted') }
    await loadAll()
    emit('changed')
  } catch (err) {
    deleteError.value = err?.message || t('telegramCenter.feedback.actionFailed')
  } finally {
    deletingInFlight.value = false
  }
}
</script>

<style scoped>
.tg-bindings,
.tg-bindings__section,
.tg-claimed-card,
.tg-pairing-box,
.tg-pairing-list,
.tg-claimed-list,
.tg-manual-form,
.tg-pairing-code-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  min-width: 0;
}

.tg-bindings {
  gap: var(--space-5);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
  line-height: 1.55;
}

.tg-bindings__section + .tg-bindings__section,
.tg-claimed-card + .tg-claimed-card,
.tg-binding-row + .tg-binding-row {
  border-top: 1px solid var(--color-border-subtle);
  padding-top: var(--space-4);
}

.tg-bindings__section-head,
.tg-bindings__head-actions,
.tg-claimed-card__identity,
.tg-claimed-card__actions,
.tg-manual-form__bottom,
.tg-manual-form__actions,
.tg-binding-row,
.tg-binding-row__head,
.tg-binding-row__meta,
.tg-binding-row__actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.tg-bindings__section-head,
.tg-manual-form__bottom,
.tg-binding-row { justify-content: space-between; }
.tg-bindings__head-actions { gap: var(--space-1); }
.tg-bindings__title,
.tg-manual-form__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
}

.tg-claimed-card__title,
.tg-binding-row__title { font-weight: var(--font-semibold); }

.tg-bindings__desc,
.tg-bindings__muted,
.tg-claimed-card__sub,
.tg-pairing-code-card__expiry,
.tg-binding-row__meta {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  line-height: 1.65;
}

.tg-claimed-card__sub,
.tg-binding-row__meta { display: flex; margin-top: var(--space-1); }
.tg-bindings__error,
.tg-binding-row__delete { margin: 0; color: var(--color-danger-text); }
.tg-binding-row__operator { color: var(--color-warning-text); }
.tg-pairing-box { gap: var(--space-2); }
.tg-pairing-code-card { gap: var(--space-1); }
.tg-manual-form__grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 0.8fr);
  gap: var(--space-3);
}

.tg-manual-form__grid > :last-child { grid-column: 1 / -1; }
.tg-binding-row { padding-bottom: var(--space-4); }
.tg-binding-row:last-child { padding-bottom: 0; }
.tg-binding-row__main { min-width: 0; flex: 1 1 12rem; }
.tg-binding-row__actions { gap: 0; }
.tg-binding-row--disabled .tg-binding-row__title { color: var(--color-text-secondary); }

@media (max-width: 460px) {
  .tg-manual-form__grid { grid-template-columns: minmax(0, 1fr); }
  .tg-bindings__title { font-size: var(--text-sm); }
  .tg-bindings__section-head { gap: var(--space-1); }
}
</style>
