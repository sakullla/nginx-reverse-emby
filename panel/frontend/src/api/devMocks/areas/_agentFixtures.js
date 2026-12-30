// Mock agent fleet shared by every DEV mock area.
import { isEnglishLocale } from './_shared.js'
import { keepOnlyLocalAgent, makeAgentHealthy, readMockScenario } from './_scenarios.js'
import { defaultScaleFixtures } from '../../../../scripts/capture/scale.mjs'

const mockAgentRegions = [
  { prefix: 'hk', name: '香港', domain: 'hk.nodes.example.com' },
  { prefix: 'sg', name: '新加坡', domain: 'sg.nodes.example.com' },
  { prefix: 'jp', name: '日本', domain: 'jp.nodes.example.com' },
  { prefix: 'us-west', name: '美西', domain: 'usw.nodes.example.com' },
  { prefix: 'us-east', name: '美东', domain: 'use.nodes.example.com' },
  { prefix: 'eu', name: '欧洲', domain: 'eu.nodes.example.com' },
  { prefix: 'cn-bj', name: '北京', domain: 'bj.nodes.example.com' },
  { prefix: 'cn-sh', name: '上海', domain: 'sh.nodes.example.com' },
  { prefix: 'au', name: '澳大利亚', domain: 'au.nodes.example.com' },
  { prefix: 'in', name: '印度', domain: 'in.nodes.example.com' },
]

const mockAgents = [
  {
    id: 'local',
    name: isEnglishLocale() ? 'Local Agent' : '本机 Agent',
    agent_url: '',
    version: '1.0.0',
    platform: 'linux/amd64',
    runtime_package_version: '1.0.0',
    runtime_package_platform: 'linux',
    runtime_package_arch: 'amd64',
    capabilities: ['service_snapshot_v2', 'plugin_rpc_generation'],
    runtime_package_sha256: 'local-runtime-sha-1234567890',
    desired_package_sha256: 'local-runtime-sha-1234567890',
    package_sync_status: 'aligned',
    tags: ['local'],
    mode: 'local',
    status: 'online',
    is_local: true,
    outbound_proxy_url: '',
    last_seen_at: new Date().toISOString(),
    services_count: { web: 12, port: 3 },
    // revisions match + success → 所有规则显示"已生效"
    desired_revision: 5,
    current_revision: 5,
    last_apply_revision: 5,
    last_apply_status: 'success',
    last_apply_message: ''
  },
  {
    id: 'edge-1',
    name: '边缘节点-01',
    agent_url: 'http://edge-1.example.com:8080',
    version: '1.0.0',
    platform: 'linux/amd64',
    runtime_package_version: '1.0.0',
    runtime_package_platform: 'linux',
    runtime_package_arch: 'amd64',
    capabilities: ['service_snapshot_v2', 'plugin_rpc_generation', 'panel_download_relay_v1'],
    download_relay_listener_id: 1,
    version_lock_supported: true,
    desired_version: '',
    runtime_package_sha256: 'ac801e03'.repeat(8),
    desired_package_sha256: 'b607011f'.repeat(8),
    package_sync_status: 'pending',
    tags: ['edge', 'emby'],
    mode: 'master',
    status: 'online',
    is_local: false,
    outbound_proxy_url: 'socks://user:xxxxx@127.0.0.1:1080',
    traffic_stats_interval: '30s',
    last_seen_at: new Date().toISOString(),
    services_count: { web: 8, port: 2 },
    // desired > current → 所有规则显示"待同步"
    desired_revision: 3,
    current_revision: 2,
    last_apply_revision: 2,
    last_apply_status: null,
    last_apply_message: ''
  },
  {
    id: 'edge-2',
    name: '边缘节点-02',
    agent_url: 'http://edge-2.example.com:8080',
    version: '1.0.0',
    runtime_package_version: '1.0.0',
    runtime_package_platform: 'linux',
    runtime_package_arch: 'arm64',
    runtime_package_sha256: 'edge2-runtime-sha-1234567890',
    desired_package_sha256: 'edge2-runtime-sha-1234567890',
    package_sync_status: 'aligned',
    tags: ['edge'],
    mode: 'master',
    status: 'online',
    is_local: false,
    outbound_proxy_url: '',
    last_seen_at: new Date().toISOString(),
    services_count: { web: 5, port: 1 },
    // revisions match but apply failed → 所有规则显示"应用失败"
    desired_revision: 2,
    current_revision: 2,
    last_apply_revision: 2,
    last_apply_status: 'failed',
    last_apply_message: 'nginx: configuration file test failed'
  },
  ...Array.from({ length: 30 }, (_, i) => {
    const region = mockAgentRegions[i % mockAgentRegions.length]
    const n = Math.floor(i / mockAgentRegions.length) + 1
    const id = `${region.prefix}-${String(n).padStart(2, '0')}`
    const isMasterMode = i % 5 === 0
    const rev = i + 1
    const applyFailed = i % 11 === 3
    const isPending = i % 7 === 2
    return {
      id,
      name: `${region.name}-${String(n).padStart(2, '0')}`,
      agent_url: isMasterMode ? `http://${id}.${region.domain}:8080` : '',
      version: '1.0.0',
      runtime_package_version: '1.0.0',
      runtime_package_platform: i % 5 === 4 ? 'windows' : (i % 2 === 0 ? 'linux' : 'darwin'),
      runtime_package_arch: i % 3 === 0 ? 'arm64' : 'amd64',
      platform: `${i % 5 === 4 ? 'windows' : (i % 2 === 0 ? 'linux' : 'darwin')}/${i % 3 === 0 ? 'arm64' : 'amd64'}`,
      capabilities: i % 5 === 4 ? ['service_snapshot_v2'] : ['service_snapshot_v2', 'plugin_rpc_generation', 'panel_download_relay_v1'],
      runtime_package_sha256: `runtime-sha-${id}`,
      desired_package_sha256: i % 4 === 0 ? `desired-sha-${id}` : `runtime-sha-${id}`,
      package_sync_status: i % 4 === 0 ? 'pending' : 'aligned',
      tags: [region.prefix],
      mode: isMasterMode ? 'master' : 'pull',
      status: i % 6 === 5 ? 'offline' : 'online',
      is_local: false,
      outbound_proxy_url: '',
      // Offline nodes were last seen in the past (hours to days) so the UI shows a real "last online" time.
      last_seen_at: i % 6 === 5
        ? new Date(Date.now() - (i % 12 === 5 ? 3 * 3600 * 1000 : 2 * 86400 * 1000)).toISOString()
        : new Date().toISOString(),
      last_seen_ip: `10.0.${Math.floor(i / 10) + 1}.${(i % 10) + 10}`,
      services_count: { web: (i % 20) + 1, port: (i % 8) + 1 },
      desired_revision: rev,
      current_revision: isPending ? rev - 1 : rev,
      last_apply_revision: isPending ? rev - 1 : rev,
      last_apply_status: applyFailed ? 'failed' : 'success',
      last_apply_message: applyFailed ? 'nginx config test failed' : '',
      // Nodes without service_snapshot_v2 receive no new configuration.
      ...(i % 9 === 4 ? { version: '0.9.4', config_blocked: 'needs_upgrade' } : {})
    }
  })
]

// Scenario flags (panel_dev_mock_flags) reshape the fleet before anything
// derives from it; without flags the fixtures stay as declared above.
const mockScenario = readMockScenario()
// scale: replace the hand-written fleet with the deterministic scale fleet.
if (mockScenario.scale) mockAgents.splice(0, mockAgents.length, ...defaultScaleFixtures().agents)
if (mockScenario.singleNode) keepOnlyLocalAgent(mockAgents)
if (mockScenario.allHealthy) mockAgents.forEach(makeAgentHealthy)

mockAgents.forEach((agent, index) => {
  const rxBytes = 1024 * 1024 * (120 + index * 17)
  const txBytes = 1024 * 1024 * (48 + index * 9)
  const memoryPercent = (index * 5 + 42) % 92
  const diskPercent = (index * 3 + 35) % 88
  const memoryTotal = 16 * 1024 ** 3
  const diskTotal = 512 * 1024 ** 3
  agent.monitor = {
    id: agent.id,
    name: agent.name,
    status: agent.status,
    last_seen_at: agent.last_seen_at,
    last_seen_ip: agent.last_seen_ip,
    version: agent.version,
    platform: agent.runtime_package_platform,
    mode: agent.mode,
    tags: agent.tags,
    is_local: agent.is_local,
    metrics: {
      cpu_usage_percent: agent.status === 'offline' ? null : (index * 7 + 18) % 86,
      cpu_used_cores: agent.status === 'offline' ? null : Number((((index * 7 + 18) % 86) / 100 * 8).toFixed(2)),
      cpu_total_cores: agent.status === 'offline' ? null : 8,
      memory_usage_percent: agent.status === 'offline' ? null : memoryPercent,
      memory_used_bytes: agent.status === 'offline' ? null : Math.round(memoryTotal * memoryPercent / 100),
      memory_total_bytes: agent.status === 'offline' ? null : memoryTotal,
      disk_usage_percent: diskPercent,
      disk_used_bytes: Math.round(diskTotal * diskPercent / 100),
      disk_total_bytes: diskTotal,
      network: {
        rx_bytes: rxBytes,
        tx_bytes: txBytes,
        rx_bytes_per_second: agent.status === 'offline' ? null : 1024 * (index + 8),
        tx_bytes_per_second: agent.status === 'offline' ? null : 1024 * (index + 3),
        rate_available: agent.status !== 'offline',
        rate_unavailable_reason: agent.status === 'offline' ? 'offline' : ''
      }
    }
  }
})

export { mockAgentRegions, mockAgents }
