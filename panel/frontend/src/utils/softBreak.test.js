import { describe, expect, it } from 'vitest'
import { softBreakParts } from './softBreak'

describe('softBreakParts', () => {
  it('keeps short labels as a single part', () => {
    expect(softBreakParts('集群概览')).toEqual(['集群概览'])
    expect(softBreakParts('')).toEqual([])
  })

  it('offers wrap points after URL punctuation while keeping short TLDs attached', () => {
    expect(softBreakParts('https://local.jellyfin.staging.proxy.services.internal.company.io')).toEqual([
      'https:',
      '/',
      '/',
      'local.',
      'jellyfin.',
      'staging.',
      'proxy.',
      'services.',
      'internal.',
      'company.io'
    ])
  })

  it('avoids orphan wrap points for short TLDs, trailing ports and short tail segments', () => {
    expect(softBreakParts('https://sntp.nosla.953699.xyz')).toEqual([
      'https:', '/', '/', 'sntp.', 'nosla.', '953699.xyz'
    ])
    expect(softBreakParts('https://sntp.nosla.953699.xyz:443')).toEqual([
      'https:', '/', '/', 'sntp.', 'nosla.', '953699.', 'xyz:443'
    ])
    expect(softBreakParts('https://emby.example.com/')).toEqual([
      'https:', '/', '/', 'emby.', 'example.com/'
    ])
    expect(softBreakParts('192.168.0.109:80')).toEqual([
      '192.', '168.', '0.', '109:80'
    ])
    expect(softBreakParts('192.168.0.109:27382')).toEqual([
      '192.', '168.', '0.', '109:', '27382'
    ])
  })

  it('breaks query strings and hyphens without splitting letters or leaving short tails orphaned', () => {
    const parts = softBreakParts('edge-1.example.com?q=1')
    expect(parts.join('')).toBe('edge-1.example.com?q=1')
    expect(parts.every((part) => !/[a-z]{2} [a-z]/i.test(part))).toBe(true)
    expect(parts).toContain('edge-')
    expect(parts).toContain('example.')
    expect(parts.at(-1)).toBe('com?q=1')
  })
})
