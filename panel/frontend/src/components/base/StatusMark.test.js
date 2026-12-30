import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StatusMark from './StatusMark.vue'

function mark(props) {
  const wrapper = mount(StatusMark, { props })
  const { 'data-tone': tone, 'data-shape': shape, 'aria-hidden': hidden } = wrapper.attributes()
  const html = wrapper.html()
  wrapper.unmount()
  return { tone, shape, hidden, html }
}

describe('StatusMark', () => {
  it.each([
    ['failed', 'danger', 'square'],
    ['offline', 'danger', 'square'],
    ['sync_failed', 'warning', 'triangle'],
    ['degraded', 'warning', 'triangle'],
    ['active', 'success', 'dot'],
    ['pending', 'info', 'ring'],
    ['disabled', 'neutral', 'dash'],
    ['something-new', 'neutral', 'dash'],
  ])('draws %s as %s %s', (status, tone, shape) => {
    expect(mark({ status })).toMatchObject({ tone, shape, hidden: 'true' })
  })

  it('draws five different shapes and prefers an explicit tone', () => {
    const shapes = ['danger', 'warning', 'info', 'success', 'neutral'].map((tone) => mark({ tone }).html.replace(/(class|data-\w+)="[^"]*"/g, ''))
    expect(new Set(shapes).size).toBe(5)
    expect(mark({ status: 'failed', tone: 'warning' }).shape).toBe('triangle')
    expect(mark({ tone: 'constructor' })).toMatchObject({ tone: 'neutral', shape: 'dash' })
  })
})
