<template>
  <SectionCard
    v-if="migration || loadError"
    class="migration-panel"
    :title="title"
    :aria-label="title"
    :description="migration && !migration.enabled ? t('infra.pki.autoMigrationDesc') : ''"
  >
    <template #actions>
      <BaseButton v-if="!migration || loadError" variant="secondary" @click="refresh">{{ t('infra.common.retry') }}</BaseButton>
      <BaseButton v-else-if="!migration.enabled" :loading="busy" :disabled="busy" @click="enable">
        {{ t('infra.pki.autoMigrationEnableBtn') }}
      </BaseButton>
      <PkiStatusBadge
        v-else
        :status="migration.mode === 'strict' ? 'active' : 'info'"
        :label="migration.mode === 'strict' ? t('infra.pki.autoMigrationStrict') : t('infra.pki.autoMigrationCompat')"
      />
    </template>
    <div v-if="error || loadError" class="migration-error" role="alert">{{ error || loadError }}</div>
    <template v-if="migration?.enabled">
      <div class="migration-progress" role="status">
        <strong v-if="!strictActive">{{ phaseLabel(migration.phase) }}</strong>
        <span>{{ t('infra.pki.autoMigrationReadyCount', { ready: migration.ready, required: migration.required }) }}</span>
      </div>
      <div v-if="progress != null" class="migration-meter" aria-hidden="true">
        <span :style="{ width: progress + '%' }" :class="{ 'is-ready': progress === 100 }"></span>
      </div>
      <ul v-if="migration.blockers?.length" class="migration-blockers" :aria-label="t('infra.pki.autoMigrationBlockersAria')">
        <li v-for="(blocker, index) in migration.blockers" :key="index">
          <div>
            <strong :title="blocker.agent_id || undefined">
              <span class="i-ph-warning-circle-fill" aria-hidden="true"></span>
              {{ agentDisplayName(blocker.agent_id) || kindLabel(blocker.kind) || t('infra.pki.autoMigrationControlPlane') }}
            </strong>
            <span v-if="blocker.resource" class="migration-detail">{{ blocker.resource }}</span>
          </div>
          <span>{{ reasonLabel(blocker.code) }}</span>
          <time v-if="proofTime(blocker.last_proof)" :datetime="blocker.last_proof">
            {{ t('infra.pki.autoMigrationLastHandshake', { time: proofTime(blocker.last_proof) }) }}
          </time>
        </li>
      </ul>
    </template>
  </SectionCard>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import SectionCard from '../base/SectionCard.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { api } from '../../api/client'
import { formatPanelDateTime } from '../../utils/panelDateTime.js'
import { useI18n } from '../../i18n/index.js'

defineProps({
  agentDisplayName: { type: Function, default: (id) => id }
})

const emit = defineEmits(['attention'])
const { t } = useI18n()

const migration = ref(null)
const progress = computed(() => {
  const { ready, required } = migration.value || {}
  if (!Number.isFinite(ready) || !Number.isFinite(required) || required <= 0) return null
  return Math.max(0, Math.min(100, ready / required * 100))
})
// Live readiness can return to applying_strict after the irreversible commit.
const strictActive = computed(() => {
  const status = migration.value
  return status?.enabled && status.mode === 'strict' && (Boolean(status.strict_committed_at) || status.phase === 'complete')
})
const title = computed(() => strictActive.value ? t('infra.pki.transportStatusTitle') : t('infra.pki.autoMigrationTitle'))
const busy = ref(false)
const error = ref('')
const loadError = ref('')
const attention = computed(() => {
  if (error.value || loadError.value) return t('infra.pki.autoMigrationRefreshError')
  const count = migration.value?.blockers?.length
  if (count) return t('infra.pki.migrationProblem', { count })
  if (migration.value?.enabled && !strictActive.value) return phaseLabel(migration.value.phase)
  return ''
})
watch(attention, text => emit('attention', text))

let timer = 0
let refreshing = false
const requests = new AbortController()

function lookupOrFallback(prefix, code, fallback) {
  const key = `${prefix}.${code}`
  const translated = t(key)
  return translated === key ? fallback : translated
}

function phaseLabel(phase) {
  if (!phase) return t('infra.pki.autoMigrationChecking')
  return lookupOrFallback('infra.pki.autoMigrationPhases', phase, t('infra.pki.autoMigrationChecking'))
}

function kindLabel(kind) {
  if (!kind) return ''
  return lookupOrFallback('infra.pki.autoMigrationKinds', kind, '')
}

function reasonLabel(code) {
  if (!code) return t('infra.pki.autoMigrationDefaultReason')
  return lookupOrFallback('infra.pki.autoMigrationReasons', code, t('infra.pki.autoMigrationDefaultReason'))
}

function proofTime(value) {
  if (!value || value.startsWith('0001-')) return ''
  const time = new Date(value)
  return Number.isNaN(time.getTime()) ? '' : formatPanelDateTime(time)
}

function scheduleRefresh() {
  window.clearTimeout(timer)
  if (!requests.signal.aborted) {
    const pending = loadError.value || (migration.value?.enabled && migration.value.phase !== 'complete')
    timer = window.setTimeout(refresh, pending ? 5000 : 30000)
  }
}

async function refresh() {
  if (refreshing || busy.value) return
  refreshing = true
  const previous = migration.value
  try {
    const { data } = await api.get('/pki/control-migration', { signal: requests.signal })
    if (!busy.value && migration.value === previous && data?.migration) migration.value = data.migration
    loadError.value = ''
  } catch (cause) {
    if (!requests.signal.aborted && (cause.status || cause.response?.status) !== 404) {
      loadError.value = t('infra.pki.autoMigrationRefreshError')
    }
  } finally {
    refreshing = false
    scheduleRefresh()
  }
}

async function enable() {
  if (busy.value || migration.value?.enabled) return
  busy.value = true
  error.value = ''
  try {
    const { data } = await api.post('/pki/control-migration/enable', {}, { signal: requests.signal })
    migration.value = data.migration
    loadError.value = ''
  } catch (cause) {
    if (!requests.signal.aborted) error.value = cause.response?.data?.message || t('infra.pki.autoMigrationEnableError')
  } finally {
    busy.value = false
    scheduleRefresh()
  }
}

defineExpose({ refresh })

onMounted(refresh)
onUnmounted(() => {
  requests.abort()
  window.clearTimeout(timer)
})
</script>

<style scoped>
.migration-panel :deep(.section-block__body:empty) { display: none; }

.migration-progress {
  align-items: center;
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--space-2) var(--space-4);
  color: var(--color-text-primary);
}

.migration-meter {
  width: 100%;
  margin-block: var(--space-2) var(--space-3);
  height: 0.375rem;
  overflow: hidden;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
}
.migration-meter span { display: block; height: 100%; background: var(--color-primary); border-radius: inherit; }
.migration-meter span.is-ready { background: var(--color-success-solid); }
.migration-progress span {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.migration-blockers {
  display: grid;
  gap: 8px;
  list-style: none;
  margin: 0;
  padding: 0;
}

.migration-blockers li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 14px;
  padding-block: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-sm);
  overflow-wrap: anywhere;
}

.migration-blockers strong span { vertical-align: -0.15em; margin-right: var(--space-1); color: var(--color-warning-text); }
.migration-blockers time { margin-left: auto; color: var(--color-text-secondary); font-size: var(--text-xs); font-variant-numeric: tabular-nums; }
.migration-detail {
  margin-inline-start: 6px;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}

.migration-error {
  color: var(--color-danger-text);
  font-size: var(--text-sm);
}

.migration-blockers time {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  margin-left: auto;
}
</style>
