// Capture scenario: certificates, internal PKI, relay listeners and egress profiles.

function buildFixtureCertificates() {
  return [
    {
      id: 1,
      agent_id: 'local',
      domain: 'emby.example.com',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'acme',
      issuer_mode: 'master_cf_dns',
      enabled: true,
      status: 'active',
      issued_at: '2026-10-01T08:00:00Z',
      not_after: '2027-06-01T00:00:00Z',
      tags: ['media', 'https'],
      used_by_services: [
        { id: 12, name: 'Emby 家庭影院', kind: 'web', entry_agent_id: 'local' }
      ]
    },
    {
      id: 2,
      agent_id: 'edge-hk',
      domain: 'hk-app.example.com',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'acme',
      issuer_mode: 'local_http01',
      enabled: true,
      status: 'error',
      last_error: 'ACME DNS challenge failed',
      next_retry_at: '2026-12-17T10:30:00Z',
      retry_count: 2,
      tags: ['edge'],
      used_by_services: [
        { id: 14, name: '香港边缘站点', kind: 'web', entry_agent_id: 'edge-hk' }
      ]
    },
    {
      id: 3,
      agent_id: 'local',
      domain: 'staging.example.com',
      scope: 'domain',
      usage: 'https',
      certificate_type: 'uploaded',
      enabled: true,
      status: 'active',
      issued_at: '2026-11-15T06:00:00Z',
      not_after: '2027-11-15T06:00:00Z',
      tags: ['staging'],
      used_by_services: []
    }
  ]
}

function buildFixtureListeners() {
  return [
    {
      id: 2,
      agent_id: 'edge-hk',
      name: 'edge-hk-auto-40002',
      enabled: true,
      listen_host: '0.0.0.0',
      bind_hosts: ['0.0.0.0'],
      listen_port: 40002,
      public_host: 'hk-relay.example.com',
      public_port: 40002,
      transport_mode: 'quic',
      allow_transport_fallback: true,
      obfs_mode: 'off',
      tls_mode: 'pin_and_ca',
      certificate_id: 11,
      managed_by_service_id: 12,
      revision: 4,
      tags: ['auto', 'hk']
    },
    {
      id: 1,
      agent_id: 'local',
      name: 'local-relay-quic',
      enabled: true,
      listen_host: '0.0.0.0',
      bind_hosts: ['0.0.0.0'],
      listen_port: 40001,
      public_host: 'entry.example.com',
      public_port: 40001,
      transport_mode: 'tls_tcp',
      obfs_mode: 'early_window_v2',
      tls_mode: 'pin_and_ca',
      certificate_id: 10,
      revision: 4,
      tags: ['edge', 'primary']
    }
  ]
}

function buildFixtureEgressProfiles() {
  return [
    {
      id: 1,
      name: '日本 SOCKS5 出口',
      type: 'socks',
      proxy_url: 'socks5://jp-exit.internal:1080',
      enabled: true,
      revision: 3,
      description: '东京机房出站代理，用于跨区域媒体回源'
    },
    {
      id: 2,
      name: '香港直连备份',
      type: 'direct',
      proxy_url: '',
      enabled: false,
      revision: 1,
      description: '备用直连出口配置'
    }
  ]
}

export function createFixtureState() {
  return {
    migration: { enabled: false, phase: 'disabled', mode: 'compat', ready: 0, required: 0 },
    certificates: buildFixtureCertificates(),
    listeners: buildFixtureListeners(),
    egressProfiles: buildFixtureEgressProfiles()
  }
}

export function handleApi({ route, url, pathname, method, state, json }) {
  if (pathname === '/certificates' && method === 'GET') {
    const agentId = (url.searchParams.get('agent_id') || '').trim()
    const items = agentId
      ? state.certificates.filter((cert) => cert.agent_id === agentId)
      : state.certificates
    return json(route, { certificates: items, total: items.length, page: 1, page_size: 20 })
  }
  const agentCertsMatch = pathname.match(/^\/agents\/([^/]+)\/certificates$/)
  if (agentCertsMatch && method === 'GET') {
    const agentId = decodeURIComponent(agentCertsMatch[1])
    return json(route, { certificates: state.certificates.filter((cert) => cert.agent_id === agentId) })
  }
  if (pathname === '/relay-listeners' && method === 'GET') {
    const agentId = (url.searchParams.get('agent_id') || '').trim()
    const items = agentId
      ? state.listeners.filter((item) => item.agent_id === agentId)
      : state.listeners
    return json(route, { listeners: items, total: items.length, page: 1, page_size: 20 })
  }
  const agentRelaysMatch = pathname.match(/^\/agents\/([^/]+)\/relay-listeners$/)
  if (agentRelaysMatch && method === 'GET') {
    const agentId = decodeURIComponent(agentRelaysMatch[1])
    return json(route, { listeners: state.listeners.filter((item) => item.agent_id === agentId) })
  }
  if (pathname === '/egress-profiles' && method === 'GET') {
    return json(route, { profiles: state.egressProfiles })
  }
  if (pathname === '/pki/control-migration') return json(route, { migration: state.migration })
  if (pathname === '/pki/control-migration/enable' && method === 'POST') {
    state.migration = {
      enabled: true, phase: 'verifying_links', mode: 'compat', ready: 2, required: 3,
      blockers: [{ agent_id: 'edge-hk', kind: 'relay', code: 'relay_handshake_pending', resource: '21/quic', last_proof: '2026-10-01T08:00:00Z' }]
    }
    return json(route, { migration: state.migration })
  }
  if (pathname === '/pki/overview') {
    return json(route, {
      overview: {
        pki_domain_id: 'fixture-domain',
        pki_epoch: 4,
        security_revision: 18,
        upgrade_state: 'tunnel_mtls_only',
        identity_count: 2,
        certificate_count: 2,
        runtime_status: 'healthy'
      }
    })
  }
  if (pathname === '/pki/authorities') {
    return json(route, {
      authorities: [
        { id: 'ca-2', generation: 2, status: 'active', fingerprint_sha256: 'a8d9e1f2c3b4a5d6e7f8091a2b3c4d5e', not_after: '2036-01-01T00:00:00Z' },
        { id: 'ca-1', generation: 1, status: 'retired', fingerprint_sha256: '11223344556677889900aabbccddeeff', not_after: '2031-01-01T00:00:00Z' }
      ]
    })
  }
  if (pathname === '/pki/identities') {
    return json(route, {
      identities: [
        { id: 'id-local', kind: 'agent', agent_id: 'local', state: 'active', current_certificate_id: 'pki-cert-1', rotation_phase: 'idle' },
        { id: 'id-hk', kind: 'agent', agent_id: 'edge-hk', state: 'active', current_certificate_id: 'pki-cert-2', rotation_phase: 'renewing' }
      ]
    })
  }
  if (pathname === '/pki/certificates') {
    return json(route, {
      certificates: [
        { id: 'pki-cert-1', identity_id: 'id-local', purpose: 'client_auth', ca_generation: 2, serial_hex: '01ab', public_key_fingerprint_sha256: 'ff112233', status: 'active', not_before: '2026-08-01T00:00:00Z', not_after: '2027-02-01T00:00:00Z', next_action: 'renew at one-third lifetime' },
        { id: 'pki-cert-2', identity_id: 'id-hk', purpose: 'both', ca_generation: 2, serial_hex: '01ac', public_key_fingerprint_sha256: 'ee445566', status: 'active', not_before: '2026-08-01T00:00:00Z', not_after: '2027-02-01T00:00:00Z', next_action: 'renew at one-third lifetime' }
      ]
    })
  }
  if (pathname === '/pki/alerts') {
    return json(route, {
      alerts: [
        { id: 'alert-1', level: 'warning', kind: 'renewal_due', object_type: 'identity', object_id: 'id-hk', reason: 'certificate nearing one-third lifetime', last_seen: '2026-12-16T08:00:00Z' }
      ]
    })
  }
  if (pathname === '/pki/events') {
    return json(route, {
      events: [
        { id: 'ev-1', type: 'rotate', object_type: 'identity', object_id: 'id-hk', result: 'success', source: 'scheduler', occurred_at: '2026-12-16T07:30:00Z', reason: 'scheduled renew' },
        { id: 'ev-2', type: 'enrollment', object_type: 'identity', object_id: 'id-local', result: 'success', source: 'control-plane', occurred_at: '2026-12-15T12:00:00Z', reason: 'auto enrollment' }
      ]
    })
  }
  if (pathname.startsWith('/pki/')) return json(route, {})
  return undefined
}

export const steps = [
  {
    name: 'certs',
    order: 600,
    async run({ page, L, capture, open, chooseLocalAgent, closeDialog }) {
      await open('/certs', L('公网证书', 'Public Certificates'))
      await capture('certs')
      await chooseLocalAgent()
      await page.getByRole('button', { name: L('新建证书', 'New Certificate') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('certs-create')
      await closeDialog()
    }
  },
  {
    name: 'pki',
    order: 610,
    async run({ page, L, capture, open }) {
      await open('/pki', L('内部 PKI', 'Internal PKI'))
      const enableMigration = page.getByRole('button', { name: L('启用自动迁移', 'Enable Auto Migration') })
      await enableMigration.waitFor()
      await capture('pki')
      await enableMigration.click()
      await page.getByText(L('正在验证链路', 'Verifying Links'), { exact: true }).waitFor()
      await capture('pki-automatic-migration')
    }
  },
  {
    name: 'relays',
    order: 620,
    async run({ page, L, capture, open, chooseLocalAgent, closeDialog }) {
      await open('/relay-listeners', L('Relay 监听器', 'Relay Listeners'))
      await capture('relays')
      await chooseLocalAgent()
      await page.getByRole('button', { name: L('新建监听器', 'New Listener') }).click()
      await page.getByRole('dialog').waitFor()
      await capture('relays-create')
      await page.getByText(L('监听证书来源', 'Listener Certificate Source'), { exact: true }).scrollIntoViewIfNeeded()
      await capture('relays-transport')
      await closeDialog()
    }
  },
  {
    name: 'egress',
    order: 630,
    async run({ L, capture, open }) {
      await open('/egress-profiles', L('出口', 'Egress'))
      await capture('egress')
    }
  }
]
