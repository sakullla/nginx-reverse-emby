// Same API response for search, list, inspection and detail journeys.
export function monitoredService({ threshold = false, issuance = null } = {}) {
  const sample = { service_id: 1, revision: 3, protocol: 'http', checked_at: '2026-12-21T07:15:00Z' }
  return {
    id: 1, kind: 'web', name: 'Mirror cluster', enabled: true, revision: 3, status: 'active',
    entry_agent_id: 'local', entry: { frontend_url: 'https://mirror.example.org' },
    certificate: { state: 'ready', certificate_id: 7, domain: 'mirror.example.org', not_after: '2099-04-20' },
    nodes: [{ agent_id: 'local', name: 'Local', roles: ['entry'], state: 'applied', online: true }],
    backends: [{ url: 'https://first.example.org' }, { url: 'https://second.example.org' }],
    path: { mode: 'direct' }, routing: { path_mode: 'direct' },
    options: { health_check: { interval_seconds: 10, timeout_seconds: 2, path: '/health' } },
    health: {
      agent_id: 'local', healthy: threshold ? 2 : 1, unhealthy: threshold ? 0 : 1,
      targets: [
        { ...sample, backend: 0, state: 'healthy', status_code: 200 },
        { ...sample, backend: 1, state: threshold ? 'healthy' : 'unhealthy', status_code: 503, reason: 'unexpected_status' }
      ]
    },
    checks: issuance ? [{ kind: 'certificate_issuance', status: 'failed', ...issuance }] : []
  }
}
