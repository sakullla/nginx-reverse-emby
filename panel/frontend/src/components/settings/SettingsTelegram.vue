<template>
  <div class="tg-center" data-testid="settings-telegram">
    <BaseCallout v-if="denied" tone="warning" data-testid="telegram-denied">
      {{ t('telegramCenter.denied') }}
    </BaseCallout>

    <template v-else>
      <SectionCard data-testid="telegram-hero-card">
        <div class="tg-header">
          <h2>{{ t('telegramCenter.hero.title') }}</h2>
          <BaseButton
            variant="ghost"
            size="sm"
            :loading="loadingBots"
            :aria-label="t('telegramCenter.hero.refreshBtn')"
            :title="t('telegramCenter.hero.refreshBtn')"
            data-testid="telegram-refresh-btn"
            @click="loadAll"
          >
            <span v-if="!loadingBots" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
          </BaseButton>
          <BaseButton v-if="bots.length" variant="primary" data-testid="telegram-create-btn" @click="openCreate">
            <span class="i-ph-plus-bold" aria-hidden="true"></span>
            {{ t('telegramCenter.hero.addBotBtn') }}
          </BaseButton>
        </div>

        <BaseCallout
          v-if="feedbackBanner"
          :tone="feedbackBanner.ok ? 'success' : 'danger'"
          compact
          live
          dismissible
          data-testid="telegram-feedback"
          @dismiss="feedbackBanner = null"
        >
          {{ feedbackBanner.message }}
        </BaseCallout>

        <SkeletonList
          v-if="loadingBots && !bots.length"
          variant="rows"
          :count="2"
          :label="t('telegramCenter.bots.loading')"
          data-testid="telegram-bots-loading"
        />

        <ErrorState
          v-else-if="botsError && !bots.length"
          compact
          :title="t('telegramCenter.bots.loadErrorTitle')"
          :message="botsError"
          :retrying="loadingBots"
          data-testid="telegram-bots-error"
          @retry="loadBots"
        />

        <div v-else-if="!bots.length" class="tg-empty" data-testid="telegram-bots-empty">
          <span class="tg-empty__icon" aria-hidden="true"><span class="i-ph-telegram-logo-duotone"></span></span>
          <p>{{ t('telegramCenter.bots.emptyDesc') }}</p>
          <div class="tg-empty__actions">
            <CommandSnippet command="/newbot" prompt="" compact />
            <BaseButton variant="ghost" href="https://t.me/BotFather" target="_blank" rel="noopener noreferrer">
              @BotFather
              <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
            </BaseButton>
          </div>
          <BaseButton variant="primary" data-testid="telegram-empty-create-btn" @click="openCreate">
            <span class="i-ph-plus-bold" aria-hidden="true"></span>
            {{ t('telegramCenter.bots.emptyCta') }}
          </BaseButton>
          <p>{{ t('telegramCenter.bots.statusHint') }}</p>
        </div>

        <template v-else>
          <SettingsListFilters
            v-model="botFilter"
            :options="filterOptions"
            :label="t('telegramCenter.bots.filterLabel')"
            data-testid="telegram-bot-filters"
          />
          <BaseInput
            v-if="bots.length > 6 || search"
            v-model="search"
            input-type="search"
            :placeholder="t('telegramCenter.bots.search')"
            :aria-label="t('telegramCenter.bots.search')"
            data-testid="telegram-bot-search"
          />
          <p v-if="botsError" role="alert" class="tg-refresh-error">
            {{ botsError }}
            <BaseButton size="sm" variant="ghost" @click="loadBots">{{ t('common.retry') }}</BaseButton>
          </p>
          <p v-if="!visibleBots.length" class="tg-no-match">
            {{ t('telegramCenter.bots.noMatches') }}
            <BaseButton size="sm" variant="ghost" @click="resetBotFilters">{{ t('telegramCenter.audit.resetBtn') }}</BaseButton>
          </p>
          <ul v-else class="tg-bot-list" role="list">
            <TelegramBotCard
              v-for="bot in visibleBots"
              :key="bot.id"
              :bot="bot"
              :toggling="togglingBotIds.has(bot.id)"
              :testing="testingBotIds.has(bot.id)"
              :syncing="syncingBotIds.has(bot.id)"
              @toggle="requestToggle"
              @test="handleTestBot"
              @sync="handleSyncCommands"
              @bindings="openBindings"
              @audit="filterAuditByBot"
              @edit="openEdit"
              @clone="openClone"
              @delete="openDeleteDialog"
            />
          </ul>
        </template>
        <section ref="auditSectionRef" class="tg-audit-wrap">
          <button
            type="button"
            class="tg-audit-toggle"
            :aria-expanded="auditOpen"
            data-testid="telegram-audit-toggle"
            @click="toggleAudit(!auditOpen)"
          >
            <span class="i-ph-clock-counter-clockwise" aria-hidden="true"></span>
            {{ t('telegramCenter.audit.title') }}
            <span :class="auditOpen ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
          </button>
          <TelegramAuditPanel
            v-if="auditOpen"
            :bots="bots"
            :events="auditEvents"
            :total="auditTotal"
            :page="auditPage"
            :total-pages="auditTotalPages"
            :loading="loadingAudit"
            :error="auditError"
            :filters="auditFilters"
            @retry="loadAudit(auditRequestedPage)"
            @search="searchAudit"
            @page="loadAudit"
            @reset="resetAudit"
          />
        </section>
      </SectionCard>

      <!-- Create / Edit / Clone Bot Drawer -->
      <TelegramBotDrawer
        v-model="showBotDrawer"
        :editing-bot="editingBot"
        :cloning-from="cloningBot"
        :saving="savingBot"
        :server-error="botDrawerError"
        @submit="submitBotForm"
        @clear-error="botDrawerError = ''"
      />

      <!-- Bindings & Pairing Wizard Drawer -->
      <TelegramBindingsDrawer
        :bot="managingBindingsBot"
        @close="managingBindingsBot = null"
        @changed="handleBindingsChanged"
      />

      <ConfirmDialog
        :model-value="Boolean(pausingBot)"
        :title="t('telegramCenter.card.disable')"
        :message="pauseImpact"
        :detail="pausingBot?.bot_username ? '@' + pausingBot.bot_username : pausingBot?.id"
        :confirm-text="t('telegramCenter.card.disable')"
        :loading="togglingBotIds.has(pausingBot?.id)"
        data-test="telegram-pause-confirm"
        tone="warning"
        @confirm="handleToggleBot(pausingBot)"
        @cancel="pausingBot = null"
      />

      <!-- Delete Bot Confirmation & Reference Conflict Modal -->
      <BaseModal
        :model-value="Boolean(deletingBot)"
        :title="t('telegramCenter.deleteDialog.title')"
        :prevent-close="deleting"
        show-footer
        data-test="telegram-delete-modal"
        @update:model-value="closeDeleteDialog"
      >
        <div v-if="deletingBot" class="tg-delete-dialog">
          <p class="tg-delete-dialog__msg">
            {{ t('telegramCenter.deleteDialog.message', { name: deletingBot.name }) }}
          </p>

          <BaseCallout
            v-if="deleteError"
            tone="danger"
            compact
            live
            data-testid="telegram-delete-error"
          >
            {{ deleteError }}
          </BaseCallout>

          <BaseCallout
            v-if="deleteInUseChannels.length"
            tone="warning"
            :title="t('telegramCenter.deleteDialog.inUseTitle')"
            live
            data-testid="telegram-delete-conflict"
          >
            <p>{{ t('telegramCenter.deleteDialog.inUseDesc', { count: deleteInUseChannels.length }) }}</p>
            <ul class="tg-delete-dialog__channels">
              <li v-for="ch in deleteInUseChannels" :key="ch.id || ch.name">
                {{ ch.name || ch.id }}
              </li>
            </ul>
            <template #actions>
              <BaseButton
                variant="secondary"
                size="sm"
                :to="hasRouter ? '/notifications' : null"
                :href="!hasRouter ? '/notifications' : ''"
                @click="closeDeleteDialog(false)"
              >
                {{ t('telegramCenter.deleteDialog.openNotificationsBtn') }}
              </BaseButton>
            </template>
          </BaseCallout>
        </div>

        <template #footer>
          <div class="tg-delete-dialog__footer">
            <BaseButton variant="ghost" :disabled="deleting" @click="closeDeleteDialog(false)">
              {{ t('common.cancel') }}
            </BaseButton>
            <BaseButton
              v-if="deleteInUseChannels.length"
              variant="danger"
              :loading="deleting"
              data-testid="telegram-force-delete-btn"
              @click="executeDeleteBot(true)"
            >
              {{ deleting ? t('telegramCenter.deleteDialog.deletingBtn') : t('telegramCenter.deleteDialog.forceDeleteBtn') }}
            </BaseButton>
            <BaseButton
              v-else
              variant="danger"
              :loading="deleting"
              data-testid="telegram-confirm-delete-btn"
              @click="executeDeleteBot(false)"
            >
              {{ deleting ? t('telegramCenter.deleteDialog.deletingBtn') : t('telegramCenter.deleteDialog.confirmBtn') }}
            </BaseButton>
          </div>
        </template>
      </BaseModal>
    </template>
  </div>
</template>

<script setup>
import { computed, getCurrentInstance, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  createTelegramBot,
  deleteTelegramBot,
  fetchTelegramAudit,
  fetchTelegramBots,
  syncTelegramBotCommands,
  testTelegramBot,
  toggleTelegramBot,
  updateTelegramBot
} from '../../api/telegram'
import {
  BaseButton,
  BaseCallout,
  BaseInput,
  BaseModal,
  CommandSnippet,
  ConfirmDialog,
  ErrorState,
  SectionCard,
  SkeletonList
} from '../base'
import TelegramAuditPanel from '../telegram/TelegramAuditPanel.vue'
import TelegramBindingsDrawer from '../telegram/TelegramBindingsDrawer.vue'
import TelegramBotCard from '../telegram/TelegramBotCard.vue'
import TelegramBotDrawer from '../telegram/TelegramBotDrawer.vue'
import { computeAuditTimeBounds, runtimeStateTone, telegramDiagnostic } from '../telegram/telegramModel'
import SettingsListFilters from './SettingsListFilters.vue'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'

const AUDIT_PAGE_SIZE = 20

const { t } = useI18n()
const { actor, can, refreshActor } = useAccessControl()
const hasRouter = Boolean(getCurrentInstance()?.appContext.config.globalProperties.$router)

const denied = ref(false)
const bots = ref([])
const search = ref('')
const botFilter = ref('all')
const filters = [
  { key: 'all', icon: 'i-ph-robot', match: () => true },
  { key: 'pending', icon: 'i-ph-chats-circle', tone: 'warning', match: bot => bot.pending_pairings > 0 },
  { key: 'issues', icon: 'i-ph-warning-circle', tone: 'danger',
    match: bot => bot.enabled && (runtimeStateTone(bot) !== 'success' || bot.runtime?.last_error || bot.runtime?.diagnostic_hint) },
  { key: 'disabled', icon: 'i-ph-power', match: bot => !bot.enabled }
]
const matchingBots = computed(() => {
  const term = search.value.trim().toLowerCase()
  if (!term) return bots.value
  return bots.value.filter(bot => [bot.name, bot.bot_display_name, bot.bot_username && '@' + bot.bot_username]
    .some(value => value?.toLowerCase().includes(term)))
})
const filterOptions = computed(() => filters.map(({ key, icon, tone, match }) => ({
  key, icon, tone, label: t('telegramCenter.bots.' + key), count: matchingBots.value.filter(match).length
})))
const visibleBots = computed(() => {
  const selected = filters.find(filter => filter.key === botFilter.value)
  return matchingBots.value.filter(selected.match)
})

function resetBotFilters() {
  search.value = ''
  botFilter.value = 'all'
}

const loadingBots = ref(true)
let botsSequence = 0
let active = true
const botsError = ref('')

const togglingBotIds = ref(new Set())
const testingBotIds = ref(new Set())
const syncingBotIds = ref(new Set())
const feedbackBanner = ref(null)
watch(feedbackBanner, (feedback, _, onCleanup) => {
  if (!feedback?.ok) return
  const timer = setTimeout(() => { feedbackBanner.value = null }, 4800)
  onCleanup(() => clearTimeout(timer))
})

const showBotDrawer = ref(false)
const editingBot = ref(null)
const cloningBot = ref(null)
const savingBot = ref(false)
const botDrawerError = ref('')

const managingBindingsBot = ref(null)
const pausingBot = ref(null)
const pauseImpact = computed(() => {
  const bot = pausingBot.value
  if (!bot) return ''
  const count = bot.alert_channel_count
  const message = t('telegramCenter.card.pauseImpact', { name: bot.name || bot.id })
  if (count === 0) return message
  const channels = Number.isSafeInteger(count) && count > 0
    ? t('telegramCenter.card.pauseChannels', { count })
    : t('telegramCenter.card.pauseChannelsUnknown')
  return [message, channels].join(' ')
})

const deletingBot = ref(null)
const deleting = ref(false)
const deleteError = ref('')
const deleteInUseChannels = ref([])

const auditSectionRef = ref(null)
const auditEvents = ref([])
const auditTotal = ref(0)
const auditPage = ref(1)
const auditRequestedPage = ref(1)
const auditTotalPages = ref(1)
const loadingAudit = ref(false)
const auditError = ref('')
const auditFilters = ref({
  bot_id: '',
  action: '',
  result: '',
  q: '',
  timeRange: ''
})

async function loadBots() {
  if (denied.value || !active) return
  const request = ++botsSequence
  loadingBots.value = true
  botsError.value = ''
  try {
    const res = await fetchTelegramBots()
    if (request === botsSequence) bots.value = res.bots
  } catch (err) {
    if (request !== botsSequence) return
    if (err?.status === 403 || err?.response?.status === 403) {
      denied.value = true
      return
    }
    botsError.value = telegramDiagnostic(err?.message) || t('telegramCenter.bots.loadErrorTitle')
  } finally {
    if (request === botsSequence) loadingBots.value = false
  }
}

const auditOpen = ref(false)
let auditSequence = 0

function toggleAudit(open) {
  auditOpen.value = open
  if (open) loadAudit(1)
  else {
    auditSequence++
    loadingAudit.value = false
  }
}

async function loadAudit(nextPage = 1, overrideFilters = null) {
  if (denied.value || !auditOpen.value || !active) return
  const sequence = ++auditSequence
  auditRequestedPage.value = nextPage
  loadingAudit.value = true
  auditError.value = ''
  try {
    const src = overrideFilters || auditFilters.value
    const { since, until } = computeAuditTimeBounds(src.timeRange)
    const res = await fetchTelegramAudit({
      bot_id: src.bot_id,
      action: src.action,
      result: src.result,
      q: src.q,
      since,
      until,
      page: nextPage,
      limit: AUDIT_PAGE_SIZE
    })
    if (auditSequence !== sequence) return
    auditEvents.value = res.events
    auditTotal.value = res.total
    auditPage.value = res.page
    auditTotalPages.value = Math.max(1, res.total_pages)
  } catch (err) {
    if (auditSequence !== sequence) return
    auditError.value = telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed')
  } finally {
    if (auditSequence === sequence) loadingAudit.value = false
  }
}

async function loadAll() {
  if (denied.value) return
  await Promise.all([loadBots(), loadAudit(auditPage.value)])
}

function searchAudit(nextFilters) {
  auditFilters.value = { ...nextFilters }
  loadAudit(1, auditFilters.value)
}

function resetAudit() {
  auditFilters.value = { bot_id: '', action: '', result: '', q: '', timeRange: '' }
  loadAudit(1, auditFilters.value)
}

function filterAuditByBot(bot) {
  if (!bot?.id) return
  auditOpen.value = true
  auditFilters.value = { ...auditFilters.value, bot_id: bot.id }
  loadAudit(1, auditFilters.value)
  nextTick(() => {
    const section = auditSectionRef.value
    section?.querySelector('button')?.focus({ preventScroll: true })
    section?.scrollIntoView?.({ block: 'start' })
  })
}

function openCreate() {
  editingBot.value = null
  cloningBot.value = null
  botDrawerError.value = ''
  showBotDrawer.value = true
}

function openEdit(bot) {
  editingBot.value = bot
  cloningBot.value = null
  botDrawerError.value = ''
  showBotDrawer.value = true
}

function openClone(bot) {
  editingBot.value = null
  cloningBot.value = bot
  botDrawerError.value = ''
  showBotDrawer.value = true
}

function openBindings(bot) {
  managingBindingsBot.value = bot
}

async function handleBindingsChanged() {
  await Promise.all([loadBots(), loadAudit(1)])
}

async function submitBotForm(payload) {
  if (savingBot.value) return
  savingBot.value = true
  botDrawerError.value = ''
  feedbackBanner.value = null
  try {
    if (editingBot.value) {
      await updateTelegramBot(editingBot.value.id, payload)
      feedbackBanner.value = { ok: true, message: t('telegramCenter.feedback.updated', { name: payload.name }) }
    } else {
      const created = await createTelegramBot(payload)
      resetBotFilters()
      if (payload.enabled && created?.id) openBindings(created)
      feedbackBanner.value = { ok: true, message: t('telegramCenter.feedback.created', { name: payload.name }) }
    }
    showBotDrawer.value = false
    await loadAll()
  } catch (err) {
    botDrawerError.value = telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed')
  } finally {
    savingBot.value = false
  }
}

function requestToggle(bot) {
  if (bot.enabled) pausingBot.value = bot
  else handleToggleBot(bot)
}

async function handleToggleBot(bot) {
  if (!bot?.id || togglingBotIds.value.has(bot.id)) return
  const nextEnabled = !bot.enabled
  togglingBotIds.value.add(bot.id)
  feedbackBanner.value = null
  try {
    await toggleTelegramBot(bot.id, nextEnabled)
    feedbackBanner.value = {
      ok: true,
      message: nextEnabled
        ? t('telegramCenter.feedback.enabled', { name: bot.name })
        : t('telegramCenter.feedback.disabled', { name: bot.name })
    }
    await loadBots()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed') }
  } finally {
    if (pausingBot.value?.id === bot.id) pausingBot.value = null
    togglingBotIds.value.delete(bot.id)
  }
}

async function handleTestBot(bot) {
  if (!bot?.id || testingBotIds.value.has(bot.id)) return
  testingBotIds.value.add(bot.id)
  feedbackBanner.value = null
  try {
    const result = await testTelegramBot(bot.id)
    if (result?.ok) {
      feedbackBanner.value = {
        ok: true,
        message: t('telegramCenter.feedback.testPassed', {
          name: bot.name,
          username: result.bot_username || bot.bot_username || '-',
          latency: result.latency_ms ?? 0
        })
      }
    } else {
      feedbackBanner.value = {
        ok: false,
        message: t('telegramCenter.feedback.testFailed', {
          name: bot.name,
          error: telegramDiagnostic(result?.error) || t('telegramCenter.feedback.actionFailed')
        })
      }
    }
    await loadBots()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed') }
  } finally {
    testingBotIds.value.delete(bot.id)
  }
}

async function handleSyncCommands(bot) {
  if (!bot?.id || syncingBotIds.value.has(bot.id)) return
  syncingBotIds.value.add(bot.id)
  feedbackBanner.value = null
  try {
    await syncTelegramBotCommands(bot.id)
    feedbackBanner.value = {
      ok: true,
      message: t('telegramCenter.feedback.commandsSynced', { name: bot.name })
    }
    await loadBots()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed') }
  } finally {
    syncingBotIds.value.delete(bot.id)
  }
}

function openDeleteDialog(bot) {
  deletingBot.value = bot
  deleteError.value = ''
  deleteInUseChannels.value = []
}

function closeDeleteDialog(open) {
  if (open || deleting.value) return
  deletingBot.value = null
  deleteError.value = ''
  deleteInUseChannels.value = []
}

async function executeDeleteBot(force = false) {
  if (!deletingBot.value || deleting.value) return
  deleting.value = true
  deleteError.value = ''
  const target = deletingBot.value
  try {
    await deleteTelegramBot(target.id, { force })
    deletingBot.value = null
    deleteInUseChannels.value = []
    feedbackBanner.value = {
      ok: true,
      message: t('telegramCenter.feedback.deleted', { name: target.name })
    }
    if (auditFilters.value.bot_id === target.id) {
      auditFilters.value = { ...auditFilters.value, bot_id: '' }
    }
    await loadAll()
  } catch (err) {
    const conflictChannels = err?.channels || err?.response?.data?.channels
    if ((err?.status === 409 || err?.response?.status === 409 || err?.code === 'telegram_bot_in_use') && Array.isArray(conflictChannels) && conflictChannels.length > 0) {
      deleteInUseChannels.value = conflictChannels
    } else {
      deleteError.value = telegramDiagnostic(err?.message) || t('telegramCenter.feedback.actionFailed')
    }
  } finally {
    deleting.value = false
  }
}

onMounted(async () => {
  try {
    if (!actor.value && typeof refreshActor === 'function') {
      await refreshActor()
    }
    if (!active) return
    denied.value = !can('system.admin')
    if (!denied.value) {
      await loadAll()
    }
  } catch (err) {
    loadingBots.value = false
    botsError.value = telegramDiagnostic(err?.message) || t('telegramCenter.bots.loadErrorTitle')
  }
})
onBeforeUnmount(() => {
  active = false
  auditSequence++
  botsSequence++
})
</script>

<style scoped>
.tg-center {
  min-width: 0;
  container: telegram / inline-size;
}

.tg-header,
.tg-empty__actions,
.tg-audit-toggle {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
}

.tg-header h2 {
  margin: 0 auto 0 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
}

.tg-header > [data-testid="telegram-refresh-btn"] { font-size: 1.1rem; }
.tg-bot-list { padding: 0; margin: 0; list-style: none; }
.tg-bot-list > * + * { border-top: 1px solid var(--color-border-subtle); }
.tg-refresh-error { color: var(--color-danger-text); overflow-wrap: break-word; word-break: normal; }
.tg-no-match { font-size: var(--text-sm); color: var(--color-text-muted); text-align: center; }

.tg-empty {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-4);
  justify-items: start;
  min-width: 0;
}

.tg-empty__icon {
  display: grid;
  place-items: center;
  width: 2.75rem;
  height: 2.75rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  font-size: 1.375rem;
}

.tg-empty p {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.6;
}

.tg-audit-wrap { scroll-margin-top: 80px; min-width: 0; }
.tg-audit-toggle {
  width: 100%;
  padding: var(--space-4) 0 var(--space-1);
  font: inherit;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  border: 0;
  border-top: 1px solid var(--color-border-subtle);
  background: none;
  cursor: pointer;
}

.tg-audit-toggle > :first-child { font-size: 1.125rem; color: var(--color-text-secondary); }
.tg-audit-toggle > :last-child { margin-inline-start: auto; }
.tg-audit-toggle:hover { color: var(--color-primary); }
.tg-audit-toggle[aria-expanded="true"] { margin-bottom: var(--space-3); }

.tg-delete-dialog {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-3);
}

.tg-delete-dialog__msg {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.tg-delete-dialog__channels {
  margin: var(--space-2) 0 0;
  padding-left: var(--space-4);
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: var(--space-1);
  font-size: var(--text-xs);
}

.tg-delete-dialog__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
  flex-wrap: wrap;
}

@container telegram (max-width: 385px) {
  .tg-header { gap: var(--space-1); }
  .tg-header h2 { font-size: var(--text-base); }
  .tg-header > .btn { padding-inline: var(--space-2); }
}

@container telegram (max-width: 320px) {
  .tg-header > [data-testid="telegram-create-btn"] span { display: none; }
}
</style>
