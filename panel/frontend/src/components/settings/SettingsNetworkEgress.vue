<template>
  <div class="settings-egress">
    <NetworkCenterChrome
      domain="egress"
      :title="t('infra.egress.title')"
      class="settings-egress__header"
    >
      <template #actions>
        <BaseButton variant="primary" class="settings-egress__create-btn" @click="startCreate">
          <span class="i-ph-plus-bold" aria-hidden="true"></span>
          {{ t('infra.egress.createBtn') }}
        </BaseButton>
      </template>
    </NetworkCenterChrome>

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
            <span>{{ t('infra.relay.colStatus') }}</span>
          </div>
        </template>
        <ResourceRow
          v-for="{ profile, name, address, services, disabled } in visibleProfiles"
          :key="profile.id"
          :title="name"
          :muted="disabled"
          data-testid="egress-card"
          clickable
          @open="startEdit(profile)"
        >
          <template #meta>
            <div class="egress-list__route">
              <span
                class="egress-list__type-badge"
                :data-egress-type="egressTypeTone(profile.type)"
                data-testid="egress-type-badge"
              >{{ typeLabel(profile.type) }}</span>
              <span v-if="address" class="egress-list__address egress-list__address--proxy">{{ address }}</span>
            </div>
            <div
              v-if="openServices === profile.id"
              class="settings-egress__services"
              data-testid="egress-service-refs"
              @click.stop
            >
              <span>{{ t('infra.egress.usedByLabel') }}</span>
              <ServiceRefLinks v-if="services.length" :services="services" :max-visible="6" compact />
              <!-- No reference list on the row: one filtered /services page on demand. -->
              <LazyServiceRefsBody v-else :egress-profile-id="profile.id" :max-visible="6" />
              <button type="button" class="settings-egress__hide" @click="hideServices">{{ t('infra.common.hideReferences') }}</button>
            </div>
          </template>
          <template #status>
            <StatusPill
              :status="disabled ? 'disabled' : 'active'"
              :label="disabled ? t('infra.common.disabled') : t('infra.common.enabled')"
              size="sm"
            />
          </template>
          <template #actions>
            <BaseActionMenu
              :items="rowMenuItems"
              :label="t('common.moreActions') + ' · ' + name"
              @select="onRowMenu(profile, $event)"
            />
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
import ConfirmDialog from '../base/ConfirmDialog.vue'
import { useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { parseProxyAddress } from '../egress/proxyAddress'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import EmptyState from '../base/EmptyState.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ResourceList from '../base/ResourceList.vue'
import ResourceRow from '../base/ResourceRow.vue'
import ErrorState from '../base/ErrorState.vue'
import NetworkCenterChrome from '../relay/NetworkCenterChrome.vue'
import SkeletonList from '../base/SkeletonList.vue'
import StatusPill from '../base/StatusPill.vue'
import DeleteConfirmDialog from '../DeleteConfirmDialog.vue'
import EgressProfileForm from '../egress/EgressProfileForm.vue'
import ServiceRefLinks from '../certs/ServiceRefLinks.vue'
import LazyServiceRefsBody from '../certs/LazyServiceRefsBody.vue'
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

const profiles = computed(() => profilesData.value ?? [])
const isSaving = computed(() => createEgressProfile.isPending.value || updateEgressProfile.isPending.value)
const profilesErrorMessage = computed(
  () => profilesError.value?.response?.data?.message || profilesError.value?.message || t('infra.egress.errorFallback')
)

const searchQuery = ref('')
const statusFilter = ref('all')
const rows = computed(() => profiles.value.map(profile => ({
  profile,
  disabled: profile.enabled === false,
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

// The profile whose linked services are shown below its row.
const openServices = ref(null)
const rowMenuItems = computed(() => [
  { id: 'edit', label: t('infra.common.edit') },
  { id: 'services', label: t('infra.common.viewServices') },
  { id: 'delete', label: t('infra.common.delete'), tone: 'danger' }
])

// The button goes away with the block it closes; the row menu that opened the
// block takes the focus back.
function hideServices(event) {
  event.currentTarget.closest('[data-testid="egress-card"]')?.querySelector('.base-action-menu__trigger')?.focus()
  openServices.value = null
}

function onRowMenu(profile, item) {
  if (item?.id === 'edit') startEdit(profile)
  else if (item?.id === 'services') openServices.value = profile.id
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

function egressTypeTone(type) {
  const key = String(type || '').toLowerCase()
  if (key === 'direct') return 'direct'
  if (key.startsWith('socks')) return 'socks'
  if (key === 'http' || key === 'https') return 'http'
  return 'proxy'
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
  --cols: minmax(0, 1fr) minmax(0, 1.5fr) 7rem 2.25rem;
}

.egress-list__head,
.egress-list :deep(.resource-row) {
  display: grid;
  grid-template-columns: var(--cols);
  align-items: center;
  gap: 0 var(--space-4);
}

.egress-list__head { width: 100%; }

.egress-list :deep(.resource-row) {
  grid-template-areas:
    'main address status actions'
    'services services services services';
}

.egress-list :deep(.resource-row__main) { grid-area: main; }
.egress-list :deep(.resource-row__title) {
  white-space: normal;
  overflow-wrap: anywhere;
}
.egress-list :deep(.resource-row__meta) { display: contents; }
.egress-list :deep(.resource-row__actions) { grid-area: actions; }
.egress-list :deep(.resource-row__status) { grid-area: status; justify-content: flex-start; }

.settings-egress__services {
  grid-area: services;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 var(--space-3);
  min-width: 0;
  padding-top: var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  cursor: auto;
}

.settings-egress__hide {
  min-height: 1.5rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--color-text-secondary);
  font: inherit;
  cursor: pointer;
}

.settings-egress__hide:hover { color: var(--color-primary); }
.settings-egress__hide:focus-visible { outline: none; border-radius: var(--radius-xs); box-shadow: var(--shadow-focus); }

.egress-list__route {
  grid-area: address;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.egress-list__type-badge {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  padding: 0 0.5rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--color-proto-proxy-border);
  background: var(--color-proto-proxy-bg);
  color: var(--color-proto-proxy-text);
  font-size: 0.6875rem;
  font-weight: var(--font-semibold);
  letter-spacing: 0.01em;
  white-space: nowrap;
  flex-shrink: 0;
}

.egress-list__type-badge[data-egress-type='direct'] {
  background: var(--color-proto-https-bg);
  border-color: var(--color-proto-https-border);
  color: var(--color-proto-https-text);
}

.egress-list__type-badge[data-egress-type='socks'] {
  background: var(--color-proto-tcp-bg);
  border-color: var(--color-proto-tcp-border);
  color: var(--color-proto-tcp-text);
}

.egress-list__type-badge[data-egress-type='http'] {
  background: var(--color-proto-http-bg);
  border-color: var(--color-proto-http-border);
  color: var(--color-proto-http-text);
}

.egress-list__address {
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: var(--text-sm);
  color: var(--color-text-primary);
}

.egress-list__address--proxy {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

@container egress (max-width: 42rem) {
  .egress-list :deep(.resource-list__header) { display: none; }
  .egress-list :deep(.resource-list__header + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .egress-list :deep(.resource-row) {
    grid-template-areas:
      'main status actions'
      'address address address'
      'services services services';
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 0 var(--space-2);
  }
}

@media (min-width: 1920px) {
  .settings-egress { max-width: 1600px; }
}
</style>
