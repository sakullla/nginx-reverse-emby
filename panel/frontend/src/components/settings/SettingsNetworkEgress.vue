<template>
  <div class="settings-egress">
    <PageHeader
      :title="t('infra.egress.title')"
      :description="t('infra.egress.description')"
      class="settings-egress__header"
    >
      <template #badge>
        <InfoTip
          :label="t('infra.egress.helpLabel')"
          :content="t('infra.egress.helpBody')"
          :learn-more-href="SERVICE_DOC_LINKS.egress"
          placement="bottom"
        />
      </template>
      <template #actions>
        <BaseButton variant="primary" class="settings-egress__create-btn" @click="startCreate">
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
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
      illustration="generic"
      :title="t('infra.egress.emptyTitle')"
      :description="t('infra.egress.emptyHint')"
    >
      <template #action>
        <BaseButton variant="primary" @click="startCreate">{{ t('infra.egress.emptyCreateCta') }}</BaseButton>
      </template>
    </EmptyState>

    <template v-else>
      <FilterToolbar
        class="settings-egress__toolbar"
        :search="searchQuery"
        :search-placeholder="t('infra.egress.searchPlaceholder')"
        :search-label="t('infra.egress.searchPlaceholder')"
        :segments="statusSegments"
        :segment="statusFilter"
        :segment-label="t('infra.egress.statusFilterLabel')"
        @update:search="searchQuery = $event"
        @update:segment="statusFilter = $event"
      />

      <EmptyState
        v-if="!visibleProfiles.length"
        compact
        illustration="search"
        :title="t('infra.egress.noMatchTitle')"
        description=""
      >
        <template #action>
          <BaseButton variant="secondary" data-testid="egress-clear-filters" @click="clearFilters">
            {{ t('infra.common.clearFilters') }}
          </BaseButton>
        </template>
      </EmptyState>

      <ResourceList v-else :aria-label="t('infra.egress.listAria')" data-testid="egress-list">
        <ResourceRow
          v-for="profile in visibleProfiles"
          :key="profile.id"
          :title="profile.name || t('infra.egress.fallbackName', { id: profile.id })"
          :muted="profile.enabled === false"
          data-testid="egress-card"
        >
          <template #leading>
            <span class="i-ph-globe-hemisphere-west settings-egress__icon"></span>
          </template>
          <template #badges>
            <BaseBadge tone="neutral" subtone="secondary" shape="square" size="sm" mono>
              {{ typeLabel(profile.type) }}
            </BaseBadge>
          </template>
          <template #subtitle>
            <span class="settings-egress__sub">
              <span class="settings-egress__mono">#{{ profile.id }}</span>
              <code v-if="profile.proxy_url" class="settings-egress__mono settings-egress__proxy" :title="profile.proxy_url">{{ profile.proxy_url }}</code>
              <span v-if="profile.description" class="settings-egress__desc" :title="profile.description">{{ profile.description }}</span>
              <span v-if="profile.revision != null" class="settings-egress__mono">{{ t('infra.egress.revisionLabel', { rev: profile.revision }) }}</span>
            </span>
          </template>
          <template #meta>
            <div class="settings-egress__services">
              <ServiceRefLinks
                v-if="servicesFor(profile).length"
                :services="servicesFor(profile)"
                :label="t('infra.egress.usedByLabel')"
                :max-visible="2"
                compact
                data-testid="egress-service-refs"
              />
              <span v-else class="settings-egress__muted">{{ t('infra.egress.unusedByServices') }}</span>
            </div>
          </template>
          <template #status>
            <StatusPill
              :status="profile.enabled === false ? 'disabled' : 'active'"
              :label="profile.enabled === false ? t('infra.common.disabled') : t('infra.common.enabled')"
              size="sm"
            />
          </template>
          <template #actions>
            <BaseActionMenu
              class="settings-egress__menu"
              :items="rowMenuItems"
              @select="onRowMenu(profile, $event)"
            />
            <BaseButton variant="ghost" size="sm" class="settings-egress__btn" @click="startEdit(profile)">
              {{ t('infra.common.edit') }}
            </BaseButton>
            <BaseButton variant="ghost" size="sm" class="settings-egress__btn settings-egress__btn--danger" @click="openDeleteConfirm(profile)">
              {{ t('infra.common.delete') }}
            </BaseButton>
          </template>
        </ResourceRow>
      </ResourceList>
    </template>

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
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseBadge from '../base/BaseBadge.vue'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import EmptyState from '../base/EmptyState.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import InfoTip from '../base/InfoTip.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import ErrorState from '../base/ErrorState.vue'
import PageHeader from '../base/PageHeader.vue'
import SkeletonList from '../base/SkeletonList.vue'
import StatusPill from '../base/StatusPill.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import EgressProfileForm from '../egress/EgressProfileForm.vue'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import { formatResourceInUseError, resolveEgressServiceLinks } from '../relay/serviceReferences.js'
import { useI18n } from '../../i18n'
import { SERVICE_DOC_LINKS } from '../../constants/docLinks'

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

const searchQuery = ref('')
const statusFilter = ref('all')
const statusSegments = computed(() => [
  { value: 'all', label: t('infra.common.all'), count: profiles.value.length },
  { value: 'enabled', label: t('infra.common.enabled'), count: enabledCount.value },
  { value: 'disabled', label: t('infra.common.disabled'), count: profiles.value.length - enabledCount.value }
])
const visibleProfiles = computed(() => {
  const needle = searchQuery.value.trim().toLowerCase()
  return profiles.value.filter((profile) => {
    if (statusFilter.value === 'enabled' && profile.enabled === false) return false
    if (statusFilter.value === 'disabled' && profile.enabled !== false) return false
    if (!needle) return true
    return [profile.name, profile.type, profile.proxy_url, profile.description, `#${profile.id}`]
      .some((value) => String(value || '').toLowerCase().includes(needle))
  })
})

// Phone widths fold Edit / Delete into one row menu.
const rowMenuItems = computed(() => [
  { id: 'edit', label: t('infra.common.edit') },
  { id: 'delete', label: t('infra.common.delete'), tone: 'danger' }
])

function onRowMenu(profile, item) {
  if (item?.id === 'edit') startEdit(profile)
  else if (item?.id === 'delete') openDeleteConfirm(profile)
}

function clearFilters() {
  searchQuery.value = ''
  statusFilter.value = 'all'
}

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
  gap: var(--space-4);
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.settings-egress__header {
  margin-bottom: 0;
}

.settings-egress__icon {
  width: 1.125rem;
  height: 1.125rem;
}

.settings-egress__sub {
  display: inline;
  min-width: 0;
}

.settings-egress__sub > * + *::before {
  content: '·';
  margin: 0 var(--space-1-5);
  color: var(--color-text-tertiary);
  font-family: var(--font-sans, inherit);
}

.settings-egress__mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.settings-egress__proxy,
.settings-egress__desc {
  overflow-wrap: anywhere;
}

.settings-egress__proxy {
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.settings-egress__services {
  display: flex;
  align-items: center;
  min-width: 0;
  max-width: 22rem;
}

.settings-egress__muted {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

.settings-egress__btn--danger {
  color: var(--color-danger-text);
}

.settings-egress .settings-egress__menu {
  display: none;
}

@media (max-width: 640px) {
  .settings-egress__services {
    max-width: 100%;
  }

  .settings-egress .settings-egress__menu {
    display: inline-flex;
  }

  .settings-egress .settings-egress__btn {
    display: none;
  }
}

@media (min-width: 1920px) {
  .settings-egress { max-width: 1600px; }
}
</style>
