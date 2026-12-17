<template>
  <div class="agents-page" :class="{ 'agents-page--bulk-active': bulkBarVisible }">
    <header class="agents-page__header">
      <div class="agents-page__header-left">
        <h1 class="agents-page__title">{{ t('agents.page.title') }}</h1>
        <p class="agents-page__subtitle" data-testid="agents-subtitle">{{ subtitleText }}</p>
      </div>
      <div class="agents-page__header-right">
        <BaseButton
          variant="secondary"
          class="agents-page__refresh"
          data-testid="agents-refresh"
          :disabled="isFetching"
          :title="isFetching ? t('agents.page.refreshing') : t('agents.page.refreshTitle')"
          @click="refreshAgents"
        >
          <svg v-if="!isFetching" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
          <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 12a9 9 0 1 1-6.219-8.56"/></svg>
          <span class="btn-text">{{ isFetching ? t('agents.page.refreshing') : t('agents.page.refresh') }}</span>
        </BaseButton>
        <a
          :title="t('agents.page.docs')"
          class="btn btn-secondary docs-link agents-page__docs-link"
          :href="DOC_LINKS.agents"
          target="_blank"
          rel="noopener"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/>
          </svg>
          <span class="btn-text">{{ t('agents.page.docs') }}</span>
        </a>
        <BaseButton
          v-if="canBulk"
          variant="secondary"
          class="agents-page__bulk-toggle"
          :class="{ 'is-active': bulkMode }"
          :aria-pressed="bulkMode ? 'true' : 'false'"
          :title="t('agents.page.bulkTitle')"
          data-testid="agents-bulk-toggle"
          @click="toggleBulkMode"
        >
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
            <rect x="3" y="3" width="7" height="7" rx="1.5"/><path d="m5 6.5 1.2 1.2L8.5 5"/>
            <line x1="13" y1="6.5" x2="21" y2="6.5"/>
            <rect x="3" y="14" width="7" height="7" rx="1.5"/>
            <line x1="13" y1="17.5" x2="21" y2="17.5"/>
          </svg>
          <span class="btn-text">{{ bulkMode ? t('agents.page.exitBulk') : t('agents.page.bulk') }}</span>
        </BaseButton>
        <BaseButton v-if="selectedAgentId" variant="secondary" :disabled="applying" @click="handleApply">
          <svg v-if="!applying" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" aria-hidden="true"><polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/></svg>
          <svg v-else width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 12a9 9 0 1 1-6.219-8.56"/></svg>
          {{ applying ? t('agents.page.pushing') : t('agents.page.pushConfig') }}
        </BaseButton>
        <BaseButton variant="primary" data-testid="agents-join-btn" @click="openJoinModal">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" aria-hidden="true">
            <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
          </svg>
          {{ t('agents.page.addNode') }}
        </BaseButton>
      </div>
    </header>

    <OperationStatusList />

    <!-- Needs-upgrade gate banner -->
    <BaseCallout
      v-if="needsUpgradeAgents.length"
      tone="warning"
      class="agents-page__upgrade-banner"
      data-testid="agents-upgrade-banner"
      :title="t('agents.upgrade.bannerTitle', { count: needsUpgradeAgents.length })"
    >
      <p>{{ t('agents.upgrade.bannerBody') }}</p>
      <p class="agents-page__upgrade-nodes" data-testid="agents-upgrade-banner-nodes">{{ upgradeBannerNodesText }}</p>
      <template #actions>
        <BaseButton
          variant="secondary"
          size="sm"
          data-testid="agents-upgrade-guide-btn"
          @click="upgradeGuideOpen = true"
        >
          {{ t('agents.upgrade.openGuide') }}
        </BaseButton>
        <BaseButton
          v-if="needsUpgradeAgents.length === 1"
          variant="ghost"
          size="sm"
          data-testid="agents-upgrade-view-node"
          @click="router.push(`/agents/${needsUpgradeAgents[0].id}`)"
        >
          {{ t('agents.upgrade.viewNode') }}
        </BaseButton>
      </template>
    </BaseCallout>

    <!-- Filter Bar -->
    <AgentFilterBar
      v-model:view="view"
      v-model:search-query="searchQuery"
      v-model:status-filter="statusFilter"
      v-model:mode-filter="modeFilter"
      v-model:tag-filter="tagFilter"
      v-model:sort-field="sortField"
      v-model:sort-order="sortOrder"
      :available-tags="availableTags"
      :has-active-filters="hasActiveFilters"
      @clear-filters="clearFilters"
      @toggle-sort-order="toggleSortOrder"
    />

    <!-- Load failure: separate from the genuine empty state -->
    <ErrorState
      v-if="isError && !agents.length && !isLoading"
      class="agents-page__error"
      data-testid="agents-error"
      :title="t('agents.page.loadErrorTitle')"
      :message="t('agents.page.loadErrorMessage')"
      :retrying="isFetching"
      @retry="refreshAgents"
    />

    <!-- Empty with filters -->
    <EmptyState
      v-if="agents.length && !filteredAgents.length"
      :title="t('agents.page.filterEmptyTitle')"
      description=""
    >
      <template #icon>
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
        </svg>
      </template>
      <template #action>
        <BaseButton variant="secondary" @click="clearFilters">{{ t('agents.page.clearFilters') }}</BaseButton>
      </template>
    </EmptyState>

    <!-- Monitor View -->
    <transition-group
      v-else-if="view === 'monitor' && filteredAgents.length"
      name="agent-list"
      tag="div"
      class="agent-grid"
      data-testid="agent-monitor-grid"
    >
      <div
        v-for="agent in pagedAgents"
        :key="agent.id"
        class="agent-grid__item"
        :class="{ 'agent-grid__item--selected': bulkMode && bulk.isSelected(String(agent.id)) }"
      >
        <label v-if="bulkMode" class="agent-grid__select" @click.stop>
          <input
            type="checkbox"
            class="agent-grid__checkbox"
            :aria-label="t('agents.page.selectNodeAria', { name: agent.name })"
            :checked="bulk.isSelected(String(agent.id))"
            @change="onSelectAgent(agent)"
          />
          <span>{{ t('agents.page.selectShort') }}</span>
        </label>
        <AgentMonitorCard
          :agent="agent"
          @details="agent => (bulkMode ? onSelectAgent(agent) : router.push(`/agents/${agent.id}`))"
        />
      </div>
    </transition-group>

    <!-- List View -->
    <AgentTable
      v-else-if="view === 'list' && filteredAgents.length"
      :agents="pagedAgents"
      :clickable="true"
      :selectable="bulkMode"
      :selected-keys="bulk.selectedIds.value"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      @select="onSelectAgent"
      @select-all="bulk.toggleAll()"
      @click="agent => router.push(`/agents/${agent.id}`)"
      @rename="startEdit"
      @delete="startDelete"
    />

    <ListPagination
      v-if="filteredAgents.length > AGENT_PAGE_SIZE"
      v-model:page="page"
      :page-size="AGENT_PAGE_SIZE"
      :total="filteredAgents.length"
    />

    <BulkActionBar
      v-if="bulkBarVisible"
      :count="bulk.selectedCount.value"
      :busy="bulkBusy"
      :progress="bulkProgress"
      :show-select-all="true"
      :all-selected="bulk.isAllSelected.value"
      :indeterminate="bulk.isIndeterminate.value"
      :actions="bulkActions"
      @action="onBulkAction"
      @toggle-all="bulk.toggleAll()"
      @cancel="exitBulkMode"
    />

    <EmptyState
      v-if="!agents.length && !isLoading && !isError"
      :title="t('agents.page.emptyTitle')"
      :description="t('agents.page.emptyDescription')"
    >
      <template #icon>
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/>
          <line x1="6" y1="6" x2="6.01" y2="6"/><line x1="6" y1="18" x2="6.01" y2="18"/>
        </svg>
      </template>
      <template #action>
        <BaseButton variant="primary" data-testid="agents-empty-join" @click="openJoinModal">{{ t('agents.page.emptyAddCta') }}</BaseButton>
      </template>
    </EmptyState>

    <SkeletonList v-if="isLoading" :variant="view === 'list' ? 'rows' : 'cards'" :count="view === 'list' ? 5 : 6" />

    <AgentUpgradeGuideModal
      v-model="upgradeGuideOpen"
      :agents="needsUpgradeAgents"
      :show-node-links="true"
      @view-node="item => router.push(`/agents/${item.id}`)"
    />

    <BaseModal
      :model-value="showJoinModal"
      :title="t('agents.join.title')"
      :subtitle="t('agents.join.subtitle')"
      size="lg"
      :close-on-click-modal="true"
      @update:model-value="onJoinModalChange"
    >
      <div class="join-modal">
        <section class="join-section">
          <div class="join-section__label">{{ t('agents.join.platformLabel') }}</div>
          <div class="join-platforms" role="tablist" :aria-label="t('agents.join.platformLabel')">
            <button
              v-for="p in platforms"
              :key="p.id"
              type="button"
              class="join-platform"
              :class="{ 'join-platform--active': selectedPlatform === p.id }"
              role="tab"
              :aria-selected="selectedPlatform === p.id"
              @click="selectedPlatform = p.id"
            >
              <span class="join-platform__icon" aria-hidden="true">
                <svg v-if="p.id === 'linux'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/></svg>
                <svg v-else-if="p.id === 'macos'" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 3c1.5 0 3 1 3.5 2.5C16 7 15 8.5 13.5 9"/><path d="M9 20c-2 0-4-2-4-5 0-3 2-5 5-6 1 0 2 .3 3 .8"/><path d="M15 20c2 0 4-2 4-5 0-2.5-1.5-4.5-3.5-5.5"/></svg>
                <svg v-else width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="12" rx="1"/><path d="M8 20h8"/><path d="M12 16v4"/></svg>
              </span>
              <span>{{ p.label }}</span>
            </button>
          </div>
        </section>

        <section class="join-section">
          <div class="join-section__head">
            <div class="join-section__label">{{ t('agents.join.commandLabel') }}</div>
            <BaseButton
              variant="primary"
              size="sm"
              :disabled="!canCopyJoinCommand"
              :class="{ 'btn--copied': copied }"
              @click="copyCommand"
            >
              <svg v-if="!copied" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <rect x="9" y="9" width="13" height="13" rx="2"/>
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
              </svg>
              <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                <polyline points="20 6 9 17 4 12"/>
              </svg>
              {{ copied ? t('agents.join.copied') : t('agents.join.copyCommand') }}
            </BaseButton>
          </div>
          <div
            class="join-command-card"
            :class="{
              'join-command-card--loading': joinCommandState === 'loading',
              'join-command-card--unavailable': joinCommandState === 'unavailable',
            }"
          >
            <code class="join-command-line">{{ displayJoinCommand }}</code>
          </div>
          <p v-if="joinLocalBootstrap" class="join-status__text">
            {{ t('agents.join.localBootstrapHint') }}
          </p>
        </section>

        <section class="join-section">
          <label class="join-token-card" :class="{ 'join-token-card--active': useOneTimeToken }">
            <input
              class="join-token-card__checkbox"
              type="checkbox"
              :checked="useOneTimeToken"
              @change="onOneTimeTokenToggle($event.target.checked)"
            >
            <span class="join-token-card__body">
              <span class="join-token-card__title-row">
                <strong>{{ t('agents.join.oneTimeTitle') }}</strong>
                <span class="join-token-card__badge">{{ t('agents.join.oneTimeDefaultBadge') }}</span>
              </span>
              <span class="join-token-card__desc">
                {{ t('agents.join.oneTimeDesc') }}
              </span>
            </span>
          </label>

          <div
            class="join-status"
            :class="{
              'join-status--error': Boolean(joinStatusTone === 'error'),
              'join-status--ok': joinStatusTone === 'ok',
              'join-status--loading': joinStatusTone === 'loading',
            }"
          >
            <div class="join-status__main">
              <span class="join-status__dot" aria-hidden="true"></span>
              <span class="join-status__text">{{ joinStatusText }}</span>
            </div>
            <BaseButton
              v-if="useOneTimeToken && !joinTokenBusy"
              variant="secondary"
              size="sm"
              @click="createJoinEnrollmentToken"
            >{{ joinTokenError ? t('agents.join.retryGenerate') : t('agents.join.regenerate') }}</BaseButton>
          </div>
        </section>

        <section class="join-section">
          <div class="join-section__label">{{ t('agents.join.stepsLabel') }}</div>
          <ol class="join-steps">
            <li v-for="(step, index) in getCurrentSteps()" :key="step">
              <span class="join-steps__index">{{ index + 1 }}</span>
              <span class="join-steps__text">{{ step }}</span>
            </li>
          </ol>
        </section>
      </div>
    </BaseModal>

    <!-- Edit Modal -->
    <BaseModal
      :model-value="!!editingAgent"
      :title="t('agents.edit.title')"
      :subtitle="editingAgent?.name || editingAgent?.id"
      size="md"
      :show-footer="true"
      :before-close="guardEditBeforeClose"
      :prevent-close="updateAgent.isPending.value"
      data-test="agents-edit-modal"
      @update:model-value="onEditModalChange"
      @confirm="confirmEdit"
    >
      <div class="edit-modal" data-testid="agents-edit-modal-body">
        <div class="form-group">
          <label for="agents-edit-name">{{ t('agents.edit.nameLabel') }}</label>
          <input
            id="agents-edit-name"
            ref="editNameInputRef"
            v-model="editName"
            class="input-base"
            :class="{ 'input-error': Boolean(editErrors.name) }"
            data-testid="agents-edit-name"
            :placeholder="t('agents.edit.namePlaceholder')"
            :aria-invalid="editErrors.name ? 'true' : undefined"
            :aria-describedby="editErrors.name ? 'agents-edit-name-error' : undefined"
            @input="editErrors.name = ''"
            @keyup.enter="confirmEdit"
          />
          <FieldError v-if="editErrors.name" id="agents-edit-name-error" data-testid="agents-edit-name-error">
            {{ editErrors.name }}
          </FieldError>
        </div>
        <div v-if="!editingAgent?.is_local" class="form-group">
          <label for="agents-edit-outbound">{{ t('agents.edit.outboundLabel') }}</label>
          <input
            id="agents-edit-outbound"
            ref="editOutboundInputRef"
            v-model="editOutboundProxy"
            class="input-base"
            :class="{ 'input-error': Boolean(editErrors.outbound_proxy_url) }"
            data-testid="agents-edit-outbound"
            :placeholder="t('agents.edit.outboundPlaceholder')"
            :aria-invalid="editErrors.outbound_proxy_url ? 'true' : undefined"
            :aria-describedby="editErrors.outbound_proxy_url ? 'agents-edit-outbound-error' : 'agents-edit-outbound-hint'"
            @input="editErrors.outbound_proxy_url = ''"
            @keyup.enter="confirmEdit"
          />
          <FieldError v-if="editErrors.outbound_proxy_url" id="agents-edit-outbound-error" data-testid="agents-edit-outbound-error">
            {{ editErrors.outbound_proxy_url }}
          </FieldError>
          <span id="agents-edit-outbound-hint" class="edit-modal__hint">{{ t('agents.edit.outboundHint') }}</span>
        </div>
        <div v-if="!editingAgent?.is_local" class="form-group">
          <label for="agents-edit-tags">{{ t('agents.edit.tagsLabel') }}</label>
          <div class="edit-modal__tag-editor">
            <span v-for="(tag, index) in editTags" :key="tag" class="tag">
              {{ tag }}
              <button
                type="button"
                class="edit-modal__tag-remove"
                :aria-label="t('agents.edit.removeTagAria', { tag })"
                @click="removeEditTag(index)"
              >
                <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                  <line x1="18" y1="6" x2="6" y2="18"/>
                  <line x1="6" y1="6" x2="18" y2="18"/>
                </svg>
              </button>
            </span>
            <input
              id="agents-edit-tags"
              v-model="editTagInput"
              class="edit-modal__tag-input"
              data-testid="agents-edit-tag-input"
              :placeholder="t('agents.edit.tagsPlaceholder')"
              @keydown.enter.prevent="addEditTag"
            />
          </div>
        </div>
      </div>
      <template #footer>
        <BaseButton
          variant="secondary"
          data-testid="agents-edit-cancel"
          :disabled="updateAgent.isPending.value"
          @click="requestCloseEdit"
        >
          {{ t('agents.edit.cancel') }}
        </BaseButton>
        <BaseButton
          variant="primary"
          data-testid="agents-edit-save"
          :loading="updateAgent.isPending.value"
          :disabled="updateAgent.isPending.value"
          @click="confirmEdit"
        >
          {{ updateAgent.isPending.value ? t('agents.edit.saving') : t('agents.edit.save') }}
        </BaseButton>
      </template>
    </BaseModal>

    <ConfirmDialog
      v-model="editConfirmOpen"
      :title="editConfirmTitle"
      :message="editConfirmMessage"
      :confirm-text="editConfirmText"
      :cancel-text="editCancelText"
      tone="warning"
      data-test="agents-edit-unsaved-confirm"
      @confirm="confirmEditLeave"
      @cancel="cancelEditLeave"
    />

    <DeleteConfirmDialog
      :show="!!deletingAgent"
      :title="t('agents.page.deleteTitle')"
      :message="t('agents.page.deleteMessage')"
      :name="deletingAgent?.name"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="deleteAgent.isPending?.value"
      @confirm="confirmDelete"
      @cancel="deletingAgent = null"
    />

    <DeleteConfirmDialog
      :show="bulkDeleteOpen"
      :title="t('agents.page.bulkDeleteTitle')"
      :message="t('agents.page.bulkDeleteMessage', { count: bulk.selectedCount.value })"
      :confirm-text="t('agents.page.deleteConfirm')"
      :loading="bulkBusy"
      :error="bulkDeleteError"
      @confirm="confirmBulkDelete"
      @cancel="closeBulkDelete"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onScopeDispose } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from '../i18n/index.js'
import { useAgents, useUpdateAgent, useDeleteAgent } from '../hooks/useAgents'
import { useAgentMonitorStream } from '../hooks/useAgentMonitorStream'
import { mergeAgentsWithMonitor } from '../utils/agentMonitor.js'
import { buildOutboundProxyPayload } from './outboundProxyURL.js'
import { useAgentFilters } from '../hooks/useAgentFilters'
import AgentFilterBar from '../components/AgentFilterBar.vue'
import AgentMonitorCard from '../components/AgentMonitorCard.vue'
import AgentTable from '../components/AgentTable.vue'
import AgentUpgradeGuideModal from '../components/agent/AgentUpgradeGuideModal.vue'
import {
  getAgentPortServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade
} from '../components/agent/agentUpgrade.js'
import ListPagination from '../components/common/ListPagination.vue'
import BulkActionBar from '../components/common/BulkActionBar.vue'
import BaseButton from '../components/base/BaseButton.vue'
import BaseCallout from '../components/base/BaseCallout.vue'
import BaseModal from '../components/base/BaseModal.vue'
import ConfirmDialog from '../components/base/ConfirmDialog.vue'
import FieldError from '../components/base/FieldError.vue'
import DeleteConfirmDialog from '../components/DeleteConfirmDialog.vue'
import OperationStatusList from '../components/operations/OperationStatusList.vue'
import SkeletonList from '../components/base/SkeletonList.vue'
import EmptyState from '../components/base/EmptyState.vue'
import ErrorState from '../components/base/ErrorState.vue'
import { useDirtySnapshot, useUnsavedGuard } from '../composables/useUnsavedGuard'
import { useBulkSelection } from '../composables/useBulkSelection'
import { runBulk, summarizeBulk } from '../utils/runBulk.js'
import { fetchSystemInfo, applyConfig, deleteAgent as apiDeleteAgent } from '../api'
import { createPkiEnrollmentToken } from '../api/pki'
import { useAgent } from '../context/AgentContext'
import { messageStore } from '../stores/messages'
import { DOC_LINKS } from '../constants/docLinks'

const router = useRouter()
const { t, locale } = useI18n()
const { selectedAgentId } = useAgent()

const { data, isLoading, isError, isFetching, refetch } = useAgents()
const updateAgent = useUpdateAgent()
const deleteAgent = useDeleteAgent()

const monitorStreamEnabled = ref(false)
const { data: monitorAgents, active: monitorStreamActive } = useAgentMonitorStream({ enabled: monitorStreamEnabled })

const agents = computed(() => mergeAgentsWithMonitor(data.value, monitorAgents.value, {
  active: monitorStreamActive.value
}))

const needsUpgradeAgents = computed(() => agents.value.filter(isAgentNeedsUpgrade))
const upgradeGuideOpen = ref(false)

const upgradeBannerNodesText = computed(() => {
  const list = needsUpgradeAgents.value
  if (!list.length) return ''
  const preview = list.slice(0, 3).map((item) => item.name || item.id).join(', ')
  if (list.length <= 3) {
    return t('agents.upgrade.bannerNodes', { names: preview })
  }
  return t('agents.upgrade.bannerNodes', {
    names: t('agents.upgrade.bannerMoreNodes', { names: preview, count: list.length })
  })
})

// Filter/sort state
const {
  view,
  statusFilter,
  modeFilter,
  tagFilter,
  sortField,
  sortOrder,
  searchQuery,
  availableTags,
  filteredAgents,
  hasActiveFilters,
  clearFilters,
  toggleSortOrder
} = useAgentFilters(agents)

watch(view, () => {
  monitorStreamEnabled.value = view.value === 'monitor'
}, { immediate: true })

// Pagination over the filtered list. Reset to page 1 only on user-side input
// changes (search/filter/sort/view) — never on background data refreshes.
const AGENT_PAGE_SIZE = 20
const page = ref(1)
const pagedAgents = computed(() => {
  const start = (page.value - 1) * AGENT_PAGE_SIZE
  return filteredAgents.value.slice(start, start + AGENT_PAGE_SIZE)
})
watch([searchQuery, statusFilter, modeFilter, tagFilter, sortField, sortOrder, view], () => {
  page.value = 1
})
watch(() => Math.ceil(filteredAgents.value.length / AGENT_PAGE_SIZE), (totalPages) => {
  if (page.value > totalPages) page.value = Math.max(1, totalPages)
})

function refreshAgents() {
  return refetch?.()
}

const bulkMode = ref(false)
const bulkBusy = ref(false)
const bulkProgress = ref(null)
const bulkDeleteOpen = ref(false)
const bulkDeleteError = ref('')
const bulkActions = computed(() => [
  { id: 'apply', label: t('agents.page.bulkApplyAction'), variant: 'secondary' },
  { id: 'delete', label: t('agents.page.bulkDeleteAction'), variant: 'danger-soft' }
])
const pageAgentIds = computed(() => pagedAgents.value.map((agent) => String(agent.id)))
const bulk = useBulkSelection(pageAgentIds)
const canBulk = computed(() => filteredAgents.value.length > 0)
const bulkBarVisible = computed(() => bulkMode.value && canBulk.value)

function toggleBulkMode() {
  if (bulkMode.value) exitBulkMode()
  else bulkMode.value = true
}

function exitBulkMode() {
  if (bulkBusy.value) return
  bulkMode.value = false
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
  bulk.clear()
}

function onSelectAgent(agent) {
  if (!bulkMode.value || !agent?.id) return
  bulk.toggle(String(agent.id))
}

watch([searchQuery, statusFilter, modeFilter, tagFilter, sortField, sortOrder, view, page], () => {
  bulk.clear()
  bulkDeleteError.value = ''
})

watch(pageAgentIds, (ids) => {
  if (bulkBusy.value || !bulk.hasSelection.value) return
  const visible = new Set(ids)
  const kept = bulk.selectedList.value.filter((id) => visible.has(id))
  if (kept.length !== bulk.selectedCount.value) bulk.setSelection(kept)
})

watch(canBulk, (available) => {
  if (!available && bulkMode.value && !bulkBusy.value) exitBulkMode()
})

function selectedAgentsList() {
  const byId = new Map(pagedAgents.value.map((agent) => [String(agent.id), agent]))
  return bulk.selectedList.value.map((id) => byId.get(id)).filter(Boolean)
}

async function executeBulk(items, task) {
  const byId = new Map(items.map((agent) => [String(agent.id), agent]))
  bulkBusy.value = true
  bulkProgress.value = { done: 0, total: byId.size }
  try {
    return await runBulk([...byId.keys()], (id) => task(byId.get(id)), {
      onProgress: (progress) => { bulkProgress.value = progress },
      onSettled: () => {
        refreshAgents()
      }
    })
  } finally {
    bulkBusy.value = false
    bulkProgress.value = null
  }
}

function onBulkAction(actionId) {
  if (actionId === 'apply') runBulkApply()
  else if (actionId === 'delete') openBulkDelete()
}

async function runBulkApply() {
  const targets = selectedAgentsList()
  if (!targets.length || bulkBusy.value) return
  const result = await executeBulk(targets, (agent) => applyConfig(agent.id))
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('agents.page.bulkApplyAction'))
  if (result.failed.length) messageStore.error(summary, t('agents.page.bulkApplyPartialError'))
  else messageStore.success(summary)
}

function openBulkDelete() {
  if (!bulk.selectedCount.value) return
  bulkDeleteError.value = ''
  bulkDeleteOpen.value = true
}

function closeBulkDelete() {
  if (bulkBusy.value) return
  bulkDeleteOpen.value = false
  bulkDeleteError.value = ''
}

async function confirmBulkDelete() {
  const targets = selectedAgentsList()
  if (!targets.length || bulkBusy.value) return
  bulkDeleteError.value = ''
  const result = await executeBulk(targets, (agent) => {
    if (agent.is_local) {
      throw new Error(t('agents.page.localNodeCannotDelete'))
    }
    return apiDeleteAgent(agent.id)
  })
  bulk.setSelection(result.failed)
  const summary = summarizeBulk(result, t('agents.page.bulkDeleteAction'))
  if (result.failed.length) {
    bulkDeleteError.value = summary
    return
  }
  bulkDeleteOpen.value = false
  messageStore.success(summary)
}

const onlineCount = computed(() => agents.value.filter(a => a.status === 'online').length)
const totalWebServices = computed(() => (agents.value || []).reduce((sum, a) => sum + getAgentWebServiceCount(a), 0))
const totalPortServices = computed(() => (agents.value || []).reduce((sum, a) => sum + getAgentPortServiceCount(a), 0))

const subtitleText = computed(() => {
  const total = agents.value.length
  const shown = filteredAgents.value.length
  const params = {
    total,
    shown,
    online: onlineCount.value,
    web: totalWebServices.value,
    port: totalPortServices.value
  }
  const base = shown === total
    ? t('agents.page.subtitleTotal', params)
    : t('agents.page.subtitleFiltered', params)
  if (needsUpgradeAgents.value.length > 0) {
    return `${base}${t('agents.page.subtitleUpgradeSuffix', { count: needsUpgradeAgents.value.length })}`
  }
  return base
})

const showJoinModal = ref(false)
const selectedPlatform = ref('linux')
const copied = ref(false)
const useOneTimeToken = ref(true)
const joinEnrollmentToken = ref(null)
const joinTokenBusy = ref(false)
const joinTokenError = ref('')
let joinTokenRequest = 0
const editingAgent = ref(null)
const editName = ref('')
const editOutboundProxy = ref('')
const editTags = ref([])
const editTagInput = ref('')
const editErrors = ref({ name: '', outbound_proxy_url: '' })
const editNameInputRef = ref(null)
const editOutboundInputRef = ref(null)
const deletingAgent = ref(null)
const applying = ref(false)

const { isDirty: isEditDirty, markClean: markEditClean } = useDirtySnapshot(() => ({
  name: editName.value,
  outbound_proxy_url: editOutboundProxy.value,
  tags: [...editTags.value],
  tag_input: editTagInput.value,
}))

const {
  confirmOpen: editConfirmOpen,
  confirmTitle: editConfirmTitle,
  confirmMessage: editConfirmMessage,
  confirmText: editConfirmText,
  cancelText: editCancelText,
  requestLeave: requestEditLeave,
  confirmLeave: confirmEditLeave,
  cancelLeave: cancelEditLeave,
  reset: resetEditUnsavedGuard,
  guardBeforeClose: guardEditBeforeClose,
} = useUnsavedGuard({
  isDirty: () => Boolean(editingAgent.value) && isEditDirty.value,
})

let disposed = false
let copyTimeout = null

function clearCopyTimeout() {
  if (copyTimeout) {
    clearTimeout(copyTimeout)
    copyTimeout = null
  }
}

onScopeDispose(() => {
  disposed = true
  clearCopyTimeout()
})

async function handleApply() {
  if (!selectedAgentId.value || applying.value) return
  applying.value = true
  try {
    await applyConfig(selectedAgentId.value)
  } finally {
    if (!disposed) {
      applying.value = false
    }
  }
}

const systemInfo = ref(null)
fetchSystemInfo().then(info => {
  if (!disposed) {
    systemInfo.value = info
  }
}).catch(() => {})

const activeJoinToken = computed(() => useOneTimeToken.value
  ? joinEnrollmentToken.value?.token || ''
  : systemInfo.value?.master_register_token || '')

const joinScriptUrl = computed(() => {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  return `${origin}/panel-api/public/join-agent.sh`
})

const joinPowerShellScriptUrl = computed(() => {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const base = typeof window !== 'undefined' && window.__NRE_PANEL_BASE__
    ? String(window.__NRE_PANEL_BASE__).replace(/\/+$/, '')
    : ''
  return `${origin}${base}/join-agent.ps1`
})

const joinCAFingerprint = computed(() => {
  const pin = joinEnrollmentToken.value?.control_ca_sha256 || ''
  return useOneTimeToken.value && /^[a-f0-9]{64}$/i.test(pin) ? pin : ''
})

const joinMasterUrl = computed(() => joinEnrollmentToken.value?.control_master_url || window.location.origin)
const joinLocalBootstrap = computed(() => joinCAFingerprint.value && !joinMasterUrl.value.startsWith('https://'))

function shellArgument(value) {
  return "'" + value.replaceAll("'", "'\\''") + "'"
}

function powershellArgument(value) {
  return "'" + String(value).replaceAll("'", "''") + "'"
}

const joinCommandModeFlag = computed(() => (useOneTimeToken.value ? '' : '--fixed-register-token'))

const joinInstallFlag = computed(() => {
  if (selectedPlatform.value === 'macos') return '--install-launchd'
  if (selectedPlatform.value === 'linux') return '--install-systemd'
  return ''
})

const joinCommandState = computed(() => {
  if (useOneTimeToken.value && joinTokenBusy.value) return 'loading'
  if (activeJoinToken.value) return 'ready'
  return 'unavailable'
})

const displayJoinCommand = computed(() => {
  if (joinCommandState.value === 'loading') return t('agents.join.creatingToken')
  if (!activeJoinToken.value) return t('agents.join.tokenNotReady')
  if (selectedPlatform.value === 'windows') {
    const modeFlag = useOneTimeToken.value ? '' : ' -FixedRegisterToken'
    const flags = `-RegisterToken ${powershellArgument(activeJoinToken.value)}${modeFlag} -InstallService`
    if (!joinCAFingerprint.value) {
      return `& ([scriptblock]::Create((irm ${powershellArgument(joinPowerShellScriptUrl.value)}))) ${flags}`
    }
    const master = joinMasterUrl.value.replace(/\/+$/, '')
    const trustedFlags = `-MasterUrl ${powershellArgument(master)} -ControlCaSha256 ${powershellArgument(joinCAFingerprint.value)} ${flags}`
    if (joinLocalBootstrap.value) {
      return `.\\join-agent.ps1 ${trustedFlags}`
    }
    const hasPanelBase = typeof window !== 'undefined' && Boolean(window.__NRE_PANEL_BASE__)
    const scriptUrl = hasPanelBase ? `${master}/panel-api/public/join-agent.ps1` : `${master}/join-agent.ps1`
    const assetBaseUrl = `${master}/panel-api/public/agent-assets`
    return `& ([scriptblock]::Create((irm ${powershellArgument(scriptUrl)}))) ${trustedFlags} -AssetBaseUrl ${powershellArgument(assetBaseUrl)}`
  }
  const modeFlag = joinCommandModeFlag.value ? ` ${joinCommandModeFlag.value}` : ''
  const flags = `--register-token ${shellArgument(activeJoinToken.value)}${modeFlag} ${joinInstallFlag.value}`
  if (!joinCAFingerprint.value) return `curl -fsSL ${joinScriptUrl.value} | sh -s -- ${flags}`

  const master = joinMasterUrl.value
  const trustedFlags = `--master-url ${shellArgument(master)} --control-ca-sha256 ${shellArgument(joinCAFingerprint.value)} ${flags}`
  if (joinLocalBootstrap.value) {
    return `sh ./join-agent.sh ${trustedFlags}`
  }
  const assets = `${master}/panel-api/public`
  return `curl -fsSL --proto '=https' --proto-redir '=https' ${shellArgument(`${assets}/join-agent.sh`)} | sh -s -- ${trustedFlags} --asset-base-url ${shellArgument(`${assets}/agent-assets`)}`
})

const canCopyJoinCommand = computed(() => Boolean(activeJoinToken.value))

const joinStatusTone = computed(() => {
  if (useOneTimeToken.value) {
    if (joinTokenBusy.value) return 'loading'
    if (joinTokenError.value || !joinEnrollmentToken.value) return 'error'
    return 'ok'
  }
  return activeJoinToken.value ? 'ok' : 'error'
})

const joinStatusText = computed(() => {
  if (useOneTimeToken.value) {
    if (joinTokenBusy.value) return t('agents.join.statusCreating')
    if (joinTokenError.value) return joinTokenError.value
    if (joinEnrollmentToken.value) {
      const expiresText = new Date(joinEnrollmentToken.value.expires_at).toLocaleString(locale.value)
      return t('agents.join.statusReady', { expires: expiresText })
    }
    return t('agents.join.statusMissing')
  }
  if (activeJoinToken.value) return t('agents.join.statusFixedReady')
  return t('agents.join.statusFixedMissing')
})

function readableJoinTokenError(error) {
  const message = String(error?.message || '').trim()
  if (locale.value !== 'en-US' && message && /[\u4e00-\u9fff]/.test(message)) return message
  if (locale.value === 'en-US' && message && !/[\u4e00-\u9fff]/.test(message)) return message
  return t('agents.join.tokenErrorFallback')
}

async function createJoinEnrollmentToken() {
  if (joinTokenBusy.value) return
  const request = ++joinTokenRequest
  joinTokenBusy.value = true
  joinTokenError.value = ''
  joinEnrollmentToken.value = null
  try {
    const token = await createPkiEnrollmentToken({ scope: 'new_agent' })
    if (request === joinTokenRequest && showJoinModal.value && useOneTimeToken.value) {
      joinEnrollmentToken.value = token
    }
  } catch (error) {
    if (request === joinTokenRequest) {
      joinTokenError.value = readableJoinTokenError(error)
    }
  } finally {
    if (!disposed && request === joinTokenRequest) joinTokenBusy.value = false
  }
}

function openJoinModal() {
  showJoinModal.value = true
  useOneTimeToken.value = true
  createJoinEnrollmentToken()
}

function closeJoinModal() {
  joinTokenRequest += 1
  showJoinModal.value = false
  joinTokenBusy.value = false
  joinEnrollmentToken.value = null
  joinTokenError.value = ''
}

function onJoinModalChange(open) {
  if (open) {
    showJoinModal.value = true
    return
  }
  closeJoinModal()
}

function onOneTimeTokenToggle(checked) {
  copied.value = false
  if (!checked) {
    joinTokenRequest += 1
    joinTokenBusy.value = false
    joinEnrollmentToken.value = null
    joinTokenError.value = ''
    useOneTimeToken.value = false
    return
  }
  useOneTimeToken.value = true
  if (!joinEnrollmentToken.value) createJoinEnrollmentToken()
}

const platforms = computed(() => [
  {
    id: 'linux',
    label: 'Linux',
    steps: [0, 1, 2, 3].map((i) => t(`agents.join.steps.linux.${i}`))
  },
  {
    id: 'macos',
    label: 'macOS',
    steps: [0, 1, 2].map((i) => t(`agents.join.steps.macos.${i}`))
  },
  {
    id: 'windows',
    label: 'Windows',
    steps: [0, 1, 2, 3].map((i) => t(`agents.join.steps.windows.${i}`))
  }
])

function getCurrentSteps() {
  return platforms.value.find(p => p.id === selectedPlatform.value)?.steps || []
}

async function copyCommand() {
  if (!activeJoinToken.value) {
    messageStore.error(t('agents.join.commandNotReadyToast'))
    return
  }
  const text = displayJoinCommand.value
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.style.position = 'fixed'
      textarea.style.left = '-999999px'
      document.body.appendChild(textarea)
      textarea.select()
      const success = document.execCommand('copy')
      document.body.removeChild(textarea)
      if (!success) throw new Error('execCommand failed')
    }
    messageStore.success(t('agents.join.copiedToast'))
    copied.value = true
    clearCopyTimeout()
    copyTimeout = setTimeout(() => {
      copyTimeout = null
      if (!disposed) {
        copied.value = false
      }
    }, 1500)
  } catch (err) {
    console.error('Copy failed:', err)
    messageStore.error(t('agents.join.copyFailedToast'))
  }
}

const SUPPORTED_OUTBOUND_PROXY_SCHEMES = new Set(['socks:', 'socks4:', 'socks4a:', 'socks5:', 'socks5h:', 'http:'])

function validateOutboundProxyInput(raw) {
  const trimmed = String(raw || '').trim()
  if (!trimmed) return ''
  let parsed
  try {
    parsed = new URL(trimmed)
  } catch {
    return t('agents.edit.outboundInvalidUrl')
  }
  if (!SUPPORTED_OUTBOUND_PROXY_SCHEMES.has(parsed.protocol.toLowerCase())) {
    return t('agents.edit.outboundInvalidScheme')
  }
  if (!parsed.hostname) {
    return t('agents.edit.outboundMissingHost')
  }
  const authority = trimmed.slice(trimmed.indexOf('://') + 3).split(/[/?#]/)[0]
  const hostPort = authority.includes('@') ? authority.slice(authority.lastIndexOf('@') + 1) : authority
  const portMatch = hostPort.match(/:(\d+)$/)
  if (!portMatch) {
    return t('agents.edit.outboundMissingPort')
  }
  const portNum = Number(portMatch[1])
  if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
    return t('agents.edit.outboundInvalidPort')
  }
  return ''
}

function startEdit(agent) {
  editingAgent.value = agent
  editName.value = agent.name || ''
  editOutboundProxy.value = agent.is_local ? '' : agent.outbound_proxy_url || ''
  editTags.value = agent.is_local ? [] : (Array.isArray(agent.tags) ? [...agent.tags] : [])
  editTagInput.value = ''
  editErrors.value = { name: '', outbound_proxy_url: '' }
  markEditClean()
  resetEditUnsavedGuard()
}

function addEditTag() {
  const tag = editTagInput.value.trim()
  if (tag && !editTags.value.includes(tag)) {
    editTags.value.push(tag)
  }
  editTagInput.value = ''
}

function removeEditTag(index) {
  editTags.value.splice(index, 1)
}

function closeEdit() {
  resetEditUnsavedGuard()
  editingAgent.value = null
  editName.value = ''
  editOutboundProxy.value = ''
  editTags.value = []
  editTagInput.value = ''
  editErrors.value = { name: '', outbound_proxy_url: '' }
}

async function requestCloseEdit() {
  if (updateAgent.isPending.value) return
  const allowed = await requestEditLeave()
  if (allowed) closeEdit()
}

function onEditModalChange(open) {
  if (!open) closeEdit()
}

async function confirmEdit() {
  if (!editingAgent.value || updateAgent.isPending.value) return
  const nextErrors = { name: '', outbound_proxy_url: '' }
  const name = editName.value.trim()
  if (!name) {
    nextErrors.name = t('agents.edit.nameRequired')
  }

  let proxyPayload = null
  if (!editingAgent.value.is_local) {
    const proxyFormatError = validateOutboundProxyInput(editOutboundProxy.value)
    if (proxyFormatError) {
      nextErrors.outbound_proxy_url = proxyFormatError
    } else {
      try {
        proxyPayload = buildOutboundProxyPayload(
          editingAgent.value.outbound_proxy_url,
          editOutboundProxy.value
        )
      } catch {
        nextErrors.outbound_proxy_url = t('agents.edit.outboundRedacted')
      }
    }
  }

  editErrors.value = nextErrors
  if (nextErrors.name || nextErrors.outbound_proxy_url) {
    nextTick(() => {
      if (nextErrors.name) editNameInputRef.value?.focus?.()
      else if (nextErrors.outbound_proxy_url) editOutboundInputRef.value?.focus?.()
    })
    return
  }

  const payload = {}
  if (name !== editingAgent.value.name) {
    payload.name = name
  }
  if (!editingAgent.value.is_local) {
    if (proxyPayload) {
      Object.assign(payload, proxyPayload)
    }
    addEditTag()
    const currentTags = Array.isArray(editingAgent.value.tags) ? editingAgent.value.tags : []
    if (JSON.stringify(editTags.value) !== JSON.stringify(currentTags)) {
      payload.tags = [...editTags.value]
    }
  }
  if (Object.keys(payload).length > 0) {
    try {
      await updateAgent.mutateAsync({
        agentId: editingAgent.value.id,
        payload
      })
    } catch {
      return
    }
  }
  closeEdit()
}

function startDelete(agent) {
  deletingAgent.value = agent
}

function confirmDelete() {
  if (deletingAgent.value) {
    deleteAgent.mutate(deletingAgent.value.id)
  }
  deletingAgent.value = null
}
</script>

<style scoped>
.agents-page {
  max-width: none;
  margin: 0 auto;
  animation: fadeInUp var(--duration-normal) var(--ease-default) both;
}

.agents-page__header {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  margin-bottom: var(--space-5);
  gap: var(--space-4);
  flex-wrap: wrap;
}

.agents-page__header-left { flex: 1 1 18rem; min-width: min(18rem, 100%); }

.agents-page__header-right {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex-shrink: 0;
  flex-wrap: wrap;
  max-width: 100%;
}

.agents-page__title {
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  margin: 0 0 0.25rem;
  color: var(--color-text-primary);
  letter-spacing: -0.025em;
  line-height: var(--leading-tight);
}

.agents-page__subtitle {
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  margin: 0;
  font-variant-numeric: tabular-nums;
  text-wrap: balance;
}

.agents-page__upgrade-banner {
  margin-bottom: var(--space-4);
}

.agents-page__upgrade-nodes {
  margin-top: var(--space-1);
  font-size: var(--text-xs);
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
}

.agent-list-move {
  transition: transform 0.3s ease;
}

/* Uniform card grid: every card fills 100% of its grid track width across all viewports. */
.agent-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(300px, 100%), 1fr));
  gap: var(--space-4);
  align-items: start;
}

@media (min-width: 1280px) {
  .agent-grid {
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  }
}

.agent-grid__item {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 0.35rem;
  width: 100%;
  min-width: 0;
}

.agent-grid__item--selected {
  outline: 2px solid var(--color-primary);
  border-radius: var(--radius-xl);
}

.agent-grid__select {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  cursor: pointer;
  user-select: none;
  padding: 0.15rem 0.25rem;
}

.agent-grid__checkbox {
  width: 16px;
  height: 16px;
  accent-color: var(--color-primary);
  cursor: pointer;
}

/* Join modal */
.join-modal {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.join-section {
  display: flex;
  flex-direction: column;
  gap: 0.55rem;
}

.join-section__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}

.join-section__label {
  font-size: 0.75rem;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--color-text-tertiary);
}

.join-platforms {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.5rem;
}

.join-platform {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  min-height: 2.5rem;
  padding: 0.55rem 0.7rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  color: var(--color-text-secondary);
  font: inherit;
  font-size: 0.875rem;
  font-weight: 600;
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              color var(--duration-fast) var(--ease-default),
              background var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.join-platform:hover {
  border-color: color-mix(in srgb, var(--color-primary) 35%, var(--color-border-default));
  color: var(--color-primary);
}

.join-platform--active {
  border-color: color-mix(in srgb, var(--color-primary) 55%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-subtle) 75%, var(--color-bg-surface));
  color: var(--color-primary);
  box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle));
}

.join-platform__icon {
  display: inline-flex;
  opacity: 0.9;
}

.join-command-card {
  padding: 0.85rem 1rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  background: var(--color-bg-subtle);
  overflow-x: auto;
}

.join-command-card--loading {
  border-color: color-mix(in srgb, var(--color-primary) 22%, var(--color-border-default));
}

.join-command-card--unavailable {
  border-color: color-mix(in srgb, var(--color-danger) 18%, var(--color-border-default));
}

.join-command-line {
  display: block;
  font-family: var(--font-mono);
  font-size: 0.8125rem;
  line-height: 1.6;
  color: var(--color-text-primary);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.join-token-card {
  display: flex;
  align-items: flex-start;
  gap: 0.7rem;
  padding: 0.8rem 0.9rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default),
              background var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}

.join-token-card--active {
  border-color: color-mix(in srgb, var(--color-primary) 42%, var(--color-border-default));
  background: color-mix(in srgb, var(--color-primary-subtle) 55%, var(--color-bg-surface));
  box-shadow: var(--shadow-focus, 0 0 0 3px var(--color-primary-subtle));
}

.join-token-card__checkbox {
  margin-top: 0.2rem;
  width: 1.05rem;
  height: 1.05rem;
  accent-color: var(--color-primary);
  flex-shrink: 0;
}

.join-token-card__body {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
}

.join-token-card__title-row {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}

.join-token-card__title-row strong {
  color: var(--color-text-primary);
  font-size: 0.9rem;
}

.join-token-card__badge {
  display: inline-flex;
  align-items: center;
  padding: 0.1rem 0.4rem;
  border-radius: var(--radius-full);
  background: color-mix(in srgb, var(--color-primary) 12%, transparent);
  color: var(--color-primary);
  font-size: 0.68rem;
  font-weight: 700;
  letter-spacing: 0.02em;
}

.join-token-card__desc {
  color: var(--color-text-tertiary);
  font-size: 0.75rem;
  line-height: 1.45;
}

.join-status {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.7rem 0.85rem;
  border-radius: var(--radius-xl);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.8125rem;
  line-height: 1.45;
}

.join-status__main {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  min-width: 0;
  flex: 1;
}

.join-status__dot {
  width: 0.5rem;
  height: 0.5rem;
  margin-top: 0.4rem;
  border-radius: 50%;
  background: var(--color-text-tertiary);
  flex-shrink: 0;
}

.join-status__text {
  min-width: 0;
}

.join-status--ok {
  background: var(--color-success-50);
  border-color: color-mix(in srgb, var(--color-success) 22%, var(--color-border-default));
  color: var(--color-text-primary);
}

.join-status--ok .join-status__dot {
  background: var(--color-success);
}

.join-status--loading {
  background: var(--color-primary-50);
  border-color: color-mix(in srgb, var(--color-primary) 20%, var(--color-border-default));
}

.join-status--loading .join-status__dot {
  background: var(--color-primary);
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--color-primary) 14%, transparent);
}

.join-status--error {
  background: var(--color-danger-50);
  border-color: color-mix(in srgb, var(--color-danger) 22%, var(--color-border-default));
  color: var(--color-danger);
}

.join-status--error .join-status__dot {
  background: var(--color-danger);
}

.join-steps {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}

.join-steps li {
  display: flex;
  align-items: flex-start;
  gap: 0.6rem;
  padding: 0.55rem 0.65rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
}

.join-steps__index {
  width: 1.35rem;
  height: 1.35rem;
  border-radius: var(--radius-full);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  background: color-mix(in srgb, var(--color-primary) 12%, transparent);
  color: var(--color-primary);
  font-size: 0.75rem;
  font-weight: 700;
}

.join-steps__text {
  color: var(--color-text-secondary);
  font-size: 0.875rem;
  line-height: 1.45;
}

@media (max-width: 640px) {
  .join-platforms {
    grid-template-columns: 1fr;
  }

  .join-section__head {
    flex-direction: column;
    align-items: stretch;
  }

  .join-status {
    flex-direction: column;
    align-items: stretch;
  }
}

.form-group { display: flex; flex-direction: column; gap: 0.375rem; }
.form-group label { font-size: 0.875rem; font-weight: 500; color: var(--color-text-secondary); }

.edit-modal {
  display: flex;
  flex-direction: column;
  gap: 0.875rem;
}
.edit-modal__hint {
  font-size: 0.75rem;
  color: var(--color-text-muted);
}
.edit-modal__tag-editor {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
  padding: 0.375rem 0.625rem;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  background: var(--color-bg-surface);
  transition: border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}
.edit-modal__tag-editor:focus-within {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}
.edit-modal__tag-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  background: transparent;
  color: inherit;
  padding: 0;
  cursor: pointer;
  opacity: 0.7;
}
.edit-modal__tag-remove:hover { opacity: 1; }
.edit-modal__tag-input {
  flex: 1;
  min-width: 8rem;
  border: none;
  outline: none;
  background: transparent;
  padding: 0.25rem 0;
  font-size: 0.875rem;
  color: var(--color-text-primary);
  font-family: inherit;
}
.input-base {
  width: 100%;
  padding: 0.5rem 0.75rem;
  border-radius: var(--radius-lg);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  font-size: 0.875rem;
  color: var(--color-text-primary);
  outline: none;
  font-family: inherit;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default),
              box-shadow var(--duration-fast) var(--ease-default);
}
.input-base:focus {
  border-color: var(--color-primary);
  box-shadow: var(--shadow-focus);
}
.input-base.input-error {
  border-color: var(--color-danger);
}
.input-base.input-error:focus {
  border-color: var(--color-danger);
  box-shadow: var(--shadow-focus-danger);
}

@media (min-width: 641px) and (max-width: 1023px) {
  .agents-page__header {
    flex-direction: column;
    align-items: stretch;
    gap: 0.75rem;
  }
  .agents-page__header-left {
    flex: none;
  }
  .agents-page__header-right {
    width: 100%;
    flex-wrap: wrap;
  }
}

@media (max-width: 640px) {
  .agents-page__header {
    flex-direction: column;
    align-items: stretch;
    margin-bottom: 0.85rem;
    gap: 0.65rem;
  }
  .agents-page__header-left {
    flex: none;
  }
  .agents-page__header-right {
    width: 100%;
    gap: 0.5rem;
  }
  .agents-page__title {
    font-size: 1.25rem;
  }
  .agents-page__subtitle {
    font-size: 0.75rem;
    line-height: 1.35;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    overflow: hidden;
  }
  .agent-grid {
    grid-template-columns: 1fr;
    gap: 0.75rem;
  }
}

.agents-page--bulk-active {
  padding-bottom: 4.5rem;
}

@media (min-width: 1920px) {
  .agents-page { max-width: 1600px; }
}
@media (min-width: 2560px) {
  .agents-page { max-width: 2000px; }
}
</style>
