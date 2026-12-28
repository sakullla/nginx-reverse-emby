import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseField from './BaseField.vue'
import BaseInput from './BaseInput.vue'

describe('BaseField', () => {
  it('shows a hint only with focus or an error and always links it through aria-describedby', async () => {
    const wrapper = mount({
      components: { BaseField, BaseInput },
      data: () => ({ error: '' }),
      template: `
        <div>
          <BaseField label="目标地址" hint="填写节点能访问到的地址" learn-more-href="https://docs.example/backend" :error="error">
            <template #default="{ id, describedBy, invalid }">
              <BaseInput :id="id" :invalid="invalid" :aria-describedby="describedBy" />
            </template>
          </BaseField>
          <button type="button" class="next">下一步</button>
        </div>`,
    }, { attachTo: document.body })
    try {
      const input = wrapper.get('input')
      const hint = wrapper.get('[data-testid="field-hint"]')
      const described = () => input.attributes('aria-describedby').split(' ').map((id) => document.getElementById(id)?.textContent.trim())
      expect(wrapper.find('.info-tip, [class*="i-ph-info"]').exists()).toBe(false)
      expect(hint.isVisible()).toBe(false)
      expect(described()).toEqual(['填写节点能访问到的地址'])
      // The documentation link sits in the hint, not next to the label.
      expect(wrapper.find('a.base-field__learn').exists()).toBe(false)
      expect(hint.get('a').attributes('href')).toBe('https://docs.example/backend')

      input.element.focus()
      await wrapper.vm.$nextTick()
      expect(hint.isVisible()).toBe(true)
      hint.get('a').element.focus()
      await wrapper.vm.$nextTick()
      expect(hint.isVisible()).toBe(true)
      wrapper.get('.next').element.focus()
      await wrapper.vm.$nextTick()
      expect(hint.isVisible()).toBe(false)

      await wrapper.setData({ error: '地址无法访问' })
      expect(hint.isVisible()).toBe(true)
      expect(described()).toEqual(['填写节点能访问到的地址', '地址无法访问'])
      await wrapper.setData({ error: '' })
      expect(hint.isVisible()).toBe(false)
      expect(described()).toEqual(['填写节点能访问到的地址'])
    } finally {
      wrapper.unmount()
    }
  })

  it('wires label, description and error to the slotted control', async () => {
    const wrapper = mount({
      components: { BaseField, BaseInput },
      data: () => ({ error: '' }),
      template: `
        <BaseField label="访问域名" description="填写公网域名" :error="error" learn-more-href="https://docs.example/services" required>
          <template #default="{ id, describedBy, invalid }">
            <BaseInput :id="id" :invalid="invalid" :aria-describedby="describedBy" />
          </template>
        </BaseField>`,
    })
    const input = wrapper.get('input')
    const label = wrapper.get('label')
    expect(label.attributes('for')).toBe(input.attributes('id'))
    expect(label.text()).toContain('访问域名')
    expect(wrapper.get(`#${input.attributes('aria-describedby')}`).text()).toBe('填写公网域名')
    expect(input.attributes('aria-invalid')).toBeUndefined()

    await wrapper.setData({ error: '请输入完整域名' })
    const ids = input.attributes('aria-describedby').split(' ')
    expect(ids).toHaveLength(2)
    expect(wrapper.get(`#${ids[1]}`).text()).toContain('请输入完整域名')
    expect(wrapper.get(`#${ids[1]}`).attributes('role')).toBe('alert')
    expect(input.attributes('aria-invalid')).toBe('true')

    const learn = wrapper.get('a.base-field__learn')
    expect(learn.attributes('href')).toBe('https://docs.example/services')
    expect(learn.attributes('target')).toBe('_blank')
    expect(learn.attributes('rel')).toContain('noopener')
    expect(learn.text()).toContain('了解更多')
  })
})
