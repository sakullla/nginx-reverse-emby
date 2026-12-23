import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BeginnerTip from './BeginnerTip.vue'

describe('BeginnerTip', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('renders title, description, badge and learn-more link', () => {
    const wrapper = mount(BeginnerTip, {
      props: {
        title: 'Auto HTTPS',
        description: 'Web services issue certificates automatically.',
        badge: true,
        learnMoreHref: 'https://example.com/docs',
      },
    })

    expect(wrapper.text()).toContain('Auto HTTPS')
    expect(wrapper.text()).toContain('Web services issue certificates automatically.')
    expect(wrapper.find('.beginner-tip__badge').exists()).toBe(true)
    expect(wrapper.find('.beginner-tip__link').attributes('href')).toBe('https://example.com/docs')
  })

  it('dismisses and remembers dismissal when storageKey is set', async () => {
    const wrapper = mount(BeginnerTip, {
      props: {
        title: 'Tip',
        dismissible: true,
        storageKey: 'test_tip_dismissed',
      },
    })

    await wrapper.get('[data-testid="beginner-tip-dismiss"]').trigger('click')
    expect(wrapper.emitted('dismiss')).toHaveLength(1)
    expect(wrapper.find('[data-testid="beginner-tip"]').exists()).toBe(false)
    expect(localStorage.getItem('test_tip_dismissed')).toBe('1')

    const remounted = mount(BeginnerTip, {
      props: {
        title: 'Tip',
        dismissible: true,
        storageKey: 'test_tip_dismissed',
      },
    })
    expect(remounted.find('[data-testid="beginner-tip"]').exists()).toBe(false)
  })
})
