// Area: agent tasks (diagnostics results polled by the UI).
import { api, isDev, sleep } from './_shared.js'

const mockTasksByAgent = {}

function ensureMockTaskMap(agentId) {
  const key = String(agentId)
  if (!mockTasksByAgent[key]) mockTasksByAgent[key] = {}
  return mockTasksByAgent[key]
}

function buildMockDiagnosticResult(kind, ruleId) {
  const sent = 10
  const failed = ruleId % 3 === 0 ? 1 : 0
  const succeeded = sent - failed
  const avg = 18 + (ruleId % 7) * 9
  const backendLabels = kind === 'http'
    ? ['http://10.0.0.11:8096/healthz', 'http://10.0.0.12:8096/healthz']
    : ['127.0.0.1:9001', '127.0.0.1:9002']
  const samples = Array.from({ length: sent }, (_, index) => {
    const backend = backendLabels[index % backendLabels.length]
    const sampleFailed = index < failed
    return {
      attempt: index + 1,
      backend,
      success: !sampleFailed,
      latency_ms: sampleFailed ? 0 : avg + index * 2,
      status_code: kind === 'http' && !sampleFailed ? 200 : 0,
      error: sampleFailed ? 'dial timeout' : ''
    }
  })
  const backends = backendLabels.map((backend, index) => {
    const backendSamples = samples.filter((sample) => sample.backend === backend)
    const successful = backendSamples.filter((sample) => sample.success)
    const latencies = successful.map((sample) => sample.latency_ms)
    const total = latencies.reduce((sum, value) => sum + value, 0)
    return {
      backend,
      summary: {
        sent: backendSamples.length,
        succeeded: successful.length,
        failed: backendSamples.length - successful.length,
        loss_rate: Number(((backendSamples.length - successful.length) / backendSamples.length).toFixed(1)),
        avg_latency_ms: successful.length ? Number((total / successful.length).toFixed(1)) : 0,
        min_latency_ms: successful.length ? Math.min(...latencies) : 0,
        max_latency_ms: successful.length ? Math.max(...latencies) : 0,
        quality: successful.length === backendSamples.length ? 'good' : 'fair'
      },
      adaptive: {
        preferred: backend === backendLabels[0],
        reason: backend === backendLabels[0] ? 'performance_higher' : '',
        stability: backend === backendLabels[0] ? 1 : 0.8,
        recent_succeeded: successful.length,
        recent_failed: backendSamples.length - successful.length,
        latency_ms: successful.length ? Number((total / successful.length).toFixed(1)) : 0,
        sustained_throughput_bps: backend === backendLabels[0] ? 4 * 1024 * 1024 : 768 * 1024,
        performance_score: backend === backendLabels[0] ? 0.88 : 0.63,
        state: index === 0 ? 'warm' : 'recovering',
        sample_confidence: index === 0 ? 1 : 0.45,
        slow_start_active: index !== 0,
        outlier: index !== 0,
        traffic_share_hint: index === 0 ? 'normal' : 'recovery'
      },
      children: kind === 'http'
        ? [
            {
              backend: `${backend} [203.0.113.${11 + backendLabels.indexOf(backend)}:8096]`,
              summary: {
                sent: Math.max(1, Math.floor(backendSamples.length / 2)),
                succeeded: Math.max(1, Math.floor(successful.length / 2)),
                failed: Math.max(0, Math.floor((backendSamples.length - successful.length) / 2)),
                loss_rate: 0,
                avg_latency_ms: successful.length ? Number((total / successful.length).toFixed(1)) : 0,
                min_latency_ms: successful.length ? Math.min(...latencies) : 0,
                max_latency_ms: successful.length ? Math.max(...latencies) : 0,
                quality: successful.length === backendSamples.length ? 'good' : 'fair'
              },
              adaptive: {
                preferred: backend === backendLabels[0],
                reason: backend === backendLabels[0] ? 'performance_higher' : '',
                stability: backend === backendLabels[0] ? 1 : 0.8,
                recent_succeeded: successful.length,
                recent_failed: backendSamples.length - successful.length,
                latency_ms: successful.length ? Number((total / successful.length).toFixed(1)) : 0,
                sustained_throughput_bps: backend === backendLabels[0] ? 4 * 1024 * 1024 : 768 * 1024,
                performance_score: backend === backendLabels[0] ? 0.88 : 0.63,
                state: index === 0 ? 'warm' : 'recovering',
                sample_confidence: index === 0 ? 1 : 0.45,
                slow_start_active: index !== 0,
                outlier: index !== 0,
                traffic_share_hint: index === 0 ? 'normal' : 'recovery'
              }
            }
          ]
        : []
    }
  })
  return {
    id: `task-${Date.now()}`,
    agent_id: '',
    state: 'completed',
    type: kind === 'http' ? 'diagnose_http_rule' : 'diagnose_l4_tcp_rule',
    payload: {
      rule_id: ruleId,
      rule_kind: kind
    },
    result: {
      kind,
      rule_id: ruleId,
      summary: {
        sent,
        succeeded,
        failed,
        loss_rate: Number((failed / sent).toFixed(1)),
        avg_latency_ms: avg,
        min_latency_ms: Math.max(5, avg - 8),
        max_latency_ms: avg + 17,
        quality: failed === 0 && avg < 60 ? 'excellent' : failed === 0 ? 'good' : 'fair'
      },
      backends,
      relay_paths: [
        {
          path: [1, 4],
          selected: true,
          success: true,
          latency_ms: Number((avg * 0.7).toFixed(1)),
          adaptive: { preferred: true, state: 'warm', latency_ms: Number((avg * 0.7).toFixed(1)) },
          hops: [
            { from: 'client', to_listener_id: 1, to_listener_name: 'relay-a', to_agent_name: '本机 Agent', latency_ms: 12.1, success: true },
            { from_listener_id: 1, from_listener_name: 'relay-a', from_agent_name: '本机 Agent', to_listener_id: 4, to_listener_name: 'relay-d', to_agent_name: 'edge-1', latency_ms: 15.4, success: true },
            { from_listener_id: 4, from_listener_name: 'relay-d', from_agent_name: 'edge-1', to: backendLabels[0], latency_ms: Number(Math.max(5, avg - 12).toFixed(1)), success: true }
          ]
        },
        {
          path: [2, 4],
          selected: false,
          success: failed === 0,
          latency_ms: failed === 0 ? Number((avg * 1.1).toFixed(1)) : 0,
          error: failed === 0 ? '' : 'relay dial timeout',
          adaptive: { preferred: false, state: failed === 0 ? 'recovering' : 'cold' },
          hops: [
            { from: 'client', to_listener_id: 2, to_listener_name: 'relay-b', to_agent_name: 'edge-1', latency_ms: failed === 0 ? 24.8 : 0, success: failed === 0, error: failed === 0 ? '' : 'timeout' },
            { from_listener_id: 2, from_listener_name: 'relay-b', from_agent_name: 'edge-1', to_listener_id: 4, to_listener_name: 'relay-d', to_agent_name: 'edge-1', latency_ms: failed === 0 ? 18.2 : 0, success: failed === 0, error: failed === 0 ? '' : 'timeout' },
            { from_listener_id: 4, from_listener_name: 'relay-d', from_agent_name: 'edge-1', to: backendLabels[1], latency_ms: failed === 0 ? Number(Math.max(5, avg - 8).toFixed(1)) : 0, success: failed === 0, error: failed === 0 ? '' : 'timeout' }
          ]
        }
      ],
      selected_relay_path: [1, 4],
      samples
    }
  }
}

function queueMockDiagnosticCompletion(agentId, taskRecord) {
  const tasks = ensureMockTaskMap(agentId)
  tasks[taskRecord.id] = {
    ...taskRecord,
    updated_at: new Date().toISOString()
  }
  window.setTimeout(() => {
    const current = tasks[taskRecord.id]
    if (!current) return
    tasks[taskRecord.id] = {
      ...current,
      state: 'completed',
      updated_at: new Date().toISOString(),
      result: taskRecord.result
    }
  }, 900)
}

export async function fetchAgentTask(agentId, taskId) {
  if (isDev) {
    await sleep(250)
    const tasks = ensureMockTaskMap(agentId)
    const task = tasks[String(taskId)]
    if (!task) throw new Error('task not found')
    return { ok: true, task }
  }
  const { data } = await api.get(`/agents/${encodeURIComponent(agentId)}/tasks/${encodeURIComponent(taskId)}`)
  return data
}

export { buildMockDiagnosticResult, queueMockDiagnosticCompletion }
