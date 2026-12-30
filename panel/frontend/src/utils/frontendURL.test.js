import { describe, expect, it } from 'vitest'
import { buildFrontendURL, parseFrontendURL } from './frontendURL'

describe('frontendURL', () => {
  it('rejects ambiguous hosts and discarded private URL parts', () => {
    for (const entry of ['https://name:password@media.example', 'name@media.example', 'https://media.example/#section',
      '/local', 'https:///media.example', 'ftp://files.example', 'media.example:0', 'media.example\\other', 'http:/missing-host']) {
      expect(buildFrontendURL(entry, true)).toBe('')
    }
    expect(buildFrontendURL('media.example/a@b', true)).toBe('https://media.example/a@b')
  })

  it('normalizes a port using the final protocol', () => {
    expect(buildFrontendURL('http://media.example:80/path', true)).toBe('https://media.example:80/path')
    expect(buildFrontendURL('media.example:443/path', false)).toBe('http://media.example:443/path')
  })

  it('keeps host-only values and applies the HTTPS flag', () => {
    expect(parseFrontendURL('media.example.com')).toEqual({
      raw: 'media.example.com',
      href: 'https://media.example.com',
      https: true,
      host: 'media.example.com'
    })
    expect(buildFrontendURL('media.example.com', true)).toBe('https://media.example.com')
    expect(buildFrontendURL('media.example.com', false)).toBe('http://media.example.com')
  })

  it('preserves host, port, and path from a complete URL', () => {
    const raw = 'https://doh.hk.966733.xyz:9998/XEIYeThAtsNTjcjwPQhcmc5dEp5U66'
    expect(parseFrontendURL(raw)).toEqual({
      raw,
      href: raw,
      https: true,
      host: 'doh.hk.966733.xyz:9998'
    })
    expect(buildFrontendURL(raw, true)).toBe(raw)
    expect(buildFrontendURL(raw, false)).toBe('http://doh.hk.966733.xyz:9998/XEIYeThAtsNTjcjwPQhcmc5dEp5U66')
  })

  it('preserves path when the scheme is omitted', () => {
    expect(buildFrontendURL('doh.hk.966733.xyz:9998/XEIYeThAtsNTjcjwPQhcmc5dEp5U66', true))
      .toBe('https://doh.hk.966733.xyz:9998/XEIYeThAtsNTjcjwPQhcmc5dEp5U66')
  })

  it('rejects empty or invalid values', () => {
    expect(buildFrontendURL('', true)).toBe('')
    expect(buildFrontendURL('ftp://files.example.com', true)).toBe('')
    expect(parseFrontendURL('https://').host).toBe('')
  })
})
