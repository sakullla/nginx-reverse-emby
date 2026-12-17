// Area: auth, system info, health and backup.
import { api, createDevUnauthorizedError, isDev, readDevMockFlags, sleep } from './_shared.js'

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
              package_version: 1,
              source_architecture: 'pure-go',
              exported_at: new Date().toISOString(),
              includes_certificates: true,
              counts: {
                agents: 2,
                http_rules: 4,
                l4_rules: 1,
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

export async function importBackup(file) {
  if (isDev) {
    await sleep(900)
    return {
      manifest: {
        package_version: 1,
        source_architecture: 'main-legacy',
        exported_at: new Date().toISOString(),
        includes_certificates: true,
        counts: {
          agents: 2,
          http_rules: 3,
          l4_rules: 1,
          relay_listeners: 1,
          certificates: 2,
          version_policies: 1
        }
      },
      summary: {
        imported: {
          agents: 1,
          http_rules: 2,
          l4_rules: 1,
          relay_listeners: 1,
          certificates: 1,
          version_policies: 1
        },
        skipped_conflict: {
          agents: 1,
          http_rules: 1,
          l4_rules: 0,
          relay_listeners: 0,
          certificates: 0,
          version_policies: 0
        },
        skipped_invalid: {
          agents: 0,
          http_rules: 0,
          l4_rules: 0,
          relay_listeners: 0,
          certificates: 0,
          version_policies: 0
        },
        skipped_missing_material: {
          agents: 0,
          http_rules: 0,
          l4_rules: 0,
          relay_listeners: 0,
          certificates: 1,
          version_policies: 0
        }
      },
      report: {
        imported: [
          { kind: 'agent', key: 'edge-1' },
          { kind: 'http_rule', key: 'https://media.example.com' }
        ],
        skipped_conflict: [
          { kind: 'agent', key: 'edge-2', reason: 'agent name already exists' }
        ],
        skipped_invalid: [],
        skipped_missing_material: [
          { kind: 'certificate', key: 'relay.example.com', reason: 'certificate material missing from backup' }
        ]
      },
      file_name: file?.name || 'mock-backup.tar.gz'
    }
  }
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await api.post('/system/backup/import', formData, {
    timeout: 0
  })
  return data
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
      counts: {
        agents: 3,
        http_rules: 12,
        l4_rules: 4,
        relay_listeners: 2,
        certificates: 5,
        version_policies: 1
      }
    }
  }
}
