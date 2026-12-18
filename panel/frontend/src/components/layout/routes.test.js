import { describe, expect, it, vi } from 'vitest'

vi.mock('../../api', () => ({ verifyToken: vi.fn(async () => true) }))
vi.mock('../../api/setup', () => ({ fetchSetupStatus: vi.fn(async () => ({ ok: true })) }))

const { default: router } = await import('../../router/index.js')

function recordFor(path) {
  return router.getRoutes().find((record) => record.path === path)
}

describe('service-center route table', () => {
  it('resolves the service list, creation wizard and numeric service details', () => {
    expect(router.resolve('/services').name).toBe('services')
    expect(router.resolve('/services/new').name).toBe('service-create')
    const detail = router.resolve('/services/42')
    expect(detail.name).toBe('service-detail')
    expect(detail.params.id).toBe('42')
    expect(router.resolve('/services/not-a-number').name).toBeUndefined()
  })

  it.each([
    ['/rules', 'web'],
    ['/l4', 'port'],
  ])('redirects the %s bookmark to /services?kind=%s keeping other query params', (path, kind) => {
    const { redirect } = recordFor(path)
    expect(redirect({ query: {} })).toEqual({ path: '/services', query: { kind } })
    expect(redirect({ query: { q: 'emby' } })).toEqual({ path: '/services', query: { q: 'emby', kind } })
  })

  it.each([
    ['/resource-groups', 'plugins'],
    ['/access', 'dashboard'],
    ['/access/users', 'dashboard'],
    ['/access/resource-groups', 'dashboard'],
  ])('keeps the legacy %s bookmark redirect to %s', (path, name) => {
    expect(recordFor(path).redirect).toEqual({ name })
    expect(router.resolve(path).name).toBeUndefined()
  })

  it('routes the advanced destinations used by the navigation', () => {
    for (const [path, name] of [
      ['/relay-listeners', 'relay-listeners'],
      ['/egress-profiles', 'egress-profiles'],
      ['/pki', 'pki'],
      ['/certs', 'certs'],
      ['/logs', 'logs'],
      ['/notifications', 'notifications'],
      ['/plugins/marketplace', 'plugin-marketplace'],
      ['/plugins/repositories', 'plugin-repositories'],
      ['/design-system', 'design-system'],
    ]) {
      expect(router.resolve(path).name, path).toBe(name)
    }
  })
})
