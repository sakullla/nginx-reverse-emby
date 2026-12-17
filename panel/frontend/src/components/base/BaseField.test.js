import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import BaseField from './BaseField.vue'
import BaseInput from './BaseInput.vue'

describe('BaseField', () => {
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
