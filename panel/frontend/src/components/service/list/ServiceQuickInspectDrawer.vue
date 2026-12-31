<template>
  <DefineInspectorBody>
    <BaseCallout v-if="blockedRead" tone="warning" data-testid="quick-inspect-unavailable">
      {{ notFound ? t('serviceCenter.detail.notFoundDesc') : t('serviceCenter.guide.noAccess') }}
    </BaseCallout>
    <SkeletonList v-else-if="!resolvedService && serviceQuery.isFetching.value" :rows="4" />

    <div v-else-if="resolvedService" class="quick-inspect" data-testid="quick-inspect-body">
      <BaseCallout
        v-if="serviceQuery.isError.value"
        tone="warning"
        compact
        data-testid="quick-inspect-error"
      >
        {{ t('serviceCenter.quickInspect.loadFailed') }}
        <button
          type="button"
          class="quick-inspect__link-btn"
          :disabled="serviceQuery.isFetching.value"
          data-testid="quick-inspect-reload"
          @click="serviceQuery.refetch()"
        >{{ t('serviceCenter.quickInspect.reload') }}</button>
      </BaseCallout>

      <!-- 1. Reason and what to do about it -->
      <section class="quick-inspect__section" data-testid="quick-inspect-status">
        <div class="quick-inspect__access-row" data-testid="quick-inspect-access">
          <CopyField
            v-if="access.copy"
            :value="access.copy"
            :label="t('serviceCenter.fields.entryAddress')"
            inline
            wrap
            mono
            data-testid="quick-inspect-copy"
          />
          <template v-else>
            <span class="quick-inspect__mono">
              <template v-if="access.display"><template v-for="(part, idx) in breakableUrl(access.display)" :key="idx"><wbr v-if="idx" />{{ part }}</template></template>
              <template v-else>{{ t('serviceCenter.common.noAddress') }}</template>
            </span>
            <CopyButton
              v-if="access.ports"
              :value="access.ports"
              :label="t('common.copyPort')"
              :success-message="t('common.portCopied')"
              data-testid="quick-inspect-copy-port"
            />
          </template>
          <a
            v-if="openHref"
            class="quick-inspect__open-link"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('serviceCenter.actions.openEntry')"
            data-testid="quick-inspect-open-url"
          >
            <span class="quick-inspect__open-text">{{ t('serviceCenter.actions.open') }}</span>
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </div>
        <div class="quick-inspect__guidance" :data-tone="guidanceTone">
          <h3 class="quick-inspect__guidance-title">
            <StatusMark :tone="guidanceTone" />
            <span>{{ guidance.label }}</span>
          </h3>
          <p>{{ guidance.text }}</p>
          <time v-if="guidance.checkedAt" :datetime="guidance.checkedAt" data-testid="quick-inspect-checked">
            {{ t('serviceCenter.guide.lastChecked', { time: formatServiceTimestamp(guidance.checkedAt, locale) }) }}
          </time>
          <p v-if="reportedReason" class="quick-inspect__reason" data-testid="quick-inspect-reason">{{ safeChangeText(reportedReason) }}</p>
        </div>
        <p v-if="certNotice" class="quick-inspect__notice" data-testid="quick-inspect-cert-notice">
          <StatusMark :tone="certNotice.tone" />
          <span>{{ certNotice.reason }}</span>
        </p>
        <div class="quick-inspect__actions" data-testid="quick-inspect-actions">
          <div class="quick-inspect__controls">
            <BaseButton
              v-for="(fix, index) in fixes"
              :key="fix.key"
              :variant="index ? 'secondary' : 'primary'"
              size="sm"
              :to="fix.to"
              data-testid="quick-inspect-fix"
              @click="$emit('update:modelValue', false)"
            >
              <span class="i-ph-arrow-right" aria-hidden="true"></span>
              {{ fix.label }}
            </BaseButton>
            <BaseButton
              v-if="canWrite && canRetry"
              variant="secondary"
              size="sm"
              :loading="retrying"
              data-testid="quick-inspect-retry"
              @click="$emit('retry', resolvedService)"
            >
              <span class="i-ph-arrow-clockwise" aria-hidden="true"></span>
              {{ t('serviceCenter.actions.retry') }}
            </BaseButton>
            <BaseButton
              v-if="canWrite && canDiagnose"
              variant="secondary"
              size="sm"
              data-testid="quick-inspect-diagnose"
              @click="handleDiagnose"
            >
              <span class="i-ph-stethoscope" aria-hidden="true"></span>
              {{ t('serviceCenter.quickInspect.diagnose') }}
            </BaseButton>
            <BaseButton
              :variant="backendProblem && !fixes.length ? 'primary' : 'secondary'"
              size="sm"
              data-testid="quick-inspect-logs"
              @click="handleOpenLogs"
            >
              <span class="i-ph-list-magnifying-glass" aria-hidden="true"></span>
              {{ t('serviceCenter.links.viewAccessLogs') }}
            </BaseButton>
            <BaseButton
              v-if="canWrite && resolvedService.status !== 'deleting'"
              variant="secondary"
              size="sm"
              data-testid="quick-inspect-edit"
              @click="handleEdit"
            >
              <span class="i-ph-pencil-simple" aria-hidden="true"></span>
              {{ t(backendProblem ? 'serviceCenter.guide.editTarget' : 'serviceCenter.actions.edit') }}
            </BaseButton>
          </div>
          <BaseMenu
            v-if="canWrite && resolvedService.status !== 'deleting'"
            :items="[serviceToggleItem(resolvedService, t, toggling)]"
            :aria-label="t('serviceCenter.actions.manage')"
            variant="icon"
            align="end"
            @select="$emit('toggle-enabled', resolvedService, !resolvedService.enabled)"
          />
        </div>
      </section>

      <!-- 2. Complete access route -->
      <section class="quick-inspect__section" data-testid="quick-inspect-topology">
        <div class="quick-inspect__section-head">
          <h3 class="quick-inspect__heading">{{ t('serviceCenter.quickInspect.pathTitle') }}</h3>
          <span v-if="serviceQuery.isFetching.value" class="quick-inspect__muted" role="status">
            {{ t('serviceCenter.quickInspect.syncingDetails') }}
          </span>
        </div>
        <ServiceTopologyDiagram :service="resolvedService" :agents="resolvedAgents" compact />
      </section>

      <!-- Service details -->
      <section class="quick-inspect__section" data-testid="quick-inspect-meta">
        <h3 class="quick-inspect__heading">{{ t('serviceCenter.quickInspect.metaTitle') }}</h3>
        <dl class="quick-inspect__facts">
          <div v-if="trafficStatsEnabled">
            <dt>{{ t('serviceCenter.fields.cycleTraffic') }}</dt>
            <dd>
              <button
                v-if="traffic"
                type="button"
                class="quick-inspect__link-btn"
                data-testid="quick-inspect-traffic"
                @click="handleOpenTraffic"
              >
                {{ formatBytes(traffic.usedBytes) }}
              </button>
              <span v-else class="quick-inspect__muted">{{ t('serviceCenter.traffic.noData') }}</span>
            </dd>
          </div>
          <div v-if="certificate.applicable">
            <dt>{{ t('serviceCenter.fields.certificate') }}</dt>
            <dd>{{ certificate.label }}</dd>
          </div>
          <div v-if="tags.length">
            <dt>{{ t('serviceCenter.fields.tags') }}</dt>
            <dd class="quick-inspect__tags">
              <span v-for="tag in tags" :key="tag" class="quick-inspect__tag">#{{ tag }}</span>
            </dd>
          </div>
          <div v-if="resolvedService.updated_at">
            <dt>{{ t('serviceCenter.fields.updatedAt') }}</dt>
            <dd>{{ formatServiceTimestamp(resolvedService.updated_at, locale) }}</dd>
          </div>
          <div v-if="resolvedService.revision">
            <dt>{{ t('serviceCenter.fields.revision') }}</dt>
            <dd class="quick-inspect__mono">r{{ resolvedService.revision }}</dd>
          </div>
          <div>
            <dt>{{ t('serviceCenter.fields.id') }}</dt>
            <dd class="quick-inspect__mono">#{{ resolvedService.id }}</dd>
          </div>
        </dl>
      </section>
    </div>
  </DefineInspectorBody>

  <DefineInspectorFooter>
    <div class="quick-inspect__footer">
      <div
        v-if="pageIndex >= 0 && pageLength > 1"
        role="group"
        class="quick-inspect__pager"
        :aria-label="positionLabel"
        @keydown="onPagerKeydown"
      >
        <button
          type="button"
          class="quick-inspect__step"
          :title="t('serviceCenter.quickInspect.previous')"
          :aria-label="t('serviceCenter.quickInspect.previous')"
          :aria-disabled="!canStep(-1)"
          aria-keyshortcuts="ArrowLeft"
          data-testid="quick-inspect-previous"
          @click="step(-1)"
        ><span class="i-ph-caret-left" aria-hidden="true"></span></button>
        <span role="status" aria-atomic="true">
          <span aria-hidden="true">{{ pageIndex + 1 }} / {{ pageLength }}</span>
          <span class="visually-hidden">{{ drawerTitle }} · {{ positionLabel }}</span>
        </span>
        <button
          type="button"
          class="quick-inspect__step"
          :title="t('serviceCenter.quickInspect.next')"
          :aria-label="t('serviceCenter.quickInspect.next')"
          :aria-disabled="!canStep(1)"
          aria-keyshortcuts="ArrowRight"
          data-testid="quick-inspect-next"
          @click="step(1)"
        ><span class="i-ph-caret-right" aria-hidden="true"></span></button>
      </div>
      <BaseButton
        class="quick-inspect__close"
        variant="ghost"
        size="sm"
        data-testid="quick-inspect-close"
        @click="$emit('update:modelValue', false)"
      >
        {{ t('common.close') }}
      </BaseButton>
      <BaseButton
        v-if="resolvedService"
        variant="primary"
        size="sm"
        data-testid="quick-inspect-open-detail"
        @click="handleOpenDetail"
      >
        {{ t('serviceCenter.actions.openFullDetail') }}
      </BaseButton>
    </div>
  </DefineInspectorFooter>

  <!-- Desktop wide viewports: docked non-blocking contextual inspector panel -->
  <aside
    v-if="docked && modelValue"
    ref="dock"
    class="quick-inspect-dock"
    role="complementary"
    :aria-label="drawerTitle"
    data-test="service-quick-inspect-drawer"
    data-testid="service-quick-inspect-drawer"
  >
    <header class="quick-inspect-dock__header">
      <div class="quick-inspect-dock__heading">
        <h2 ref="dockTitle" tabindex="-1" class="quick-inspect-dock__title" :title="drawerTitle">{{ drawerTitle }}</h2>
        <p v-if="drawerSubtitle" class="quick-inspect-dock__subtitle" :title="drawerSubtitle">{{ drawerSubtitle }}</p>
      </div>
      <div class="quick-inspect-dock__header-actions">
        <button
          type="button"
          class="quick-inspect-dock__close"
          :aria-label="t('common.close')"
          @click="$emit('update:modelValue', false)"
        >
          <span class="i-ph-x" aria-hidden="true"></span>
        </button>
      </div>
    </header>

    <div ref="dockBody" class="quick-inspect-dock__body">
      <ReuseInspectorBody />
    </div>

    <footer class="quick-inspect-dock__footer">
      <ReuseInspectorFooter />
    </footer>
  </aside>

  <!-- Narrow & mobile viewports: slide-over / bottom-sheet drawer -->
  <BaseDrawer
    v-else-if="!docked"
    ref="drawer"
    :model-value="modelValue"
    :title="drawerTitle"
    :subtitle="drawerSubtitle"
    size="md"
    data-test="service-quick-inspect-drawer"
    data-testid="service-quick-inspect-drawer"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <ReuseInspectorBody />

    <template #footer>
      <ReuseInspectorFooter />
    </template>
  </BaseDrawer>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { BaseButton, BaseCallout, BaseDrawer, BaseMenu, CopyField, SkeletonList, StatusMark } from '../../base'
import CopyButton from '../../common/CopyButton.vue'
import ServiceTopologyDiagram from '../detail/ServiceTopologyDiagram.vue'
import {
  formatServiceTimestamp,
  safeHttpHref,
  serviceAttentionSummary,
  serviceAgentRoute,
  serviceCanDiagnose,
  serviceCanRetry,
  serviceCertificateDisplay,
  serviceCertificateNotice,
  serviceClientAddress,
  serviceCycleTraffic,
  serviceDisplayName,
  serviceHeadline,
  serviceKindLabel
} from './servicePresenter.js'
import { serviceNoticeRoute, serviceToggleItem } from './useServiceListItem.js'
import { agentsFromServices, mergeAgentLists, useAgentLookup } from '../serviceAgents.js'
import { hasOpenModal } from '../../../composables/useModalStack.js'
import { safeChangeText } from '../../../utils/safeChangeText.js'
import { currentServiceSnapshot, serviceReadBlocked } from '../../../api/serviceModel.js'
import { useService } from '../../../hooks/useServices.js'
import { formatBytes } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
import { useResourceAccess } from '../../../context/resourceAccess.js'

function createTemplatePair() {
  let renderFn = null
  const Define = (_, { slots }) => {
    renderFn = slots.default
    return null
  }
  const Reuse = () => (typeof renderFn === 'function' ? renderFn() : null)
  return [Define, Reuse]
}

const [DefineInspectorBody, ReuseInspectorBody] = createTemplatePair()
const [DefineInspectorFooter, ReuseInspectorFooter] = createTemplatePair()

const props = defineProps({
  modelValue: { type: Boolean, required: true },
  docked: { type: Boolean, default: false },
  serviceId: { type: [String, Number], default: '' },
  initialService: { type: Object, default: null },
  // Each new value moves the focus into the dock. The drawer does it itself.
  focusRequest: { type: Number, default: 0 },
  pageIndex: { type: Number, default: -1 },
  pageLength: { type: Number, default: 0 },
  pagingDisabled: { type: Boolean, default: false },
  agents: { type: Array, default: () => [] },
  trafficStatsEnabled: { type: Boolean, default: true },
  toggling: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits([
  'update:modelValue',
  'open-detail',
  'step',
  'open-traffic',
  'open-logs',
  'edit',
  'diagnose',
  'retry',
  'toggle-enabled'
])

const { t, locale } = useI18n()
const { canWrite } = useResourceAccess()

function onDockedKeydown(event) {
  if (event.key !== 'Escape' || event.defaultPrevented || event.isComposing) return
  if (hasOpenModal() || event.keyCode === 229) return
  if (event.target?.closest?.('input, select, textarea, [contenteditable="true"]') && !dock.value?.contains(event.target)) return
  emit('update:modelValue', false)
}

watch(
  () => props.docked && props.modelValue,
  (active) => {
    if (typeof window === 'undefined') return
    if (active) window.addEventListener('keydown', onDockedKeydown)
    else window.removeEventListener('keydown', onDockedKeydown)
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  if (typeof window !== 'undefined') window.removeEventListener('keydown', onDockedKeydown)
})

const activeId = computed(() => String(props.serviceId || props.initialService?.id || '').trim())
const drawer = ref(null)
const dock = ref(null)
const dockBody = ref(null)
const dockTitle = ref(null)
const positionLabel = computed(() => t('serviceCenter.quickInspect.position', { current: props.pageIndex + 1, count: props.pageLength }))

function canStep(offset) {
  const index = props.pageIndex + offset
  return !props.pagingDisabled && props.pageIndex >= 0 && index >= 0 && index < props.pageLength
}

function step(offset) {
  if (canStep(offset)) emit('step', offset)
}

function onPagerKeydown(event) {
  if (event.isComposing || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
  if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  event.preventDefault()
  step(event.key === 'ArrowLeft' ? -1 : 1)
}

watch(activeId, () => {
  if (dockBody.value) dockBody.value.scrollTop = 0
  drawer.value?.resetBodyScroll()
}, { flush: 'post' })

// The dock is not modal: the focus may enter and leave it freely.
let answeredRequest = 0
watch([dock, () => props.focusRequest], ([panel, request]) => {
  if (!panel || request === answeredRequest) return
  answeredRequest = request
  dockTitle.value?.focus({ preventScroll: true })
}, { flush: 'post' })

// Retry and the switch are disabled while they run, which drops the focus.
// Give it back once the review is closed or the request is done.
let usedControl = null
watch(() => props.toggling || props.retrying, async (busy) => {
  if (busy) {
    const active = document.activeElement
    const panel = active?.closest('.quick-inspect-dock, [role="dialog"]')
    usedControl = panel ? { control: active, panel } : null
    return
  }
  if (!usedControl) return
  const { control, panel } = usedControl
  usedControl = null
  await nextTick()
  // The review may still hold the focus while it fades out.
  const active = document.activeElement
  const claimed = panel.contains(active) || (active !== document.body && !active?.closest('[role="dialog"], [role="alertdialog"]'))
  if (claimed || !props.modelValue) return
  ;(control.isConnected && !control.disabled ? control : dockTitle.value)?.focus({ preventScroll: true })
})

// The toolbar, filter chips and notices above the list all change height.
// Measure the actual sticky offset so the footer stays inside the viewport.
watch(dock, (panel, _, onCleanup) => {
  if (!panel) return
  const main = panel.closest('main')
  const scrollArea = main || window
  let frame = 0
  function measure() {
    frame = 0
    // At the end of the page the list pushes the panel above its sticky place.
    // Growing by that amount would push it further, out of view.
    const place = (parseFloat(getComputedStyle(panel).top) || 0) + (main ? parseFloat(getComputedStyle(main).paddingTop) || 0 : 0)
    const top = Math.max(place, Math.ceil(panel.getBoundingClientRect().top))
    panel.style.setProperty('--inspect-top', `${top}px`)
  }
  function schedule() {
    if (!frame) frame = window.requestAnimationFrame(measure)
  }
  measure()
  const observer = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(schedule) : null
  observer?.observe(panel.closest('.content__inner') || panel.parentElement)
  scrollArea.addEventListener('scroll', schedule, { passive: true })
  window.addEventListener('resize', schedule)
  onCleanup(() => {
    observer?.disconnect()
    scrollArea.removeEventListener('scroll', schedule)
    window.removeEventListener('resize', schedule)
    if (frame) window.cancelAnimationFrame(frame)
  })
})

const serviceQuery = useService(activeId, {
  retry: false,
  enabled: computed(() => props.modelValue && Boolean(activeId.value))
})

const matchingInitialService = computed(() => (
  props.initialService && String(props.initialService.id) === activeId.value
    ? props.initialService
    : null
))

const blockedRead = computed(() => serviceReadBlocked(serviceQuery.error?.value))
const notFound = computed(() => {
  const error = serviceQuery.error?.value
  return error?.notFound || Number(error?.status ?? error?.response?.status) === 404
})
const resolvedService = computed(() => {
  if (blockedRead.value) return null
  const initial = matchingInitialService.value
  const fetched = currentServiceSnapshot(serviceQuery.data?.value, initial)
  if (fetched && String(fetched.id) === activeId.value) {
    if (fetched.traffic == null && initial?.traffic != null) {
      return { ...fetched, traffic: initial.traffic }
    }
    return fetched
  }
  return initial
})

const nodeLookup = useAgentLookup(
  computed(() => [resolvedService.value?.entry_agent_id, resolvedService.value?.service_agent_id]),
  { enabled: computed(() => props.modelValue && Boolean(resolvedService.value)) }
)

const resolvedAgents = computed(() => mergeAgentLists(
  props.agents,
  agentsFromServices(resolvedService.value),
  nodeLookup.agents.value
))

const drawerTitle = computed(() => (
  resolvedService.value
    ? serviceDisplayName(resolvedService.value, t)
    : t('serviceCenter.quickInspect.title')
))

const drawerSubtitle = computed(() => {
  if (!resolvedService.value) return ''
  return [serviceKindLabel(resolvedService.value, t), `#${resolvedService.value.id}`].join(' · ')
})

const guidance = computed(() => (
  resolvedService.value
    ? serviceHeadline(resolvedService.value, t, locale.value)
    : { key: 'unknown', tone: 'info', title: '', text: '' }
))

// Neither switched off nor "not verified yet" is work in progress.
const guidanceTone = computed(() => (
  ['disabled', 'unknown', 'stale'].includes(guidance.value.key) ? 'neutral' : guidance.value.tone
))
const backendProblem = computed(() => ['backendHealth', 'probe', 'timeout'].includes(guidance.value.key))
// What the control plane or the node reported for the problem in the headline.
const reportedReason = computed(() => {
  const service = resolvedService.value
  switch (guidance.value.key) {
    case 'issuance': return guidance.value.issuance?.certificate_id ? guidance.value.issuance.message : ''
    case 'probe': return guidance.value.focus?.detail?.startsWith('HTTP ') ? '' : guidance.value.focus?.detail || ''
    case 'certError': return (service.certificate || service.state?.certificate)?.last_error || ''
    case 'applyError': return (service.nodes || []).find((node) => node.state === 'failed')?.message || ''
    case 'cutoverError': return service.cutover?.last_error || ''
    case 'failure': return service.status_reason || ''
    default: return ''
  }
})
const certNotice = computed(() => (resolvedService.value ? serviceCertificateNotice(resolvedService.value, t) : null))
const certificate = computed(() => (resolvedService.value ? serviceCertificateDisplay(resolvedService.value, t) : { applicable: false }))
// Pages that settle a problem. Retry, diagnose and the full details have their
// own buttons, so a link to the details is only worth it for a cutover.
const CUTOVER_GUIDES = ['cutover', 'oldEntryOffline', 'switching', 'waiting', 'certificate']
const fixes = computed(() => {
  const service = resolvedService.value
  if (!service) return []
  const fault = guidance.value.node
  const targets = fault?.agent_id
    ? [{ key: 'node', label: fault.name || fault.agent_id, to: serviceAgentRoute(service, fault.agent_id) }]
    : []
  const actions = [serviceAttentionSummary(service, t)?.action, certNotice.value?.action]
    .filter((action) => action && (action.key !== 'detail' || CUTOVER_GUIDES.includes(guidance.value.key)))
    .map((action) => ({ ...action, to: serviceNoticeRoute(service, action) }))
    .filter((action) => action.to)
  return [...targets, ...actions]
})

const access = computed(() => (
  resolvedService.value
    ? serviceClientAddress(resolvedService.value, resolvedAgents.value, t)
    : { display: '', copy: '' }
))

const openHref = computed(() => (
  resolvedService.value?.kind === 'web' && !access.value.loopback
    ? safeHttpHref(access.value.copy)
    : ''
))

const traffic = computed(() => (
  serviceCycleTraffic(resolvedService.value || {})
  || serviceCycleTraffic(matchingInitialService.value || {})
))
const canDiagnose = computed(() => serviceCanDiagnose(resolvedService.value))
const canRetry = computed(() => serviceCanRetry(resolvedService.value))
const tags = computed(() => (
  Array.isArray(resolvedService.value?.tags) ? resolvedService.value.tags.filter(Boolean) : []
))

function handleEdit() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  if (backendProblem.value) emit('edit', target, { field: 'backends' })
  else emit('edit', target)
}

function handleDiagnose() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('diagnose', target)
}

function handleOpenLogs() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('open-logs', target)
}

function handleOpenDetail() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('open-detail', target)
}

function handleOpenTraffic() {
  if (!resolvedService.value) return
  const target = resolvedService.value
  emit('update:modelValue', false)
  emit('open-traffic', target)
}
</script>

<style scoped>
/* Docked desktop contextual inspector card */
.quick-inspect-dock {
  position: sticky;
  top: var(--space-2);
  display: flex;
  flex-direction: column;
  max-height: max(17rem, calc(100dvh - var(--inspect-top, 12rem) - var(--inspect-bottom, var(--space-4))));
  min-width: 0;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
  box-sizing: border-box;
}

.quick-inspect-dock__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-2-5);
  padding: var(--space-3-5) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-bg-surface);
  flex-shrink: 0;
}

.quick-inspect-dock__heading {
  min-width: 0;
  flex: 1 1 auto;
}

.quick-inspect-dock__title {
  margin: 0;
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
  letter-spacing: var(--tracking-tight);
  line-height: 1.3;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-inspect-dock__title:focus { outline: none; }
.quick-inspect-dock__title:focus-visible {
  border-radius: var(--radius-xs);
  box-shadow: var(--shadow-focus);
}

.quick-inspect-dock__subtitle {
  margin: 2px 0 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.quick-inspect-dock__header-actions {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex-shrink: 0;
}

.quick-inspect-dock__close {
  display: inline-grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-muted);
  font-size: 1rem;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.quick-inspect-dock__close:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.quick-inspect-dock__close:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.quick-inspect-dock__body {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: var(--space-4);
  overscroll-behavior: contain;
}

.quick-inspect-dock__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  flex-shrink: 0;
}

.quick-inspect__footer {
  container: inspect-actions / inline-size;
  width: 100%;
  min-width: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-2);
}

.quick-inspect__pager {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin-inline-end: auto;
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.quick-inspect__step {
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: 2.125rem;
  padding: 0;
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-surface);
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  font-size: 1rem;
  cursor: pointer;
}
.quick-inspect__step[aria-disabled="true"] { opacity: 0.45; cursor: default; }
.quick-inspect__step[aria-disabled="false"]:is(:hover, :focus-visible) {
  color: var(--color-primary);
  border-color: var(--color-primary);
  background: var(--color-primary-subtle);
}

@container inspect-actions (max-width: 22rem) {
  .quick-inspect__pager + .quick-inspect__close { display: none; }
  .quick-inspect__pager ~ .btn { padding-inline: var(--space-2); }
}

@container inspect-actions (max-width: 17rem) {
  .quick-inspect__pager > span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
}

/* Shared inspector body styles */
.quick-inspect {
  container: service-inspect / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 0;
  min-width: 0;
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
}

.quick-inspect__section {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2-5);
  padding-block: var(--space-3-5);
  min-width: 0;
}

.quick-inspect__section:first-child {
  padding-top: 0;
}

.quick-inspect__section:last-child {
  padding-bottom: 0;
}

.quick-inspect__section + .quick-inspect__section {
  border-top: 1px solid var(--color-border-subtle);
}

.quick-inspect__section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.quick-inspect__heading {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.quick-inspect__muted {
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

.quick-inspect__guidance {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1);
  padding: var(--space-3);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
  overflow-wrap: anywhere;
  word-break: normal;
}
.quick-inspect__guidance[data-tone="danger"] { background: var(--color-danger-soft); }
.quick-inspect__guidance[data-tone="warning"] { background: var(--color-warning-soft); }
.quick-inspect__guidance[data-tone="info"] { background: var(--color-info-soft); }

.quick-inspect__guidance p,
.quick-inspect__notice { margin: 0; }

.quick-inspect__guidance-title,
.quick-inspect__notice {
  display: flex;
  align-items: baseline;
  gap: var(--space-1-5);
  color: var(--color-text-primary);
}
.quick-inspect__guidance-title {
  margin: 0;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}
.quick-inspect__guidance[data-tone="danger"] .quick-inspect__guidance-title { color: var(--color-danger-text); }
.quick-inspect__guidance[data-tone="warning"] .quick-inspect__guidance-title { color: var(--color-warning-text); }
.quick-inspect__notice { font-size: var(--text-xs); }

.quick-inspect__reason {
  font-family: var(--font-mono);
  color: var(--color-text-primary);
}

.quick-inspect__actions {
  display: flex;
  align-items: flex-start;
  gap: var(--space-1-5);
}

.quick-inspect__guidance time {
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

.quick-inspect__controls {
  min-width: 0;
  flex: 1;
  display: flex;
  gap: var(--space-1-5);
  flex-wrap: wrap;
}

.quick-inspect__controls :deep(.btn) {
  flex: 1 1 auto;
  padding-inline: var(--space-2);
  font-size: var(--text-xs);
  gap: var(--space-1);
}

.quick-inspect__controls :deep(.btn span) { font-size: 1rem; }
.quick-inspect__controls:has(> :nth-child(4)) {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

@container service-inspect (width < 24rem) {
  .quick-inspect__controls:has(> :nth-child(3)) {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .quick-inspect__controls > :nth-child(odd):last-child { grid-column: 1 / -1; }
}

@container service-inspect (width < 20rem) {
  .quick-inspect__controls:not(:has(> :nth-child(4))) :deep(.btn > span[aria-hidden]) { display: none; }
}

.quick-inspect__access-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  overflow-wrap: anywhere;
  min-width: 0;
}

.quick-inspect__access-row :deep(.copy-field) { flex: 1; }
@container service-inspect (width < 19rem) {
  .quick-inspect__open-text { display: none; }
  .quick-inspect__access-row .quick-inspect__open-link {
    justify-content: center;
    min-width: 2rem;
    font-size: var(--text-md);
  }
}
.quick-inspect__access-row :deep(.copy-field__button) {
  width: 2rem;
  height: 2rem;
}

.quick-inspect__open-link {
  display: inline-flex;
  flex-shrink: 0;
  min-height: 2rem;
  align-items: center;
  gap: var(--space-1);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.quick-inspect__open-link:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.quick-inspect__mono {
  min-width: 0;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
  word-break: normal;
}

.quick-inspect__facts {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-1-5);
  margin: 0;
}

.quick-inspect__facts > div {
  display: grid;
  grid-template-columns: 6.5rem minmax(0, 1fr);
  gap: var(--space-2-5);
  align-items: baseline;
  font-size: var(--text-xs);
}

.quick-inspect__facts dt {
  color: var(--color-text-tertiary);
}

.quick-inspect__facts dd {
  margin: 0;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
  word-break: normal;
}

.quick-inspect__link-btn {
  border: 0;
  padding: 0;
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-family: var(--font-mono);
  font-weight: var(--font-medium);
  white-space: nowrap;
  cursor: pointer;
}

.quick-inspect__link-btn:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.quick-inspect__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1-5);
}

.quick-inspect__tag {
  display: inline-flex;
  align-items: center;
  padding: 0.125rem var(--space-1-5);
  border-radius: var(--radius-xs);
  border: 0;
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
}
</style>
