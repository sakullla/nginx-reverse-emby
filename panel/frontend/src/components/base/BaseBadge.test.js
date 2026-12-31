import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import BaseBadge from './BaseBadge.vue'
import baseBadgeSource from './BaseBadge.vue?raw'

const PROTOCOL_TONES = ['https', 'http', 'tcp', 'udp', 'sni', 'quic', 'proxy', 'relay']
const SEMANTIC_TONES = ['success', 'warning', 'danger', 'info', 'primary', 'neutral']

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('BaseBadge', () => {
  it.each(PROTOCOL_TONES)('defaults protocol tone %s to square micro-tag without conflicting pill class', (tone) => {
    wrapper = mount(BaseBadge, {
      props: { tone },
      slots: { default: tone.toUpperCase() },
    })

    const el = wrapper.get('.base-badge')
    expect(el.classes()).toContain(`base-badge--${tone}`)
    expect(el.classes()).toContain('base-badge--square')
    expect(el.classes()).not.toContain('base-badge--pill')
    expect(el.text()).toBe(tone.toUpperCase())
  })

  it('allows explicit shape="pill" override on protocol tones', () => {
    wrapper = mount(BaseBadge, {
      props: { tone: 'https', shape: 'pill' },
      slots: { default: 'HTTPS' },
    })

    const el = wrapper.get('.base-badge')
    expect(el.classes()).toContain('base-badge--https')
    expect(el.classes()).toContain('base-badge--pill')
    expect(el.classes()).not.toContain('base-badge--square')
  })

  it.each(SEMANTIC_TONES)('defaults semantic/neutral tone %s to pill capsule and allows explicit square override', async (tone) => {
    wrapper = mount(BaseBadge, {
      props: { tone },
      slots: { default: 'Status' },
    })

    const el = wrapper.get('.base-badge')
    expect(el.classes()).toContain(`base-badge--${tone}`)
    expect(el.classes()).toContain('base-badge--pill')
    expect(el.classes()).not.toContain('base-badge--square')

    await wrapper.setProps({ shape: 'square' })
    expect(el.classes()).toContain('base-badge--square')
    expect(el.classes()).not.toContain('base-badge--pill')
  })

  it('applies subtone only to neutral badges and supports dot, mono and size props', () => {
    wrapper = mount(BaseBadge, {
      props: { tone: 'neutral', subtone: 'secondary', size: 'md', mono: true, dot: true },
      slots: { default: 'v1.2.3' },
    })

    const el = wrapper.get('.base-badge')
    expect(el.classes()).toEqual(expect.arrayContaining([
      'base-badge--neutral',
      'base-badge--secondary',
      'base-badge--pill',
      'base-badge--md',
      'base-badge--mono',
    ]))
    expect(el.find('.base-badge__dot').exists()).toBe(true)
  })

  it.each([
    ['danger', 'square'], ['warning', 'triangle'], ['info', 'ring'], ['success', 'dot'], ['neutral', 'dash'],
  ])('draws the shared status shape for a %s dot', (tone, shape) => {
    wrapper = mount(BaseBadge, { props: { tone, dot: true }, slots: { default: 'x' } })
    expect(wrapper.get('.base-badge__dot').attributes('data-shape')).toBe(shape)
  })

  it('keeps a plain dot for tones without a status meaning', () => {
    wrapper = mount(BaseBadge, { props: { tone: 'primary', dot: true }, slots: { default: 'x' } })
    expect(wrapper.find('.status-mark').exists()).toBe(false)
    expect(wrapper.find('.base-badge__dot--plain').exists()).toBe(true)
  })

  it('keeps protocol and neutral micro-tag styling restrained without redundant outer borders', () => {
    const css = parse(baseBadgeSource).descriptor.styles.map((style) => style.content).join('\n')
    const protoMatch = css.match(/\.base-badge--https[\s\S]*?\{[^}]*\}/)
    expect(protoMatch).toBeTruthy()
    const protoBlock = protoMatch[0]
    expect(protoBlock).toContain('background: var(--color-bg-sunken)')
    expect(protoBlock).toContain('border-color: transparent')
    expect(protoBlock).toContain('color: var(--color-text-secondary)')
    expect(protoBlock).toContain('font-family: var(--font-mono)')
    expect(protoBlock).toContain('border-radius: var(--radius-xs)')

    const neutralRule = css.match(/\.base-badge--neutral\s*\{[^}]*\}/)?.[0] || ''
    expect(neutralRule).toContain('border-color: transparent')

    const squareRule = css.match(/\.base-badge--square\s*\{[^}]*\}/)?.[0] || ''
    const pillRule = css.match(/\.base-badge--pill\s*\{[^}]*\}/)?.[0] || ''
    expect(squareRule).toContain('border-radius: var(--radius-xs)')
    expect(pillRule).toContain('border-radius: var(--radius-full)')
    // Explicit shape classes follow tone rules so shape="pill" / shape="square" always take precedence when set.
    expect(css.indexOf('.base-badge--pill')).toBeGreaterThan(css.indexOf('.base-badge--https'))
    expect(css.indexOf('.base-badge--square')).toBeGreaterThan(css.indexOf('.base-badge--https'))
  })
})
