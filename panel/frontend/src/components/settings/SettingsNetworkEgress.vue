<template>
  <div class="settings-egress">
    <PageHeader
      :title="t('infra.egress.title')"
      compact
      inline-actions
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
      v-if="isLoading && !profiles.length"
      variant="rows"
      :count="3"
      :label="t('infra.egress.loadingLabel')"
      data-testid="egress-loading"
    />

    <ErrorState
      v-else-if="isError && !profiles.length"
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
    />

    <template v-else>
      <ErrorState
        v-if="isError"
        compact
        :title="t('infra.egress.refreshFailed')"
        :message="profilesErrorMessage"
        :retrying="isFetching"
        @retry="refetch"
      />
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

      <ResourceList v-else class="egress-list" :aria-label="t('infra.egress.listAria')" data-testid="egress-list">
        <template #header>
          <div class="egress-list__head" aria-hidden="true">
            <span>{{ t('infra.egressForm.nameLabel') }}</span>
            <span>{{ t('infra.egress.route') }}</span>
            <span>{{ t('infra.egress.usedByLabel') }}</span>
            <span>{{ t('infra.relay.colStatus') }}</span>
            <span>{{ t('infra.relay.colActions') }}</span>
          </div>
        </template>
        <ResourceRow
          v-for="{ profile, name, address, services } in visibleProfiles"
          :key="profile.id"
          :title="name"
          :muted="profile.enabled === false"
          data-testid="egress-card"
          clickable
          @open="startEdit(profile)"
        >
          <template #meta>
            <span class="egress-list__address" :class="{ 'egress-list__address--proxy': address }">{{ address || typeLabel(profile.type) }}</span>
            <div class="settings-egress__services">
              <ServiceRefLinks
                v-if="services.length"
                :services="services"
                :label="t('infra.egress.usedByLabel')"
                :max-visible="2"
                compact
                data-testid="egress-service-refs"
              />
              <!-- No reference list on the row: one filtered /services page on demand. -->
              <LazyServiceRefs
                v-else
                :label="t('infra.egress.usedByLabel')"
                :egress-profile-id="profile.id"
                :max-visible="2"
                compact
                data-testid="egress-lazy-service-refs"
              />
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
              :label="t('common.moreActions') + ' · ' + name"
              @select="onRowMenu(profile, $event)"
            />
            <BaseIconButton
              v-for="item in rowMenuItems"
              :key="item.id"
              :title="item.label + ' · ' + name"
              :tone="item.tone"
              class="settings-egress__btn"
              :data-testid="'egress-row-' + item.id"
              @click="onRowMenu(profile, item)"
            >
              <span :class="item.id === 'edit' ? 'i-ph-pencil-simple' : 'i-ph-trash'" aria-hidden="true"></span>
            </BaseIconButton>
          </template>
        </ResourceRow>
      </ResourceList>
    </template>

    <BaseModal
      :model-value="showForm"
      :title="editingProfile ? t('infra.egress.modalEditTitle') : t('infra.egress.modalCreateTitle')"
      :subtitle="formSubtitle"
      :before-close="formGuard.guardBeforeClose"
      :prevent-close="isSaving"
      fit-content-on-mobile
      @update:model-value="closeForm"
    >
      <EgressProfileForm
        :initial-data="editingProfile"
        :is-loading="isSaving"
        :submit-error="submitError"
        @dirty-change="formDirty = $event"
        @clear-error="submitError = ''"
        @submit="handleSubmit"
        @cancel="formGuard.requestLeave(closeForm)"
      />
    </BaseModal>

    <ConfirmDialog
      v-model="formGuard.confirmOpen.value"
      :title="t('infra.common.unsavedTitle')"
      :message="t('infra.common.unsavedMessage')"
      :confirm-text="t('infra.common.unsavedConfirm')"
      :cancel-text="t('infra.common.unsavedCancel')"
      tone="danger"
      @confirm="formGuard.confirmLeave()"
      @cancel="formGuard.cancelLeave()"
    />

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
import { computed, ref } from 'vue'
import {
  useEgressProfiles,
  useCreateEgressProfile,
  useUpdateEgressProfile,
  useDeleteEgressProfile
} from '../../hooks/useEgressProfiles'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseIconButton from '../base/BaseIconButton.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import { useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { parseProxyAddress } from '../egress/proxyAddress'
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
import LazyServiceRefs from '../certs/LazyServiceRefs.vue'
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

const profiles = computed(() => profilesData.value ?? [])
const isSaving = computed(() => createEgressProfile.isPending.value || updateEgressProfile.isPending.value)
const profilesErrorMessage = computed(
  () => profilesError.value?.response?.data?.message || profilesError.value?.message || t('infra.egress.errorFallback')
)

const searchQuery = ref('')
const statusFilter = ref('all')
const rows = computed(() => profiles.value.map(profile => ({
  profile,
  name: profile.name || t('infra.egress.fallbackName', { id: profile.id }),
  address: profile.type !== 'direct' && parseProxyAddress(profile.proxy_url)?.address,
  services: resolveEgressServiceLinks(profile)
})))
const searchedProfiles = computed(() => {
  const needle = searchQuery.value.trim().toLowerCase()
  if (!needle) return rows.value
  return rows.value.filter(({ profile, name, address, services }) =>
    [name, profile.type, typeLabel(profile.type), address, profile.description, '#' + profile.id, ...services.map(service => service.name)]
      .some(value => String(value || '').toLowerCase().includes(needle))
  )
})
const searchedEnabledCount = computed(() => searchedProfiles.value.filter(({ profile }) => profile.enabled !== false).length)
const statusSegments = computed(() => [
  { value: 'all', label: t('infra.common.all'), count: searchedProfiles.value.length },
  { value: 'enabled', label: t('infra.common.enabled'), count: searchedEnabledCount.value },
  { value: 'disabled', label: t('infra.common.disabled'), count: searchedProfiles.value.length - searchedEnabledCount.value }
])
const visibleProfiles = computed(() => searchedProfiles.value.filter(({ profile }) => {
  if (statusFilter.value === 'enabled' && profile.enabled === false) return false
  if (statusFilter.value === 'disabled' && profile.enabled !== false) return false
  return true
}))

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
const submitError = ref('')
const formDirty = ref(false)
const formGuard = useUnsavedGuard({ isDirty: formDirty })
const formSubtitle = computed(() => {
  const profile = editingProfile.value
  if (!profile) return ''
  const revision = profile.revision != null ? t('infra.egress.revisionLabel', { rev: profile.revision }) : ''
  return ['#' + profile.id, revision].filter(Boolean).join(' · ')
})

function typeLabel(type) {
  const key = String(type || '').toLowerCase()
  const fullKey = `infra.egress.types.${key}`
  const translated = t(fullKey)
  if (translated !== fullKey) return translated
  return type || t('infra.egress.types.unknown')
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
  formDirty.value = false
  submitError.value = ''
  formGuard.reset()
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
  if (isSaving.value) return
  submitError.value = ''
  try {
    if (editingProfile.value) {
      await updateEgressProfile.mutateAsync({ id: editingProfile.value.id, ...payload })
    } else {
      await createEgressProfile.mutateAsync(payload)
    }
    closeForm()
  } catch (err) {
    submitError.value = formatResourceInUseError(err, t('infra.egress.saveFailed'), t)
  }
}

function confirmDelete() {
  if (!deletingProfile.value || deleteEgressProfile.isPending?.value) return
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

.egress-list {
  container: egress / inline-size;
  --cols: minmax(0, 1fr) minmax(0, 1.55fr) minmax(6rem, 1fr) 5.5rem 4.5rem;
}

.egress-list__head,
.egress-list :deep(.resource-row) {
  display: grid;
  grid-template-columns: var(--cols);
  align-items: center;
  gap: var(--space-3);
}

.egress-list__head { width: 100%; }
.egress-list__head > :last-child { text-align: end; }

.egress-list :deep(.resource-row) {
  grid-template-areas: 'main address services status actions';
  min-height: 4rem;
  padding-block: var(--space-3-5);
}

.egress-list :deep(.resource-row__main) { grid-area: main; }
.egress-list :deep(.resource-row__title) {
  white-space: normal;
  overflow-wrap: anywhere;
}
.egress-list :deep(.resource-row__meta) { display: contents; }
.egress-list :deep(.resource-row__actions) { grid-area: actions; }
.egress-list :deep(.resource-row__status) { grid-area: status; justify-content: flex-start; }
.egress-list .settings-egress__menu { display: none; }
.settings-egress__services { grid-area: services; min-width: 0; }

.egress-list__address {
  grid-area: address;
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}

.egress-list__address--proxy {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

@container egress (max-width: 42rem) {
  .egress-list :deep(.resource-list__header),
  .egress-list .settings-egress__btn { display: none; }
  .egress-list .settings-egress__menu { display: inline-flex; }
  .egress-list :deep(.resource-row) {
    grid-template-areas:
      'main status actions'
      'address address address'
      'services services services';
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: var(--space-1-5) var(--space-2);
  }
}

@media (min-width: 1920px) {
  .settings-egress { max-width: 1600px; }
}
</style>
