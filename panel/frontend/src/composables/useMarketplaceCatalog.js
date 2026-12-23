import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchRepositoryContents, fetchRepositorySources, refreshRepositorySource } from '../api/pluginRepositories'
import { fetchPluginPackageDetail, fetchPlugins, installPlugin, upgradePlugin } from '../api/plugins'
import { sanitizePluginText } from '../api/pluginSecurity'
import { messageStore } from '../stores/messages'
import { formatPanelDateTime } from '../utils/panelDateTime.js'
import { pluginOperationKindLabel } from '../utils/pluginOperationLabels.js'
import { t } from '../i18n/index.js'

const DOWNLOAD_STEP_IDS = ['connect', 'download', 'verify', 'permissions']

export function sourceQueryValue(source) {
  if (Array.isArray(source)) return String(source[0] || '').trim()
  return String(source || '').trim()
}

export function resolveMarketplacePackage(packages, pluginId, sourceQuery) {
  const id = String(pluginId || '').trim()
  if (!id) return null
  const matches = (packages || []).filter((item) => String(item?.plugin?.id || '').trim() === id)
  if (!matches.length) return null
  const sourceId = sourceQueryValue(sourceQuery)
  if (sourceId) {
    return matches.find((item) => String(item?.source?.id || '').trim() === sourceId) || null
  }
  return matches.find((item) => item?.source?.kind === 'official') || matches[0]
}

export function marketplaceDetailHref(item) {
  const pluginId = String(item?.plugin?.id || '').trim()
  if (!pluginId) return ''
  const sourceId = String(item?.source?.id || '').trim()
  const path = `/plugins/marketplace/${encodeURIComponent(pluginId)}`
  return sourceId ? `${path}?source=${encodeURIComponent(sourceId)}` : path
}

export function packageKey(item) {
  return `${item?.source?.id || ''}:${item?.plugin?.id || ''}:${item?.plugin?.version || ''}`
}

export function pluginTitle(item) {
  const plugin = item?.plugin || {}
  const name = String(plugin.name || plugin.manifest?.name || '').trim()
  if (name) return name
  const id = String(plugin.id || '').trim()
  if (id) return id
  return t('plugins.marketplace.catalog.untitled')
}

export function pluginBlurb(item) {
  return sanitizePluginText(item?.plugin?.description || item?.plugin?.manifest?.description || '').trim()
}

export function sourceKindLabel(kind) {
  return kind === 'official'
    ? t('plugins.common.officialSource')
    : t('plugins.common.unofficialSource')
}

export function sourceName(sourceItem) {
  const name = String(sourceItem?.name || '').trim()
  if (!name) return ''
  if (name === sourceKindLabel(sourceItem?.kind) || name === '官方来源' || name === '非官方来源') return ''
  return name
}

export function formatVersionTag(version) {
  const text = String(version || '').trim()
  if (!text) return ''
  return /^[vV]/.test(text) ? text : `v${text}`
}

export function formatPackageSize(bytes) {
  if (!Number.isFinite(bytes) || bytes <= 0) return ''
  if (bytes < 1024) return `${Math.round(bytes)} B`
  if (bytes < 1024 * 1024) {
    const kb = bytes / 1024
    return `${kb >= 10 ? kb.toFixed(0) : kb.toFixed(1)} KB`
  }
  const mb = bytes / (1024 * 1024)
  return `${mb >= 10 ? mb.toFixed(0) : mb.toFixed(1)} MB`
}

export function packageSizeLabel(item) {
  const blob = Number(item?.plugin?.blob_size)
  if (Number.isFinite(blob) && blob > 0) return formatPackageSize(blob)
  const artifacts = Array.isArray(item?.plugin?.artifacts) ? item.plugin.artifacts : []
  const total = artifacts.reduce((sum, artifact) => sum + (Number(artifact?.size) || 0), 0)
  return total > 0 ? formatPackageSize(total) : ''
}

export function previewPackageDetail(item) {
  const plugin = item?.plugin || {}
  return {
    catalog_only: true,
    digest: plugin.sha256,
    version: plugin.version,
    runtime: plugin.runtime || {},
    artifacts: plugin.artifacts || [],
    signature: { key_id: plugin.signature_key_id || '' },
    manifest: {
      id: plugin.id,
      name: plugin.name,
      description: plugin.description || '',
      compatibility: plugin.compatibility || {},
      extension_points: plugin.capabilities || [],
    },
  }
}

export function pluginHasUpgrade(current, item) {
  if (!current) return false
  const installedVersion = String(current.active_version || '').trim()
  const marketVersion = String(item?.plugin?.version || '').trim()
  if (installedVersion && marketVersion) return installedVersion !== marketVersion
  const installedDigest = String(current.active_package_digest || '').trim().toLowerCase()
  const marketDigest = String(item?.plugin?.sha256 || '').trim().toLowerCase()
  return Boolean(installedDigest && marketDigest && installedDigest !== marketDigest)
}

export function useMarketplaceCatalog() {
  const router = useRouter()

  const loading = ref(true)
  const actionBusy = ref(false)
  const detailLoading = ref(false)
  const catalogRefreshing = ref(false)
  const error = ref('')
  const actionError = ref('')
  const packages = ref([])
  const installed = ref([])
  const catalogSources = ref([])
  const lastCatalogCompletedAt = ref('')
  const selected = ref(null)
  const detail = ref(null)
  const detailPrepared = ref(false)
  const confirmVisible = ref(false)
  const downloadElapsedSec = ref(0)
  const packageDetailCache = new Map()
  let downloadTimer = 0

  const downloadSteps = computed(() => DOWNLOAD_STEP_IDS.map((id) => ({
    id,
    label: t(`plugins.marketplace.catalog.steps.${id}`)
  })))
  const downloadPhase = computed(() => {
    if (detailPrepared.value && !detailLoading.value) return 'ready'
    if (downloadElapsedSec.value < 2) return 'connect'
    if (downloadElapsedSec.value < 6) return 'download'
    if (downloadElapsedSec.value < 10) return 'verify'
    return 'permissions'
  })
  const downloadStepIndex = computed(() => {
    const steps = downloadSteps.value
    if (downloadPhase.value === 'ready') return steps.length
    const index = steps.findIndex((step) => step.id === downloadPhase.value)
    return index >= 0 ? index : 0
  })
  const downloadStepStates = computed(() => downloadSteps.value.map((step, index) => ({
    ...step,
    status: index < downloadStepIndex.value
      ? 'done'
      : index === downloadStepIndex.value
        ? 'current'
        : 'pending'
  })))
  const downloadPhaseLabel = computed(() => {
    if (downloadPhase.value === 'connect') return t('plugins.marketplace.catalog.phaseConnect')
    if (downloadPhase.value === 'download') {
      const size = packageSizeLabel(selected.value)
      return size
        ? t('plugins.marketplace.catalog.phaseDownloadSize', { size })
        : t('plugins.marketplace.catalog.phaseDownload')
    }
    if (downloadPhase.value === 'verify') return t('plugins.marketplace.catalog.phaseVerify')
    if (downloadPhase.value === 'permissions') return t('plugins.marketplace.catalog.phasePermissions')
    return t('plugins.marketplace.catalog.phaseReady')
  })
  const downloadHint = computed(() => (
    source.value.kind === 'official'
      ? t('plugins.marketplace.catalog.hintOfficial')
      : t('plugins.marketplace.catalog.hintCustom')
  ))

  const source = computed(() => selected.value?.source || {})
  const installedPlugin = computed(() => installed.value.find((item) => item.plugin_id === selected.value?.plugin.id))
  const selectedInstalledVersion = computed(() => String(installedPlugin.value?.active_version || '').trim())
  const isUpgrade = computed(() => pluginHasUpgrade(installedPlugin.value, selected.value))
  const requiredPermissions = computed(() => detail.value?.permissions || [])
  const permissionDiff = computed(() => ({
    added: Array.isArray(detail.value?.permission_diff?.added) ? detail.value.permission_diff.added : [],
    removed: Array.isArray(detail.value?.permission_diff?.removed) ? detail.value.permission_diff.removed : []
  }))
  const hasPermissionDiff = computed(() => (
    permissionDiff.value.added.length > 0 || permissionDiff.value.removed.length > 0
  ))
  const alreadyInstalled = computed(() => !!installedPlugin.value && !isUpgrade.value && !hasPendingOperation())
  const selectedPluginID = computed(() => String(selected.value?.plugin.id || '').trim())
  const selectedDetailPath = computed(() => selectedPluginID.value ? `/plugins/${encodeURIComponent(selectedPluginID.value)}` : '')
  const hasPendingDetailLink = computed(() => hasPendingOperation())
  const statusRefreshing = ref(false)
  const pendingOperationLabel = computed(() => {
    const kind = installedPlugin.value?.pending_kind
    return pluginOperationKindLabel(kind)
  })
  const hasHTTPBackend = computed(() => {
    const pkg = detail.value
    const providers = pkg?.manifest?.http_backend_providers || pkg?.http_backend_providers
    const extensions = pkg?.manifest?.extension_points || []
    return (Array.isArray(providers) && providers.some((provider) => String(provider?.id || '').trim()))
      || (Array.isArray(extensions) && extensions.includes('http.backend-provider'))
  })
  const pluginPurpose = computed(() => {
    const description = sanitizePluginText(detail.value?.manifest?.description || '').trim()
    if (description) return description
    return hasHTTPBackend.value
      ? t('plugins.marketplace.catalog.purposeHttp')
      : t('plugins.marketplace.catalog.purposeOther')
  })
  const nextStepHint = computed(() => {
    if (hasPendingOperation()) {
      return t('plugins.marketplace.catalog.nextPending', { label: pendingOperationLabel.value })
    }
    if (alreadyInstalled.value) {
      return hasHTTPBackend.value
        ? t('plugins.marketplace.catalog.nextInstalledHttp')
        : t('plugins.marketplace.catalog.nextInstalledOther')
    }
    if (isUpgrade.value) {
      return hasHTTPBackend.value
        ? t('plugins.marketplace.catalog.nextUpgradeHttp')
        : t('plugins.marketplace.catalog.nextUpgradeOther')
    }
    return hasHTTPBackend.value
      ? t('plugins.marketplace.catalog.nextInstallHttp')
      : t('plugins.marketplace.catalog.nextInstallOther')
  })

  const catalogUpdatedLabel = computed(() => {
    const fallback = t('plugins.marketplace.catalog.notUpdatedYet')
    if (!lastCatalogCompletedAt.value) return fallback
    const formatted = formatPanelDateTime(lastCatalogCompletedAt.value, '')
    return formatted || fallback
  })

  onMounted(load)
  onBeforeUnmount(stopDownloadProgress)

  function catalogSourceList(sourceList) {
    return (sourceList || []).filter((sourceItem) => String(sourceItem?.id || '').trim())
  }

  function latestCompletedAt(sourceList) {
    let latestMs = Number.NaN
    let latestValue = ''
    for (const sourceItem of catalogSourceList(sourceList)) {
      const raw = sourceItem?.last_completed_at
      if (raw == null || raw === '') continue
      const ms = new Date(raw).getTime()
      if (!Number.isFinite(ms)) continue
      if (!Number.isFinite(latestMs) || ms > latestMs) {
        latestMs = ms
        latestValue = raw
      }
    }
    return latestValue
  }

  function rememberCatalogCompletedAt(sourceList) {
    const next = latestCompletedAt(sourceList)
    if (next) lastCatalogCompletedAt.value = next
  }

  function packagesFromContents(sourceList, contentResults, previousPackages) {
    const previousBySource = new Map()
    for (const item of previousPackages || []) {
      const id = String(item?.source?.id || '').trim()
      if (!id) continue
      const list = previousBySource.get(id) || []
      list.push(item)
      previousBySource.set(id, list)
    }
    return sourceList.flatMap((sourceItem, index) => {
      const result = contentResults[index]
      if (!result || result.status === 'rejected') {
        return previousBySource.get(sourceItem.id) || []
      }
      const value = result.value || { entries: [], directPlugin: null }
      const entries = [...(value.entries || [])]
      if (value.directPlugin) entries.push(value.directPlugin)
      return entries.map((plugin) => ({ source: sourceItem, plugin }))
    })
  }

  async function load(options = {}) {
    const silent = options.silent === true
    if (!silent) loading.value = true
    error.value = ''
    try {
      const [sourceList, current] = await Promise.all([fetchRepositorySources(), fetchPlugins()])
      catalogSources.value = catalogSourceList(sourceList)
      installed.value = current
      rememberCatalogCompletedAt(catalogSources.value)
      const contentResults = await Promise.allSettled(
        catalogSources.value.map((sourceItem) => fetchRepositoryContents(sourceItem.id))
      )
      packages.value = packagesFromContents(catalogSources.value, contentResults, packages.value)
      const colon = t('plugins.marketplace.catalog.colon')
      const sep = t('plugins.marketplace.catalog.semicolon')
      const catalogFallback = t('plugins.marketplace.catalog.catalogLoadFailed')
      error.value = contentResults.flatMap((result, index) => result.status === 'rejected'
        ? [`${catalogSources.value[index].name || catalogSources.value[index].id}${colon}${sanitizePluginText(result.reason?.message || catalogFallback)}`]
        : []).join(sep)
    } catch (cause) {
      error.value = sanitizePluginText(
        cause?.message || t('plugins.marketplace.catalog.marketLoadFailed')
      )
    } finally {
      loading.value = false
    }
  }

  async function refreshCatalog() {
    if (catalogRefreshing.value || actionBusy.value || detailLoading.value) return
    catalogRefreshing.value = true
    try {
      let sourceList = catalogSources.value
      if (!sourceList.length) {
        try {
          sourceList = catalogSourceList(await fetchRepositorySources())
          catalogSources.value = sourceList
          rememberCatalogCompletedAt(sourceList)
        } catch (cause) {
          messageStore.error(sanitizePluginText(
            cause?.message || t('plugins.marketplace.catalog.sourcesLoadFailed')
          ))
          return
        }
      }
      const failures = []
      const results = await Promise.allSettled(
        sourceList.map((sourceItem) => refreshRepositorySource(sourceItem.id))
      )
      results.forEach((result, index) => {
        if (result.status !== 'rejected') return
        const sourceItem = sourceList[index]
        failures.push({
          id: sourceItem?.id,
          name: sourceItem?.name || sourceItem?.id || t('plugins.marketplace.catalog.repositorySource'),
          message: sanitizePluginText(
            result.reason?.message || t('plugins.marketplace.catalog.sourceRefreshFailed')
          )
        })
      })
      await load({ silent: true })
      if (failures.length) {
        const colon = t('plugins.marketplace.catalog.colon')
        const sep = t('plugins.marketplace.catalog.semicolon')
        messageStore.error(failures.map((item) => `${item.name}${colon}${item.message}`).join(sep))
        return
      }
      if (error.value) {
        messageStore.error(error.value)
        return
      }
      if (sourceList.length) messageStore.success(t('plugins.marketplace.catalog.catalogUpdated'))
    } finally {
      catalogRefreshing.value = false
    }
  }

  function packageDetailKey(item) {
    return `${item?.source?.id || ''}:${item?.plugin?.sha256 || ''}:${item?.plugin?.version || ''}`
  }

  async function cachedPackageDetail(item) {
    const key = packageDetailKey(item)
    if (packageDetailCache.has(key)) return await packageDetailCache.get(key)
    const pending = fetchPluginPackageDetail({
      source_id: item?.source?.id,
      plugin_id: item?.plugin?.id,
      version: item?.plugin?.version,
      digest: item?.plugin?.sha256
    })
    packageDetailCache.set(key, pending)
    try {
      const resolved = await pending
      packageDetailCache.set(key, resolved)
      return resolved
    } catch (error) {
      packageDetailCache.delete(key)
      throw error
    }
  }

  function startDownloadProgress() {
    downloadElapsedSec.value = 0
    if (downloadTimer) window.clearInterval(downloadTimer)
    downloadTimer = window.setInterval(() => {
      downloadElapsedSec.value += 1
    }, 1000)
  }

  function stopDownloadProgress() {
    if (!downloadTimer) return
    window.clearInterval(downloadTimer)
    downloadTimer = 0
  }

  async function preparePackageDetail(item) {
    const requestedKey = packageKey(item)
    detailLoading.value = true
    actionError.value = ''
    startDownloadProgress()
    try {
      const prepared = await cachedPackageDetail(item)
      // A catalog card can be inspected while a different package is still
      // downloading. Never attach the earlier package's permissions or
      // identity to the newly selected card.
      if (packageKey(selected.value) !== requestedKey) return false
      detail.value = prepared
      detailPrepared.value = true
      return true
    } catch (cause) {
      if (packageKey(selected.value) !== requestedKey) return false
      detail.value = previewPackageDetail(item)
      detailPrepared.value = false
      if (!String(item?.plugin?.sha256 || '').startsWith('preview-')) {
        actionError.value = humanLoadError(
          cause,
          t('plugins.marketplace.catalog.packageDetailFailed')
        )
        if (!confirmVisible.value) messageStore.error(actionError.value)
      }
      return false
    } finally {
      stopDownloadProgress()
      detailLoading.value = false
    }
  }

  function showCatalogItem(item) {
    if (actionBusy.value) return
    selected.value = item || null
    detail.value = item ? previewPackageDetail(item) : null
    detailPrepared.value = false
    confirmVisible.value = false
    actionError.value = ''
  }

  function isSelected(item) {
    return packageKey(item) === packageKey(selected.value)
  }

  function installedVersion(item) {
    const current = installed.value.find((plugin) => plugin.plugin_id === item?.plugin?.id)
    return String(current?.active_version || '').trim()
  }

  function installedStatusCode(item) {
    const current = installed.value.find((plugin) => plugin.plugin_id === item?.plugin.id)
    if (!current) return 'not_installed'
    if (String(current.pending_operation_id || '').trim()) return 'pending'
    if (pluginHasUpgrade(current, item)) return 'upgrade'
    return 'installed'
  }

  function hasUpgradeVersionDiff(item) {
    if (installedStatusCode(item) !== 'upgrade') return false
    const currentVer = installedVersion(item)
    const marketVer = String(item?.plugin?.version || '').trim()
    return Boolean(currentVer && marketVer && currentVer !== marketVer)
  }

  function versionComparisonLabel(item) {
    const marketVer = formatVersionTag(item?.plugin?.version)
    if (hasUpgradeVersionDiff(item)) {
      return `${formatVersionTag(installedVersion(item))} → ${marketVer}`
    }
    return marketVer
  }

  function installedStatus(item) {
    const code = installedStatusCode(item)
    if (code === 'not_installed') return t('plugins.marketplace.catalog.statusNotInstalled')
    if (code === 'pending') return t('plugins.marketplace.catalog.statusPending')
    if (code === 'upgrade') return t('plugins.marketplace.catalog.statusUpgrade')
    return t('plugins.marketplace.catalog.statusInstalled')
  }

  function statusTone(item) {
    const code = installedStatusCode(item)
    if (code === 'installed') return 'success'
    if (code === 'upgrade' || code === 'pending') return 'warning'
    return 'neutral'
  }

  function isPendingConflictMessage(message) {
    return /already pending/i.test(String(message || ''))
  }

  function isMarketplaceBusyMessage(message) {
    return /refresh lease|source generation changed|marketplace source config revision|official marketplace branch changed/i.test(String(message || ''))
  }

  function pendingPlugin() {
    return installedPlugin.value
  }

  function hasPendingOperation() {
    return Boolean(String(pendingPlugin()?.pending_operation_id || '').trim())
  }

  function isPendingSameUpgrade() {
    const pending = pendingPlugin()
    const pendingKind = String(pending?.pending_kind || '').trim().toLowerCase()
    const pendingDigest = String(pending?.pending_target_digest || '').trim()
    const selectedDigest = String(selected.value?.plugin?.sha256 || '').trim()
    return hasPendingOperation()
      && pendingKind === 'upgrade'
      && pendingDigest
      && selectedDigest
      && pendingDigest.toLowerCase() === selectedDigest.toLowerCase()
  }

  function humanLoadError(cause, fallback, stage = 'download') {
    const raw = sanitizePluginText(cause?.message || fallback)
    if (isMarketplaceBusyMessage(raw)) {
      return t('plugins.marketplace.catalog.errors.marketBusy')
    }
    if (isPendingConflictMessage(raw) || (cause?.status === 409 && hasPendingOperation())) {
      if (isPendingSameUpgrade()) {
        return t('plugins.marketplace.catalog.errors.pendingSameUpgrade')
      }
      if (hasPendingOperation()) {
        return t('plugins.marketplace.catalog.errors.pendingOther')
      }
      return t('plugins.marketplace.catalog.errors.pendingServer')
    }
    if (cause?.status === 409 || /plugin state conflict/i.test(raw)) {
      return t('plugins.marketplace.catalog.errors.stateConflict')
    }
    if (/timeout|timed out|exceeded|econnaborted/i.test(raw)) {
      if (stage === 'submit') {
        return t('plugins.marketplace.catalog.errors.submitTimeout')
      }
      return t('plugins.marketplace.catalog.errors.downloadTimeout')
    }
    if (/status code 5\d\d|network error|failed to fetch/i.test(raw)) {
      return t('plugins.marketplace.catalog.errors.serverUnreachable')
    }
    return raw
  }

  function cardActionLabel(item) {
    const code = installedStatusCode(item)
    if (code === 'upgrade') return t('plugins.marketplace.catalog.actionUpdate')
    if (code === 'installed') return t('plugins.marketplace.catalog.actionOpen')
    if (code === 'pending') return t('plugins.marketplace.catalog.actionProgress')
    return t('plugins.marketplace.catalog.actionInstall')
  }

  function tableActionClass(item) {
    return installedStatusCode(item) === 'installed' ? 'btn btn--ghost btn--sm' : 'btn btn--primary btn--sm'
  }

  async function startCardAction(item) {
    if (!item?.plugin?.id || actionBusy.value || detailLoading.value) return
    selected.value = item
    error.value = ''
    actionError.value = ''
    detail.value = previewPackageDetail(item)
    detailPrepared.value = false
    const code = installedStatusCode(item)
    if (code === 'pending') {
      confirmVisible.value = true
      return
    }
    if (code === 'installed') {
      await router.push(`/plugins/${encodeURIComponent(item.plugin.id)}`)
      return
    }
    confirmVisible.value = true
    await preparePackageDetail(item)
  }

  function cancelConfirm() {
    if (actionBusy.value) return
    confirmVisible.value = false
    actionError.value = ''
  }

  function onConfirmVisible(open) {
    if (open) {
      confirmVisible.value = true
      return
    }
    cancelConfirm()
  }

  async function refreshInstalled(strict = false) {
    try {
      installed.value = await fetchPlugins()
    } catch (cause) {
      if (strict) throw cause
      // Keep the last known installed list so retry and pending checks still work.
    }
  }

  async function refreshOperationStatus() {
    if (statusRefreshing.value || actionBusy.value || detailLoading.value) return
    const item = selected.value
    const key = packageKey(item)
    statusRefreshing.value = true
    try {
      await refreshInstalled(true)
      if (!confirmVisible.value || packageKey(selected.value) !== key) return
      actionError.value = ''
      if (!hasPendingOperation() && selected.value && !alreadyInstalled.value && !detailPrepared.value) {
        await preparePackageDetail(item)
      }
    } catch (cause) {
      if (confirmVisible.value && packageKey(selected.value) === key) {
        actionError.value = sanitizePluginText(
          cause?.message || t('plugins.marketplace.catalog.statusRefreshFailed')
        )
      }
    } finally {
      statusRefreshing.value = false
    }
  }

  async function applyPackage() {
    if (!selected.value || actionBusy.value || detailLoading.value || statusRefreshing.value || hasPendingOperation()) return
    const item = selected.value
    const pluginID = String(item?.plugin?.id || '').trim()
    if (!pluginID) return
    actionBusy.value = true
    actionError.value = ''
    try {
      await refreshInstalled(true)
      if (hasPendingOperation()) return
      if (alreadyInstalled.value) {
        confirmVisible.value = false
        await router.push(`/plugins/${encodeURIComponent(pluginID)}`)
        return
      }
      if (!detailPrepared.value) {
        // A retry that only retrieves permissions must leave them visible for
        // review. Installation requires a separate confirmation afterwards.
        await preparePackageDetail(item)
        return
      }
      // Both the verified permission list and current installation state may
      // have changed while the package was downloading. Snapshot them only
      // after the final refresh, immediately before choosing the mutation.
      const current = installed.value.find((plugin) => plugin.plugin_id === pluginID)
      if (hasPendingOperation()) {
        return
      }
      const shouldUpgrade = pluginHasUpgrade(current, item)
      if (current && !shouldUpgrade) {
        confirmVisible.value = false
        await router.push(`/plugins/${encodeURIComponent(pluginID)}`)
        return
      }
      const selection = {
        source_id: item.source?.id,
        plugin_id: pluginID,
        version: item.plugin?.version,
        digest: item.plugin?.sha256,
        confirmed_permissions: [...requiredPermissions.value].sort(),
        risk_accepted: item.source?.kind !== 'official'
      }
      const result = shouldUpgrade ? await upgradePlugin(pluginID, selection) : await installPlugin(selection)
      confirmVisible.value = false
      actionError.value = ''
      messageStore.success(
        result?.pending_operation_id
          ? t('plugins.marketplace.catalog.submittedPending')
          : shouldUpgrade
            ? t('plugins.marketplace.catalog.upgraded')
            : t('plugins.marketplace.catalog.installedSuccess')
      )
      await router.push(`/plugins/${encodeURIComponent(pluginID)}`)
    } catch (cause) {
      confirmVisible.value = true
      await refreshInstalled()
      const pending = hasPendingOperation() && (isPendingConflictMessage(cause?.message) || cause?.status === 409)
      actionError.value = pending
        ? ''
        : humanLoadError(cause, t('plugins.marketplace.catalog.submitFailed'), 'submit')
    } finally {
      actionBusy.value = false
    }
  }

  return {
    loading,
    actionBusy,
    detailLoading,
    catalogRefreshing,
    error,
    actionError,
    packages,
    installed,
    catalogSources,
    catalogUpdatedLabel,
    selected,
    detail,
    detailPrepared,
    confirmVisible,
    statusRefreshing,
    pendingOperationLabel,
    refreshOperationStatus,
    downloadElapsedSec,
    downloadPhase,
    downloadStepIndex,
    downloadSteps,
    downloadStepStates,
    downloadPhaseLabel,
    downloadHint,
    source,
    installedPlugin,
    selectedInstalledVersion,
    isUpgrade,
    requiredPermissions,
    permissionDiff,
    hasPermissionDiff,
    alreadyInstalled,
    selectedDetailPath,
    hasPendingDetailLink,
    hasHTTPBackend,
    pluginPurpose,
    nextStepHint,
    load,
    refreshCatalog,
    preparePackageDetail,
    showCatalogItem,
    startCardAction,
    cancelConfirm,
    onConfirmVisible,
    applyPackage,
    isSelected,
    installedVersion,
    hasUpgradeVersionDiff,
    versionComparisonLabel,
    installedStatus,
    installedStatusCode,
    statusTone,
    cardActionLabel,
    tableActionClass,
    pluginTitle,
    pluginBlurb,
    sourceKindLabel,
    sourceName,
    formatVersionTag,
    packageSizeLabel,
    packageKey,
    marketplaceDetailHref,
  }
}
