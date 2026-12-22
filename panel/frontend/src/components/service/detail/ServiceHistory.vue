<template>
  <SectionCard :title="t('serviceCenter.history.title')" data-testid="service-history">
    <template #actions>
      <BaseButton variant="secondary" size="sm" :loading="loading" @click="refresh">{{ t('serviceCenter.history.refresh') }}</BaseButton>
    </template>
    <div class="history">
      <BaseCallout v-if="error" tone="warning">{{ error }}</BaseCallout>
      <BaseCallout v-if="outcome" tone="success" role="status">{{ outcome }}</BaseCallout>
      <template v-if="history">
        <span>{{ t('serviceCenter.history.retentionHint', { time: earliest }) }}</span>
        <BaseCallout v-if="!history.can_restore" tone="info">{{ t('serviceCenter.history.adminOnlyNotice') }}</BaseCallout>
        <BaseButton v-else-if="service.enabled && !service.cutover && !service.deletion" variant="secondary" size="sm" @click="review('unpublished')">
          {{ t('serviceCenter.history.unpublishKeepConfig') }}
        </BaseButton>
        <p v-if="!history.items.length">{{ t('serviceCenter.history.empty') }}</p>
        <article v-for="entry in history.items.slice(0, limit)" :key="entry.version">
          <div class="history__line">
            <strong>{{ date(entry.created_at) }}</strong>
            <BaseBadge :tone="entry.version === history.current_version ? 'primary' : 'neutral'">{{ status(entry.status) }}</BaseBadge>
            <span v-if="entry.version === history.current_version">{{ t('serviceCenter.history.currentBadge') }}</span>
          </div>
          <span>{{ entry.source }} · {{ entry.actor || '—' }} · {{ actionLabel(entry.action) }} · {{ entry.version }}</span>
          <div v-if="entry.changed_fields?.length">{{ entry.changed_fields.map(fieldLabel).join(' · ') }}</div>
          <div v-if="entry.operation_id">{{ t('serviceCenter.history.operationLabel') }} · <CopyField inline :value="entry.operation_id" /></div>
          <span v-for="node in entry.nodes" :key="node.agent_id">{{ node.agent_id }} · r{{ node.revision }} · {{ status(node.state) }}</span>
          <div v-if="entry.reason && entry.reason !== 'current_version'">{{ reason(entry.reason) }}</div>
          <details v-if="history.can_restore && entry.version !== history.current_version">
            <summary>{{ t('serviceCenter.history.compareSummary') }}</summary>
            <ServiceImpact :impact="{ before: current?.config, after: entry.config, affected_agents: entry.nodes?.map(n => n.agent_id) }" compare />
          </details>
          <div class="history__line">
            <BaseButton v-if="history.can_restore && entry.restorable" variant="secondary" size="sm" data-testid="preview-restore" @click="review(entry.version)">
              {{ t('serviceCenter.history.previewRestore') }}
            </BaseButton>
            <BaseButton v-if="entry.version === history.current_version && ['failed', 'pending', 'degraded'].includes(service.status)" variant="secondary" size="sm" @click="$emit('retry')">
              {{ t('serviceCenter.history.retryDeployment') }}
            </BaseButton>
          </div>
        </article>
        <BaseButton v-if="limit < history.items.length" variant="ghost" @click="limit += 20">{{ t('serviceCenter.history.loadMore') }}</BaseButton>
      </template>
    </div>
    <BaseModal :model-value="!!target" :title="t('serviceCenter.history.restoreModalTitle')" :prevent-close="saving" show-footer @update:model-value="close">
      <div class="history">
        <BaseCallout tone="warning">
          {{ t('serviceCenter.history.restoreWarning') }}
        </BaseCallout>
        <div v-if="previewing" role="status">{{ t('serviceCenter.history.checkingDependencies') }}</div>
        <BaseCallout v-if="reviewError" tone="danger" role="alert">{{ reviewError }}</BaseCallout>
        <ServiceImpact v-if="preview" :impact="preview.impact" compare />
      </div>
      <template #footer>
        <BaseButton variant="secondary" :disabled="saving" @click="close">{{ t('common.cancel') }}</BaseButton>
        <BaseButton variant="primary" :loading="saving" :disabled="!preview?.plan_token || !!reviewError" data-testid="apply-restore" @click="apply">
          {{ t('serviceCenter.history.applyRestore') }}
        </BaseButton>
      </template>
    </BaseModal>
  </SectionCard>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useQueryClient } from '@tanstack/vue-query'
import { fetchServiceHistory, restoreService } from '../../../api'
import { useI18n } from '../../../i18n'
import { BaseBadge, BaseButton, BaseCallout, BaseModal, CopyField, SectionCard } from '../../base'
import { TRACKED_PATHS } from '../editor/serviceDiff'
import ServiceImpact from '../editor/ServiceImpact.vue'
import { protectionError, writeOptions } from '../editor/serviceChanges'

const props = defineProps({ service: { type: Object, required: true } })
const emit = defineEmits(['refresh', 'retry'])
const { isEnglish: en, t } = useI18n()
const qc = useQueryClient()
const history = ref(null)
const loading = ref(false)
const limit = ref(20)
const error = ref('')
const outcome = ref('')
const previewing = ref(false)
const saving = ref(false)
const target = ref(null)
const preview = ref(null)
const reviewError = ref('')
const current = computed(() => history.value?.items.find(row => row.version === history.value.current_version))
const earliest = computed(() => date(history.value?.items.filter(row => row.restorable).at(-1)?.created_at))
const date = value => value ? new Date(value).toLocaleString(en.value ? 'en-US' : 'zh-CN') : '—'

function translateOrFallback(key, fallback) {
  const translated = t(key)
  return translated === key ? fallback : translated
}

const status = value => value ? translateOrFallback(`serviceCenter.history.statuses.${value}`, value) : '—'

function actionLabel(action = '') {
  if (!action) return '—'
  const fallback = en.value ? action.replace(/^service\./, '').replace(/[_.]/g, ' ') : action
  return translateOrFallback(`serviceCenter.history.actions.${action}`, fallback)
}

function fieldLabel(key) {
  if (key === 'options') return t('serviceCenter.history.advancedSettingsField')
  const field = TRACKED_PATHS.find(item => item.key === key)
  return field ? t(field.labelKey) : key
}

function reason(code) {
  if (!code) return ''
  return translateOrFallback(`serviceCenter.history.reasons.${code}`, code)
}

let sequence = 0
async function load() {
  const seq = ++sequence
  loading.value = true
  error.value = ''
  try {
    const result = await fetchServiceHistory(props.service.id)
    if (sequence === seq) history.value = result
  } catch (err) {
    if (sequence !== seq) return
    history.value = null
    error.value = err.status === 403 ? reason('permission_denied') : t('serviceCenter.history.loadError')
  } finally {
    if (sequence === seq) loading.value = false
  }
}
function refresh() {
  emit('refresh')
  load()
}
watch(() => [props.service.id, props.service.version, props.service.status].join('/'), (_, old) => {
  if (old && old.split('/')[0] !== String(props.service.id)) {
    close()
    outcome.value = ''
    history.value = null
  }
  load()
}, { immediate: true })

function close() {
  target.value = null
  preview.value = null
  reviewError.value = ''
}

async function review(version) {
  close()
  target.value = { id: props.service.id, version, options: writeOptions({ version: history.value.current_version }) }
  const selected = target.value
  previewing.value = true
  try {
    const plan = await restoreService(selected.id, version, { version: selected.options.version, preview: true })
    if (target.value !== selected) return
    if (!plan.valid || !plan.plan_token) {
      reviewError.value = protectionError(plan, en.value)
      return
    }
    preview.value = plan
  } catch (err) {
    if (target.value === selected) reviewError.value = protectionError(err, en.value)
  } finally {
    if (target.value === selected) previewing.value = false
  }
}

async function apply() {
  if (!preview.value?.plan_token || saving.value) return
  const selected = target.value
  saving.value = true
  try {
    const result = await restoreService(selected.id, selected.version, { ...selected.options, planToken: preview.value.plan_token })
    qc.invalidateQueries({ queryKey: ['services'] })
    qc.invalidateQueries({ queryKey: ['agents'] })
    if (target.value !== selected) return
    close()
    outcome.value = [t('serviceCenter.history.savedOutcome'), result.service?.version].filter(Boolean).join(' ')
    refresh()
  } catch (err) {
    if (target.value === selected) reviewError.value = protectionError(err, en.value)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.history, .history article { display: grid; min-width: 0; gap: var(--space-3); justify-items: start; font-size: var(--text-sm); line-height: 1.55; overflow-wrap: anywhere; }
.history article { width: 100%; border-top: 1px solid var(--color-border); padding-top: var(--space-4); gap: var(--space-2); }
.history span { color: var(--color-text-secondary); }
.history__line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.history summary { cursor: pointer; color: var(--color-primary); padding-block: var(--space-2); }
.history details, .history article > div { max-width: 100%; }
</style>
