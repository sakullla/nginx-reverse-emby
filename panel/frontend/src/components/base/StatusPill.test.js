import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import StatusPill from './StatusPill.vue'
import statusPillSource from './StatusPill.vue?raw'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('StatusPill', () => {
  it.each([
    ['active', 'success', false],
    ['online', 'success', false],
    ['pending', 'info', true],
    ['deleting', 'info', true],
    ['degraded', 'warning', false],
    ['blocked', 'warning', false],
    ['failed', 'danger', false],
    ['offline', 'danger', false],
    ['disabled', 'neutral', false],
    ['custom-backend-state', 'neutral', false],
  ])('maps status %s to tone %s (pulse=%s)', (status, tone, pulsing) => {
    wrapper = mount(StatusPill, { props: { status } })
    const el = wrapper.get('.status-pill')
    expect(el.attributes('data-status')).toBe(status)
    expect(el.classes()).toContain(`status-pill--${tone}`)
    expect(el.classes().includes('status-pill--pulse')).toBe(pulsing)
    if (status === 'custom-backend-state') {
      expect(el.text()).toBe('custom-backend-state')
    }
  })

  it('supports custom label, size variants and explicit pulse override', () => {
    wrapper = mount(StatusPill, {
      props: { status: 'active', label: '运行中', size: 'sm', pulse: true, title: '全部后端健康' },
    })
    const el = wrapper.get('.status-pill')
    expect(el.classes()).toEqual(expect.arrayContaining(['status-pill--success', 'status-pill--sm', 'status-pill--pulse']))
    expect(el.attributes('title')).toBe('全部后端健康')
    expect(el.get('.status-pill__label').text()).toBe('运行中')
  })

  it('gives every operational tone a tinted semantic capsule with border, text and glowing dot', () => {
    const css = parse(statusPillSource).descriptor.styles.map((style) => style.content).join('\n')
    const block = (tone) => css.match(new RegExp(`\\.status-pill--${tone} \\{[^}]*--dot-color[^}]*\\}`))[0]
    for (const tone of ['success', 'info', 'warning', 'danger']) {
      expect(block(tone), tone).toContain(`--pill-bg: var(--color-${tone}-soft)`)
      expect(block(tone), tone).toContain(`--pill-border: var(--color-${tone}-border)`)
      expect(block(tone), tone).toContain(`color: var(--color-${tone}-text)`)
      expect(block(tone), tone).toContain(`--dot-glow: var(--color-${tone}-glow)`)
    }
    expect(block('neutral')).toContain('--pill-bg: var(--color-bg-subtle)')
    expect(block('neutral')).toContain('--pill-border: var(--color-border-default)')
    expect(css).not.toContain('padding-inline: 0')
  })

  it('truncates long labels cleanly inside the single-line capsule without spilling past the border', () => {
    const { descriptor } = parse(statusPillSource)
    const css = descriptor.styles.map((style) => style.content).join('\n')
    const base = css.match(/\.status-pill \{[^}]*\}/)[0]
    const label = css.match(/\.status-pill__label \{[^}]*\}/)?.[0] || ''
    expect(base).toContain('white-space: nowrap')
    expect(base).toContain('max-width: 100%')
    expect(base).not.toContain('overflow-wrap: anywhere')
    expect(label).toContain('min-width: 0')
    expect(label).toContain('overflow: hidden')
    expect(label).toContain('text-overflow: ellipsis')
  })
})
