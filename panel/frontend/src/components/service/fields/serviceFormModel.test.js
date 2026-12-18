import { describe, expect, it } from 'vitest'
import {
  canUseRelayObfs,
  computeEditorCustomizations,
  countExpandedRelayPaths,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput,
  hasInvalidPolicyOverlay,
  parsePolicyOverlay
} from './serviceFormModel'
import { WIZARD_TEMPLATES, applyWizardTemplate, revertWizardTemplate } from '../composer/serviceTemplates'

describe('serviceFormModel', () => {
  it('round-trips web plugin_provider backend and preserves stored basic_auth usernames without passwords', () => {
    const view = {
      id: 1,
      kind: 'web',
      name: 'Plugin Media',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['plugin'],
      entry: { frontend_url: 'https://plugin.example.com', redirect_http_to_https: true, redirect_http_status: 308, http3_enabled: false },
      backends: [{ kind: 'plugin_provider', plugin_provider: { instance_id: 'inst-1', provider_id: 'prov-a' } }],
      load_balancing: { strategy: 'round_robin' },
      routing: { path_mode: 'direct' },
      options: {
        basic_auth: { enabled: true, realm: 'Private', users: [{ username: 'alice' }] },
        proxy_redirect: true,
        pass_proxy_headers: true
      }
    }

    const draft = draftFromServiceView(view)
    expect(draft.web_backend_mode).toBe('plugin_provider')
    expect(draft.plugin_provider).toEqual({ instance_id: 'inst-1', provider_id: 'prov-a' })
    expect(draft.basic_auth.users[0]).toEqual({ username: 'alice', password: '', existing: true })

    const input = draftToServiceInput(draft)
    expect(input.backends).toEqual([{ kind: 'plugin_provider', plugin_provider: { instance_id: 'inst-1', provider_id: 'prov-a' } }])
    expect(input.entry.redirect_http_status).toBe(308)
    expect(input.entry.http3_enabled).toBe(false)
    expect(input.options.basic_auth).toEqual({ enabled: true, realm: 'Private', users: [{ username: 'alice' }] })
  })

  it('drops PROXY Protocol and relay_obfs for UDP port services', () => {
    const draft = createEmptyDraft('port', { entryAgentId: 'local' })
    draft.protocol = 'udp'
    draft.listen_port = '51820'
    draft.port_backends = [{ host: '10.0.0.2', port: '51820' }]
    draft.proxy_protocol = { decode: true, send: true, trusted_peers_text: '10.0.0.0/8' }
    draft.path_mode = 'custom'
    draft.relay_layers = [[1]]
    draft.relay_obfs = true

    const input = draftToServiceInput(draft)
    expect(input.options.tuning).toBeUndefined()
    expect(input.routing.relay_obfs).toBeUndefined()
  })

  it('round-trips port tls_sni and proxy_entry_auth cleanly', () => {
    const sniView = {
      id: 2,
      kind: 'port',
      name: 'TLS Mux',
      entry_agent_id: 'local',
      enabled: true,
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 443, listen_mode: 'tls_sni', sni_hosts: ['a.example.com', '*.b.example.com'], sni_default: true },
      backends: [{ host: '127.0.0.1', port: 8443 }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'auto' },
      options: {}
    }
    const sniInput = draftToServiceInput(draftFromServiceView(sniView))
    expect(sniInput.entry.listen_mode).toBe('tls_sni')
    expect(sniInput.entry.sni_hosts).toEqual(['a.example.com', '*.b.example.com'])
    expect(sniInput.entry.sni_default).toBe(true)

    const proxyView = {
      id: 3,
      kind: 'port',
      name: 'Socks Entry',
      entry_agent_id: 'local',
      enabled: true,
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 1080, listen_mode: 'proxy', proxy_entry_auth: { enabled: true, username: 'ops' } },
      backends: [],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'direct' },
      options: {}
    }
    const proxyInput = draftToServiceInput(draftFromServiceView(proxyView))
    expect(proxyInput.entry.listen_mode).toBe('proxy')
    expect(proxyInput.backends).toEqual([])
    expect(proxyInput.entry.proxy_entry_auth).toEqual({ enabled: true, username: 'ops' })
  })

  it('counts expanded relay paths, parses policy overlay JSON, and reports zero customizations on pristine drafts', () => {
    expect(countExpandedRelayPaths([[1, 2], [3, 4, 5]])).toBe(6)
    expect(countExpandedRelayPaths([])).toBe(0)
    expect(parsePolicyOverlay('{"mode":"block"}')).toEqual({ ok: true, value: { mode: 'block' } })
    expect(parsePolicyOverlay('{bad json').ok).toBe(false)

    const webCustom = computeEditorCustomizations(createEmptyDraft('web'))
    expect(Object.values(webCustom).every((count) => count === 0)).toBe(true)

    const portCustom = computeEditorCustomizations(createEmptyDraft('port'))
    expect(Object.values(portCustom).every((count) => count === 0)).toBe(true)
  })

  it('validates policy overlay JSON only when policy_ref_id is present', () => {
    const draft = createEmptyDraft('web')
    draft.policy_ref_overlay_text = '{not-json'
    expect(hasInvalidPolicyOverlay(draft)).toBe(false)

    draft.policy_ref_id = 'policy:official.waf:default'
    expect(hasInvalidPolicyOverlay(draft)).toBe(true)

    draft.policy_ref_overlay_text = '{"mode":"block"}'
    expect(hasInvalidPolicyOverlay(draft)).toBe(false)

    draft.policy_ref_overlay_text = '   '
    expect(hasInvalidPolicyOverlay(draft)).toBe(false)
  })

  it('disables relay_obfs in auto and direct modes and keeps customizations aligned with ServiceInput', () => {
    const draft = createEmptyDraft('web', { entryAgentId: 'local' })
    draft.frontend_host = 'app.example.com'
    draft.web_backends = [{ url: 'http://127.0.0.1:8080' }]
    draft.path_mode = 'auto'
    draft.relay_obfs = true

    expect(canUseRelayObfs(draft)).toBe(false)
    expect(computeEditorCustomizations(draft).routingRelay).toBe(0)
    expect(draftToServiceInput(draft).routing.relay_obfs).toBeUndefined()

    draft.path_mode = 'direct'
    expect(canUseRelayObfs(draft)).toBe(false)
    expect(draftToServiceInput(draft).routing.relay_obfs).toBeUndefined()

    draft.path_mode = 'relay'
    expect(canUseRelayObfs(draft)).toBe(true)
    expect(computeEditorCustomizations(draft).routingRelay).toBe(2) // path_mode + relay_obfs
    expect(draftToServiceInput(draft).routing.relay_obfs).toBe(true)

    draft.path_mode = 'custom'
    draft.relay_layers = []
    expect(canUseRelayObfs(draft)).toBe(false)
    expect(draftToServiceInput(draft).routing.relay_obfs).toBeUndefined()

    draft.relay_layers = [[1]]
    expect(canUseRelayObfs(draft)).toBe(true)
    expect(draftToServiceInput(draft).routing.relay_obfs).toBe(true)
  })

  it('defaults pass_proxy_headers to false across createEmptyDraft and all web templates, serializes false explicitly, and only counts true as customized', () => {
    const pristine = createEmptyDraft('web', { entryAgentId: 'local' })
    expect(pristine.pass_proxy_headers).toBe(false)
    expect(computeEditorCustomizations(pristine).protocolPerf).toBe(0)

    const pristineInput = draftToServiceInput(pristine)
    expect(pristineInput.options.pass_proxy_headers).toBe(false)

    // Checking pass_proxy_headers marks protocolPerf customized and serializes true
    pristine.pass_proxy_headers = true
    expect(computeEditorCustomizations(pristine).protocolPerf).toBe(1)
    expect(draftToServiceInput(pristine).options.pass_proxy_headers).toBe(true)

    // draftFromServiceView preserves false/omitted as false and true as true
    expect(draftFromServiceView({ kind: 'web', options: {} }).pass_proxy_headers).toBe(false)
    expect(draftFromServiceView({ kind: 'web', options: { pass_proxy_headers: false } }).pass_proxy_headers).toBe(false)
    expect(draftFromServiceView({ kind: 'web', options: { pass_proxy_headers: true } }).pass_proxy_headers).toBe(true)

    // Every web wizard template (including Emby) keeps pass_proxy_headers unchecked by default
    const webTemplates = WIZARD_TEMPLATES.filter((tpl) => tpl.kind === 'web')
    expect(webTemplates.length).toBeGreaterThan(0)
    for (const tpl of webTemplates) {
      const draft = createEmptyDraft('web', { entryAgentId: 'local' })
      draft.pass_proxy_headers = true // ensure applyWizardTemplate resets it back to false
      applyWizardTemplate(draft, tpl.id)
      expect(draft.pass_proxy_headers, tpl.id).toBe(false)
      expect(draftToServiceInput(draft).options.pass_proxy_headers, tpl.id).toBe(false)
    }
  })

  it('applies a template without discarding typed input and undoes only untouched presets', () => {
    const draft = createEmptyDraft('web', { entryAgentId: 'local' })
    draft.name = 'Home media'
    draft.frontend_host = 'media.example.com'
    draft.web_backends = [{ url: 'http://10.0.0.5:8096' }]
    draft.basic_auth.enabled = true

    applyWizardTemplate(draft, 'webEmby')
    expect(draft.name).toBe('Home media')
    expect(draft.frontend_host).toBe('media.example.com')
    expect(draft.web_backends).toEqual([{ url: 'http://10.0.0.5:8096' }])
    expect(draft.basic_auth.enabled).toBe(true)
    expect(draft.entry_agent_id).toBe('local')
    expect(draft.rillight_acceleration).toBe(true)
    expect(draft.tags_text).toBe('media')

    // Another template: the previous presets the user kept are undone.
    applyWizardTemplate(draft, 'webNas', { previousTemplateId: 'webEmby' })
    expect(draft.rillight_acceleration).toBe(false)
    expect(draft.tags_text).toBe('nas')
    expect(draft.web_backends).toEqual([{ url: 'http://10.0.0.5:8096' }])

    // Changing a preset value keeps it when leaving the template.
    draft.tags_text = 'nas, family'
    revertWizardTemplate(draft, 'webNas')
    expect(draft.tags_text).toBe('nas, family')
    expect(draft.frontend_host).toBe('media.example.com')
  })

  it('fills only empty port fields from a template and keeps the range width for a typed start port', () => {
    const draft = createEmptyDraft('port', { entryAgentId: 'local' })
    draft.listen_port = '40000'
    applyWizardTemplate(draft, 'portRange')
    expect(draft.listen_port).toBe('40000')
    expect(draft.port_range_enabled).toBe(true)
    expect(draft.listen_port_end).toBe('40050')
    expect(draft.port_backends).toEqual([{ host: '127.0.0.1', port: '30000' }])

    draft.proxy_entry_auth.username = 'ops'
    applyWizardTemplate(draft, 'portProxy', { previousTemplateId: 'portRange' })
    expect(draft.listen_mode).toBe('proxy')
    expect(draft.port_range_enabled).toBe(false)
    expect(draft.proxy_entry_auth).toEqual({ enabled: true, username: 'ops', password: '' })
    expect(draft.listen_port).toBe('40000')
  })
})
