import { describe, expect, it } from 'vitest'
import {
  ADVANCED_GROUP_KEYS,
  advancedGroupForField,
  advancedGroupsForKind,
  canUseRelayObfs,
  cloneDraftFromServiceView,
  cloneFrontendHost,
  computeAdvancedGroupCustomizations,
  countExpandedRelayPaths,
  createEmptyDraft,
  draftFromServiceView,
  draftToServiceInput,
  hasInvalidPolicyOverlay,
  hasLegacyRoutingConfig,
  incrementClonePort,
  isLocalAddress,
  isLoopbackHost,
  msToSecondsText,
  parsePolicyOverlay,
  secondsTextToMs
} from './serviceFormModel'
import {
  EMPTY_STARTER_CARDS,
  PORT_QUICK_PRESETS,
  WIZARD_TEMPLATES,
  applyPortQuickPreset,
  applyWizardTemplate,
  getWebScenePresets,
  revertWizardTemplate
} from '../composer/serviceTemplates'

describe('serviceFormModel', () => {
  it('distinguishes loopback and private targets from DNS names with numeric prefixes', () => {
    for (const host of ['127.0.0.1', 'LOCALHOST.', '[::1]', '::1']) {
      expect(isLoopbackHost(host)).toBe(true)
      expect(isLocalAddress(host)).toBe(true)
    }
    for (const host of ['10.1.0.5', '192.168.1.1', '172.31.2.8', '[fc00::1]', 'fe80::52']) {
      expect(isLoopbackHost(host)).toBe(false)
      expect(isLocalAddress(host)).toBe(true)
    }
    for (const host of ['10.example.com', '127.0.example.com', '172.32.1.5', '2001:db8::1']) {
      expect(isLocalAddress(host)).toBe(false)
    }
  })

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

    const webCustom = computeAdvancedGroupCustomizations(createEmptyDraft('web'))
    expect(Object.values(webCustom).every((count) => count === 0)).toBe(true)

    const portCustom = computeAdvancedGroupCustomizations(createEmptyDraft('port'))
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
    expect(computeAdvancedGroupCustomizations(draft).routingRelay).toBe(0)
    expect(draftToServiceInput(draft).routing.relay_obfs).toBeUndefined()

    draft.path_mode = 'direct'
    expect(canUseRelayObfs(draft)).toBe(false)
    expect(draftToServiceInput(draft).routing.relay_obfs).toBeUndefined()

    draft.path_mode = 'relay'
    expect(canUseRelayObfs(draft)).toBe(true)
    expect(computeAdvancedGroupCustomizations(draft).routingRelay).toBe(2) // path_mode + relay_obfs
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
    expect(computeAdvancedGroupCustomizations(pristine).backendConnection).toBe(0)

    const pristineInput = draftToServiceInput(pristine)
    expect(pristineInput.options.pass_proxy_headers).toBe(false)

    // Checking pass_proxy_headers marks 后端连接 customized and serializes true
    pristine.pass_proxy_headers = true
    expect(computeAdvancedGroupCustomizations(pristine).backendConnection).toBe(1)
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
    expect(draft.port_backends).toEqual([{ host: '', port: '30000' }])

    draft.proxy_entry_auth.username = 'ops'
    applyWizardTemplate(draft, 'portProxy', { previousTemplateId: 'portRange' })
    expect(draft.listen_mode).toBe('proxy')
    expect(draft.port_range_enabled).toBe(false)
    expect(draft.proxy_entry_auth).toEqual({ enabled: true, username: 'ops', password: '' })
    expect(draft.listen_port).toBe('40000')
  })

  it('defaults new drafts to direct routing and preserves legacy routing config only until switched', () => {
    const emptyWeb = createEmptyDraft('web', { entryAgentId: 'edge-1' })
    expect(emptyWeb.path_mode).toBe('direct')
    expect(emptyWeb.legacy_routing_preserved).toBe(false)
    expect(draftToServiceInput(emptyWeb).routing).toEqual({ path_mode: 'direct' })

    const legacyCrossNode = {
      id: 77,
      kind: 'web',
      name: 'Legacy Cross',
      entry_agent_id: 'edge-1',
      service_agent_id: 'home-1',
      enabled: true,
      entry: { frontend_url: 'https://legacy.example.com' },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      routing: { path_mode: 'relay', relay_listen_port: 40001, relay_public_host: 'relay.example.com', relay_obfs: true }
    }
    expect(hasLegacyRoutingConfig(legacyCrossNode)).toBe(true)
    const editDraft = draftFromServiceView(legacyCrossNode)
    expect(editDraft.legacy_routing_preserved).toBe(true)
    const untouchedInput = draftToServiceInput(editDraft)
    expect(untouchedInput.service_agent_id).toBe('home-1')
    expect(untouchedInput.routing).toEqual({
      path_mode: 'relay',
      relay_listen_port: 40001,
      relay_public_host: 'relay.example.com',
      relay_obfs: true
    })

    // Switching to direct strips legacy routing fields cleanly
    editDraft.legacy_routing_preserved = false
    editDraft.path_mode = 'direct'
    editDraft.service_agent_id = ''
    editDraft.relay_listen_port = ''
    editDraft.relay_public_host = ''
    const switchedInput = draftToServiceInput(editDraft)
    expect(switchedInput.service_agent_id).toBeUndefined()
    expect(switchedInput.routing).toEqual({ path_mode: 'direct' })
  })

  it('increments clone ports by +1 except 80, 443 and 65535', () => {
    expect(incrementClonePort(27382)).toBe(27383)
    expect(incrementClonePort('8080')).toBe(8081)
    expect(incrementClonePort(80)).toBe(80)
    expect(incrementClonePort(443)).toBe(443)
    expect(incrementClonePort(65535)).toBe(65535)
    expect(incrementClonePort(0)).toBeNull()

    expect(cloneFrontendHost('192.168.0.109:27382')).toEqual({
      host: '192.168.0.109:27383',
      portIncremented: true,
      originalPort: 27382,
      nextPort: 27383,
      portStart: 14,
      portEnd: 19
    })
    expect(cloneFrontendHost('sntp.nosla.953699.xyz:443')).toMatchObject({
      host: 'sntp.nosla.953699.xyz:443',
      portIncremented: false
    })
    expect(cloneFrontendHost('example.com:80')).toMatchObject({
      host: 'example.com:80',
      portIncremented: false
    })
    expect(cloneFrontendHost('emby.example.com')).toMatchObject({
      host: 'emby.example.com',
      portIncremented: false
    })
    expect(cloneFrontendHost('[2001:db8::1]:27382/app')).toMatchObject({
      host: '[2001:db8::1]:27383/app',
      portIncremented: true,
      originalPort: 27382,
      nextPort: 27383
    })
  })

  it('clones web and port services by preserving access addresses, incrementing non-80/443 ports, and handling default vs custom names', () => {
    const webView = {
      id: 11,
      kind: 'web',
      name: 'Emby Media',
      entry_agent_id: 'edge-1',
      service_agent_id: 'local',
      enabled: false,
      tags: ['media', 'hd'],
      entry: { frontend_url: 'https://emby.example.com', redirect_http_to_https: true, redirect_http_status: 308, http3_enabled: true },
      backends: [{ url: 'http://127.0.0.1:8096' }],
      load_balancing: { strategy: 'round_robin' },
      routing: { path_mode: 'relay', relay_layers: [[1]], relay_obfs: true, relay_listen_port: 40001 },
      options: {
        rillight_acceleration: true,
        basic_auth: { enabled: true, realm: 'Private', users: [{ username: 'alice' }] },
        legacy_unmapped: { stale: true }
      },
      policy_ref: { id: 'policy:official.waf:default', overlay: { mode: 'block' } },
      egress_profile_id: 5,
      access_log_enabled: false
    }

    const webClone = cloneDraftFromServiceView(webView, { copySuffix: '（副本）' })
    expect(webClone.name).toBe('Emby Media（副本）')
    expect(webClone.enabled).toBe(true)
    expect(webClone.frontend_protocol).toBe('https://')
    expect(webClone.frontend_host).toBe('emby.example.com')
    expect(webClone._clone_meta.portIncremented).toBe(false)
    expect(webClone.redirect_http_to_https).toBe(true)
    expect(webClone.redirect_http_status).toBe(308)
    expect(webClone.http3_mode).toBe('on')
    expect(webClone.web_backends).toEqual([{ url: 'http://127.0.0.1:8096' }])
    expect(webClone.entry_agent_id).toBe('edge-1')
    expect(webClone.service_agent_id).toBe('')
    expect(webClone.path_mode).toBe('custom')
    expect(webClone.relay_layers).toEqual([[1]])
    expect(webClone.relay_listen_port).toBe('')
    expect(webClone.relay_obfs).toBe(true)
    expect(webClone.legacy_routing_preserved).toBe(false)
    expect(webClone.rillight_acceleration).toBe(true)
    expect(webClone.policy_ref_id).toBe('policy:official.waf:default')
    expect(webClone._original_policy_ref).toBeNull()
    expect(webClone.legacy_unmapped).toBeNull()
    expect(webClone.basic_auth.users).toEqual([{ username: 'alice', password: '', existing: false }])

    // Does not double-append copy suffix
    const doubleClone = cloneDraftFromServiceView({ ...webView, name: 'Emby Media（副本）' }, { copySuffix: '（副本）' })
    expect(doubleClone.name).toBe('Emby Media（副本）')

    // Web with non-80/443 port and address-derived name: increments port and clears name
    const ipPortWebClone = cloneDraftFromServiceView({
      ...webView,
      name: 'http://192.168.0.109:27382',
      entry: { frontend_url: 'http://192.168.0.109:27382' },
      routing: { path_mode: 'auto' }
    })
    expect(ipPortWebClone.frontend_protocol).toBe('http://')
    expect(ipPortWebClone.frontend_host).toBe('192.168.0.109:27383')
    expect(ipPortWebClone.name).toBe('')
    expect(ipPortWebClone.path_mode).toBe('direct')
    expect(ipPortWebClone._clone_meta).toMatchObject({ portIncremented: true, originalPort: 27382, nextPort: 27383 })

    // Web with :443 port keeps :443 unchanged
    const https443Clone = cloneDraftFromServiceView({
      ...webView,
      name: 'sntp.nosla.953699.xyz:443',
      entry: { frontend_url: 'https://sntp.nosla.953699.xyz:443' }
    })
    expect(https443Clone.frontend_host).toBe('sntp.nosla.953699.xyz:443')
    expect(https443Clone.name).toBe('')
    expect(https443Clone._clone_meta.portIncremented).toBe(false)

    // Single TCP port: increments port +1 and clears default name
    const singlePortClone = cloneDraftFromServiceView({
      id: 21,
      kind: 'port',
      name: 'TCP 27382',
      entry_agent_id: 'local',
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 27382, listen_mode: 'tcp' },
      backends: [{ host: '10.0.0.8', port: 27382 }],
      routing: { path_mode: 'direct' }
    })
    expect(singlePortClone.listen_port).toBe('27383')
    expect(singlePortClone.name).toBe('')
    expect(singlePortClone._clone_meta.portIncremented).toBe(true)

    // Single port 80 / 443 / 65535 and port range keep original port
    for (const keptPort of [80, 443, 65535]) {
      const keptClone = cloneDraftFromServiceView({
        kind: 'port',
        entry_agent_id: 'local',
        entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: keptPort, listen_mode: 'tcp' },
        backends: [{ host: '10.0.0.8', port: keptPort }]
      })
      expect(keptClone.listen_port).toBe(String(keptPort))
      expect(keptClone._clone_meta.portIncremented).toBe(false)
    }
    const rangeClone = cloneDraftFromServiceView({
      kind: 'port',
      entry_agent_id: 'local',
      entry: { protocol: 'tcp', listen_host: '0.0.0.0', listen_port: 30000, listen_port_end: 30050, listen_mode: 'tcp' },
      backends: [{ host: '10.0.0.8', port: 30000 }]
    })
    expect(rangeClone.listen_port).toBe('30000')
    expect(rangeClone.listen_port_end).toBe('30050')
    expect(rangeClone._clone_meta.portIncremented).toBe(false)

    // TLS SNI service preserves listen_port, sni_hosts and sni_default
    const portView = {
      id: 22,
      kind: 'port',
      name: 'TLS Mux',
      entry_agent_id: 'local',
      enabled: true,
      tags: ['sni'],
      entry: {
        protocol: 'tcp',
        listen_host: '0.0.0.0',
        listen_port: 443,
        listen_port_end: 0,
        listen_mode: 'tls_sni',
        sni_hosts: ['stream.example.com'],
        sni_default: true
      },
      backends: [{ host: '10.0.0.8', port: 8443 }],
      load_balancing: { strategy: 'adaptive' },
      routing: { path_mode: 'direct' },
      options: { tuning: { proxy_protocol: { decode: true, send: false } } }
    }

    const portClone = cloneDraftFromServiceView(portView)
    expect(portClone.name).toBe('TLS Mux (Copy)')
    expect(portClone.listen_port).toBe('443')
    expect(portClone.listen_port_end).toBe('')
    expect(portClone.sni_hosts_text).toBe('stream.example.com')
    expect(portClone.sni_default).toBe(true)
    expect(portClone.listen_mode).toBe('tls_sni')
    expect(portClone.port_backends).toEqual([{ host: '10.0.0.8', port: '8443' }])
    expect(portClone.proxy_protocol.decode).toBe(true)
  })

  it('counts changes per intent group (7 web groups, 5 port groups) and maps field errors to the group that holds them', () => {
    expect(advancedGroupsForKind('web')).toEqual([...ADVANCED_GROUP_KEYS])
    expect(advancedGroupsForKind('port')).toEqual(['accessSecurity', 'backendConnection', 'routingRelay', 'protocol', 'loggingMeta'])
    const emptyWeb = computeAdvancedGroupCustomizations(createEmptyDraft('web'))
    const emptyPort = computeAdvancedGroupCustomizations(createEmptyDraft('port'))
    expect(Object.keys(emptyWeb)).toEqual([...ADVANCED_GROUP_KEYS])
    expect(Object.values(emptyWeb).every((n) => n === 0)).toBe(true)
    expect(Object.values(emptyPort).every((n) => n === 0)).toBe(true)

    const web = createEmptyDraft('web', { entryAgentId: 'edge-1' })
    web.basic_auth.enabled = true
    web.policy_ref_id = 'policy:official.waf:default'
    web.cors.enabled = true
    web.rillight_acceleration = true
    web.http3_mode = 'on'
    web.upstream_tls.insecure_skip_verify = true
    web.timeouts.dial_ms = '3000'
    web.load_balancing_strategy = 'round_robin'
    web.service_agent_id = 'local'
    web.path_mode = 'relay'
    web.tags_text = 'media'
    // Backend source and extra backends live in the required block and are not counted.
    web.web_backends = [{ url: 'http://a' }, { url: 'http://b' }]
    expect(computeAdvancedGroupCustomizations(web)).toEqual({
      accessSecurity: 2,
      headersCors: 1,
      backendConnection: 3,
      media: 1,
      routingRelay: 2,
      protocol: 1,
      loggingMeta: 1
    })

    const port = createEmptyDraft('port', { entryAgentId: 'local' })
    port.policy_ref_id = 'policy:official.ip-policy:l4-lan-only'
    port.listen_host = '127.0.0.1'
    port.proxy_protocol.decode = true
    port.egress_profile_id = '3'
    port.access_log_mode = 'on'
    port.load_balancing_strategy = 'round_robin'
    expect(computeAdvancedGroupCustomizations(port)).toMatchObject({
      accessSecurity: 1,
      headersCors: 0,
      backendConnection: 1,
      media: 0,
      routingRelay: 1,
      protocol: 2,
      loggingMeta: 1
    })

    // Settings that used to be visible in the required block: a redirect that
    // is off or answers 308 differs from the default. Neither applies to http://.
    const redirect = createEmptyDraft('web')
    redirect.redirect_http_status = 308
    expect(computeAdvancedGroupCustomizations(redirect).protocol).toBe(1)
    redirect.redirect_http_to_https = false
    expect(computeAdvancedGroupCustomizations(redirect).protocol).toBe(1)
    redirect.http3_mode = 'off'
    expect(computeAdvancedGroupCustomizations(redirect).protocol).toBe(2)
    redirect.frontend_protocol = 'http://'
    expect(computeAdvancedGroupCustomizations(redirect).protocol).toBe(0)

    // Stored accounts are kept while the password is switched off.
    const accounts = draftFromServiceView({ kind: 'web', options: { basic_auth: { enabled: false, users: [{ username: 'ops' }] } } })
    expect(computeAdvancedGroupCustomizations(accounts).accessSecurity).toBe(1)

    // UDP drops PROXY protocol from the 协议 count
    port.protocol = 'udp'
    expect(computeAdvancedGroupCustomizations(port).protocol).toBe(1)

    expect(advancedGroupForField('entry.frontend_url', 'web')).toBe('core')
    expect(advancedGroupForField('backends', 'web')).toBe('core')
    expect(advancedGroupForField('options.basic_auth.users[0]', 'web')).toBe('accessSecurity')
    expect(advancedGroupForField('policy_ref.overlay', 'port')).toBe('accessSecurity')
    expect(advancedGroupForField('options.cors.allow_origins', 'web')).toBe('headersCors')
    expect(advancedGroupForField('options.timeouts.dial_ms', 'web')).toBe('backendConnection')
    expect(advancedGroupForField('options.upstream_tls.server_name', 'web')).toBe('backendConnection')
    expect(advancedGroupForField('load_balancing.strategy', 'port')).toBe('backendConnection')
    expect(advancedGroupForField('options.rillight_acceleration', 'web')).toBe('media')
    expect(advancedGroupForField('entry.http3_enabled', 'web')).toBe('protocol')
    expect(advancedGroupForField('entry.listen_host', 'port')).toBe('protocol')
    expect(advancedGroupForField('options.tuning.proxy_protocol', 'port')).toBe('protocol')
    expect(advancedGroupForField('routing.relay_layers', 'web')).toBe('routingRelay')
    expect(advancedGroupForField('egress_profile_id', 'port')).toBe('routingRelay')
    expect(advancedGroupForField('tags', 'web')).toBe('loggingMeta')
  })

  it('edits timeouts in seconds while the draft and API keep milliseconds; empty means default', () => {
    expect(msToSecondsText('')).toBe('')
    expect(msToSecondsText('0')).toBe('')
    expect(msToSecondsText(3000)).toBe('3')
    expect(msToSecondsText('1500')).toBe('1.5')
    expect(msToSecondsText('250')).toBe('0.25')
    expect(secondsTextToMs('')).toBe('')
    expect(secondsTextToMs('0')).toBe('')
    expect(secondsTextToMs('-2')).toBe('')
    expect(secondsTextToMs('abc')).toBe('')
    expect(secondsTextToMs('2')).toBe('2000')
    expect(secondsTextToMs('1,5')).toBe('1500')
    expect(secondsTextToMs('0.25')).toBe('250')

    const draft = createEmptyDraft('web', { entryAgentId: 'local' })
    draft.frontend_host = 'app.example.com'
    draft.web_backends = [{ url: 'http://127.0.0.1:8080' }]
    draft.timeouts.dial_ms = secondsTextToMs('4')
    draft.timeouts.response_header_ms = secondsTextToMs('30')
    expect(draftToServiceInput(draft).options.timeouts).toEqual({ dial_ms: 4000, response_header_ms: 30000 })
    expect(msToSecondsText(draftFromServiceView({ kind: 'web', options: { timeouts: { dial_ms: 4000 } } }).timeouts.dial_ms)).toBe('4')
  })

  it('exposes 3 streamlined web scene presets, lightweight port quick presets, and 3 empty starter cards', () => {
    expect(getWebScenePresets().map((tpl) => tpl.id)).toEqual(['webEmby', 'webNas', 'webSite'])
    expect(PORT_QUICK_PRESETS.map((item) => item.id)).toEqual(['portSsh', 'portGameTcp', 'portDatabase'])
    expect(EMPTY_STARTER_CARDS.map((item) => [item.id, item.templateId])).toEqual([
      ['web', ''], ['port', ''], ['proxy', 'portProxy']
    ])

    const draft = createEmptyDraft('port', { entryAgentId: 'local' })
    applyPortQuickPreset(draft, 'portSsh')
    expect(draft.listen_port).toBe('2222')
    expect(draft.port_backends).toEqual([{ host: '', port: '22' }])
    expect(draft.tags_text).toBe('ssh')

    // Does not clobber already-entered port/backend
    draft.listen_port = '2200'
    draft.port_backends = [{ host: '10.0.0.5', port: '22' }]
    applyPortQuickPreset(draft, 'portDatabase')
    expect(draft.listen_port).toBe('2200')
    expect(draft.port_backends).toEqual([{ host: '10.0.0.5', port: '22' }])
  })
})
