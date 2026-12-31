import { describe, expect, it } from 'vitest'
import { applyWizardTemplate, hasValidPortBackend, validateComposerDraft } from '../composer/serviceTemplates'
import { createEmptyDraft, draftToServiceInput } from './serviceFormModel'

const translate = key => key
const web = () => ({
  ...createEmptyDraft('web', { entryAgentId: 'local' }),
  frontend_protocol: 'http://',
  frontend_host: '[2001:db8::8]:8080/media/',
  web_backends: [{ url: '[fd00::2]:8096/emby' }]
})
const port = () => ({
  ...createEmptyDraft('port', { entryAgentId: 'local' }),
  listen_port: '27382',
  port_backends: [{ host: 'fd00::2', port: '8096' }]
})

describe('publisher address handling', () => {
  it('keeps an explicit public protocol, IPv6, ports and supported path prefixes through every web preset', () => {
    for (const template of ['webEmby', 'webNas', 'webSite']) {
      const draft = web()
      applyWizardTemplate(draft, template)
      expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
      expect(draftToServiceInput(draft)).toMatchObject({
        entry: { frontend_url: 'http://[2001:db8::8]:8080/media/' },
        backends: [{ url: 'http://[fd00::2]:8096/emby' }]
      })
    }
  })

  it.each([
    'http://user:secret@example.com', 'http://example.com/?q=lost',
    'http://example.com/#lost', 'http://example.com:', 'http://example.com:0',
    'http://example.com:65536', 'http://https://example.com', 'http://2001:db8::2:8080',
    'http:example.com', 'ftp://example.com', 'http://example.com/../different',
    'http://.example.com', 'http://bad..example.com', 'http://127.1',
    'http://*:8000', 'https://*.example.com', 'http://＊:8096'
  ])('does not silently reinterpret %s', (url) => {
    const draft = web()
    draft.web_backends = [{ url }]
    expect(validateComposerDraft(draft, translate).errors['backends[0].url']).toBeTruthy()
  })

  it('rejects unsupported frontend suffixes and mismatched protocols without mutating input', () => {
    const draft = web()
    for (const host of ['example.com/path?q=1', 'example.com#fragment', 'https://example.com', 'ftp://example.com']) {
      draft.frontend_host = host
      expect(validateComposerDraft(draft, translate).errors['entry.frontend_url']).toBeTruthy()
      expect(draft.frontend_host).toBe(host)
    }
  })

  it.each([
    '0.0.0.0:8080', '[::]:8000', '[0:0:0:0:0:0:0:0]/app', '[0:0::0]:81',
    '[::ffff:0.0.0.0]:8098', '[::ffff:0:0]', '[0000:0000:0000:0000:0000:FFFF:0000:0000]/app'
  ])(
    'rejects an unspecified Web host %s but allows an unrelated edit to an existing service', host => {
      const draft = { ...web(), frontend_host: host }
      expect(validateComposerDraft(draft, translate).errors).toEqual({
        'entry.frontend_url': 'serviceWizard.validation.unspecifiedWebHost'
      })
      const original = draftToServiceInput(draft)
      draft.name = 'Renamed'
      expect(validateComposerDraft(draft, translate, original).errors).toEqual({})
      draft.frontend_host = '[::1]:8096'
      expect(validateComposerDraft(draft, translate).errors).toEqual({})
    }
  )

  it.each(['0.0.0.0', '[::]', '0:0:0:0:0:0:0:0', '[::ffff:0.0.0.0]', '::FFFF:0:0'])('keeps %s valid as a port binding', listen_host => {
    const draft = { ...port(), listen_host }
    expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
    expect(draftToServiceInput(draft).entry.listen_host).toBe(listen_host.replace(/^\[|\]$/g, ''))
  })

  it.each([
    '0.0.0.0', '::', '[::]', '0:0:0:0:0:0:0:0', '::ffff:0.0.0.0', '[::FFFF:0:0]',
    '[0000:0000:0000:0000:0000:FFFF:0000:0000]:8096', '0.0.0.0:8096', '*', '*.example.com', '＊'
  ])('requires a concrete port destination instead of %s, except for an unchanged legacy target', host => {
    const draft = { ...port(), port_backends: [{ host, port: '8096' }] }
    expect(hasValidPortBackend(draft)).toBe(false)
    expect(validateComposerDraft(draft, translate).errors['backends[0].host']).toBeTruthy()
    const original = draftToServiceInput(draft)
    draft.name = 'Renamed'
    expect(validateComposerDraft(draft, translate, original)).toEqual({ errors: {}, missing: [] })
    draft.port_backends[0].port = '8097'
    expect(validateComposerDraft(draft, translate, original).errors['backends[0].host']).toBeTruthy()
    draft.port_backends[0].host = '::ffff:192.0.2.4'
    expect(hasValidPortBackend(draft)).toBe(true)
    expect(validateComposerDraft(draft, translate, original)).toEqual({ errors: {}, missing: [] })
  })

  it('accepts a concrete IPv4-mapped Web host without rewriting the URL', () => {
    const draft = { ...web(), frontend_host: '[::ffff:192.0.2.8]:8098/media' }
    expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
    expect(draftToServiceInput(draft).entry.frontend_url).toBe('http://[::ffff:192.0.2.8]:8098/media')
  })

  it.each(['http://[::ffff:0.0.0.0]:8096', '[::ffff:0:0]:8096', 'http://0.0.0.0:8096', 'http://[::]:8096'])(
    'rejects a new unspecified Web backend %s and keeps existing unrelated edits possible', url => {
      const draft = web()
      draft.web_backends.push({ url })
      expect(validateComposerDraft(draft, translate).errors).toEqual({
        'backends[1].url': 'serviceWizard.validation.unspecifiedWebBackend'
      })
      const original = draftToServiceInput(draft)
      draft.name = 'Renamed'
      expect(validateComposerDraft(draft, translate, original).errors).toEqual({})
    }
  )

  it('validates every port target, even with a usable first target, and never needs a fixed target for a proxy', () => {
    const draft = port()
    expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
    for (const host of ['https://nas.example.com', 'nas:70000', 'nas/app', 'nas#frag', 'nas?query', 'user@nas']) {
      draft.port_backends[1] = { host, port: '8080' }
      expect(validateComposerDraft(draft, translate).errors['backends[1].host']).toBeTruthy()
    }
    draft.port_backends[1] = { host: 'nas', port: '1e3' }
    expect(validateComposerDraft(draft, translate).errors['backends[1].port']).toBeTruthy()
    draft.listen_mode = 'proxy'
    expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
    expect(draftToServiceInput(draft).backends).toEqual([])
  })

  it('normalizes bracketed IPv6 and combined targets before blur and rejects two different ports', () => {
    const draft = port()
    draft.listen_host = '[::]'
    draft.port_backends = [{ host: '[fd00::2]:8096', port: '' }, { host: '[fd00::3]', port: '8097' }]
    expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
    expect(draftToServiceInput(draft)).toMatchObject({
      entry: { listen_host: '::' },
      backends: [{ host: 'fd00::2', port: 8096 }, { host: 'fd00::3', port: 8097 }]
    })
    draft.port_backends[0].port = '8098'
    draft.listen_host = 'http://localhost'
    expect(validateComposerDraft(draft, translate).errors).toEqual({
      'entry.listen_host': 'serviceWizard.validation.listenHost',
      'backends[0].host': 'serviceWizard.validation.portConflict'
    })
    expect(draft.port_backends[0]).toEqual({ host: '[fd00::2]:8096', port: '8098' })
  })

  it('rejects offset overflow at the exact backend while allowing the same fixed port', () => {
    const draft = port()
    draft.port_range_enabled = true
    draft.listen_port_end = '27384'
    draft.port_backends.push({ host: 'nas', port: '65534' })
    expect(validateComposerDraft(draft, translate).errors).toEqual({ 'backends[1].port': 'serviceWizard.validation.portOffset' })
    draft.backend_port_mode = 'fixed'
    expect(validateComposerDraft(draft, translate)).toEqual({ errors: {}, missing: [] })
  })
})
