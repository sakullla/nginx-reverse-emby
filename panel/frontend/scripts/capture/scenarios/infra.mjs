// Capture scenario: certificates, internal PKI, relay listeners and egress profiles.

export function createFixtureState() {
  return { migration: { enabled: false, phase: 'disabled', mode: 'compat', ready: 0, required: 0 } }
}

export function handleApi({ route, pathname, method, state, json }) {
  if (pathname === '/pki/control-migration') return json(route, { migration: state.migration })
  if (pathname === '/pki/control-migration/enable' && method === 'POST') {
    state.migration = {
      enabled: true, phase: 'verifying_links', mode: 'compat', ready: 2, required: 3,
      blockers: [{ agent_id: 'edge-1', kind: 'relay', code: 'relay_handshake_pending', resource: '21/quic', last_proof: '2026-10-01T08:00:00Z' }]
    }
    return json(route, { migration: state.migration })
  }
  if (pathname === '/pki/overview') {
    return json(route, {
      overview: {
        pki_domain_id: 'fixture-domain', security_revision: 18, identity_count: 3,
        certificate_count: 5, runtime_status: 'healthy'
      }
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
