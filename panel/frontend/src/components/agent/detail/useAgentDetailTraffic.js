// Traffic state for the node detail page: summary, trend, breakdown, the
// policy form and the calibrate / cleanup mutations. Created once by the page
// and shared by the overview and traffic tabs.
import { computed, ref, watch } from 'vue'
import {
  useCalibrateTraffic,
  useCleanupTraffic,
  useTrafficPolicy,
  useTrafficSummary,
  useTrafficTrend,
  useUpdateTrafficPolicy,
} from '../../../hooks/useTraffic'
import { useUpdateAgent } from '../../../hooks/useAgents'
import { messageStore } from '../../../stores/messages'
import {
  agentTrafficBytes,
  formatBytes,
  formatQuota,
  normalizeTrafficPolicy,
  normalizeTrafficTrendPoints,
} from '../../../utils/trafficStats.js'
import {
  bytesToQuotaInput,
  isBlankOrPositiveInteger,
  isIntegerInRange,
  isPositiveInteger,
  normalizeTrafficBreakdownRows,
  quotaInputToBytes,
} from './agentDetailFormat.js'

export function normalizeTrafficPolicyForm(policy = {}, trafficStatsInterval = '') {
  const normalized = normalizeTrafficPolicy(policy)
  const quota = bytesToQuotaInput(normalized.monthly_quota_bytes)
  return {
    ...normalized,
    monthly_quota_value: quota.value,
    monthly_quota_unit: quota.unit,
    traffic_stats_interval: trafficStatsInterval,
  }
}

export function useAgentDetailTraffic({ agentId, agent, enabled, servicesById, t }) {
  const scopedAgentId = computed(() => (enabled.value ? agentId.value : null))
  const policyQuery = useTrafficPolicy(scopedAgentId)
  const summaryQuery = useTrafficSummary(scopedAgentId)
  const granularity = ref('day')
  const trendQuery = useTrafficTrend(scopedAgentId, computed(() => ({ granularity: granularity.value })))
  const updatePolicyMutation = useUpdateTrafficPolicy()
  const calibrateMutation = useCalibrateTraffic()
  const cleanupMutation = useCleanupTraffic()
  const updateAgent = useUpdateAgent({ silent: true })

  const summaryLoading = computed(() => summaryQuery.isLoading.value)
  const trendLoading = computed(() => trendQuery.isLoading.value)
  const policyLoading = computed(() => policyQuery.isLoading.value)
  const summary = computed(() => summaryQuery.data.value ?? {})
  const summaryFailed = computed(() => summaryQuery.isError.value || (!summaryLoading.value
    && !['used_bytes', 'accounted_bytes', 'host_total', 'rx_bytes', 'tx_bytes'].some(key => summary.value[key] != null)))
  const trendFailed = computed(() => trendQuery.isError.value)
  const policyFailed = computed(() => policyQuery.isError.value || (!policyLoading.value && !policyQuery.data.value))
  const savedPolicy = ref(normalizeTrafficPolicyForm())
  const policyForm = ref({ ...savedPolicy.value })
  const policyError = ref('')
  const saving = ref(false)
  const dirty = computed(() => Object.keys(savedPolicy.value).some(key =>
    String(policyForm.value[key] ?? '') !== String(savedPolicy.value[key] ?? '')))
  const trendPoints = computed(() => normalizeTrafficTrendPoints(
    trendQuery.data.value ?? [], summary.value.policy?.direction || savedPolicy.value.direction))

  function resetPolicy() {
    policyForm.value = { ...savedPolicy.value }
    policyError.value = ''
  }

  // Polls can refresh individual settings. Only update fields the user has
  // not edited, and never carry a draft across nodes.
  watch(agentId, () => {
    savedPolicy.value = normalizeTrafficPolicyForm()
    resetPolicy()
  })
  watch([policyQuery.data, () => agent.value?.traffic_stats_interval, enabled], ([policy, interval, isEnabled]) => {
    if (!isEnabled || !policy || saving.value) return
    const latest = normalizeTrafficPolicyForm(policy, interval || '')
    const draft = { ...policyForm.value }
    for (const key of Object.keys(latest)) {
      if (String(draft[key] ?? '') === String(savedPolicy.value[key] ?? '')) draft[key] = latest[key]
    }
    savedPolicy.value = latest
    policyForm.value = draft
  }, { immediate: true })

  const granularityOptions = computed(() => [
    { value: 'hour', label: t('agents.detail.traffic.granularityHour') },
    { value: 'day', label: t('agents.detail.traffic.granularityDay') },
    { value: 'month', label: t('agents.detail.traffic.granularityMonth') },
  ])

  const healthBadge = computed(() => {
    if (summaryLoading.value) return { tone: 'neutral', label: t('agents.detail.traffic.healthLoading') }
    if (summaryFailed.value) return { tone: 'neutral', label: '—' }
    if (summary.value.blocked) return { tone: 'danger', label: t('agents.detail.traffic.healthBlocked') }
    return { tone: 'success', label: t('agents.detail.traffic.healthNormal') }
  })

  const hasQuota = computed(() => {
    const quota = summary.value.monthly_quota_bytes
    return !(quota == null || quota === '')
  })

  const usedDisplay = computed(() => (summaryLoading.value || summaryFailed.value ? '—' : formatBytes(agentTrafficBytes(summary.value))))

  const remainingDisplay = computed(() => {
    if (summaryLoading.value || summaryFailed.value) return '—'
    if (!hasQuota.value) return t('agents.detail.traffic.unlimited')
    if (summary.value.remaining_bytes != null && summary.value.remaining_bytes !== '') {
      return formatBytes(summary.value.remaining_bytes)
    }
    const used = agentTrafficBytes(summary.value)
    return formatBytes(Math.max(0, Number(summary.value.monthly_quota_bytes) - used))
  })

  const quotaHint = computed(() => {
    if (summaryFailed.value) return '—'
    if (summaryLoading.value) return t('agents.detail.traffic.loadingEllipsis')
    if (!hasQuota.value) return t('agents.detail.traffic.noQuota')
    return t('agents.detail.traffic.quotaDisplay', {
      quota: formatQuota(summary.value.monthly_quota_bytes, t('agents.detail.traffic.unlimited')),
    })
  })

  const managementHint = computed(() => {
    if (!summaryLoading.value && summary.value.blocked) return t('agents.detail.traffic.quotaExceededBlocked')
    return quotaHint.value
  })

  const managementTone = computed(() => {
    if (summaryLoading.value) return 'muted'
    if (summary.value.blocked) return 'alert'
    return hasQuota.value ? 'default' : 'muted'
  })

  function serviceRowLabel(id) {
    const svc = servicesById.value.get(String(id))
    return svc?.name ? `${svc.name} (#${id})` : t('agents.detail.traffic.serviceRowLabel', { id })
  }

  const breakdownTabs = computed(() => {
    const tabs = []
    const serviceRows = normalizeTrafficBreakdownRows(summary.value.services)
    if (serviceRows.length) {
      tabs.push({
        id: 'services',
        label: t('agents.detail.traffic.tabServices'),
        rows: serviceRows.map((row) => ({ ...row, label: serviceRowLabel(row.scope_id) })),
      })
    }
    const groups = [
      ['http', 'tabHttp', summary.value.http_rules],
      ['l4', 'tabL4', summary.value.l4_rules],
      ['relay', 'tabRelay', summary.value.relay_listeners],
      ['host', 'tabHost', [
        ...(summary.value.host_total ? [summary.value.host_total] : []),
        ...(summary.value.host_interfaces || []),
      ]],
    ]
    for (const [id, labelKey, rows] of groups) {
      const normalized = normalizeTrafficBreakdownRows(rows)
      if (normalized.length) tabs.push({ id, label: t(`agents.detail.traffic.${labelKey}`), rows: normalized })
    }
    return tabs
  })

  function breakdownLabel(row) {
    switch (row.scope_type) {
      case 'service':
        return serviceRowLabel(row.scope_id)
      case 'http':
        return 'HTTP'
      case 'l4':
        return 'L4'
      case 'relay':
        return 'Relay'
      case 'http_rule':
        return t('agents.detail.traffic.httpRuleRowLabel', { id: row.scope_id })
      case 'l4_rule':
        return t('agents.detail.traffic.l4RuleRowLabel', { id: row.scope_id })
      case 'relay_listener':
        return t('agents.detail.traffic.relayRowLabel', { id: row.scope_id })
      default:
        return row.scope_id ? `${row.scope_type} #${row.scope_id}` : row.scope_type || '-'
    }
  }

  const savingPolicy = computed(() => Boolean(saving.value || updatePolicyMutation.isPending?.value || updateAgent.isPending?.value))
  const calibrating = computed(() => Boolean(calibrateMutation.isPending?.value))
  const cleaning = computed(() => Boolean(cleanupMutation.isPending?.value))

  function validatePolicyForm(form) {
    if (!isIntegerInRange(form.cycle_start_day, 1, 28)) return t('agents.detail.traffic.validationCycleDay')
    if (quotaInputToBytes(form.monthly_quota_value, form.monthly_quota_unit) === undefined) {
      return t('agents.detail.traffic.validationMonthlyQuota')
    }
    if (!isPositiveInteger(form.hourly_retention_days)) return t('agents.detail.traffic.validationHourlyRetention')
    if (!isPositiveInteger(form.daily_retention_months)) return t('agents.detail.traffic.validationDailyRetention')
    if (!isBlankOrPositiveInteger(form.monthly_retention_months)) return t('agents.detail.traffic.validationMonthlyRetention')
    const interval = String(form.traffic_stats_interval || '').trim()
    if (interval && !agent.value?.is_local && interval !== savedPolicy.value.traffic_stats_interval &&
        (!/^\+?(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+$/.test(interval) || !/[1-9]/.test(interval))) {
      return t('agents.detail.traffic.invalidInterval')
    }
    return ''
  }

  async function savePolicy() {
    if (!agent.value || !enabled.value || savingPolicy.value || policyFailed.value || policyLoading.value) return
    const target = agent.value
    const form = { ...policyForm.value }
    policyError.value = validatePolicyForm(form)
    if (policyError.value) return

    const previous = savedPolicy.value
    // The display unit may round the quota. Preserve the exact byte count
    // whenever only other fields are being changed.
    const quotaEdited = form.monthly_quota_value !== previous.monthly_quota_value
      || form.monthly_quota_unit !== previous.monthly_quota_unit
    const patch = normalizeTrafficPolicy({
      ...form,
      monthly_quota_bytes: quotaEdited
        ? quotaInputToBytes(form.monthly_quota_value, form.monthly_quota_unit)
        : previous.monthly_quota_bytes,
    })
    const saveSettings = JSON.stringify(patch) !== JSON.stringify(normalizeTrafficPolicy(previous))
    const nextInterval = String(form.traffic_stats_interval || '').trim()
    const saveInterval = !target.is_local && nextInterval !== previous.traffic_stats_interval

    saving.value = true
    let settingsSaved = false
    try {
      if (saveSettings) {
        await updatePolicyMutation.mutateAsync({ agentId: target.id, patch })
        if (target.id !== agentId.value) return
        savedPolicy.value = normalizeTrafficPolicyForm(patch, previous.traffic_stats_interval)
        settingsSaved = true
      }
      if (saveInterval) {
        await updateAgent.mutateAsync({ agentId: target.id, payload: { traffic_stats_interval: nextInterval } })
        if (target.id !== agentId.value) return
        savedPolicy.value = { ...savedPolicy.value, traffic_stats_interval: nextInterval }
      }
      resetPolicy()
      if (saveSettings || saveInterval) messageStore.success(t('agents.detail.traffic.policySaved'))
    } catch {
      if (target.id !== agentId.value) return
      const key = settingsSaved ? 'intervalPartialError' : saveSettings ? 'policySaveError' : 'intervalSaveError'
      policyError.value = t(`agents.detail.traffic.${key}`)
    } finally {
      saving.value = false
    }
  }

  async function calibrate(usedBytes) {
    if (!agent.value || !enabled.value || calibrating.value || summaryFailed.value || summaryLoading.value) return false
    try {
      await calibrateMutation.mutateAsync({ agentId: agent.value.id, usedBytes })
      messageStore.success(t('agents.detail.traffic.calibrated'))
      return true
    } catch {
      return false
    }
  }

  async function cleanup() {
    if (!agent.value || !enabled.value || cleaning.value || policyFailed.value || policyLoading.value) return false
    try {
      await cleanupMutation.mutateAsync({ agentId: agent.value.id })
      messageStore.success(t('agents.detail.traffic.cleaned'))
      return true
    } catch {
      return false
    }
  }

  return {
    enabled,
    policyForm,
    savedPolicy,
    policyError,
    dirty,
    resetPolicy,
    policyLoading,
    policyFailed,
    summaryFailed,
    trendFailed,
    summaryRetrying: summaryQuery.isFetching,
    policyRetrying: policyQuery.isFetching,
    trendRetrying: trendQuery.isFetching,
    retrySummary: () => summaryQuery.refetch(),
    retryPolicy: () => policyQuery.refetch(),
    retryTrend: () => trendQuery.refetch(),
    summary,
    summaryLoading,
    trendLoading,
    trendPoints,
    granularity,
    granularityOptions,
    healthBadge,
    usedDisplay,
    remainingDisplay,
    quotaHint,
    managementHint,
    managementTone,
    breakdownTabs,
    breakdownLabel,
    savingPolicy,
    calibrating,
    cleaning,
    savePolicy,
    calibrate,
    cleanup,
  }
}
