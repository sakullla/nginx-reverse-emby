<template>
  <div class="tg-center" data-testid="settings-telegram">
    <BaseCallout v-if="denied" tone="warning" data-testid="telegram-denied">
      {{ t('telegramCenter.denied') }}
    </BaseCallout>

    <template v-else>
      <BeginnerTip
        :title="t('telegramCenter.beginnerTip.title')"
        :description="t('telegramCenter.beginnerTip.desc')"
        :badge="true"
        icon="i-ph-paper-plane-tilt"
        tone="info"
        compact
        dismissible
        storage-key="nre:tip:telegram"
      />

      <!-- Hero & Runtime Overview -->
      <SectionCard
        :title="t('telegramCenter.hero.title')"
        :description="t('telegramCenter.hero.subtitle')"
        data-testid="telegram-hero-card"
      >
        <template #actions>
          <div class="tg-center__hero-actions">
            <BaseBadge
              :tone="workspaceStatus.tone"
              dot
              size="md"
              data-testid="telegram-status-badge"
            >
              {{ workspaceStatus.label }}
            </BaseBadge>
            <BaseButton
              variant="ghost"
              size="sm"
              :loading="loadingBots"
              data-testid="telegram-refresh-btn"
              @click="loadAll"
            >
              <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
              <span>{{ t('telegramCenter.hero.refreshBtn') }}</span>
            </BaseButton>
            <BaseButton
              variant="primary"
              data-testid="telegram-create-btn"
              @click="openCreate"
            >
              <span class="i-ph-plus-bold" aria-hidden="true"></span>
              <span>{{ t('telegramCenter.hero.addBotBtn') }}</span>
            </BaseButton>
          </div>
        </template>

        <dl
          class="tg-center__metrics"
          :aria-label="t('telegramCenter.hero.statsAria')"
          data-testid="telegram-overview-metrics"
        >
          <div class="tg-center__metric">
            <dt class="tg-center__metric-label">{{ t('telegramCenter.hero.metrics.totalBots') }}</dt>
            <dd class="tg-center__metric-value">{{ overview.total_bots }}</dd>
          </div>
          <div class="tg-center__metric">
            <dt class="tg-center__metric-label">{{ t('telegramCenter.hero.metrics.runningBots') }}</dt>
            <dd class="tg-center__metric-value" :class="{ 'tg-center__metric-value--success': overview.running_bots > 0 }">
              {{ overview.running_bots }}
            </dd>
          </div>
          <div class="tg-center__metric">
            <dt class="tg-center__metric-label">{{ t('telegramCenter.hero.metrics.errorBots') }}</dt>
            <dd class="tg-center__metric-value" :class="{ 'tg-center__metric-value--danger': overview.error_bots > 0 }">
              {{ overview.error_bots }}
            </dd>
          </div>
          <div class="tg-center__metric">
            <dt class="tg-center__metric-label">{{ t('telegramCenter.hero.metrics.totalBindings') }}</dt>
            <dd class="tg-center__metric-value">{{ overview.total_bindings }}</dd>
          </div>
          <div class="tg-center__metric">
            <dt class="tg-center__metric-label">{{ t('telegramCenter.hero.metrics.pendingPairings') }}</dt>
            <dd class="tg-center__metric-value" :class="{ 'tg-center__metric-value--warning': overview.pending_pairings > 0 }">
              {{ overview.pending_pairings }}
            </dd>
          </div>
        </dl>
      </SectionCard>

      <!-- Action Feedback Banner -->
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

      <!-- Managed Bots Section -->
      <SectionCard
        :title="t('telegramCenter.bots.sectionTitle')"
        :description="t('telegramCenter.bots.sectionDesc')"
        data-testid="telegram-bots-section"
      >
        <SkeletonList
          v-if="loadingBots && !bots.length"
          variant="rows"
          :count="2"
          :label="t('telegramCenter.bots.loading')"
          data-testid="telegram-bots-loading"
        />

        <ErrorState
          v-else-if="botsError"
          compact
          :title="t('telegramCenter.bots.loadErrorTitle')"
          :message="botsError"
          :retrying="loadingBots"
          data-testid="telegram-bots-error"
          @retry="loadBots"
        />

        <div v-else-if="!bots.length" class="tg-empty" data-testid="telegram-bots-empty">
          <EmptyState
            illustration="generic"
            compact
            :title="t('telegramCenter.bots.emptyTitle')"
            :description="t('telegramCenter.bots.emptyDesc')"
          >
            <template #action>
              <BaseButton variant="primary" data-testid="telegram-empty-create-btn" @click="openCreate">
                <span class="i-ph-plus-bold" aria-hidden="true"></span>
                <span>{{ t('telegramCenter.bots.emptyCta') }}</span>
              </BaseButton>
            </template>
          </EmptyState>

          <div class="tg-empty__guide">
            <CommandSnippet
              command="/newbot"
              :label="t('telegramCenter.botFatherGuide.commandLabel')"
              prompt=""
              compact
            />
          </div>

          <div class="tg-empty__steps">
            <div class="tg-empty__step">
              <span class="tg-empty__step-num" aria-hidden="true">1</span>
              <strong>{{ t('telegramCenter.bots.quickSteps.step1Title') }}</strong>
              <p>{{ t('telegramCenter.bots.quickSteps.step1Desc') }}</p>
            </div>
            <div class="tg-empty__step">
              <span class="tg-empty__step-num" aria-hidden="true">2</span>
              <strong>{{ t('telegramCenter.bots.quickSteps.step2Title') }}</strong>
              <p>{{ t('telegramCenter.bots.quickSteps.step2Desc') }}</p>
            </div>
            <div class="tg-empty__step">
              <span class="tg-empty__step-num" aria-hidden="true">3</span>
              <strong>{{ t('telegramCenter.bots.quickSteps.step3Title') }}</strong>
              <p>{{ t('telegramCenter.bots.quickSteps.step3Desc') }}</p>
            </div>
          </div>
        </div>

        <ul v-else class="tg-bot-grid" role="list">
          <TelegramBotCard
            v-for="bot in bots"
            :key="bot.id"
            :bot="bot"
            :toggling="togglingBotIds.has(bot.id)"
            :testing="testingBotId === bot.id"
            :syncing="syncingBotId === bot.id"
            @toggle="handleToggleBot"
            @test="handleTestBot"
            @sync="handleSyncCommands"
            @bindings="openBindings"
            @audit="filterAuditByBot"
            @edit="openEdit"
            @clone="openClone"
            @delete="openDeleteDialog"
          />
        </ul>
      </SectionCard>

      <!-- Collapsible BotFather Quick Guide when bots already exist -->
      <WorkbenchSection
        v-if="bots.length"
        :title="t('telegramCenter.botFatherGuide.title')"
        :summary="t('telegramCenter.botFatherGuide.summary')"
        :default-open="false"
        data-test="telegram-botfather-guide"
      >
        <template #icon>
          <span class="i-ph-book-open-text"></span>
        </template>
        <div class="tg-guide">
          <CommandSnippet
            command="/newbot"
            :label="t('telegramCenter.botFatherGuide.commandLabel')"
            prompt=""
            compact
          />
          <ol class="tg-guide__list">
            <li>
              <span class="tg-guide__num" aria-hidden="true">1</span>
              <span>{{ t('telegramCenter.botFatherGuide.step1') }}</span>
            </li>
            <li>
              <span class="tg-guide__num" aria-hidden="true">2</span>
              <span>{{ t('telegramCenter.botFatherGuide.step2') }}</span>
            </li>
            <li>
              <span class="tg-guide__num" aria-hidden="true">3</span>
              <span>{{ t('telegramCenter.botFatherGuide.step3') }}</span>
            </li>
          </ol>
        </div>
      </WorkbenchSection>

      <!-- Audit Panel -->
      <section ref="auditSectionRef" class="tg-center__audit-wrap">
        <TelegramAuditPanel
          :bots="bots"
          :events="auditEvents"
          :total="auditTotal"
          :page="auditPage"
          :total-pages="auditTotalPages"
          :loading="loadingAudit"
          :error="auditError"
          :filters="auditFilters"
          @update:filters="auditFilters = $event"
          @search="searchAudit"
          @page="loadAudit"
          @reset="resetAudit"
        />
      </section>

      <!-- Create / Edit / Clone Bot Drawer -->
      <TelegramBotDrawer
        v-model="showBotDrawer"
        :editing-bot="editingBot"
        :cloning-from="cloningBot"
        :saving="savingBot"
        :server-error="botDrawerError"
        @submit="submitBotForm"
      />

      <!-- Bindings & Pairing Wizard Drawer -->
      <TelegramBindingsDrawer
        :bot="managingBindingsBot"
        @close="managingBindingsBot = null"
        @changed="handleBindingsChanged"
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
            v-if="deleteError && !deleteInUseChannels.length"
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
                <strong>{{ ch.name }}</strong>
                <code v-if="ch.id">({{ ch.id }})</code>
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
import { computed, getCurrentInstance, onMounted, ref } from 'vue'
import {
  createTelegramBot,
  deleteTelegramBot,
  fetchTelegramAudit,
  fetchTelegramBots,
  normalizeTelegramOverview,
  syncTelegramBotCommands,
  testTelegramBot,
  toggleTelegramBot,
  updateTelegramBot
} from '../../api/telegram'
import {
  BaseBadge,
  BaseButton,
  BaseCallout,
  BaseModal,
  BeginnerTip,
  CommandSnippet,
  EmptyState,
  ErrorState,
  SectionCard,
  SkeletonList,
  WorkbenchSection
} from '../base'
import TelegramAuditPanel from '../telegram/TelegramAuditPanel.vue'
import TelegramBindingsDrawer from '../telegram/TelegramBindingsDrawer.vue'
import TelegramBotCard from '../telegram/TelegramBotCard.vue'
import TelegramBotDrawer from '../telegram/TelegramBotDrawer.vue'
import { computeAuditTimeBounds } from '../telegram/telegramModel'
import { useAccessControl } from '../../context/useAccessControl'
import { useI18n } from '../../i18n'

const AUDIT_PAGE_SIZE = 20

const { t } = useI18n()
const { actor, can, refreshActor } = useAccessControl()
const hasRouter = Boolean(getCurrentInstance()?.appContext.config.globalProperties.$router)

const denied = ref(false)
const bots = ref([])
const overview = ref(normalizeTelegramOverview(null, []))
const loadingBots = ref(false)
const botsError = ref('')

const workspaceStatus = computed(() => {
  const ov = overview.value
  if (ov.error_bots > 0) {
    return {
      tone: 'danger',
      label: t('telegramCenter.hero.statusSummary.attention', { count: ov.error_bots })
    }
  }
  if (ov.running_bots > 0) {
    return {
      tone: 'success',
      label: t('telegramCenter.hero.statusSummary.healthy', { count: ov.running_bots })
    }
  }
  if (ov.total_bots > 0) {
    return {
      tone: 'neutral',
      label: t('telegramCenter.hero.statusSummary.stopped')
    }
  }
  return {
    tone: 'neutral',
    label: t('telegramCenter.hero.statusSummary.idle')
  }
})

const togglingBotIds = ref(new Set())
const testingBotId = ref('')
const syncingBotId = ref('')
const feedbackBanner = ref(null)

const showBotDrawer = ref(false)
const editingBot = ref(null)
const cloningBot = ref(null)
const savingBot = ref(false)
const botDrawerError = ref('')

const managingBindingsBot = ref(null)

const deletingBot = ref(null)
const deleting = ref(false)
const deleteError = ref('')
const deleteInUseChannels = ref([])

const auditSectionRef = ref(null)
const auditEvents = ref([])
const auditTotal = ref(0)
const auditPage = ref(1)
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
  if (denied.value) return
  loadingBots.value = true
  botsError.value = ''
  try {
    const res = await fetchTelegramBots()
    bots.value = res.bots
    overview.value = res.overview
  } catch (err) {
    if (err?.status === 403 || err?.response?.status === 403) {
      denied.value = true
      return
    }
    botsError.value = err?.message || t('telegramCenter.bots.loadErrorTitle')
  } finally {
    loadingBots.value = false
  }
}

async function loadAudit(nextPage = 1, overrideFilters = null) {
  if (denied.value) return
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
    auditEvents.value = res.events
    auditTotal.value = res.total
    auditPage.value = res.page
    auditTotalPages.value = Math.max(1, res.total_pages)
  } catch (err) {
    auditError.value = err?.message || t('telegramCenter.feedback.actionFailed')
  } finally {
    loadingAudit.value = false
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
  auditFilters.value = { ...auditFilters.value, bot_id: bot.id }
  loadAudit(1, auditFilters.value)
  auditSectionRef.value?.scrollIntoView?.({ behavior: 'smooth' })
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
      await createTelegramBot(payload)
      feedbackBanner.value = { ok: true, message: t('telegramCenter.feedback.created', { name: payload.name }) }
    }
    showBotDrawer.value = false
    await loadAll()
  } catch (err) {
    botDrawerError.value = err?.message || t('telegramCenter.feedback.actionFailed')
  } finally {
    savingBot.value = false
  }
}

async function handleToggleBot(bot) {
  if (!bot?.id || togglingBotIds.value.has(bot.id)) return
  const nextEnabled = !bot.enabled
  const nextSet = new Set(togglingBotIds.value)
  nextSet.add(bot.id)
  togglingBotIds.value = nextSet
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
    feedbackBanner.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    const cleaned = new Set(togglingBotIds.value)
    cleaned.delete(bot.id)
    togglingBotIds.value = cleaned
  }
}

async function handleTestBot(bot) {
  if (!bot?.id || testingBotId.value) return
  testingBotId.value = bot.id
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
          error: result?.error || t('telegramCenter.feedback.actionFailed')
        })
      }
    }
    await loadBots()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    testingBotId.value = ''
  }
}

async function handleSyncCommands(bot) {
  if (!bot?.id || syncingBotId.value) return
  syncingBotId.value = bot.id
  feedbackBanner.value = null
  try {
    await syncTelegramBotCommands(bot.id)
    feedbackBanner.value = {
      ok: true,
      message: t('telegramCenter.feedback.commandsSynced', { name: bot.name })
    }
    await loadBots()
  } catch (err) {
    feedbackBanner.value = { ok: false, message: err?.message || t('telegramCenter.feedback.actionFailed') }
  } finally {
    syncingBotId.value = ''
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
      deleteError.value = err?.message || t('telegramCenter.feedback.actionFailed')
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
    denied.value = !can('system.admin')
    if (!denied.value) {
      await loadAll()
    }
  } catch (err) {
    botsError.value = err?.message || t('telegramCenter.bots.loadErrorTitle')
  }
})
</script>

<style scoped>
.tg-center {
  display: grid;
  gap: var(--space-5);
  min-width: 0;
}

.tg-center__hero-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-wrap: wrap;
  min-width: 0;
  max-width: 100%;
}

.tg-center__metrics {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: var(--space-2-5);
  margin: 0;
}

.tg-center__metric {
  display: grid;
  gap: var(--space-1);
  padding: var(--space-3);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  min-width: 0;
}

.tg-center__metric-label {
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.tg-center__metric-value {
  margin: 0;
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}

.tg-center__metric-value--success {
  color: var(--color-success-text);
}

.tg-center__metric-value--danger {
  color: var(--color-danger-text);
}

.tg-center__metric-value--warning {
  color: var(--color-warning-text);
}

.tg-bot-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.tg-empty {
  display: grid;
  gap: var(--space-4);
}

.tg-empty__guide {
  max-width: 24rem;
  width: 100%;
  margin: 0 auto;
}

.tg-empty__steps {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-3);
}

.tg-empty__step {
  display: grid;
  align-content: start;
  gap: var(--space-1-5);
  padding: var(--space-3-5);
  border-radius: var(--radius-card);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
}

.tg-empty__step-num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.tg-empty__step strong {
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.tg-empty__step p {
  margin: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  line-height: 1.5;
}

.tg-guide {
  display: grid;
  gap: var(--space-3);
}

.tg-guide__list {
  margin: 0;
  padding: 0;
  list-style: none;
  display: grid;
  gap: var(--space-2);
}

.tg-guide__list li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-2-5);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.55;
}

.tg-guide__num {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.375rem;
  height: 1.375rem;
  border-radius: var(--radius-full);
  background: var(--color-primary-50);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
}

.tg-center__audit-wrap {
  min-width: 0;
}

.tg-delete-dialog {
  display: grid;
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
  gap: var(--space-1);
  font-size: var(--text-xs);
}

.tg-delete-dialog__channels code {
  margin-left: var(--space-1);
  font-family: var(--font-mono);
  color: var(--color-text-tertiary);
}

.tg-delete-dialog__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  width: 100%;
  flex-wrap: wrap;
}

@media (max-width: 960px) {
  .tg-center__metrics {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .tg-bot-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .tg-center__hero-actions {
    width: 100%;
    justify-content: flex-start;
  }

  .tg-center__metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .tg-empty__steps {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
