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
  const updatePolicyMutation = useUpdateTrafficPolicy(computed(() => agentId.value))
  const calibrateMutation = useCalibrateTraffic(computed(() => agentId.value))
  const cleanupMutation = useCleanupTraffic(computed(() => agentId.value))
  const updateAgent = useUpdateAgent()

  const policyForm = ref(normalizeTrafficPolicyForm())

  watch(agent, (value) => {
    if (value) {
      policyForm.value = { ...policyForm.value, traffic_stats_interval: value.traffic_stats_interval || '' }
    }
  }, { immediate: true })

  watch([policyQuery.data, enabled], ([policy, isEnabled]) => {
    if (isEnabled && policy) {
      policyForm.value = normalizeTrafficPolicyForm(policy, agent.value?.traffic_stats_interval || '')
    }
  }, { immediate: true })

  const summaryLoading = computed(() => Boolean(summaryQuery.isLoading.value))
  const trendLoading = computed(() => Boolean(trendQuery.isLoading.value))
  const summary = computed(() => summaryQuery.data.value ?? {})
  const trendPoints = computed(() => normalizeTrafficTrendPoints(trendQuery.data.value ?? [], policyForm.value.direction))

  const granularityOptions = computed(() => [
    { value: 'hour', label: t('agents.detail.traffic.granularityHour') },
    { value: 'day', label: t('agents.detail.traffic.granularityDay') },
    { value: 'month', label: t('agents.detail.traffic.granularityMonth') },
  ])

  const healthBadge = computed(() => {
    if (summaryLoading.value) return { tone: 'neutral', label: t('agents.detail.traffic.healthLoading') }
    if (summary.value.blocked) return { tone: 'danger', label: t('agents.detail.traffic.healthBlocked') }
    return { tone: 'success', label: t('agents.detail.traffic.healthNormal') }
  })

  const hasQuota = computed(() => {
    const quota = summary.value.monthly_quota_bytes
    return !(quota == null || quota === '')
  })

  const usedDisplay = computed(() => (summaryLoading.value ? '—' : formatBytes(agentTrafficBytes(summary.value))))

  const remainingDisplay = computed(() => {
    if (summaryLoading.value) return '—'
    if (!hasQuota.value) return t('agents.detail.traffic.unlimited')
    if (summary.value.remaining_bytes != null && summary.value.remaining_bytes !== '') {
      return formatBytes(summary.value.remaining_bytes)
    }
    const used = agentTrafficBytes(summary.value)
    return formatBytes(Math.max(0, Number(summary.value.monthly_quota_bytes) - used))
  })

  const quotaHint = computed(() => {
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

  const savingPolicy = computed(() => Boolean(updatePolicyMutation.isPending?.value || updateAgent.isPending?.value))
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
    return ''
  }

  async function savePolicy() {
    if (!agent.value || !enabled.value) return
    const form = policyForm.value
    const error = validatePolicyForm(form)
    if (error) {
      messageStore.warning(error)
      return
    }
    const payload = normalizeTrafficPolicy({
      ...form,
      monthly_quota_bytes: quotaInputToBytes(form.monthly_quota_value, form.monthly_quota_unit),
    })
    await updatePolicyMutation.mutateAsync(payload)

    const nextInterval = String(form.traffic_stats_interval || '').trim()
    if (!agent.value.is_local && nextInterval !== (agent.value.traffic_stats_interval || '')) {
      await updateAgent.mutateAsync({
        agentId: agent.value.id,
        payload: { traffic_stats_interval: nextInterval },
      })
    }
  }

  async function calibrate(usedBytes) {
    if (!agent.value || !enabled.value) return
    await calibrateMutation.mutateAsync({ used_bytes: usedBytes })
  }

  async function cleanup() {
    if (!agent.value || !enabled.value) return
    await cleanupMutation.mutateAsync()
  }

  return {
    enabled,
    policyForm,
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
