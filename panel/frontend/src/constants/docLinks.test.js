import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { DOC_LINKS, DOCS_BASE, SERVICE_DOC_LINKS } from './docLinks'

// The docs-site sidebar stays the authoritative route list (see D3 in the
// technical solution), so panel links are verified against it directly.
const docsConfigPath = resolve('../../docs-site/.vitepress/config.mjs')

function documentedDocPaths() {
  const source = readFileSync(docsConfigPath, 'utf8')
  const paths = new Set()
  for (const match of source.matchAll(/link:\s*'(\/[^']*)'/g)) {
    paths.add(match[1])
  }
  return paths
}

describe('docLinks', () => {
  it('exposes absolute documentation-site URLs without file extensions for DOC_LINKS and SERVICE_DOC_LINKS', () => {
    expect(DOCS_BASE).toBe('https://sakullla.github.io/nginx-reverse-emby')
    expect(Object.isFrozen(SERVICE_DOC_LINKS)).toBe(true)

    for (const group of [DOC_LINKS, SERVICE_DOC_LINKS]) {
      for (const url of Object.values(group)) {
        expect(url.startsWith(`${DOCS_BASE}/`)).toBe(true)
        expect(url).not.toMatch(/[?#]/)
        expect(url.endsWith('/')).toBe(false)
        expect(url.endsWith('.html')).toBe(false)
      }
    }
  })

  it('covers the static panel and service-center help targets', () => {
    expect(Object.keys(DOC_LINKS).sort()).toEqual(
      ['agents', 'certificates', 'deploy', 'httpRules', 'l4Rules', 'relay'].sort()
    )
    expect(Object.keys(SERVICE_DOC_LINKS).sort()).toEqual(
      [
        'advanced',
        'agents',
        'api',
        'certificates',
        'egress',
        'emby',
        'observability',
        'plugins',
        'port',
        'relay',
        'services',
        'troubleshooting',
        'upgrade',
        'web'
      ].sort()
    )
  })

  it('matches routes published by the documentation site (zh-CN and en-US) for DOC_LINKS and SERVICE_DOC_LINKS', () => {
    const documented = documentedDocPaths()
    expect(documented.size).toBeGreaterThan(0)
    for (const [groupName, group] of [
      ['DOC_LINKS', DOC_LINKS],
      ['SERVICE_DOC_LINKS', SERVICE_DOC_LINKS]
    ]) {
      for (const [key, url] of Object.entries(group)) {
        const routePath = url.slice(DOCS_BASE.length)
        expect(documented.has(routePath), `${groupName}.${key} (${routePath}) must match a zh-CN docs route`).toBe(true)
        expect(
          documented.has(`/en${routePath}`),
          `${groupName}.${key} (/en${routePath}) must match an en-US docs route`
        ).toBe(true)
      }
    }
  })
})
