<template>
  <div class="plugin-repositories-browser">
    <SkeletonList
      v-if="loading"
      variant="cards"
      :count="4"
      label="正在读取仓库源…"
    />

    <ErrorState
      v-else-if="loadError && !sources.length"
      title="读取失败"
      :message="loadError"
      :compact="mode === 'modal'"
      @retry="loadSources()"
    >
      <template v-if="mode === 'page'" #action>
        <div class="repository-empty-actions">
          <BaseButton variant="secondary" size="sm" @click="loadSources()">重试</BaseButton>
          <RouterLink class="btn btn--secondary btn--sm" to="/plugins/marketplace">去市场安装</RouterLink>
        </div>
      </template>
    </ErrorState>

    <template v-else-if="mode === 'modal' && inspectVisible && selectedSource">
      <div class="repository-detail" data-test="repository-source-inspect">
        <div class="repository-detail__header">
          <div class="repository-detail__eyebrow">
            <span>{{ purposeLabel(selectedSource.purpose) }}</span>
            <span :class="['repository-risk', { 'repository-risk--official': isOfficial(selectedSource) }]">
              {{ sourceKindLabel(selectedSource) }} · {{ selectedSource.risk_label || (locale === 'en-US' ? 'Risk Unlabeled' : '风险未标注') }}
            </span>
          </div>
        </div>

        <p v-if="selectedSource.last_error" class="repository-alert repository-alert--error">
          {{ locale === 'en-US' ? `Last refresh failed: ${selectedSource.last_error}` : `最近刷新失败：${selectedSource.last_error}` }}
        </p>

        <dl class="repository-detail__facts">
          <div>
            <dt>当前状态</dt>
            <dd>
              <span :class="['repository-state', `repository-state--${statusOf(selectedSource).tone}`]">
                {{ statusOf(selectedSource).label }}
              </span>
            </dd>
          </div>
          <div v-for="fact in selectedSummaryFacts" :key="fact.label">
            <dt>{{ fact.label }}</dt>
            <dd>{{ fact.value }}</dd>
          </div>
        </dl>

        <details class="repository-technical">
          <summary>技术详情</summary>
          <dl class="repository-detail__facts">
            <div
              v-for="fact in selectedTechnicalFacts"
              :key="fact.label"
              :class="{ 'repository-detail__fact-wide': fact.wide }"
            >
              <dt>{{ fact.label }}</dt>
              <dd>
                <code v-if="fact.code">{{ fact.value }}</code>
                <template v-else>{{ fact.value }}</template>
              </dd>
            </div>
          </dl>
        </details>

        <p class="repository-detail__notice">
          删除仓库源只会停止从该 Git 来源继续发现或刷新内容，不会卸载已经安装的插件。
          安装入口仍是市场目录。
        </p>
      </div>
    </template>

    <template v-else>
      <EmptyState
        v-if="!sources.length"
        title="还没有仓库源"
        description="下一步：新增一个市场索引或插件包来源。安装官方插件不必从这里开始，请先去市场。"
      >
        <template v-if="mode === 'page'" #action>
          <div class="repository-empty-actions">
            <BaseButton variant="primary" @click="openCreate">新增仓库源</BaseButton>
            <RouterLink class="btn btn--secondary" to="/plugins/marketplace">去市场安装</RouterLink>
          </div>
        </template>
      </EmptyState>

      <template v-else>
        <div class="repository-catalog-bar" data-test="repository-catalog-bar">
          <p class="repository-catalog-bar__summary">
            {{ locale === 'en-US' ? `${sources.length} repositories` : `共 ${sources.length} 个仓库源` }}
            <span v-if="failedCount > 0" class="repository-catalog-bar__failed">
              {{ locale === 'en-US' ? ` · ${failedCount} refresh failed` : ` · ${failedCount} 个刷新异常` }}
            </span>
          </p>
          <BaseButton
            variant="secondary"
            size="sm"
            :loading="refreshingAll"
            :disabled="refreshingAll || hasAnyRefreshing"
            data-test="repository-refresh-all"
            @click="refreshAll"
          >
            {{ refreshingAll ? '全部刷新中…' : '全部刷新' }}
          </BaseButton>
        </div>

        <section class="repository-catalog" aria-label="插件仓库源">
          <BaseListCard
            v-for="source in sources"
            :key="source.id"
            class="repository-card"
            clickable
            @click="openSource(source)"
          >
            <template #header-left>
              <span class="repository-card__name" :title="sourceDisplayName(source)">{{ sourceDisplayName(source) }}</span>
              <BaseBadge :tone="statusBadgeTone(source)" dot>{{ statusOf(source).label }}</BaseBadge>
            </template>
            <p class="repository-card__meta">{{ purposeLabel(source.purpose) }}</p>
            <p class="repository-card__url" :title="source.url">{{ source.url }}</p>
            <p
              v-if="source.last_error"
              class="repository-card__error"
              :title="source.last_error"
              data-test="repository-card-error"
            >
              {{ locale === 'en-US' ? `Refresh failed: ${source.last_error}` : `刷新失败：${source.last_error}` }}
            </p>
            <template #footer>
              <span class="repository-card__risk">{{ sourceKindLabel(source) }} · {{ source.risk_label || (locale === 'en-US' ? 'Risk Unlabeled' : '风险未标注') }}</span>
              <BaseButton
                variant="ghost"
                size="sm"
                class="repository-card__refresh"
                :loading="isRefreshing(source.id)"
                :disabled="isRefreshing(source.id) || refreshingAll"
                :data-test="`repository-card-refresh-${source.id}`"
                :aria-label="locale === 'en-US' ? `Refresh ${sourceDisplayName(source)}` : `刷新 ${sourceDisplayName(source)}`"
                @click.stop="refreshOne(source)"
              >
                {{ isRefreshing(source.id) ? '刷新中…' : '刷新' }}
              </BaseButton>
            </template>
          </BaseListCard>
        </section>
      </template>

      <BaseModal
        v-if="mode === 'page'"
        :model-value="inspectVisible && !!selectedSource"
        :title="selectedSource ? sourceDisplayName(selectedSource) : '仓库源'"
        :subtitle="selectedSource ? selectedSource.url : ''"
        size="md"
        show-footer
        @update:model-value="onInspectModalUpdate"
      >
        <div v-if="selectedSource" class="repository-detail" data-test="repository-source-inspect">
          <div class="repository-detail__header">
            <div class="repository-detail__eyebrow">
              <span>{{ purposeLabel(selectedSource.purpose) }}</span>
              <span :class="['repository-risk', { 'repository-risk--official': isOfficial(selectedSource) }]">
                {{ sourceKindLabel(selectedSource) }} · {{ selectedSource.risk_label || (locale === 'en-US' ? 'Risk Unlabeled' : '风险未标注') }}
              </span>
            </div>
          </div>

          <p v-if="selectedSource.last_error" class="repository-alert repository-alert--error">
            {{ locale === 'en-US' ? `Last refresh failed: ${selectedSource.last_error}` : `最近刷新失败：${selectedSource.last_error}` }}
          </p>

          <dl class="repository-detail__facts">
            <div>
              <dt>当前状态</dt>
              <dd>
                <span :class="['repository-state', `repository-state--${statusOf(selectedSource).tone}`]">
                  {{ statusOf(selectedSource).label }}
                </span>
              </dd>
            </div>
            <div v-for="fact in selectedSummaryFacts" :key="fact.label">
              <dt>{{ fact.label }}</dt>
              <dd>{{ fact.value }}</dd>
            </div>
          </dl>

          <details class="repository-technical">
            <summary>技术详情</summary>
            <dl class="repository-detail__facts">
              <div
                v-for="fact in selectedTechnicalFacts"
                :key="fact.label"
                :class="{ 'repository-detail__fact-wide': fact.wide }"
              >
                <dt>{{ fact.label }}</dt>
                <dd>
                  <code v-if="fact.code">{{ fact.value }}</code>
                  <template v-else>{{ fact.value }}</template>
                </dd>
              </div>
            </dl>
          </details>

          <p class="repository-detail__notice">
            删除仓库源只会停止从该 Git 来源继续发现或刷新内容，不会卸载已经安装的插件。
            <RouterLink to="/plugins">到已安装列表继续部署或发布</RouterLink>
          </p>
        </div>
        <template #footer>
          <BaseButton variant="ghost" size="sm" @click="closeInspect">关闭</BaseButton>
          <BaseButton
            variant="primary"
            size="sm"
            :loading="refreshingSelected"
            :disabled="refreshingSelected || refreshingAll"
            @click="refreshSelected"
          >
            {{ refreshingSelected ? '刷新中…' : '立即刷新' }}
          </BaseButton>
          <BaseButton
            v-if="selectedSource && !isOfficial(selectedSource)"
            variant="ghost"
            size="sm"
            @click="openEdit"
          >
            编辑
          </BaseButton>
          <BaseButton
            v-if="selectedSource && !isOfficial(selectedSource)"
            variant="danger-soft"
            size="sm"
            @click="openDeleteConfirm"
          >
            删除源
          </BaseButton>
        </template>
      </BaseModal>
    </template>

    <RepositorySourceForm
      v-if="showForm"
      :model-value="showForm"
      :source="editingSource"
      :saving="saving"
      @save="saveSource"
      @cancel="closeForm"
    />

    <DeleteConfirmDialog
      :show="confirmingDelete"
      title="删除仓库源？"
      message="将停止从该仓库源继续发现和刷新内容。此操作不会卸载已经安装的插件。"
      :name="selectedSource ? sourceDisplayName(selectedSource) : ''"
      confirm-text="确认删除源"
      :loading="saving"
      @confirm="removeSelected"
      @cancel="confirmingDelete = false"
    />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch, watchEffect } from 'vue'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { locale } from '../../i18n'
import {
  createRepositorySource,
  deleteRepositorySource,
  fetchRepositorySources,
  refreshRepositorySource,
  updateRepositorySource
} from '../../api/pluginRepositories'
import RepositorySourceForm from './RepositorySourceForm.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import SkeletonList from '../base/SkeletonList.vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseListCard from '../base/BaseListCard.vue'
import BaseModal from '../base/BaseModal.vue'
import { repositorySourceStatus, repositoryStatusBadgeTone } from '../../utils/pluginSourceStatus'
import { messageStore } from '../../stores/messages'

const props = defineProps({
  mode: {
    type: String,
    default: 'page',
    validator: (value) => ['page', 'modal'].includes(value)
  },
  allowPreview: {
    type: Boolean,
    default: false
  },
  active: {
    type: Boolean,
    default: true
  }
})

const emit = defineEmits(['updated', 'state-change'])

const sources = ref([])
const selectedId = ref('')
const loading = ref(false)
const saving = ref(false)
const refreshingAll = ref(false)
const refreshingMap = reactive({})
const loadError = ref('')
const showForm = ref(false)
const editingSource = ref(null)
const confirmingDelete = ref(false)
const inspectVisible = ref(false)

let loadToken = 0

const selectedSource = computed(() => sources.value.find((source) => source.id === selectedId.value) || null)
const hasAnyRefreshing = computed(() => Object.values(refreshingMap).some(Boolean))
const refreshingSelected = computed(() => Boolean(selectedSource.value?.id && refreshingMap[selectedSource.value.id]))
const failedCount = computed(() => sources.value.filter((source) => Boolean(source?.last_error)).length)

const selectedSummaryFacts = computed(() => {
  const source = selectedSource.value
  if (!source) return []
  return [
    { label: '最近完成', value: formatDate(source.last_completed_at) },
    { label: '用途', value: purposeLabel(source.purpose) },
    { label: 'Git 凭据', value: source.credential_configured ? '已配置' : '未配置' }
  ]
})

const selectedTechnicalFacts = computed(() => {
  const source = selectedSource.value
  if (!source) return []
  return [
    { label: '配置引用', value: `${source.ref_kind === 'tag' ? '标签' : '分支'} / ${source.ref_name}` },
    { label: '配置修订', value: source.config_revision || 0 },
    { label: '解析提交 OID', value: source.current_resolved_oid || '尚未解析', wide: true, code: true },
    { label: '当前快照', value: source.current_snapshot || '—' },
    { label: '签名身份', value: source.signer_key_id || '未配置' },
    { label: '签名指纹', value: source.signer_fingerprint || '—', wide: true, code: true },
    { label: '刷新间隔', value: formatInterval(source.refresh_interval_ns) }
  ]
})

watchEffect(() => {
  emit('state-change', {
    inspectVisible: inspectVisible.value,
    selectedSource: selectedSource.value,
    refreshingSelected: refreshingSelected.value,
    refreshingAll: refreshingAll.value,
    hasSources: sources.value.length > 0
  })
})

watch(() => props.active, (isActive) => {
  if (isActive) {
    loadSources()
  } else {
    resetTransientState()
  }
}, { immediate: true })

onBeforeUnmount(() => {
  loadToken += 1
})

function resetTransientState() {
  loadToken += 1
  selectedId.value = ''
  inspectVisible.value = false
  showForm.value = false
  editingSource.value = null
  confirmingDelete.value = false
  loadError.value = ''
  loading.value = false
}

async function loadSources(preferredId = selectedId.value, { silent = false } = {}) {
  const token = ++loadToken
  if (!silent) {
    loading.value = true
    loadError.value = ''
  }
  try {
    const nextSources = await fetchRepositorySources()
    if (token !== loadToken) return
    sources.value = nextSources
    loadError.value = ''
    const keep = sources.value.some((source) => source.id === preferredId) ? preferredId : ''
    selectedId.value = keep
    if (!keep) inspectVisible.value = false
  } catch (cause) {
    if (token !== loadToken) return
    if (props.allowPreview) {
      // Explicit preview entry (?preview=1) on the standalone page only.
      applyPreviewSources()
      loadError.value = ''
    } else if (!silent || !sources.value.length) {
      sources.value = []
      loadError.value = sanitizePluginText(cause?.message || '读取仓库源失败，请稍后重试')
    }
  } finally {
    if (token === loadToken && !silent) {
      loading.value = false
    }
  }
}

function applyPreviewSources() {
  sources.value = [
    {
      id: 'official-market',
      kind: 'official',
      purpose: 'market',
      name: '官方市场',
      url: 'https://git.example.com/official/market.git',
      ref_kind: 'tag',
      ref_name: 'v1.0.0',
      risk_label: 'official',
      last_result: 'succeeded',
      last_error: '',
      current_resolved_oid: 'preview-oid',
      current_snapshot: 'preview-snapshot',
      last_completed_at: new Date().toISOString()
    },
    {
      id: 'team-plugins',
      kind: 'custom',
      purpose: 'plugin',
      name: '团队插件仓库',
      url: 'https://git.example.com/team/plugins.git',
      ref_kind: 'branch',
      ref_name: 'main',
      risk_label: '需复核',
      last_result: 'succeeded',
      last_error: '',
      current_resolved_oid: 'preview-team-oid',
      current_snapshot: 'preview-team-snapshot',
      last_completed_at: new Date().toISOString()
    }
  ]
}

function isRefreshing(id) {
  return Boolean(id && refreshingMap[id])
}

function openSource(source) {
  if (!source?.id) return
  selectedId.value = source.id
  inspectVisible.value = true
}

function closeInspect() {
  inspectVisible.value = false
  if (props.mode === 'modal') {
    selectedId.value = ''
  }
}

function onInspectModalUpdate(open) {
  inspectVisible.value = open
}

function openCreate() {
  editingSource.value = null
  showForm.value = true
}

function openEdit() {
  if (!selectedSource.value || isOfficial(selectedSource.value)) return
  editingSource.value = selectedSource.value
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editingSource.value = null
}

function openDeleteConfirm() {
  if (!selectedSource.value || isOfficial(selectedSource.value)) return
  confirmingDelete.value = true
}

async function saveSource(payload) {
  saving.value = true
  try {
    const updating = Boolean(editingSource.value)
    const source = updating
      ? await updateRepositorySource(editingSource.value.id, { ...payload, config_revision: editingSource.value.config_revision })
      : await createRepositorySource(payload)
    closeForm()
    await loadSources(source?.id, { silent: sources.value.length > 0 })
    if (props.mode === 'modal' && source?.id) {
      selectedId.value = source.id
      inspectVisible.value = true
    }
    messageStore.success(updating ? '仓库源已更新' : '仓库源已创建')
    emit('updated')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || '保存仓库源失败'))
  } finally {
    saving.value = false
  }
}

async function refreshOne(source) {
  const id = String(source?.id || '').trim()
  if (!id || refreshingMap[id] || refreshingAll.value) return
  refreshingMap[id] = true
  try {
    await refreshRepositorySource(id)
    await loadSources(selectedId.value, { silent: true })
    messageStore.success('仓库源已刷新')
    emit('updated')
  } catch (cause) {
    messageStore.error(sanitizePluginText(cause?.message || '刷新仓库源失败'))
  } finally {
    delete refreshingMap[id]
  }
}

async function refreshSelected() {
  if (!selectedSource.value) return
  await refreshOne(selectedSource.value)
}

async function refreshAll() {
  if (refreshingAll.value || hasAnyRefreshing.value || !sources.value.length) return
  const targets = [...sources.value]
  refreshingAll.value = true
  for (const source of targets) {
    if (source?.id) refreshingMap[source.id] = true
  }
  try {
    const results = await Promise.allSettled(
      targets.map((source) => refreshRepositorySource(source.id))
    )
    const failed = results.filter((item) => item.status === 'rejected')
    const succeededCount = results.length - failed.length
    await loadSources(selectedId.value, { silent: true })
    if (failed.length === 0) {
      messageStore.success('全部仓库源已刷新')
    } else if (succeededCount > 0) {
      messageStore.warning(`已刷新 ${succeededCount} 个仓库源，${failed.length} 个失败`)
    } else {
      const firstError = sanitizePluginText(failed[0]?.reason?.message || '刷新仓库源失败')
      messageStore.error(firstError)
    }
    emit('updated')
  } finally {
    for (const source of targets) {
      if (source?.id) delete refreshingMap[source.id]
    }
    refreshingAll.value = false
  }
}

async function removeSelected() {
  if (!selectedSource.value || isOfficial(selectedSource.value)) return
  const id = selectedSource.value.id
  saving.value = true
  try {
    await deleteRepositorySource(id)
    confirmingDelete.value = false
    selectedId.value = ''
    inspectVisible.value = false
    await loadSources('', { silent: false })
    messageStore.success('仓库源已删除')
    emit('updated')
  } catch (cause) {
    confirmingDelete.value = false
    messageStore.error(sanitizePluginText(cause?.message || '删除仓库源失败'))
  } finally {
    saving.value = false
  }
}

function isOfficial(source) {
  return source?.kind === 'official'
}

function purposeLabel(purpose) {
  if (locale.value === 'en-US') return purpose === 'plugin' ? 'Plugin Package' : 'Marketplace Index'
  return purpose === 'plugin' ? '插件包' : '市场索引'
}

function sourceKindLabel(source) {
  if (locale.value === 'en-US') return isOfficial(source) ? 'Official' : 'Custom'
  return isOfficial(source) ? '官方来源' : '自定义来源'
}

function sourceDisplayName(source) {
  return String(source?.name || source?.id || (locale.value === 'en-US' ? 'Unnamed Source' : '未命名来源')).trim()
}

function statusOf(source) {
  return repositorySourceStatus(source, { refreshing: isRefreshing(source?.id) })
}

function statusBadgeTone(source) {
  return repositoryStatusBadgeTone(statusOf(source))
}

function formatInterval(value) {
  const nanoseconds = Number(value) || 0
  if (nanoseconds <= 0) return locale.value === 'en-US' ? 'Manual only' : '不自动刷新'
  const minutes = nanoseconds / 60_000_000_000
  if (minutes >= 60 && Number.isInteger(minutes / 60)) {
    return locale.value === 'en-US' ? `${minutes / 60}h` : `${minutes / 60} 小时`
  }
  if (Number.isInteger(minutes)) {
    return locale.value === 'en-US' ? `${minutes}m` : `${minutes} 分钟`
  }
  return `${nanoseconds} ns`
}

function formatDate(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString(locale.value)
}

defineExpose({
  loadSources,
  openCreate,
  openEdit,
  closeInspect,
  refreshSelected,
  refreshAll,
  openDeleteConfirm
})
</script>

<style scoped>
.plugin-repositories-browser {
  min-width: 0;
}

.repository-empty-actions {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.repository-catalog-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-3);
}

.repository-catalog-bar__summary {
  margin: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

.repository-catalog-bar__failed {
  color: var(--color-danger);
  font-weight: var(--font-medium);
}

.repository-catalog {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(17rem, 1fr));
  gap: 0.75rem;
  padding: var(--space-1) var(--space-1) var(--space-3);
  margin: calc(-1 * var(--space-1)) calc(-1 * var(--space-1)) calc(-1 * var(--space-1));
}

.repository-card :deep(.base-list-card__header-left) {
  flex-wrap: nowrap;
  min-width: 0;
  flex: 1;
}

.repository-card__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.9375rem;
  font-weight: 700;
  color: var(--color-text-primary);
}

.repository-card__meta,
.repository-card__url,
.repository-card__risk {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-muted);
  font-size: 0.8125rem;
}

.repository-card__url {
  font-family: var(--font-mono);
  font-size: 0.75rem;
}

.repository-card__error {
  margin: 0;
  padding: var(--space-1-5, 0.375rem) var(--space-2);
  border-radius: var(--radius-sm);
  background: var(--color-danger-subtle);
  color: var(--color-danger);
  font-size: var(--text-xs);
  line-height: 1.4;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
}

.repository-card__risk {
  flex: 1;
}

.repository-card__refresh {
  flex-shrink: 0;
}

.repository-card :deep(.base-list-card__footer) {
  align-items: center;
  justify-content: space-between;
  flex-wrap: nowrap;
  gap: var(--space-2);
  padding-top: 0.45rem;
  border-top: 1px solid var(--color-border-subtle);
}

.repository-detail { min-width: 0; }
.repository-detail__header { padding-bottom: var(--space-3); border-bottom: 1px solid var(--color-border-subtle); }
.repository-detail__eyebrow { display: flex; flex-wrap: wrap; gap: var(--space-2); color: var(--color-text-muted); font-size: var(--text-xs); }
.repository-risk { padding: 1px 7px; border-radius: var(--radius-full); background: var(--color-warning-subtle); color: var(--color-warning); }
.repository-risk--official { background: var(--color-success-subtle); color: var(--color-success); }

.repository-detail__facts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: var(--space-3) 0 0; }
.repository-detail__facts > div { min-width: 0; padding: 0.4rem 0; border-bottom: 1px solid var(--color-border-subtle); }
.repository-detail__facts > div:nth-child(odd):not(.repository-detail__fact-wide) { padding-right: var(--space-5); }
.repository-detail__facts dt { color: var(--color-text-muted); font-size: var(--text-xs); }
.repository-detail__facts dd { margin: 2px 0 0; color: var(--color-text-primary); font-size: var(--text-sm); overflow-wrap: anywhere; }
.repository-detail__facts code { font-size: var(--text-xs); }
.repository-detail__fact-wide { grid-column: 1 / -1; }
.repository-state { color: var(--color-text-secondary); }
.repository-state--current { color: var(--color-success); }
.repository-state--error { color: var(--color-danger); }
.repository-state--pending { color: var(--color-warning); }
.repository-technical { margin-top: var(--space-3); }
.repository-technical summary { cursor: pointer; color: var(--color-text-secondary); font-size: var(--text-sm); }
.repository-detail__notice { margin: var(--space-3) 0 0; color: var(--color-text-muted); font-size: var(--text-xs); }
.repository-detail__notice a { color: var(--color-primary); text-decoration: none; }
.repository-detail__notice a:hover { text-decoration: underline; }

.repository-alert { display: flex; gap: var(--space-2); margin: var(--space-3) 0 0; padding: var(--space-3); border-radius: var(--radius-md); font-size: var(--text-sm); }
.repository-alert--error { background: var(--color-danger-subtle); color: var(--color-danger); }

@media (max-width: 760px) {
  .repository-detail__facts { grid-template-columns: 1fr; }
  .repository-detail__fact-wide { grid-column: auto; }
  .repository-detail__facts > div:nth-child(odd):not(.repository-detail__fact-wide) { padding-right: 0; }
}
</style>
