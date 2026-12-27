<template>
  <section
    class="capability-card"
    :class="{ 'capability-card--compact': compact }"
    data-test="inline-plugin-capability-card"
  >
    <div v-if="!inline" class="capability-card__head">
      <div class="capability-card__heading">
        <h3 class="capability-card__title">{{ resolvedTitle }}</h3>
        <p v-if="resolvedDescription" class="capability-card__desc">{{ resolvedDescription }}</p>
      </div>
      <button
        type="button"
        class="btn btn--ghost btn--sm capability-card__refresh"
        data-test="plugin-capability-refresh"
        :disabled="loading || Boolean(busyPluginId)"
        @click="loadCapabilities"
      >
        {{ loading ? t('pluginCapability.checking') : t('pluginCapability.refreshStatus') }}
      </button>
    </div>

    <div
      v-if="loadError"
      class="capability-card__notice capability-card__notice--warn"
      role="status"
      data-test="plugin-capability-load-error"
    >
      <div class="capability-card__notice-copy">
        <strong>{{ t('pluginCapability.loadErrorTitle') }}</strong>
        <span>{{ t('pluginCapability.loadErrorDesc') }}</span>
      </div>
      <div class="capability-card__notice-actions">
        <button
          type="button"
          class="btn btn--secondary btn--sm"
          data-test="plugin-capability-retry"
          :disabled="loading"
          @click="loadCapabilities"
        >
          {{ t('common.retry') }}
        </button>
        <a
          :href="resolveAppHref('/plugins/marketplace')"
          class="btn btn--ghost btn--sm"
          data-test="plugin-capability-marketplace-fallback"
          @click="handleAppNavigate($event, '/plugins/marketplace')"
        >
          {{ t('pluginCapability.goMarketplace') }}
        </a>
      </div>
    </div>

    <div
      v-if="actionFeedback"
      class="capability-card__notice"
      :class="actionFeedback.tone === 'error' ? 'capability-card__notice--warn' : 'capability-card__notice--info'"
      role="status"
      data-test="plugin-capability-feedback"
    >
      <span>{{ actionFeedback.message }}</span>
    </div>

    <div v-if="loading && capabilities.length === 0" class="capability-card__loading" data-test="plugin-capability-loading">
      {{ t('pluginCapability.loading') }}
    </div>

    <div v-else-if="capabilities.length > 0" class="capability-card__list">
      <div
        v-for="item in capabilities"
        :key="item.plugin_id"
        class="capability-item"
        :data-test="`plugin-capability-item-${item.plugin_id}`"
        :data-state="item.state"
      >
        <div class="capability-item__main">
          <div class="capability-item__title-row">
            <span class="capability-item__name" :data-test="`plugin-capability-name-${item.plugin_id}`">{{ item.display_name || item.plugin_id }}</span>
            <BaseBadge
              v-if="!stageSummary(item)"
              :tone="stateTone(item.state)"
              size="sm"
              dot
              :data-test="`plugin-capability-state-${item.plugin_id}`"
            >
              {{ stateLabel(item.state) }}
            </BaseBadge>
            <span v-if="!compact && item.active_version" class="capability-item__version">v{{ item.active_version }}</span>
          </div>

          <p v-if="showGuidance(item)" class="capability-item__hint">{{ itemGuidance(item) }}</p>

          <details
            v-if="item.state === 'enabled' && Array.isArray(item.providers) && item.providers.length > 0"
            class="capability-item__providers"
            :data-test="`plugin-capability-providers-${item.plugin_id}`"
          >
            <summary>{{ t('pluginCapability.guidance.dnsReadyCount', { count: item.providers.length }) }}</summary>
            <span>{{ item.providers.map(formatProviderLabel).join(' · ') }}</span>
          </details>

          <p
            v-if="item.fallback_configured && item.plugin_id === 'cloudflare-dns'"
            class="capability-item__subhint"
            data-test="plugin-capability-fallback-note"
          >
            {{ t('pluginCapability.fallbackNote') }}
          </p>

          <p
            v-if="(item.state === 'degraded' || item.state === 'applying') && item.status_message"
            class="capability-item__subhint"
            :data-test="`plugin-capability-diagnostic-${item.plugin_id}`"
          >
            {{ t('pluginCapability.statusDetailPrefix') }}{{ item.status_message }}
          </p>

          <p
            v-if="item.state === 'marketplace_unavailable' && item.marketplace_error"
            class="capability-item__subhint"
          >
            {{ t('pluginCapability.marketplaceErrorPrefix') }}{{ item.marketplace_error }}
          </p>
        </div>

        <div class="capability-item__actions">
          <button
            v-if="inline"
            type="button"
            class="btn btn--ghost btn--sm capability-card__refresh"
            data-test="plugin-capability-refresh"
            :aria-label="t('pluginCapability.refreshStatus')"
            :title="t('pluginCapability.refreshStatus')"
            :disabled="loading || Boolean(busyPluginId)"
            @click="loadCapabilities"
          >
            <span class="i-ph-arrows-clockwise" aria-hidden="true"></span>
          </button>
          <template v-if="isOfficialInstallable(item)">
            <button
              type="button"
              class="btn btn--sm"
              :class="compact && bindable ? 'btn--secondary' : 'btn--primary'"
              :data-test="`plugin-capability-install-${item.plugin_id}`"
              :disabled="Boolean(busyPluginId)"
              @click="handleOneClickInstall(item)"
            >
              {{ busyPluginId === item.plugin_id ? t('pluginCapability.installing') : t('pluginCapability.oneClickInstall') }}
            </button>
            <a
              :href="resolveAppHref(item.marketplace_route)"
              class="btn btn--ghost btn--sm"
              :data-test="`plugin-capability-marketplace-${item.plugin_id}`"
              @click="handleAppNavigate($event, item.marketplace_route)"
            >
              {{ t('pluginCapability.viewMarketplace') }}
            </a>
          </template>

          <template v-else-if="item.state === 'installed_disabled'">
            <button
              type="button"
              class="btn btn--primary btn--sm"
              :data-test="`plugin-capability-enable-${item.plugin_id}`"
              :disabled="Boolean(busyPluginId)"
              @click="handleOneClickEnable(item)"
            >
              {{ busyPluginId === item.plugin_id ? t('pluginCapability.enabling') : t('pluginCapability.oneClickEnable') }}
            </button>
            <a
              :href="resolveAppHref(item.detail_route)"
              class="btn btn--ghost btn--sm"
              :data-test="`plugin-capability-detail-${item.plugin_id}`"
              @click="handleAppNavigate($event, item.detail_route)"
            >
              {{ t('pluginCapability.pluginDetail') }}
            </a>
          </template>

          <template v-else-if="item.state === 'degraded'">
            <a
              :href="resolveAppHref(item.detail_route)"
              class="btn btn--secondary btn--sm"
              :data-test="`plugin-capability-recover-${item.plugin_id}`"
              @click="handleAppNavigate($event, item.detail_route)"
            >
              {{ t('pluginCapability.viewDetailRecover') }}
            </a>
            <a
              v-if="item.ui_href"
              :href="pluginUIHref(item)"
              target="_blank"
              rel="noopener noreferrer"
              class="btn btn--ghost btn--sm"
              :data-test="`plugin-capability-open-ui-${item.plugin_id}`"
            >
              {{ openUILabel(item) }}
            </a>
          </template>

          <template v-else-if="item.state === 'applying'">
            <a
              :href="resolveAppHref(item.detail_route)"
              class="btn btn--secondary btn--sm"
              :data-test="`plugin-capability-progress-${item.plugin_id}`"
              @click="handleAppNavigate($event, item.detail_route)"
            >
              {{ t('pluginCapability.viewProgress') }}
            </a>
          </template>

          <template v-else-if="item.state === 'enabled'">
            <BaseSelect
              v-if="siteWebPolicy(item)"
              name="site-web-mode"
              size="sm"
              class="capability-item__web-mode"
              data-test="site-web-mode"
              :aria-label="t('pluginCapability.siteWebMode.label')"
              :options="siteModeOptions"
              :model-value="modelValue?.overlay?.mode || 'inherit'"
              :disabled="loading || Boolean(busyPluginId)"
              @update:model-value="changeSiteMode(item, $event)"
            />
            <button
              v-else-if="bindable && primaryBindablePolicy(item)"
              type="button"
              class="btn btn--sm"
              :class="isItemBound(item) ? 'btn--secondary' : 'btn--primary'"
              :data-test="`plugin-capability-bind-${item.plugin_id}`"
              @click="toggleQuickBind(item)"
            >
              {{ isItemBound(item) ? t('pluginCapability.boundUnbind') : t('pluginCapability.quickBind') }}
            </button>
            <a
              v-if="item.ui_href"
              :href="pluginUIHref(item)"
              target="_blank"
              rel="noopener noreferrer"
              class="btn btn--secondary btn--sm"
              :data-test="`plugin-capability-open-ui-${item.plugin_id}`"
            >
              {{ openUILabel(item) }}
            </a>
            <a
              v-else
              :href="resolveAppHref(item.detail_route)"
              class="btn btn--secondary btn--sm"
              :data-test="`plugin-capability-open-detail-${item.plugin_id}`"
              @click="handleAppNavigate($event, item.detail_route)"
            >
              {{ t('pluginCapability.openConfig') }}
            </a>
          </template>

          <template v-else>
            <a
              :href="resolveAppHref('/plugins/marketplace')"
              class="btn btn--secondary btn--sm"
              :data-test="`plugin-capability-unavailable-link-${item.plugin_id}`"
              @click="handleAppNavigate($event, '/plugins/marketplace')"
            >
              {{ t('pluginCapability.marketplace') }}
            </a>
          </template>
        </div>
      </div>
    </div>

    <div
      v-if="bindable && showPolicyBindingPicker"
      class="capability-card__binding"
      data-test="inline-policy-binding"
    >
      <div class="capability-card__binding-head">
        <label class="capability-card__binding-label">{{ t('pluginCapability.policyBindingLabel') }}</label>
        <button
          v-if="selectedPolicyId"
          type="button"
          class="btn btn--ghost btn--sm"
          data-test="inline-policy-binding-clear"
          @click="handlePolicySelect('')"
        >
          {{ t('pluginCapability.clearBinding') }}
        </button>
      </div>
      <BaseSelect
        :model-value="selectedPolicyId"
        name="inline-policy-ref"
        :aria-label="t('pluginCapability.policySelectAria')"
        class="capability-card__select"
        data-test="inline-policy-ref-select"
        :options="policySelectOptions"
        @update:model-value="handlePolicySelect"
      />
      <p class="capability-card__binding-hint">
        {{ t('pluginCapability.policyBindingHint') }}
      </p>
    </div>
  </section>
</template>

<script setup>
import { computed, getCurrentInstance, inject, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as VueRouter from 'vue-router'
import {
  enablePlugin,
  fetchPluginCapabilitiesStatus,
  fetchPluginPackageDetail,
  installPlugin
} from '../../api/plugins'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { useI18n } from '../../i18n'
import { translateZhText } from '../../i18n/domTranslator'
import BaseBadge from '../base/BaseBadge.vue'
import BaseSelect from '../base/BaseSelect.vue'

const { locale, t } = useI18n()

const props = defineProps({
  pluginIds: {
    type: Array,
    required: true
  },
  title: {
    type: String,
    default: ''
  },
  description: {
    type: String,
    default: ''
  },
  agentId: {
    type: String,
    default: ''
  },
  extensionPoint: {
    type: String,
    default: ''
  },
  bindable: {
    type: Boolean,
    default: false
  },
  allowSiteMode: {
    type: Boolean,
    default: false
  },
  modelValue: {
    type: Object,
    default: null
  },
  compact: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:modelValue', 'navigate'])

function resolveOptionalRouter() {
  try {
    if (VueRouter && Object.prototype.hasOwnProperty.call(VueRouter, 'routerKey') && VueRouter.routerKey) {
      const injected = inject(VueRouter.routerKey, null)
      if (injected) return injected
      return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
    }
    if (typeof VueRouter?.useRouter === 'function') {
      const resolved = VueRouter.useRouter()
      if (resolved) return resolved
    }
  } catch {
    // Ignore when rendered outside Vue Router or inside partial vue-router mocks.
  }
  return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
}

const router = resolveOptionalRouter()

const loading = ref(false)
const loadError = ref('')
const busyPluginId = ref('')
const actionFeedback = ref(null)
const capabilities = ref([])
const inline = computed(() => props.compact && !props.description && !props.bindable && capabilities.value.length === 1)
let loadSequence = 0
let loadController = null

const normalizedPluginIds = computed(() => (
  Array.isArray(props.pluginIds)
    ? props.pluginIds.map((id) => String(id || '').trim()).filter(Boolean)
    : []
))

const selectedPolicyId = computed(() => String(props.modelValue?.id || '').trim())

const allBindablePolicies = computed(() => {
  const list = []
  const seen = new Set()
  for (const item of capabilities.value) {
    if (!item?.enabled || !Array.isArray(item.policies)) continue
    for (const policy of item.policies) {
      const policyId = String(policy?.policy_id || '').trim()
      if (!policyId || seen.has(policyId) || !canBindPolicy(item, policy)) continue
      seen.add(policyId)
      list.push({
        policyId,
        pluginId: item.plugin_id,
        pluginName: item.display_name || item.plugin_id,
        label: String(policy?.label || policyId).trim()
      })
    }
  }
  return list
})

const showPolicyBindingPicker = computed(() => (
  allBindablePolicies.value.length > 1 ||
  (Boolean(selectedPolicyId.value) && !allBindablePolicies.value.some((policy) => policy.policyId === selectedPolicyId.value))
))

const resolvedTitle = computed(() => {
  if (!props.title) return t('pluginCapability.defaultTitle')
  return locale.value === 'en-US' ? translateZhText(props.title) : props.title
})

const resolvedDescription = computed(() => {
  if (!props.description) return ''
  return locale.value === 'en-US' ? translateZhText(props.description) : props.description
})

const policySelectOptions = computed(() => {
  const options = [{ value: '', label: t('pluginCapability.unboundDefault') }]
  const seen = new Set()
  for (const policy of allBindablePolicies.value) {
    seen.add(policy.policyId)
    options.push({
      value: policy.policyId,
      label: `${policy.pluginName} · ${policy.label}`
    })
  }
  if (selectedPolicyId.value && !seen.has(selectedPolicyId.value)) {
    options.push({
      value: selectedPolicyId.value,
      label: t('pluginCapability.currentBound', { id: selectedPolicyId.value })
    })
  }
  return options
})

function stateLabel(state) {
  switch (state) {
    case 'enabled':
    case 'installed_disabled':
    case 'degraded':
    case 'applying':
    case 'not_installed':
    case 'marketplace_unavailable':
      return t(`pluginCapability.states.${state}`)
    default:
      return t('pluginCapability.states.unknown')
  }
}

function stateTone(state) {
  switch (state) {
    case 'enabled':
      return 'success'
    case 'degraded':
      return 'danger'
    case 'installed_disabled':
    case 'applying':
    case 'marketplace_unavailable':
      return 'warning'
    default:
      return 'neutral'
  }
}

function isOfficialInstallable(item) {
  const candidate = item?.install_candidate
  return Boolean(
    item?.state === 'not_installed'
    && item?.marketplace_installable
    && candidate
    && candidate.source_kind === 'official'
    && candidate.source_id === 'official'
  )
}

function formatProviderLabel(provider) {
  const key = String(provider || '').trim().toLowerCase()
  const path = `pluginCapability.providers.${key}`
  const localized = t(path)
  return localized !== path ? localized : provider
}

function pluginUIHref(item) {
  if (!stageSummary(item)) return item.ui_href
  try {
    const url = new URL(item.ui_href, window.location.origin)
    if (url.origin !== window.location.origin) return item.ui_href
    const node = String(props.agentId || '').trim()
    if (node) url.searchParams.set('agent_id', node)
    if (props.extensionPoint === 'l4.accept') url.searchParams.set('view', 'ip')
    return url.pathname + url.search + url.hash
  } catch {
    return item.ui_href
  }
}

function openUILabel(item) {
  if (stageSummary(item)) {
    return t(props.extensionPoint === 'l4.accept' ? 'pluginCapability.manageIP' : 'pluginCapability.manageProtection')
  }
  if (inline.value) return t('pluginCapability.openConfig')
  if (item?.plugin_id === 'cloudflare-dns') return t('pluginCapability.openMultiDnsCenter')
  return t('pluginCapability.openPluginPage')
}

function canBindPolicy(item, policy) {
  // Automatic IP access is already applied to new entries. Its internal
  // chain ID must not replace the service's explicit Web or rate policy.
  return Boolean(policy?.policy_id && !policy.disabled &&
    !(item.plugin_id === 'waf' && policy.automatic && policy.kind === 'ip'))
}

function primaryBindablePolicy(item) {
  if (!item?.enabled || !Array.isArray(item.policies) || item.policies.length === 0) return null
  return item.policies.find((policy) => canBindPolicy(item, policy)) || null
}

function isItemBound(item) {
  if (!selectedPolicyId.value || !Array.isArray(item?.policies)) return false
  return item.policies.some((policy) => String(policy?.policy_id || '').trim() === selectedPolicyId.value)
}

function stageSummary(item) {
  if (item.plugin_id !== 'waf' || item.state !== 'enabled' || !Array.isArray(item.policies)) return ''
  const labels = []
  const kinds = props.extensionPoint === 'l4.accept' ? ['ip'] : ['waf', 'ip']
  for (const kind of kinds) {
    const stage = item.policies.find((policy) => policy.automatic && policy.kind === kind)
    if (!stage) continue
    const mode = stage.disabled ? 'disabled'
      : ['enforce', 'deny'].includes(stage.default_mode) ? 'enforce'
        : ['observe', 'off'].includes(stage.default_mode) ? stage.default_mode : 'active'
    labels.push(`${kind === 'waf' ? 'Web' : 'IP'} ${t('pluginCapability.protection.' + mode)}`)
  }
  return labels.join(' · ')
}

const siteModes = ['inherit', 'observe', 'deny', 'off']
const siteModeOptions = computed(() => siteModes.map((value) => ({
  value,
  label: t('pluginCapability.siteWebMode.' + value)
})))

function siteWebPolicy(item) {
  if (!props.allowSiteMode || !props.bindable || props.extensionPoint !== 'http.request' ||
    item.plugin_id !== 'waf' || !Array.isArray(item.policies)) return null
  // A legacy WAF cannot consume "off". Require both automatic stages from
  // one instance and never displace an explicitly selected chain.
  const choices = item.policies.filter((policy) => policy.automatic && policy.kind === 'waf' && !policy.disabled)
  if (choices.length !== 1) return null
  const web = choices[0]
  if (!web.instance_id || !web.policy_id || (selectedPolicyId.value && selectedPolicyId.value !== web.policy_id)) return null
  if (!item.policies.some((policy) => policy.automatic && policy.kind === 'ip' && policy.instance_id === web.instance_id)) return null
  const overlay = props.modelValue?.overlay
  if (overlay != null && (typeof overlay !== 'object' || Array.isArray(overlay) ||
    ('mode' in overlay && !siteModes.slice(1).includes(overlay.mode)))) return null
  return web
}

function changeSiteMode(item, value) {
  const web = siteWebPolicy(item)
  if (!web || !siteModes.includes(value) || loading.value) return
  const overlay = { ...props.modelValue?.overlay }
  if (value === 'inherit') delete overlay.mode
  else overlay.mode = value
  emit('update:modelValue', { id: web.policy_id, overlay: Object.keys(overlay).length ? overlay : undefined })
}

function showGuidance(item) {
  if (item.state === 'enabled' && item.plugin_id === 'cloudflare-dns') return false
  return !(props.compact && props.bindable && isOfficialInstallable(item))
}

function itemGuidance(item) {
  if (item.state === 'enabled') {
    const summary = stageSummary(item)
    if (summary) return summary
    if (item.plugin_id === 'cloudflare-dns') {
      const count = Array.isArray(item.providers) ? item.providers.length : 0
      return count > 0
        ? t('pluginCapability.guidance.dnsReadyCount', { count })
        : t('pluginCapability.guidance.dnsReady')
    }
    const policyCount = Array.isArray(item.policies) ? item.policies.length : 0
    if (policyCount > 0) {
      if (isItemBound(item)) {
        return t('pluginCapability.guidance.policyBound', { id: selectedPolicyId.value, count: policyCount })
      }
      return t('pluginCapability.guidance.policyAvailable', { count: policyCount })
    }
    return t('pluginCapability.guidance.enabledNoPolicy')
  }
  if (item.state === 'degraded') {
    return t('pluginCapability.guidance.degraded')
  }
  if (item.state === 'applying') {
    return t('pluginCapability.guidance.applying')
  }
  if (item.state === 'installed_disabled') {
    return t('pluginCapability.guidance.installedDisabled')
  }
  if (item.state === 'not_installed') {
    return isOfficialInstallable(item)
      ? t('pluginCapability.guidance.notInstalledInstallable')
      : t('pluginCapability.guidance.notInstalledUnavailable')
  }
  return t('pluginCapability.guidance.marketplaceUnavailable')
}

function resolveAppHref(path) {
  const target = String(path || '/plugins').trim() || '/plugins'
  try {
    return router?.resolve?.(target)?.href || target
  } catch {
    return target
  }
}

function handleAppNavigate(event, path) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
    return
  }
  if (!router?.push) return
  event.preventDefault()
  emit('navigate', path)
  router.push(path).catch(() => {})
}

function handlePolicySelect(value) {
  const nextId = String(value || '').trim()
  if (!nextId) {
    emit('update:modelValue', null)
    return
  }
  if (nextId === selectedPolicyId.value && props.modelValue?.overlay !== undefined) {
    emit('update:modelValue', { id: nextId, overlay: props.modelValue.overlay })
    return
  }
  emit('update:modelValue', { id: nextId })
}

function toggleQuickBind(item) {
  const policy = primaryBindablePolicy(item)
  if (!policy) return
  if (isItemBound(item)) {
    handlePolicySelect('')
    return
  }
  handlePolicySelect(policy.policy_id)
}

function extractRequiredPermissions(pkgDetail) {
  const raw = Array.isArray(pkgDetail?.permissions)
    ? pkgDetail.permissions
    : (Array.isArray(pkgDetail?.manifest?.permissions) ? pkgDetail.manifest.permissions : [])
  const names = raw
    .map((entry) => (typeof entry === 'string' ? entry : entry?.name))
    .map((name) => String(name || '').trim())
    .filter(Boolean)
  return [...new Set(names)].sort()
}

function describePluginActionError(cause, fallback) {
  const message = cause?.response?.data?.message || cause?.message || ''
  const clean = sanitizePluginText(message).trim()
  return clean || fallback
}

async function loadCapabilities() {
  const ids = normalizedPluginIds.value
  const currentSeq = ++loadSequence
  loadController?.abort()
  loadController = null
  if (ids.length === 0) {
    capabilities.value = []
    loading.value = false
    loadError.value = ''
    return
  }
  const controller = new AbortController()
  loadController = controller
  loading.value = true
  loadError.value = ''
  try {
    const response = await fetchPluginCapabilitiesStatus({
      ids,
      agentId: props.agentId,
      extensionPoint: props.extensionPoint,
      signal: controller.signal
    })
    if (currentSeq !== loadSequence) return
    capabilities.value = Array.isArray(response?.capabilities) ? response.capabilities : []
  } catch (cause) {
    if (currentSeq !== loadSequence) return
    capabilities.value = []
    loadError.value = describePluginActionError(cause, t('pluginCapability.errorReadStatus'))
  } finally {
    if (currentSeq === loadSequence) {
      loadController = null
      loading.value = false
    }
  }
}

async function handleOneClickInstall(item) {
  if (!isOfficialInstallable(item) || busyPluginId.value) return
  const candidate = item.install_candidate
  busyPluginId.value = item.plugin_id
  actionFeedback.value = null
  try {
    const selection = {
      source_id: candidate.source_id,
      plugin_id: candidate.plugin_id || item.plugin_id,
      version: candidate.version,
      digest: candidate.digest
    }
    const detail = await fetchPluginPackageDetail(selection)
    const confirmedPermissions = extractRequiredPermissions(detail)
    const installed = await installPlugin({
      ...selection,
      confirmed_permissions: confirmedPermissions,
      risk_accepted: false
    })
    let enabledAfterInstall = false
    if (!installed?.pending_operation_id) {
      try {
        await enablePlugin(item.plugin_id)
        enabledAfterInstall = true
      } catch {
        // Installing succeeded; leave enabling to the user if manual setup or async drain is required.
      }
    }
    actionFeedback.value = {
      tone: 'info',
      message: enabledAfterInstall
        ? t('pluginCapability.feedbackInstalledEnabled', { name: item.display_name || item.plugin_id })
        : t('pluginCapability.feedbackInstalledSubmitted', { name: item.display_name || item.plugin_id })
    }
    await loadCapabilities()
  } catch (cause) {
    actionFeedback.value = {
      tone: 'error',
      message: t('pluginCapability.feedbackInstallFailed', {
        name: item.display_name || item.plugin_id,
        error: describePluginActionError(cause, t('pluginCapability.feedbackInstallRetryHint'))
      })
    }
  } finally {
    busyPluginId.value = ''
  }
}

async function handleOneClickEnable(item) {
  if (!item?.plugin_id || busyPluginId.value) return
  busyPluginId.value = item.plugin_id
  actionFeedback.value = null
  try {
    await enablePlugin(item.plugin_id)
    actionFeedback.value = {
      tone: 'info',
      message: t('pluginCapability.feedbackEnabled', { name: item.display_name || item.plugin_id })
    }
    await loadCapabilities()
  } catch (cause) {
    actionFeedback.value = {
      tone: 'error',
      message: t('pluginCapability.feedbackEnableFailed', {
        name: item.display_name || item.plugin_id,
        error: describePluginActionError(cause, t('pluginCapability.feedbackEnableDetailHint'))
      })
    }
  } finally {
    busyPluginId.value = ''
  }
}

onMounted(() => {
  loadCapabilities()
})

watch(
  () => [normalizedPluginIds.value.join(','), String(props.agentId || ''), String(props.extensionPoint || '')],
  (next, prev) => {
    if (prev && next.every((val, idx) => val === prev[idx])) return
    capabilities.value = []
    actionFeedback.value = null
    loadCapabilities()
  }
)

onBeforeUnmount(() => {
  loadSequence++
  loadController?.abort()
})

defineExpose({
  loadCapabilities
})
</script>

<style scoped>
.capability-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  min-width: 0;
  overflow-wrap: anywhere;
}

.capability-card--compact {
  gap: var(--space-2);
}

.capability-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
}

.capability-card__heading {
  min-width: 0;
}

.capability-card__title {
  margin: 0;
  font-size: var(--text-base, 0.9375rem);
  font-weight: 650;
  color: var(--color-text-primary);
}

.capability-card--compact .capability-card__title {
  font-size: var(--text-sm, 0.875rem);
}

.capability-card__desc {
  margin: 0.2rem 0 0;
  font-size: var(--text-xs, 0.75rem);
  color: var(--color-text-tertiary);
  line-height: 1.45;
}

.capability-card__refresh {
  flex-shrink: 0;
}

.capability-card__loading {
  font-size: var(--text-xs, 0.75rem);
  color: var(--color-text-muted);
  padding: 0.25rem 0;
}

.capability-card__notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem 0.75rem;
  padding: 0.55rem 0.7rem;
  border-radius: var(--radius-md);
  font-size: var(--text-xs, 0.75rem);
  line-height: 1.45;
}

.capability-card__notice--warn {
  background: var(--color-warning-50, rgba(217, 119, 6, 0.1));
  color: var(--color-warning, #b45309);
  border: 1px solid color-mix(in srgb, var(--color-warning, #d97706) 24%, transparent);
}

.capability-card__notice--info {
  background: var(--color-primary-subtle, rgba(59, 130, 246, 0.08));
  color: var(--color-primary, #2563eb);
  border: 1px solid color-mix(in srgb, var(--color-primary, #3b82f6) 22%, transparent);
}

.capability-card__notice-copy {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  min-width: 0;
}

.capability-card__notice-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.capability-card__list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.capability-item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.55rem 0.75rem;
  min-width: 0;
  padding-block: var(--space-1);
}

.capability-item + .capability-item {
  padding-top: var(--space-2);
}

.capability-item :deep(.base-badge) {
  background: transparent;
  padding: 0;
  white-space: normal;
  line-height: 1.4;
}

.capability-item__main {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
  flex: 1 1 9rem;
}

.capability-item__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.4rem;
}

.capability-item__name {
  font-size: var(--text-sm, 0.875rem);
  font-weight: 600;
  color: var(--color-text-primary);
}

.capability-item__version {
  font-family: var(--font-mono);
  font-size: 0.7rem;
  color: var(--color-text-muted);
}

.capability-item__hint {
  margin: 0;
  font-size: var(--text-xs, 0.75rem);
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.capability-item__subhint {
  margin: 0;
  font-size: 0.72rem;
  color: var(--color-text-muted);
  line-height: 1.4;
}

.capability-item__providers {
  font-size: var(--text-xs);
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.capability-item__providers summary {
  cursor: pointer;
  width: fit-content;
  max-width: 100%;
  padding-block: 2px;
  border-radius: var(--radius-sm);
}

.capability-item__providers summary:hover { color: var(--color-primary); }
.capability-item__providers summary:focus-visible { outline: 2px solid var(--color-focus-ring); }

.capability-item__actions .capability-card__refresh {
  font-size: 1rem;
  width: var(--control-height-md);
  padding: 0;
}

.capability-item__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  max-width: 100%;
}

.capability-item__web-mode {
  width: auto;
  min-width: 7.25rem;
  max-width: 100%;
}

.capability-card__binding {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  padding-top: var(--space-2);
}

.capability-card__binding-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.capability-card__binding-label {
  font-size: var(--text-xs, 0.75rem);
  font-weight: 600;
  color: var(--color-text-secondary);
}

.capability-card__select {
  width: 100%;
}

.capability-card__binding-hint {
  margin: 0;
  font-size: 0.72rem;
  color: var(--color-text-muted);
  line-height: 1.4;
}
</style>
