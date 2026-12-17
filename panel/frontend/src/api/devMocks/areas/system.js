// Area: auth, system info, health and backup.
import { api, createDevUnauthorizedError, isDev, readDevMockFlags, sleep } from './_shared.js'
import { normalizeBackupCounts, normalizeBackupImportResult } from '../../serviceReferences.js'

export async function verifyToken(token) {
  if (isDev) {
    await sleep()
    const flags = readDevMockFlags()
    if (flags.force401OnVerify || token === 'expired-401') {
      throw createDevUnauthorizedError()
    }
    return token === 'admin'
  }
  const { data } = await api.get('/auth/verify', {
    headers: { 'X-Panel-Token': token }
  })
  return data.ok
}

export async function fetchSystemInfo() {
  if (isDev) {
    await sleep()
    const flags = readDevMockFlags()
    return {
      role: 'master',
      local_apply_runtime: 'go-agent',
      default_agent_id: 'local',
      local_agent_enabled: true,
      proxy_headers_globally_disabled: false,
      traffic_stats_enabled: flags.trafficStatsEnabled === false ? false : true,
      timezone: 'Asia/Shanghai'
    }
  }
  const { data } = await api.get('/info')
  return data
}

function parseDownloadFilename(contentDisposition, fallback = 'nre-backup.tar.gz') {
  const value = String(contentDisposition || '')
  const encodedMatch = value.match(/filename\*=UTF-8''([^;]+)/i)
  if (encodedMatch?.[1]) {
    try {
      return decodeURIComponent(encodedMatch[1])
    } catch {
      return fallback
    }
  }
  const plainMatch = value.match(/filename="?([^";]+)"?/i)
  return plainMatch?.[1] || fallback
}

export async function exportBackup() {
  if (isDev) {
    await sleep()
    return {
      filename: `nre-backup-${new Date().toISOString().replace(/[:.]/g, '-')}.tar.gz`,
      blob: new Blob(
        [
          JSON.stringify({
            manifest: {
              package_version: 2,
              source_architecture: 'pure-go',
              exported_at: new Date().toISOString(),
              includes_certificates: true,
              counts: {
                agents: 2,
                services: 5,
                relay_listeners: 1,
                certificates: 2,
                version_policies: 1
              }
            }
          })
        ],
        { type: 'application/gzip' }
      )
    }
  }
  const response = await api.get('/system/backup/export', {
    responseType: 'blob',
    timeout: 0
  })
  return {
    blob: response.data,
    filename: parseDownloadFilename(response.headers['content-disposition'])
  }
}

// A v1 (rule-era) package: its rules are converted to services, values the
// service model cannot express are listed as unconvertible, and the
// v1_no_access_services note explains that service groupings are lost.
function mockBackupImportResult(fileName) {
  const zero = { agents: 0, services: 0, relay_listeners: 0, certificates: 0, version_policies: 0 }
  return normalizeBackupImportResult({
    ok: true,
    manifest: {
      package_version: 1,
      source_architecture: 'main-legacy',
      exported_at: new Date().toISOString(),
      includes_certificates: true,
      counts: { agents: 2, services: 0, http_rules: 3, l4_rules: 1, relay_listeners: 1, certificates: 2, version_policies: 1 }
    },
    summary: {
      imported: { ...zero, agents: 1, services: 3, relay_listeners: 1, certificates: 1, version_policies: 1 },
      skipped_conflict: { ...zero, agents: 1, services: 1 },
      skipped_invalid: { ...zero },
      skipped_missing_material: { ...zero, certificates: 1 },
      converted: 3,
      unconvertible: 1
    },
    report: {
      imported: [
        { kind: 'agent', key: 'edge-1' },
        { kind: 'service', key: 'https://media.example.com' }
      ],
      skipped_conflict: [
        { kind: 'agent', key: 'edge-2', reason: 'agent name already exists' },
        { kind: 'service', key: 'https://exists.example.com', reason: 'frontend_url already exists' }
      ],
      skipped_invalid: [],
      skipped_missing_material: [
        { kind: 'certificate', key: 'relay.example.com', reason: 'certificate material missing from backup' }
      ],
      converted: [
        { source_kind: 'http_rule', source_key: 'https://media.example.com', source_agent_id: 'edge-1', source_id: 3, service_id: 3, service_kind: 'web', name: 'media.example.com', entry_agent_id: 'edge-1', path_mode: 'auto' },
        { source_kind: 'http_rule', source_key: 'https://files.example.com', source_agent_id: 'edge-1', source_id: 4, service_id: 4, service_kind: 'web', name: 'files.example.com', entry_agent_id: 'edge-1', path_mode: 'relay' },
        { source_kind: 'l4_rule', source_key: 'tcp/25565', source_agent_id: 'edge-1', source_id: 5, service_id: 5, service_kind: 'port', name: 'tcp-25565', entry_agent_id: 'edge-1', path_mode: 'auto' }
      ],
      unconvertible: [
        { source_kind: 'l4_rule', source_key: 'tcp/25565', service_id: 5, field: 'proxy_egress_mode', value: '"socks"', reason: 'kept in options.legacy_unmapped', preserved: true }
      ],
      notes: [
        { code: 'v1_no_access_services', message: 'v1 backups carry no access service grouping; merged services and service-managed relay listeners are not restored' }
      ]
    },
    file_name: fileName || 'mock-backup.tar.gz'
  })
}

export async function importBackup(file) {
  if (isDev) {
    await sleep(900)
    return mockBackupImportResult(file?.name)
  }
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await api.post('/system/backup/import', formData, {
    timeout: 0
  })
  return normalizeBackupImportResult(data)
}

export async function checkHealth() {
  if (isDev) return { ok: true }
  const { data } = await api.get('/health')
  return data
}

export async function exportBackupSelective(include) {
  if (isDev) {
    await sleep()
    return exportBackup()
  }
}

export async function importBackupPreview(file) {
  if (isDev) {
    await sleep(600)
    return importBackup(file)
  }
}

export async function fetchBackupResourceCounts() {
  if (isDev) {
    await sleep(200)
    return {
      ok: true,
      counts: normalizeBackupCounts({
        agents: 3,
        services: 16,
        relay_listeners: 2,
        certificates: 5,
        version_policies: 1
      })
    }
  }
}
