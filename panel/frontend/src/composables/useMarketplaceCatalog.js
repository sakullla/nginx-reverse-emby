import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { fetchRepositoryContents, fetchRepositorySources, refreshRepositorySource } from '../api/pluginRepositories'
import { fetchPluginPackageDetail, fetchPlugins, installPlugin, upgradePlugin } from '../api/plugins'
import { sanitizePluginText } from '../api/pluginSecurity'
import { messageStore } from '../stores/messages'
import { formatPanelDateTime } from '../utils/panelDateTime.js'
import { pluginOperationKindLabel } from '../utils/pluginOperationLabels.js'
import { t } from '../i18n/index.js'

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
  if (sourceItem?.kind === 'official' && /^official(?: source)?$/i.test(name)) return ''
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

function responseUncertain(cause) {
  if (cause?.status) return [502, 503, 504].includes(cause.status)
  if (cause?.code === 'invalid_plugin_response') return true
  return /timeout|timed out|network error|failed to fetch|econnaborted/i.test(cause?.message || '')
}

function matchesSubmittedPackage(current, selection) {
  return Boolean(current && !current.pending_operation_id
    && typeof selection.source_id === 'string' && selection.source_id.trim()
    && typeof selection.version === 'string' && selection.version.trim()
    && current.active_source_id === selection.source_id
    && current.active_version === selection.version
    && typeof selection.digest === 'string' && /^[a-f0-9]{64}$/i.test(selection.digest)
    && typeof current.active_package_digest === 'string'
    && current.active_package_digest.toLowerCase() === selection.digest.toLowerCase())
}

export function useMarketplaceCatalog() {
  const router = useRouter()

  const loading = ref(true)
  const catalogLoading = ref(false)
  const submissionPhase = ref('')
  const actionBusy = computed(() => Boolean(submissionPhase.value))
  const submissionLocked = computed(() => actionBusy.value && submissionPhase.value !== 'checking')
  const detailLoading = ref(false)
  const catalogRefreshing = ref(false)
  const error = ref('')
  const actionError = ref('')
  const packages = ref([])
  const installed = ref([])
  const installedById = computed(() => new Map(installed.value.map(item => [item.plugin_id, item])))
  const catalogSources = ref([])
  const lastCatalogCompletedAt = ref('')
  const selected = ref(null)
  const detail = ref(null)
  const detailPrepared = ref(false)
  const reviewChanged = ref(false)
  let reviewedInstallation = ''
  const confirmVisible = ref(false)
  const downloadElapsedSec = ref(0)
  const packageDetailCache = new Map()
  let downloadTimer = 0
  let catalogController
  let statusController
  let disposed = false
  let detailRequest = 0
  let installedRequest = 0
  let refreshRequest = 0
  let submissionRequest = 0

  // The API returns the complete verified package, without intermediate progress events.
  const downloadLabel = computed(() => {
    const size = packageSizeLabel(selected.value)
    return size
      ? t('plugins.marketplace.catalog.phaseDownloadSize', { size })
      : t('plugins.marketplace.catalog.phaseDownload')
  })

  const source = computed(() => selected.value?.source || {})
  const installedPlugin = computed(() => installedById.value.get(selected.value?.plugin?.id))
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
  const pluginPurpose = computed(() => sanitizePluginText(detail.value?.manifest?.description || '').trim())
  const nextStepHint = computed(() => {
    if (hasPendingOperation()) {
      return t('plugins.marketplace.catalog.nextPending', { label: pendingOperationLabel.value })
    }
    const runtime = detail.value?.runtime
    const extensions = detail.value?.manifest?.extension_points
    if (runtime?.host_scope === 'control-plane' && !runtime.host_scopes?.includes('agent')
      && extensions?.includes('ui.route') && !hasHTTPBackend.value) {
      return t('plugins.marketplace.catalog.nextControlPlane')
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
  onBeforeUnmount(() => {
    disposed = true
    catalogController?.abort()
    statusController?.abort()
    installedRequest++
    cancelPreparation()
  })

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

  async function loadSources(signal) {
    const sources = catalogSourceList(await fetchRepositorySources({ signal }))
    if (signal.aborted) return
    const contentResults = await Promise.allSettled(
      sources.map((sourceItem) => fetchRepositoryContents(sourceItem.id, { signal }))
    )
    return { sources, contentResults }
  }

  async function load(options = {}) {
    if (disposed) return
    catalogController?.abort()
    catalogController = new AbortController()
    const { signal } = catalogController
    const statusRequest = ++installedRequest
    const silent = options.silent === true
    catalogLoading.value = true
    if (!silent) loading.value = true
    error.value = ''
    try {
      // Repository entries depend on the sources only. Wait for the installed
      // state before exposing actions, without delaying those reads.
      const [catalog, current] = await Promise.all([loadSources(signal), fetchPlugins({ marketplace: true, signal })])
      if (signal.aborted) return
      const { sources, contentResults } = catalog
      catalogSources.value = sources
      if (statusRequest === installedRequest) installed.value = current
      rememberCatalogCompletedAt(sources)
      packages.value = packagesFromContents(sources, contentResults, packages.value)
      const colon = t('plugins.marketplace.catalog.colon')
      const sep = t('plugins.marketplace.catalog.semicolon')
      const catalogFallback = t('plugins.marketplace.catalog.catalogLoadFailed')
      error.value = contentResults.flatMap((result, index) => result.status === 'rejected'
        ? [`${catalogSources.value[index].name || catalogSources.value[index].id}${colon}${sanitizePluginText(result.reason?.message || catalogFallback)}`]
        : []).join(sep)
    } catch (cause) {
      if (signal.aborted) return
      catalogController.abort()
      error.value = cause?.code === 'invalid_plugin_response'
        ? t('plugins.marketplace.catalog.statusRefreshFailed')
        : sanitizePluginText(cause?.message || t('plugins.marketplace.catalog.marketLoadFailed'))
    } finally {
      if (catalogController?.signal === signal) {
        catalogController = undefined
        loading.value = false
        catalogLoading.value = false
      }
    }
  }

  async function refreshCatalog() {
    if (catalogLoading.value || catalogRefreshing.value || actionBusy.value || detailLoading.value) return
    catalogRefreshing.value = true
    try {
      let sourceList = catalogSources.value
      if (!sourceList.length) {
        try {
          sourceList = catalogSourceList(await fetchRepositorySources())
          if (disposed) return
          catalogSources.value = sourceList
          rememberCatalogCompletedAt(sourceList)
        } catch (cause) {
          if (disposed) return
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
      if (disposed) return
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

  function installationKey(item) {
    const active = installedById.value.get(item?.plugin?.id)
    return active ? JSON.stringify([active.active_source_id, active.active_version, active.active_package_digest]) : ''
  }

  function packageDetailKey(item) {
    // Permission differences are calculated against the active installation.
    return JSON.stringify([item?.source?.id, item?.plugin?.id, item?.plugin?.version, item?.plugin?.sha256, installationKey(item)])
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
    const startedAt = Date.now()
    downloadElapsedSec.value = 0
    if (downloadTimer) window.clearInterval(downloadTimer)
    downloadTimer = window.setInterval(() => {
      downloadElapsedSec.value = Math.floor((Date.now() - startedAt) / 1000)
    }, 1000)
  }

  function stopDownloadProgress() {
    if (!downloadTimer) return
    window.clearInterval(downloadTimer)
    downloadTimer = 0
  }

  function cancelPreparation() {
    detailRequest++
    if (statusRefreshing.value) {
      statusController?.abort()
      refreshRequest++
      installedRequest++
      statusRefreshing.value = false
    }
    stopDownloadProgress()
    detailLoading.value = false
  }

  async function preparePackageDetail(item) {
    if (!item || detailLoading.value) return false
    const request = ++detailRequest
    const requestedKey = packageDetailKey(item)
    reviewChanged.value = false
    detailLoading.value = true
    actionError.value = ''
    startDownloadProgress()
    try {
      const prepared = await cachedPackageDetail(item)
      // A catalog card can be inspected while a different package is still
      // downloading. Never attach the earlier package's permissions or
      // identity to the newly selected card.
      if (request !== detailRequest || packageDetailKey(selected.value) !== requestedKey) return false
      detail.value = prepared
      detailPrepared.value = true
      reviewedInstallation = installationKey(item)
      return true
    } catch (cause) {
      if (request !== detailRequest || packageDetailKey(selected.value) !== requestedKey) return false
      detail.value = previewPackageDetail(item)
      detailPrepared.value = false
      if (!String(item?.plugin?.sha256 || '').startsWith('preview-')) {
        actionError.value = humanLoadError(
          cause,
          t('plugins.marketplace.catalog.packageDetailFailed')
        )
      }
      return false
    } finally {
      if (request === detailRequest) {
        stopDownloadProgress()
        detailLoading.value = false
      }
    }
  }

  function showCatalogItem(item) {
    if (actionBusy.value) return
    cancelPreparation()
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
    const current = installedById.value.get(item?.plugin?.id)
    return String(current?.active_version || '').trim()
  }

  function installedStatusCode(item) {
    const current = installedById.value.get(item?.plugin?.id)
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
    if (stage === 'submit' && responseUncertain(cause) && !/timeout|timed out|econnaborted/i.test(raw)) {
      return t('plugins.marketplace.catalog.errors.submitUncertain')
    }
    if (cause?.code === 'invalid_plugin_response') return fallback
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
    return installedStatusCode(item) === 'installed' ? 'btn btn--secondary btn--sm' : 'btn btn--primary btn--sm'
  }

  async function startCardAction(item) {
    if (!item?.plugin?.id || actionBusy.value || detailLoading.value) return
    selected.value = item
    reviewChanged.value = false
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

  async function cancelConfirm() {
    if (submissionLocked.value) return
    const openerDisabled = detailLoading.value || actionBusy.value
    if (submissionPhase.value === 'checking') {
      statusController?.abort()
      installedRequest++
      submissionPhase.value = ''
    }
    cancelPreparation()
    // The modal restores focus synchronously. Let Vue re-enable the
    // marketplace button before closing it during a slow read.
    if (openerDisabled) await nextTick()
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
    const request = ++installedRequest
    statusController?.abort()
    statusController = new AbortController()
    const { signal } = statusController
    try {
      const next = await fetchPlugins({ marketplace: true, signal })
      if (signal.aborted || request !== installedRequest) return false
      installed.value = next
      return true
    } catch (cause) {
      if (signal.aborted || request !== installedRequest) return false
      if (strict) throw cause
      // Keep the last known installed list so retry and pending checks still work.
      return false
    } finally {
      if (statusController?.signal === signal) statusController = undefined
    }
  }

  async function refreshOperationStatus() {
    if (statusRefreshing.value || actionBusy.value || detailLoading.value) return
    const item = selected.value
    const request = ++refreshRequest
    statusRefreshing.value = true
    try {
      if (!await refreshInstalled(true)) return
      if (!confirmVisible.value || request !== refreshRequest) return
      actionError.value = ''
      if (!hasPendingOperation() && selected.value && !alreadyInstalled.value && !detailPrepared.value) {
        await preparePackageDetail(item)
      }
    } catch (cause) {
      if (confirmVisible.value && request === refreshRequest) {
        actionError.value = cause?.code === 'invalid_plugin_response'
          ? t('plugins.marketplace.catalog.statusRefreshFailed')
          : sanitizePluginText(cause?.message || t('plugins.marketplace.catalog.statusRefreshFailed'))
      }
    } finally {
      if (request === refreshRequest) statusRefreshing.value = false
    }
  }

  async function reconcileSubmission(cause, selection) {
    // A lost response can follow a successful write. Re-read once and
    // require the exact active package, never replay the submission.
    if (disposed) return false
    const uncertain = responseUncertain(cause)
    if (!uncertain && cause?.status !== 409 && !isPendingConflictMessage(cause?.message)) throw cause
    submissionPhase.value = 'verifying'
    const refreshed = await refreshInstalled()
    if (disposed || (refreshed && hasPendingOperation())) return false
    const current = installedById.value.get(selection.plugin_id)
    if (uncertain && refreshed && matchesSubmittedPackage(current, selection)) return true
    throw cause
  }

  async function applyPackage() {
    if (!selected.value || actionBusy.value || detailLoading.value || statusRefreshing.value || hasPendingOperation()) return
    const item = selected.value
    const pluginID = String(item?.plugin?.id || '').trim()
    if (!pluginID) return
    if (!detailPrepared.value && !alreadyInstalled.value) {
      // A retry prepares permissions for a separate review. The user can
      // still dismiss the dialog until an actual mutation starts.
      await refreshOperationStatus()
      return
    }
    const request = ++submissionRequest
    submissionPhase.value = 'checking'
    actionError.value = ''
    try {
      if (!await refreshInstalled(true) || disposed || !confirmVisible.value) return
      if (hasPendingOperation()) return
      if (alreadyInstalled.value) {
        confirmVisible.value = false
        await router.push(`/plugins/${encodeURIComponent(pluginID)}`)
        return
      }
      if (!detailPrepared.value) return
      // A different installed package can change which grants are new.
      // Present the new comparison before accepting a second confirmation.
      if (reviewedInstallation && reviewedInstallation !== installationKey(item)) {
        detailPrepared.value = false
        if (await preparePackageDetail(item)) reviewChanged.value = true
        return
      }
      const shouldUpgrade = isUpgrade.value
      const selection = {
        source_id: item.source?.id,
        plugin_id: pluginID,
        version: item.plugin?.version,
        digest: item.plugin?.sha256,
        confirmed_permissions: [...requiredPermissions.value].sort(),
        risk_accepted: item.source?.kind !== 'official'
      }
      let result
      submissionPhase.value = 'submitting'
      try {
        result = shouldUpgrade ? await upgradePlugin(pluginID, selection) : await installPlugin(selection)
      } catch (cause) {
        if (!await reconcileSubmission(cause, selection)) return
      }
      if (disposed) return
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
      if (disposed) return
      confirmVisible.value = true
      actionError.value = submissionPhase.value === 'checking' && responseUncertain(cause)
        ? t('plugins.marketplace.catalog.errors.statusUnavailable')
        : humanLoadError(cause, t('plugins.marketplace.catalog.submitFailed'), 'submit')
    } finally {
      if (request === submissionRequest) submissionPhase.value = ''
    }
  }

  return {
    loading,
    catalogLoading,
    actionBusy,
    submissionPhase,
    submissionLocked,
    reviewChanged,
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
    downloadLabel,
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
    cancelPreparation,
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
