<template>
  <BaseDrawer
    :model-value="Boolean(bot)"
    :title="t('telegramCenter.bindings.drawerTitle')"
    :subtitle="claimedCodes.length && !showManualForm ? t('telegramCenter.bindings.drawerSubtitle', { name: bot?.name }) : bot?.name"
    size="md"
    mobile-full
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

      <section v-show="!showManualForm" class="tg-bindings__section" data-testid="telegram-pairing-section">
        <div class="tg-bindings__section-head">
          <h3 class="tg-bindings__title">
            {{ claimedCodes.length ? t('telegramCenter.bindings.pendingTitle', { count: claimedCodes.length }) : t('telegramCenter.bindings.pairingTitle') }}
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
              <span v-if="!loading" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
            </BaseButton>
            <BaseButton
              :variant="pairingCodes.length ? 'ghost' : 'primary'"
              size="sm"
              :loading="generatingCode"
              :disabled="mutating || loading || atLimit || Boolean(loadError)"
              data-testid="telegram-generate-pairing-btn"
              @click="handleGenerateCode"
            >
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
        <div v-if="claimedCodes.length" class="tg-claimed-list" data-testid="telegram-claimed-pairings">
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
            <BaseCallout
              v-else-if="bindingByChat.has(item.claimed_chat_id)"
              tone="warning"
              compact
              data-testid="telegram-replace-access"
            >
              {{ t('telegramCenter.bindings.replaceAccess') }}
            </BaseCallout>
            <TelegramPermissions
              v-if="validOperators([item.claimed_user_id || ''])"
              v-model:role="approvalDrafts[item.code].role"
              v-model:users="approvalDrafts[item.code].allowed_user_ids"
              v-model:pending="approvalDrafts[item.code].pending"
              :group="item.claimed_chat_type !== 'private'"
              :claimant="item.claimed_user_id"
              test-prefix="telegram-approve"
            />
            <div class="tg-claimed-card__actions">
              <time :datetime="item.expires_at" class="tg-pairing-code-card__expiry">
                <span class="i-ph-timer" aria-hidden="true"></span>
                {{ expiryLabel(item) }}
              </time>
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
        <div v-if="pendingCodes.length" ref="codeList" class="tg-pairing-box">
          <p class="tg-bindings__desc">
            {{ t('telegramCenter.bindings.sendCommand') }}
            <a v-if="chatUrl" class="tg-direct-chat" :href="chatUrl" target="_blank" rel="noopener noreferrer" data-testid="telegram-open-pairing-chat">
              @{{ bot.bot_username }} <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </a>
          </p>
          <div class="tg-pairing-list">
            <div
              v-for="(item, index) in pendingCodes"
              :key="item.code"
              class="tg-pairing-code-card"
              data-testid="telegram-pairing-code-item"
            >
              <CommandSnippet
                sensitive
                prompt=""
                :command="item.bind_command || '/bind ' + item.code"
                :label="t('telegramCenter.bindings.bindCommandLabel') + (pendingCodes.length > 1 ? ' ' + (index + 1) : '')"
                :privacy-hint="t('telegramCenter.bindings.sendPrivate')"
                :before-copy="() => canCopyCode(item)"
              />
              <time :datetime="item.expires_at" class="tg-pairing-code-card__expiry">
                <span class="i-ph-timer" aria-hidden="true"></span>
                {{ expiryLabel(item) }}
              </time>
            </div>
          </div>
        </div>
      </section>

      <section class="tg-bindings__section" :class="{ 'tg-bindings__section--split': !showManualForm }" data-testid="telegram-whitelist-section">
        <div class="tg-bindings__section-head">
          <h3 class="tg-bindings__title">
            {{ bindingTitle }}
            <span v-if="!showManualForm && bindings.length" class="tg-bindings__count">
              {{ visibleBindings.length }}<template v-if="visibleBindings.length !== bindings.length"> / {{ bindings.length }}</template>
            </span>
          </h3>
          <BaseButton
            v-if="!showManualForm"
            variant="ghost"
            size="sm"
            data-testid="telegram-manual-binding-toggle"
            :disabled="mutating"
            @click="addBinding"
          >
            <span class="i-ph-plus" aria-hidden="true"></span>
            {{ t('telegramCenter.bindings.manualAddBtn') }}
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
          <div v-if="editingBinding" class="tg-binding-row__meta">
            {{ chatTypeLabel(manualForm.chat_type) }}
            <CopyField :value="manualForm.chat_id" :label="t('telegramCenter.bindings.chatIdLabel')" inline />
          </div>
          <div v-else class="tg-manual-form__grid">
            <BaseField v-slot="{ id, invalid, describedBy }" :label="t('telegramCenter.bindings.chatIdLabel')" required>
              <BaseInput
                :id="id"
                :invalid="invalid"
                :aria-describedby="describedBy"
                v-model="manualForm.chat_id"
                @update:model-value="suggestChatType"
                mono
                required
                :placeholder="t('telegramCenter.bindings.chatIdPlaceholder')"
                data-testid="telegram-binding-chat-id-input"
              />
            </BaseField>

            <BaseField v-slot="{ id, invalid, describedBy }" :label="t('telegramCenter.bindings.chatTypeLabel')">
              <BaseSelect
                :id="id"
                :invalid="invalid"
                :aria-describedby="describedBy"
                v-model="manualForm.chat_type"
                :options="chatTypeOptions"
                data-testid="telegram-binding-chat-type-select"
              />
            </BaseField>
          </div>

          <div v-if="existingChat" role="status" class="tg-manual-form__duplicate" data-testid="telegram-binding-existing">
            {{ t('telegramCenter.bindings.duplicate', { name: existingChat.chat_title || existingChat.chat_id }) }}
            <BaseButton type="button" variant="ghost" size="sm" @click="startEditBinding(existingChat)">
              {{ t('telegramCenter.bindings.manualFormEditTitle') }}
            </BaseButton>
          </div>
          <BaseField v-else v-slot="{ id, invalid, describedBy }" :label="t('telegramCenter.bindings.chatTitleLabel')" optional>
            <BaseInput
              :id="id"
              :invalid="invalid"
              :aria-describedby="describedBy"
              v-model="manualForm.chat_title"
              :placeholder="t('telegramCenter.bindings.chatTitlePlaceholder')"
              data-testid="telegram-binding-title-input"
            />
          </BaseField>

          <TelegramPermissions
            v-if="!existingChat"
            :key="editingBinding?.id || manualForm.chat_id"
            v-model:role="manualForm.role"
            v-model:users="manualForm.allowed_user_ids"
            v-model:pending="manualForm.pending"
            :group="manualForm.chat_type !== 'private'"
            test-prefix="telegram-binding"
          />

          <p v-if="manualError" class="tg-bindings__error" role="alert">{{ manualError }}</p>
          <div class="tg-manual-form__bottom">
            <BaseSwitch
              v-if="!existingChat"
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
                v-if="!existingChat"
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

        <SkeletonList v-else-if="loading && !bindings.length" :count="2" />
        <div v-else-if="bindings.length" class="tg-whitelist-list">
          <div v-if="bindings.length > 5 || bindingSearch || operatorsOnly" class="tg-binding-tools">
            <BaseInput
              v-model="bindingSearch"
              size="sm"
              input-type="search"
              :placeholder="t('telegramCenter.bindings.search')"
              :aria-label="t('telegramCenter.bindings.search')"
              data-testid="telegram-binding-search"
            />
            <label>
              <input v-model="operatorsOnly" type="checkbox" data-testid="telegram-binding-operators" />
              {{ t('telegramCenter.bindings.operatorsOnly') }}
            </label>
          </div>
          <p v-if="!visibleBindings.length" class="tg-bindings__muted" role="status">
            {{ t('telegramCenter.bindings.searchEmpty') }}
            <BaseButton variant="ghost" size="sm" @click="resetBindingSearch">{{ t('telegramCenter.audit.resetBtn') }}</BaseButton>
          </p>
          <article
            v-for="item in visibleBindings"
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
                  {{ accessLabel(item) }}
                </span>
                <span v-if="!item.enabled" class="tg-bindings__muted">{{ t('common.disabled') }}</span>
              </div>
              <div class="tg-binding-row__meta">
                <span>{{ chatTypeLabel(item.chat_type) }}</span>
                <CopyField v-if="item.chat_title" :value="item.chat_id" :label="t('telegramCenter.bindings.chatIdLabel')" inline />
              </div>
            </div>

            <div class="tg-binding-row__actions">
              <BaseButton
                variant="ghost"
                size="sm"
                :aria-label="t('telegramCenter.bindings.editBtn') + ' · ' + (item.chat_title || item.chat_id)"
                :title="t('telegramCenter.bindings.editBtn')"
                data-testid="telegram-binding-edit-btn"
                :disabled="mutating"
                @click="startEditBinding(item)"
              >
                <span class="i-ph-pencil-simple" aria-hidden="true"></span>
              </BaseButton>
              <BaseButton
                variant="ghost"
                size="sm"
                class="tg-binding-row__delete"
                :aria-label="t('telegramCenter.bindings.deleteBtn') + ' · ' + (item.chat_title || item.chat_id)"
                :title="t('telegramCenter.bindings.deleteBtn')"
                data-testid="telegram-binding-delete-btn"
                :disabled="mutating"
                @click="openDelete(item)"
              >
                <span class="i-ph-trash" aria-hidden="true"></span>
              </BaseButton>
            </div>
          </article>
        </div>
        <p v-else-if="!loadError" class="tg-bindings__muted">{{ t('telegramCenter.bindings.whitelistEmpty') }}</p>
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
  CommandSnippet,
  ConfirmDialog,
  CopyField,
  SkeletonList
} from '../base'
import { useI18n } from '../../i18n'
import { panelTimeZone } from '../../utils/panelDateTime'
import {
  botChatUrl,
  buildBindingPayload,
  createBindingFormState,
  formatTelegramDateTime,
  telegramDiagnostic,
  validOperators
} from './telegramModel'

const props = defineProps({
  bot: { type: Object, default: null }
})

const emit = defineEmits(['close', 'changed'])

const { t } = useI18n()
const chatUrl = computed(() => botChatUrl(props.bot?.bot_username))

const loading = ref(false)
const bindings = ref([])
const bindingSearch = ref('')
const operatorsOnly = ref(false)
const visibleBindings = computed(() => {
  const term = bindingSearch.value.trim().toLowerCase()
  return bindings.value.filter(item =>
    (!operatorsOnly.value || item.role === 'operator') &&
    (!term || [item.chat_title, item.chat_id].some(value => String(value || '').toLowerCase().includes(term)))
  )
})

function resetBindingSearch() {
  bindingSearch.value = ''
  operatorsOnly.value = false
}

const bindingByChat = computed(() => new Map(bindings.value.map(binding => [binding.chat_id, binding])))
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
const bindingTitle = computed(() => {
  if (editingBinding.value) return t('telegramCenter.bindings.manualFormEditTitle')
  if (showManualForm.value) return t('telegramCenter.bindings.manualFormCreateTitle')
  return t('telegramCenter.bindings.whitelistTitle')
})
const savingBinding = ref(false)
const manualForm = reactive(createBindingFormState(null))
const existingChat = computed(() => !editingBinding.value && bindingByChat.value.get(manualForm.chat_id.trim()))

const deletingBinding = ref(null)
const deletingInFlight = ref(false)

const pendingCodes = computed(() => pairingCodes.value.filter((item) => item.status === 'pending'))
const claimedCodes = computed(() => pairingCodes.value.filter((item) => item.status === 'claimed'))

const mutating = computed(() => Boolean(generatingCode.value || actingCode.value || savingBinding.value || deletingInFlight.value))

function suggestChatType(value) {
  const id = value.trim()
  manualError.value = ''
  manualForm.role = 'readonly'
  manualForm.allowed_user_ids = []
  manualForm.pending = false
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

function accessLabel(binding) {
  if (binding.role !== 'operator') return t('telegramCenter.bindings.roles.readonly')
  if (binding.chat_type === 'private') return t('telegramCenter.bindings.roles.operator')
  return t('telegramCenter.bindings.operatorCount', { count: binding.allowed_user_ids?.length || 0 })
}

function canApprove(item) {
  const draft = approvalDrafts[item.code]
  return draft && draft.identity === claimKey(item) && !draft.pending && validOperators([item.claimed_user_id || '']) &&
    (draft.role !== 'operator' || item.claimed_chat_type === 'private' || validOperators(draft.allowed_user_ids))
}

function claimKey(item) {
  const binding = bindingByChat.value.get(item.claimed_chat_id)
  return JSON.stringify([item.code, item.claimed_chat_id, item.claimed_chat_type, item.claimed_user_id, binding?.id, binding?.version])
}

const now = ref(Date.now())
function expiryLabel(item) {
  const seconds = Math.max(0, Math.ceil((Date.parse(item.expires_at) - now.value) / 1000))
  if (seconds <= 3600) {
    const duration = Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0')
    return t('telegramCenter.bindings.timeLeft', { duration })
  }
  return t('telegramCenter.bindings.codeExpiresAt', { time: formatTelegramDateTime(item.expires_at) + ' · ' + panelTimeZone.value })
}

function canCopyCode(item) {
  if (Date.parse(item.expires_at) <= Date.now()) {
    updateCodes(pairingCodes.value)
    return false
  }
  return pendingCodes.value.some(code => code.code === item.code)
}

function updateCodes(list) {
  now.value = Date.now()
  const previous = [...pendingCodes.value, ...claimedCodes.value]
  const active = list.filter((item) => ['pending', 'claimed'].includes(item.status) && Date.parse(item.expires_at) > Date.now())
  expired.value ||= previous.some((old) => Date.parse(old.expires_at) <= Date.now() ||
    list.some((item) => item.code === old.code && item.status === 'expired'))
  for (const code of Object.keys(approvalDrafts)) {
    const claim = active.find(item => item.code === code && item.status === 'claimed')
    if (!claim || approvalDrafts[code].identity !== claimKey(claim)) {
      if (claim && !mutating.value) notifyStaleAccess()
      delete approvalDrafts[code]
    }
  }
  for (const item of active) {
    if (item.status !== 'claimed') continue
    approvalDrafts[item.code] ||= {
      identity: claimKey(item),
      bindingVersion: bindingByChat.value.get(item.claimed_chat_id)?.version,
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
      fetchTelegramBindings(botId),
      fetchTelegramPairingCodes(botId)
    ])
    if (request !== sequence || (background && mutating.value)) return
    loadError.value = ''
    bindings.value = bindingList
    if (editingBinding.value) {
      const latest = bindingByChat.value.get(manualForm.chat_id)
      if (latest?.id !== editingBinding.value.id || latest?.version !== manualForm.binding_version) {
        closeManualForm()
        notifyStaleAccess()
      }
    }
    const previous = claimedCodes.value.length
    updateCodes(codeList)
    if (background && previous !== claimedCodes.value.length) emit('changed')
  } catch (err) {
    if (request === sequence) loadError.value = telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed')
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
    resetBindingSearch()
    bindings.value = []
    pairingCodes.value = []
    for (const code of Object.keys(approvalDrafts)) delete approvalDrafts[code]
    if (!botId) return
    loadAll()
    now.value = Date.now()
    let tick = 0
    const timer = setInterval(() => {
      if (!pairingCodes.value.length) return
      now.value = Date.now()
      if (mutating.value || loading.value) return
      if (pairingCodes.value.some(item => Date.parse(item.expires_at) <= now.value)) {
        const previousClaimCount = claimedCodes.value.length
        updateCodes(pairingCodes.value)
        if (previousClaimCount !== claimedCodes.value.length) emit('changed')
      }
      if (++tick % 3 === 0 && !polling && !document.hidden && pairingCodes.value.length) loadAll(true)
    }, 1000)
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

function notifyStaleAccess() {
  feedback.value = { ok: false, message: t('telegramCenter.bindings.staleAccess') }
}

async function refreshStaleAccess(chatId) {
  // Discard the reviewed state before fetching so a failed refresh cannot revive it.
  closeManualForm()
  bindings.value = bindings.value.filter(binding => binding.chat_id !== chatId)
  updateCodes(pairingCodes.value.filter(item => item.claimed_chat_id !== chatId))
  notifyStaleAccess()
  await loadAll()
  emit('changed')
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
    feedback.value = { ok: false, message: telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed') }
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
  if (bindingByChat.value.has(item.claimed_chat_id) && !draft.bindingVersion) {
    await refreshStaleAccess(item.claimed_chat_id)
    return
  }
  actingCode.value = item.code
  actingKind.value = 'approve'
  feedback.value = null
  try {
    const payload = {
      ...(draft.bindingVersion ? { binding_version: draft.bindingVersion } : {}),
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
    if ([404, 409].includes(err?.status ?? err?.response?.status)) {
      await refreshStaleAccess(item.claimed_chat_id)
    } else {
      feedback.value = { ok: false, message: telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed') }
    }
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
    feedback.value = { ok: false, message: telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed') }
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

function addBinding() {
  editingBinding.value = null
  Object.assign(manualForm, createBindingFormState(null))
  showManualForm.value = true
  focusManualForm()
}

function closeManualForm() {
  showManualForm.value = false
  editingBinding.value = null
  Object.assign(manualForm, createBindingFormState())
}

function startEditBinding(item) {
  editingBinding.value = item
  Object.assign(manualForm, createBindingFormState(item))
  showManualForm.value = true
  focusManualForm()
}

async function submitManualBinding() {
  if (!props.bot?.id || !showManualForm.value || mutating.value || manualForm.pending || existingChat.value) return
  if (editingBinding.value && !manualForm.binding_version) {
    await refreshStaleAccess(manualForm.chat_id)
    return
  }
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
    resetBindingSearch()
    closeManualForm()
    await loadAll()
    emit('changed')
  } catch (err) {
    const status = err?.status ?? err?.response?.status
    if (editingBinding.value && [404, 409].includes(status)) {
      await refreshStaleAccess(payload.chat_id)
      return
    }
    if (!editingBinding.value && status === 409) await loadAll()
    if (!existingChat.value) manualError.value = telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed')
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
    deleteError.value = telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed')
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
  container: bindings / inline-size;
}

.tg-claimed-card {
  padding: var(--space-4);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}
.tg-bindings__section--split {
  padding-top: var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
}
.tg-bindings__count {
  padding: var(--space-0-5) var(--space-2);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
  background: var(--color-bg-subtle);
  border-radius: var(--radius-full);
}
.tg-binding-tools,
.tg-binding-tools label,
.tg-pairing-code-card__expiry {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}
.tg-binding-tools > :first-child { min-width: 0; flex: 1 1 10rem; }
.tg-binding-tools label { min-height: var(--control-height-md); cursor: pointer; font-size: var(--text-sm); }
.tg-binding-tools input { margin: 0; width: 1rem; height: 1rem; accent-color: var(--color-primary); }
.tg-pairing-code-card__expiry { flex-wrap: nowrap; min-width: 0; font-variant-numeric: tabular-nums; }
.tg-pairing-code-card__expiry [aria-hidden] { flex-shrink: 0; font-size: 1rem; }
.tg-claimed-card__actions time { margin-inline-end: auto; }

.tg-manual-form__actions { margin-inline-start: auto; }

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
.tg-bindings__title {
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
.tg-binding-row__delete:hover,
.tg-bindings__error { margin: 0; color: var(--color-danger-text); }
.tg-binding-row__operator { color: var(--color-warning-text); }
.tg-pairing-box { gap: var(--space-2); margin-top: var(--space-2); }
.tg-claimed-card { gap: var(--space-3); }
.tg-direct-chat {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  vertical-align: middle;
  max-width: 100%;
  color: var(--color-primary);
  text-decoration: none;
  font-size: var(--text-sm);
}
.tg-direct-chat:hover { text-decoration: underline; }
.tg-pairing-code-card { gap: var(--space-1); }
.tg-pairing-code-card time { justify-self: end; }
.tg-manual-form__duplicate { color: var(--color-text-secondary); }
.tg-manual-form__duplicate .btn { color: var(--color-primary); }
.tg-manual-form__grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 0.8fr);
  gap: var(--space-3);
}

.tg-whitelist-list { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); }
.tg-binding-row { padding-block: var(--space-1); }
.tg-binding-row + .tg-binding-row { padding-top: var(--space-3); border-top: 1px solid var(--color-border-subtle); }
.tg-binding-row__main { min-width: 0; flex: 1 1 12rem; }
.tg-binding-row__actions { gap: 0; }
.tg-binding-row__actions .btn { width: var(--control-height-md); min-height: var(--control-height-md); padding: 0; }
.tg-binding-row--disabled .tg-binding-row__title { color: var(--color-text-secondary); }

@container bindings (max-width: 430px) {
  .tg-manual-form__grid { grid-template-columns: minmax(0, 1fr); }
  .tg-bindings__title { font-size: var(--text-sm); }
  .tg-bindings__section-head { gap: var(--space-1); }
  .tg-binding-row__main { flex-basis: 10rem; }
}

@container bindings (max-width: 380px) {
  .tg-claimed-card { padding: var(--space-3); }
  .tg-claimed-card__actions time { flex-basis: 100%; }
  .tg-claimed-card__actions { gap: var(--space-1); }
}
</style>
