<template>
  <div class="settings-egress">
    <ServiceReturnLink v-if="hasOrigin && !denied" />
    <NetworkCenterChrome
      domain="egress"
      :title="t('infra.networkCenter.title')"
      class="settings-egress__header"
    >
      <template v-if="canManage" #actions>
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
      :description="canManage ? t('infra.egress.emptyHint') : ''"
    >
      <template v-if="canManage" #action>
        <BaseButton variant="primary" @click="startCreate">{{ t('infra.egress.emptyCreateCta') }}</BaseButton>
      </template>
    </EmptyState>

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
        :search="search"
        :search-placeholder="t('infra.egress.searchPlaceholder')"
        :search-label="t('infra.egress.searchPlaceholder')"
        :segments="segments"
        :segment="values.status"
        :segment-label="t('infra.egress.statusFilterLabel')"
        @update:search="filter('search', $event)"
        @update:segment="filter('status', $event)"
      />
      <div ref="start" class="settings-egress__tools" tabindex="-1">
        <InfraListShortcuts
          prefix="egress"
          :values="values"
          :options="shortcuts"
          :total="total"
          :sort-options="sortOptions"
          :sort="values.sort"
          @filter="filter($event.key, $event.value)"
          @update:sort="filter('sort', $event)"
        />
      </div>

      <EmptyState
        v-if="!total"
        compact
        illustration="search"
        :title="t('infra.egress.noMatchTitle')"
        description=""
      >
        <template v-if="canManage" #action>
          <BaseButton variant="secondary" data-testid="egress-clear-filters" @click="clearFilters">
            {{ t('infra.common.clearFilters') }}
          </BaseButton>
        </template>
      </EmptyState>

      <EgressProfileList
        v-else
        :rows="visible"
        @edit="startEdit"
        @delete="openDeleteConfirm"
      />
      <ListPagination
        v-if="total > pageSize"
        :page="page"
        :page-size="pageSize"
        :total="total"
        test-prefix="egress"
        @update:page="changePage"
      />
    </template>

    <BaseModal
      v-if="canManage"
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

    <ResourceImpactDialog
      v-if="canManage"
      kind="egress"
      require-unused
      irreversible
      :items="deleteItem ? [deleteItem] : []"
      :show="!!deleteItem"
      :title="t('infra.egress.deleteTitle')"
      :message="t('infra.egress.deleteMessage')"
      :confirm-text="t('infra.common.confirmDelete')"
      :loading="deleteEgressProfile.isPending?.value"
      :error="deleteError"
      @confirm="confirmDelete"
      @cancel="closeDeleteConfirm"
    />
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useResourceAccess, useResourceResult } from '../../context/resourceAccess.js'
import {
  useEgressProfiles,
  useCreateEgressProfile,
  useUpdateEgressProfile,
  useDeleteEgressProfile
} from '../../hooks/useEgressProfiles'
import EgressProfileList from '../egress/EgressProfileList.vue'
import { useEgressList } from '../egress/useEgressList.js'
import ListPagination from '../common/ListPagination.vue'
import ServiceReturnLink from '../common/ServiceReturnLink.vue'
import InfraListShortcuts from '../certs/InfraListShortcuts.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import { useUnsavedGuard } from '../../composables/useUnsavedGuard'
import { safeProxyText } from '../egress/proxyAddress'
import BaseButton from '../base/BaseButton.vue'
import BaseModal from '../base/BaseModal.vue'
import EmptyState from '../base/EmptyState.vue'
import FilterToolbar from '../base/FilterToolbar.vue'
import ErrorState from '../base/ErrorState.vue'
import NetworkCenterChrome from '../relay/NetworkCenterChrome.vue'
import SkeletonList from '../base/SkeletonList.vue'
import ResourceImpactDialog from '../certs/ResourceImpactDialog.vue'
import EgressProfileForm from '../egress/EgressProfileForm.vue'
import { formatResourceInUseError } from '../relay/serviceReferences.js'
import { useI18n } from '../../i18n'

const { t } = useI18n()
const { canRead, canWrite } = useResourceAccess()

const {
  data: profilesData,
  isLoading,
  denied,
  isError: queryFailed = ref(false),
  error: profilesError = ref(null),
  isFetching = ref(false),
  refetch = () => {}
} = useResourceResult(useEgressProfiles(), canRead)
const isError = computed(() => denied.value || queryFailed.value)
const canManage = computed(() => canWrite.value && !denied.value)
const createEgressProfile = useCreateEgressProfile()
const updateEgressProfile = useUpdateEgressProfile()
const deleteEgressProfile = useDeleteEgressProfile()

const profiles = computed(() => profilesData.value ?? [])
const isSaving = computed(() => createEgressProfile.isPending.value || updateEgressProfile.isPending.value)
const profilesErrorMessage = computed(
  () => denied.value ? t('infra.impact.accessLost') : safeProxyText(profilesError.value?.response?.data?.message || profilesError.value?.message) || t('infra.egress.errorFallback')
)

const {
  hasOrigin, start, values, search, sortOptions, shortcuts, visible, segments,
  total, pageSize, page, changePage, filter, clearFilters
} = useEgressList(profiles, computed(() => isLoading.value || isError.value))

const showForm = ref(false)
const editingProfile = ref(null)
const deleteItem = ref(null)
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

watch(canManage, allowed => {
  if (allowed) return
  closeForm()
  closeDeleteConfirm()
})

function startCreate() {
  if (!canManage.value) return
  editingProfile.value = null
  showForm.value = true
}

function startEdit(profile) {
  if (!canManage.value) return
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

function openDeleteConfirm(row) {
  if (!canManage.value) return
  deleteError.value = ''
  deleteItem.value = row.profile
}

function closeDeleteConfirm() {
  deleteError.value = ''
  deleteItem.value = null
}

async function handleSubmit(payload) {
  if (!canManage.value) return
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
    submitError.value = safeProxyText(formatResourceInUseError(err, t('infra.egress.saveFailed'), t))
  }
}

function confirmDelete() {
  if (!canManage.value) return
  if (!deleteItem.value || deleteEgressProfile.isPending?.value) return
  deleteError.value = ''
  deleteEgressProfile.mutate(deleteItem.value.id, {
    onSuccess: () => {
      deleteError.value = ''
      deleteItem.value = null
    },
    onError: (err) => {
      deleteError.value = safeProxyText(formatResourceInUseError(err, t('infra.egress.deleteFailed'), t))
    }
  })
}
</script>

<style scoped>
.settings-egress {
  max-width: 1280px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  animation: fadeIn var(--duration-normal) var(--ease-default) both;
}

.settings-egress__header {
  margin-bottom: 0;
}

.settings-egress__tools {
  margin-bottom: calc(-1 * var(--space-3));
  scroll-margin-top: var(--space-4);
}
.settings-egress__tools:focus { outline: none; }

@media (min-width: 1920px) {
  .settings-egress { max-width: 1440px; }
}

@media (min-width: 2560px) {
  .settings-egress { max-width: 1600px; }
}
</style>
