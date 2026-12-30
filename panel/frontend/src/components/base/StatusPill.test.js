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
    ['healthy', 'success', false],
    ['pending', 'info', true],
    ['deleting', 'info', true],
    ['degraded', 'warning', false],
    ['blocked', 'warning', false],
    ['failed', 'danger', false],
    ['offline', 'danger', false],
    ['sync_failed', 'warning', false],
    ['syncing', 'info', true],
    ['constructor', 'neutral', false],
    ['disabled', 'neutral', false],
    ['custom-backend-state', 'neutral', false],
  ])('maps status %s to tone %s (pulse=%s)', (status, tone, pulsing) => {
    wrapper = mount(StatusPill, { props: { status } })
    const el = wrapper.get('.status-pill')
    expect(el.attributes('data-status')).toBe(status)
    expect(el.classes()).toContain(`status-pill--${tone}`)
    expect(el.classes().includes('status-pill--pulse')).toBe(pulsing)
    expect(el.get('.status-mark').attributes('data-tone')).toBe(tone)
    if (['custom-backend-state', 'constructor'].includes(status)) {
      expect(el.text()).toBe(status)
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

  it('keeps healthy/neutral states quiet (mark + neutral text) and reserves tinted capsules for attention states', () => {
    const css = parse(statusPillSource).descriptor.styles.map((style) => style.content).join('\n')
    const block = (tone) => css.match(new RegExp(`\\.status-pill--${tone} \\{[^}]*--pill-bg[^}]*\\}`))[0]

    expect(block('success')).toContain('--pill-bg: transparent')
    expect(block('success')).toContain('--pill-border: transparent')
    expect(block('success')).toContain('color: var(--color-text-secondary)')

    for (const tone of ['info', 'warning', 'danger']) {
      expect(block(tone), tone).toContain(`--pill-bg: var(--color-${tone}-soft)`)
      expect(block(tone), tone).toContain(`--pill-border: var(--color-${tone}-border)`)
      expect(block(tone), tone).toContain(`color: var(--color-${tone}-text)`)
    }

    expect(block('neutral')).toContain('--pill-bg: transparent')
    expect(block('neutral')).toContain('--pill-border: transparent')
    expect(block('neutral')).toContain('color: var(--color-text-muted)')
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
