<template>
  <div class="settings-egress">
    <PageHeader
      :eyebrow="t('infra.egress.eyebrow')"
      :title="t('infra.egress.title')"
      :description="t('infra.egress.description')"
      compact
      class="settings-egress__header"
    >
      <template #actions>
        <div v-if="!isLoading && !isError" class="task-header__stats" :aria-label="t('infra.egress.statsAria')">
          <div class="task-header__stat">
            <span class="task-header__stat-value">{{ profiles.length }}</span>
            <span class="task-header__stat-label">{{ t('infra.egress.statTotalLabel') }}</span>
          </div>
          <div class="task-header__stat-divider" aria-hidden="true"></div>
          <div class="task-header__stat">
            <span class="task-header__stat-value">{{ enabledCount }}</span>
            <span class="task-header__stat-label">{{ t('infra.egress.statEnabledLabel') }}</span>
          </div>
        </div>
        <BaseButton variant="primary" class="settings-egress__create-btn" @click="startCreate">
          <svg class="settings-egress__create-icon" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true">
            <path d="M12 5v14M5 12h14" stroke-linecap="round" />
          </svg>
          {{ t('infra.egress.createBtn') }}
        </BaseButton>
      </template>
    </PageHeader>

    <SkeletonList
      v-if="isLoading"
      variant="rows"
      :count="3"
      :label="t('infra.egress.loadingLabel')"
      data-testid="egress-loading"
    />

    <ErrorState
      v-else-if="isError"
      compact
      :title="t('infra.egress.errorTitle')"
      :message="profilesErrorMessage"
      :retrying="isFetching"
      data-testid="egress-error"
      @retry="refetch"
    />

    <EmptyState
      v-else-if="!profiles.length"
      :title="t('infra.egress.emptyTitle')"
      :description="t('infra.egress.emptyHint')"
    >
      <template #icon>
        <svg width="44" height="44" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <circle cx="12" cy="12" r="9" />
          <path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" />
        </svg>
      </template>
      <template #action>
        <BaseButton variant="primary" @click="startCreate">{{ t('infra.egress.emptyCreateCta') }}</BaseButton>
      </template>
    </EmptyState>

    <div v-else class="egress-list">
      <article
        v-for="profile in profiles"
        :key="profile.id"
        class="egress-card"
        :class="{ 'egress-card--disabled': profile.enabled === false }"
        data-testid="egress-card"
      >
        <div
          class="egress-card__accent"
          :class="profile.enabled === false ? 'egress-card__accent--off' : 'egress-card__accent--on'"
          aria-hidden="true"
        />

        <div class="egress-card__body">
          <div class="egress-card__top">
            <div class="egress-card__identity">
              <div class="egress-card__title-row">
                <h3 class="egress-card__name">{{ profile.name || t('infra.egress.fallbackName', { id: profile.id }) }}</h3>
                <StatusPill
                  :status="profile.enabled === false ? 'disabled' : 'active'"
                  :label="profile.enabled === false ? t('infra.common.disabled') : t('infra.common.enabled')"
                  size="sm"
                />
              </div>

              <div class="egress-card__meta">
                <BaseBadge tone="neutral" subtone="secondary" shape="square" size="sm" mono>
                  {{ typeLabel(profile.type) }}
                </BaseBadge>
                <span class="egress-card__sep" aria-hidden="true">·</span>
                <span class="egress-card__id">#{{ profile.id }}</span>
                <template v-if="profile.revision != null">
                  <span class="egress-card__sep" aria-hidden="true">·</span>
                  <span class="egress-card__rev">{{ t('infra.egress.revisionLabel', { rev: profile.revision }) }}</span>
                </template>
              </div>
            </div>

            <div class="egress-card__actions">
              <BaseButton variant="secondary" size="sm" class="egress-card__btn" @click="startEdit(profile)">
                {{ t('infra.common.edit') }}
              </BaseButton>
              <BaseButton variant="danger-soft" size="sm" class="egress-card__btn" @click="openDeleteConfirm(profile)">
                {{ t('infra.common.delete') }}
              </BaseButton>
            </div>
          </div>

          <div v-if="profile.proxy_url" class="egress-card__proxy">
            <span class="egress-card__proxy-label">{{ t('infra.egress.proxyUrlLabel') }}</span>
            <code class="egress-card__proxy-url">{{ profile.proxy_url }}</code>
          </div>

          <p class="egress-card__desc" :class="{ 'egress-card__desc--empty': !profile.description }">
            {{ profile.description || t('infra.egress.noDescription') }}
          </p>

          <div v-if="servicesFor(profile).length" class="egress-card__services" data-testid="egress-service-refs">
            <ServiceRefLinks
              :services="servicesFor(profile)"
              :label="t('infra.egress.usedByLabel')"
              compact
            />
          </div>
        </div>
      </article>
    </div>

    <BaseModal
      v-model="showForm"
      :title="editingProfile ? t('infra.egress.modalEditTitle') : t('infra.egress.modalCreateTitle')"
      size="lg"
      :close-on-click-modal="false"
    >
      <EgressProfileForm
        :initial-data="editingProfile"
        :is-loading="isSaving"
        @submit="handleSubmit"
        @cancel="showForm = false"
      />
    </BaseModal>

    <DeleteConfirmDialog
      :show="!!deletingProfile"
      :title="t('infra.egress.deleteTitle')"
      :message="t('infra.egress.deleteMessage')"
      :name="deletingProfile?.name"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteEgressProfile.isPending?.value"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="closeDeleteConfirm"
    />
  </div>
</template>

<script setup>
import { computed, inject, ref } from 'vue'
import { useQuery } from '@tanstack/vue-query'
import {
  useEgressProfiles,
  useCreateEgressProfile,
  useUpdateEgressProfile,
  useDeleteEgressProfile
} from '../../hooks/useEgressProfiles'
import * as api from '../../api'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import EmptyState from '../base/EmptyState.vue'
import ErrorState from '../base/ErrorState.vue'
import PageHeader from '../base/PageHeader.vue'
import SkeletonList from '../base/SkeletonList.vue'
import StatusPill from '../base/StatusPill.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import EgressProfileForm from '../egress/EgressProfileForm.vue'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import { formatResourceInUseError, resolveEgressServiceLinks } from '../relay/serviceReferences.js'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const {
  data: profilesData,
  isLoading,
  isError = ref(false),
  error: profilesError = ref(null),
  isFetching = ref(false),
  refetch = () => {}
} = useEgressProfiles()
const createEgressProfile = useCreateEgressProfile()
const updateEgressProfile = useUpdateEgressProfile()
const deleteEgressProfile = useDeleteEgressProfile()

// Optional query for linked services: guard when mounted in unit tests without VueQueryPlugin.
const hasQueryClient = Boolean(inject('VUE_QUERY_CLIENT', null))
const servicesRef = hasQueryClient
  ? useQuery({
      queryKey: ['services', 'all', 'egress-profile-refs'],
      queryFn: async () => {
        if (typeof api.fetchAllServices !== 'function') return []
        try {
          const items = await api.fetchAllServices()
          return Array.isArray(items) ? items : []
        } catch {
          return []
        }
      }
    }).data
  : ref([])

const profiles = computed(() => profilesData.value ?? [])
const allServices = computed(() => (Array.isArray(servicesRef.value) ? servicesRef.value : []))
const enabledCount = computed(() => profiles.value.filter((profile) => profile.enabled !== false).length)
const isSaving = computed(() => createEgressProfile.isPending.value || updateEgressProfile.isPending.value)
const profilesErrorMessage = computed(
  () => profilesError.value?.response?.data?.message || profilesError.value?.message || t('infra.egress.errorFallback')
)

const showForm = ref(false)
const editingProfile = ref(null)
const deletingProfile = ref(null)
const deleteError = ref('')

function typeLabel(type) {
  const key = String(type || '').toLowerCase()
  const fullKey = `infra.egress.types.${key}`
  const translated = t(fullKey)
  if (translated !== fullKey) return translated
  return type || t('infra.egress.types.unknown')
}

function servicesFor(profile) {
  return resolveEgressServiceLinks(profile, allServices.value)
}

function startCreate() {
  editingProfile.value = null
  showForm.value = true
}

function startEdit(profile) {
  editingProfile.value = profile
  showForm.value = true
}

function closeForm() {
  showForm.value = false
  editingProfile.value = null
}

function openDeleteConfirm(profile) {
  deleteError.value = ''
  deletingProfile.value = profile
}

function closeDeleteConfirm() {
  deleteError.value = ''
  deletingProfile.value = null
}

async function handleSubmit(payload) {
  try {
    if (editingProfile.value) {
      await updateEgressProfile.mutateAsync({ id: editingProfile.value.id, ...payload })
    } else {
      await createEgressProfile.mutateAsync(payload)
    }
    closeForm()
  } catch {
    // Error surfaced by mutation hook.
  }
}

function confirmDelete() {
  if (!deletingProfile.value) return
  deleteError.value = ''
  deleteEgressProfile.mutate(deletingProfile.value.id, {
    onSuccess: () => {
      deleteError.value = ''
      deletingProfile.value = null
    },
    onError: (err) => {
      deleteError.value = formatResourceInUseError(err, t('infra.egress.deleteFailed'), t)
    }
  })
}
</script>

<style scoped>
.settings-egress {
  max-width: 1120px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.settings-egress__header {
  margin-bottom: 0;
}

.settings-egress__create-icon {
  flex-shrink: 0;
}

.task-header__stats {
  display: inline-flex;
  align-items: stretch;
  gap: 0;
  padding: 0.35rem 0.65rem;
  border-radius: var(--radius-lg);
  background: var(--color-bg-panel, var(--color-bg-surface));
  border: 1px solid var(--color-border-default);
  box-shadow: var(--shadow-xs);
}

.task-header__stat {
  display: flex;
  flex-direction: column;
  align-items: center;
  min-width: 2.5rem;
  padding: 0 0.55rem;
}

.task-header__stat-value {
  font-size: 1rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1.15;
  color: var(--color-text-primary);
  letter-spacing: -0.02em;
}

.task-header__stat-label {
  margin-top: 0.1rem;
  font-size: 0.6875rem;
  font-weight: 500;
  color: var(--color-text-tertiary);
}

.task-header__stat-divider {
  width: 1px;
  margin: 0.15rem 0;
  background: var(--color-border-subtle);
}

.egress-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  gap: var(--space-3);
}

.egress-card {
  position: relative;
  display: flex;
  overflow: hidden;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-panel, var(--color-bg-surface));
  box-shadow: var(--shadow-xs);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.egress-card:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-sm);
}

.egress-card--disabled {
  opacity: 0.85;
}

.egress-card__accent {
  width: 3px;
  flex-shrink: 0;
}

.egress-card__accent--on {
  background: var(--color-success);
}

.egress-card__accent--off {
  background: var(--color-border-strong);
}

.egress-card__body {
  flex: 1;
  min-width: 0;
  padding: var(--space-4);
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
}

.egress-card__top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-3);
}

.egress-card__identity {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}

.egress-card__title-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
}

.egress-card__name {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: -0.015em;
  line-height: 1.3;
  color: var(--color-text-primary);
}

.egress-card__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.2rem 0.35rem;
  min-width: 0;
  font-size: 0.75rem;
  line-height: 1.35;
  color: var(--color-text-tertiary);
}

.egress-card__sep {
  color: var(--color-border-strong);
  user-select: none;
}

.egress-card__id,
.egress-card__rev {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-weight: 500;
}

.egress-card__proxy {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  min-width: 0;
  padding: 0.35rem 0.55rem;
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
  border: 1px solid var(--color-border-subtle);
}

.egress-card__proxy-label {
  flex-shrink: 0;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--color-text-muted);
}

.egress-card__proxy-url {
  min-width: 0;
  font-family: var(--font-mono);
  font-size: 0.75rem;
  color: var(--color-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.egress-card__desc {
  margin: 0;
  font-size: var(--text-sm);
  line-height: 1.5;
  color: var(--color-text-secondary);
  word-break: break-word;
}

.egress-card__desc--empty {
  color: var(--color-text-muted);
  font-style: italic;
}

.egress-card__services {
  padding-top: 0.25rem;
  border-top: 1px solid var(--color-border-subtle);
}

.egress-card__actions {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-shrink: 0;
}

@media (max-width: 640px) {
  .egress-list {
    grid-template-columns: 1fr;
  }

  .egress-card__top {
    flex-direction: column;
  }

  .egress-card__actions {
    width: 100%;
  }

  .egress-card__actions :deep(.btn) {
    flex: 1;
    justify-content: center;
  }

  .task-header__stats {
    width: 100%;
    justify-content: center;
  }
}

@media (min-width: 1920px) {
  .settings-egress { max-width: 1600px; }
}
</style>
