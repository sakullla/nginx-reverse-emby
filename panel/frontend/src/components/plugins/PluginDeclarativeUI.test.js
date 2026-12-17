// @vitest-environment jsdom

import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PluginDeclarativeUI from './PluginDeclarativeUI.vue'
import { schemaToUIComponents } from '../../api/pluginSecurity.js'
import { getSelectValue, selectOption } from '../../test/selectHelpers.js'

afterEach(() => {
  document.body.innerHTML = ''
})

function confirmModal() {
  return document.body.querySelector('[data-test="declarative-confirm-modal"]')
}

async function clickConfirmButton(testId) {
  const button = confirmModal()?.querySelector(`[data-test="${testId}"]`)
  expect(button, `confirm dialog button ${testId}`).toBeTruthy()
  button.click()
  await new Promise((resolve) => setTimeout(resolve, 0))
}

const baseDocument = {
  schema_version: 1,
  title: 'Host UI <script>guest()</script>',
  components: [
    { type: 'section', id: 'general', label: 'General', children: [
      { type: 'text', id: 'name', label: 'Name', binding: '/name' },
      { type: 'secret', id: 'token', label: 'Token', binding: '/token', required: true },
      { type: 'notice', id: 'notice', label: '<img src=x onerror=guest()>', tone: 'warning' }
    ] }
  ],
  actions: [
    { type: 'submit', id: 'save', label: 'Save' },
    { type: 'dynamic', id: 'rotate', label: 'Rotate', target_kind: 'relay', confirm: 'Continue?' }
  ]
}

const richDocument = {
  schema_version: 1,
  title: 'Rich',
  components: [
    { type: 'select', id: 'mode', label: 'Mode', binding: '/mode', options: [{ value: 'basic', label: 'Basic' }, { value: 'advanced', label: 'Advanced' }] },
    { type: 'text', id: 'extra', label: 'Extra', binding: '/extra', visible_when: { field: '/mode', op: 'eq', value: 'advanced' } },
    { type: 'number', id: 'port', label: 'Port', binding: '/port', required: true, minimum: 1, maximum: 65535 },
    { type: 'array', id: 'upstreams', label: 'Upstreams', binding: '/upstreams', children: [
      { type: 'text', id: 'host', label: 'Host', binding: '/host' },
      { type: 'number', id: 'port', label: 'Port', binding: '/port', minimum: 1, maximum: 65535 }
    ] }
  ],
  actions: [
    { type: 'submit', id: 'save', label: 'Save' }
  ]
}

describe('PluginDeclarativeUI', () => {
  it('renders only fixed host controls and never interprets package markup', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: baseDocument, config: { name: 'before' }, secretFields: [{ pointer: '/token', present: true }], canConfigure: true, canAct: true } })
    expect(wrapper.findAll('script')).toHaveLength(0)
    expect(wrapper.findAll('img')).toHaveLength(0)
    expect(wrapper.text()).toContain('<script>guest()</script>')
    await wrapper.get('input[type="text"]').setValue('after')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0]).toEqual({ config: { name: 'after' }, secret_replacements: {} })
  })

  it('requires host confirmation and emits only the typed action target', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: baseDocument, config: {}, canConfigure: true, canAct: true } })
    await wrapper.get('.declarative-target input').setValue('relay-1')
    await wrapper.findAll('button').find((button) => button.text() === 'Rotate').trigger('click')
    expect(confirmModal()).toBeTruthy()
    expect(confirmModal().textContent).toContain('Continue?')
    expect(wrapper.emitted('dynamic')).toBeUndefined()
    await clickConfirmButton('declarative-confirm-cancel')
    expect(confirmModal()).toBeFalsy()
    expect(wrapper.emitted('dynamic')).toBeUndefined()
    await wrapper.findAll('button').find((button) => button.text() === 'Rotate').trigger('click')
    await clickConfirmButton('declarative-confirm-accept')
    expect(wrapper.emitted('dynamic')[0][0]).toEqual({ action: baseDocument.actions[1], target_id: 'relay-1', confirmed: true })
  })

  it('runs a reset without a confirm text immediately and with one only after confirming', async () => {
    const resetDocument = {
      schema_version: 1,
      title: 'Resettable',
      components: [
        { type: 'section', id: 'general', label: 'General', children: [
          { type: 'text', id: 'name', label: 'Name', binding: '/name' }
        ] }
      ],
      actions: [
        { type: 'submit', id: 'save', label: 'Save' },
        { type: 'reset', id: 'reset-pl', label: '重置', confirm: '恢复默认配置？' }
      ]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: resetDocument, config: { name: 'original' }, canConfigure: true } })
    await wrapper.get('input[type="text"]').setValue('changed')
    await wrapper.findAll('button').find((button) => button.text() === '重置').trigger('click')
    expect(confirmModal().textContent).toContain('恢复默认配置？')
    await clickConfirmButton('declarative-confirm-cancel')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit').at(-1)[0].config.name).toBe('changed')
    await wrapper.findAll('button').find((button) => button.text() === '重置').trigger('click')
    await clickConfirmButton('declarative-confirm-accept')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit').at(-1)[0].config.name).toBe('original')
  })

  it('keeps required declarative secrets write-only and allows only preserve or rotate', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: baseDocument, config: { name: 'before' }, secretFields: [{ pointer: '/token', present: true }], canConfigure: true } })
    const password = wrapper.get('input[type="password"]')
    expect(password.element.value).toBe('')
    expect(wrapper.html()).not.toContain('existing-secret')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].secret_replacements).toEqual({})
    await password.setValue('rotated-secret')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[1][0].secret_replacements).toEqual({ '/token': 'rotated-secret' })
    expect(wrapper.emitted('submit')[1][0].config).not.toHaveProperty('token')
    expect(wrapper.findAll('button').some((button) => button.text() === '清除凭据')).toBe(false)
  })

  it('allows an existing optional secret to be explicitly cleared', async () => {
    const optionalDocument = structuredClone(baseDocument)
    optionalDocument.components[0].children[1].required = false
    const wrapper = mount(PluginDeclarativeUI, { props: { document: optionalDocument, config: { name: 'before' }, secretFields: [{ pointer: '/token', present: true }], canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === '清除凭据').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].secret_replacements).toEqual({ '/token': null })
  })

  it('supports array add, remove and reorder for repeatable groups', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: richDocument, config: { port: 80, upstreams: [{ host: 'a' }, { host: 'b' }] }, canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === '+ 添加').trigger('click')
    let itemWrappers = wrapper.findAll('.declarative-array-item')
    expect(itemWrappers).toHaveLength(3)
    await itemWrappers[2].find('input[type="text"]').setValue('c')
    await itemWrappers[2].findAll('button').find((button) => button.text() === '上移').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit').at(-1)[0].config.upstreams.map((item) => item.host)).toEqual(['a', 'c', 'b'])
  })

  it('preserves synthesized scalar array types and blocks item constraint failures', async () => {
    const scalarDocument = {
      schema_version: 1,
      title: 'Scalar arrays',
      components: [
        { type: 'array', id: 'ports', label: 'Ports', binding: '/ports', min_items: 1, unique_items: true, item_type: 'integer', item_minimum: 1, item_maximum: 65535, item_step: 1 },
        { type: 'array', id: 'flags', label: 'Flags', binding: '/flags', item_type: 'boolean' }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: scalarDocument, config: { ports: [80, 80], flags: [false] }, canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('不能重复')
    const portInputs = wrapper.findAll('.declarative-array input[type="number"]')
    await portInputs[1].setValue('443')
    await wrapper.find('.declarative-array input[type="checkbox"]').setValue(true)
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ ports: [80, 443], flags: [true] })
  })

  it('blocks integer and multipleOf violations before submit', async () => {
    const numericDocument = {
      schema_version: 1,
      title: 'Exact number',
      components: [{ type: 'number', id: 'workers', label: 'Workers', binding: '/workers', integer: true, step: 2 }],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: numericDocument, config: { workers: 3 }, canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('步长')
    await wrapper.get('input[type="number"]').setValue('4')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.workers).toBe(4)
  })

  it('removes a repeatable array item', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: richDocument, config: { port: 80, upstreams: [{ host: 'a' }, { host: 'b' }] }, canConfigure: true } })
    await wrapper.findAll('.declarative-array-item')[0].findAll('button').find((button) => button.text() === '移除').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.upstreams.map((item) => item.host)).toEqual(['b'])
  })

  it('hides condition-false fields and prunes them from submit', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: richDocument, config: { mode: 'basic', extra: 'stale', port: 80 }, canConfigure: true } })
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('input[type="text"]').exists()).toBe(false)
    await selectOption(wrapper, '[data-test="declarative-select"]', 'advanced')
    expect(wrapper.find('input[type="text"]').exists()).toBe(true)
    await selectOption(wrapper, '[data-test="declarative-select"]', 'basic')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ mode: 'basic', port: 80 })
  })

  it('renders constraint hints and inline validation errors', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: richDocument, config: {}, canConfigure: true } })
    expect(wrapper.text()).toContain('必填')
    expect(wrapper.text()).toContain('范围 1–65535')
    expect(wrapper.text()).not.toContain('此项为必填')
    await wrapper.get('input[type="number"]').setValue('0')
    expect(wrapper.text()).toContain('不能小于 1')
  })

  it('blocks submit and reveals required or range errors', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: richDocument, config: {}, canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('此项为必填')
    await wrapper.get('input[type="number"]').setValue('0')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('不能小于 1')
    await wrapper.get('input[type="number"]').setValue('443')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.port).toBe(443)
  })

  it('blocks submit for minLength and pattern failures', async () => {
    const constrainedDocument = {
      schema_version: 1,
      title: 'Constrained',
      components: [
        { type: 'text', id: 'name', label: 'Name', binding: '/name', required: true, min_length: 3, pattern: '^[a-z]+$' }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: constrainedDocument, config: { name: 'A' }, canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('至少 3 个字符')
    await wrapper.get('input[type="text"]').setValue('ABC')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.text()).toContain('格式不匹配')
    await wrapper.get('input[type="text"]').setValue('abc')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ name: 'abc' })
  })

  it('keeps configuration hidden for resource writers while allowing dynamic actions', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: baseDocument, config: { name: 'private-config' }, canConfigure: false, canAct: true } })
    expect(wrapper.find('.declarative-section').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Save')
    expect(wrapper.text()).not.toContain('private-config')
    await wrapper.get('.declarative-target input').setValue('relay-1')
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('submit')).toBeUndefined()
    await clickConfirmButton('declarative-confirm-accept')
    expect(wrapper.emitted('dynamic')[0][0].target_id).toBe('relay-1')
  })

  it('seeds schema defaults into a fresh config before submit', async () => {
    const defaultsDocument = {
      schema_version: 1,
      title: 'Defaults',
      components: [
        { type: 'toggle', id: 'enabled', label: 'Enabled', binding: '/enabled', default: false },
        { type: 'text', id: 'name', label: 'Name', binding: '/name', default: 'default-name' },
        { type: 'select', id: 'mode', label: 'Mode', binding: '/mode', options: [{ value: 'basic', label: 'Basic' }], default: 'basic' }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: defaultsDocument, config: {}, canConfigure: true } })
    expect(wrapper.get('input[type="checkbox"]').element.checked).toBe(false)
    expect(wrapper.get('input[type="text"]').element.value).toBe('default-name')
    expect(getSelectValue(wrapper, '[data-test="declarative-select"]')).toBe('basic')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ enabled: false, name: 'default-name', mode: 'basic' })
  })

  it('seeds an empty required schema array and allows it to submit', async () => {
    const arrayDocument = {
      schema_version: 1,
      title: 'Arrays',
      components: [
        { type: 'array', id: 'apps', label: 'apps', binding: '/apps', required: true, min_items: 0, default: [], children: [{ type: 'text', id: 'image', label: '镜像', binding: '/image', required: true }] }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: arrayDocument, config: {}, canConfigure: true } })
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ apps: [] })
    expect(wrapper.text()).not.toContain('此项为必填')
  })

  it('treats synthesized legacy accessor names as JSON data without polluting prototypes', async () => {
    const schema = JSON.parse('{"type":"object","properties":{"__proto__":{"type":"object","properties":{"polluted":{"type":"string","default":"safe-value"}}}}}')
    const unsafeDocument = {
      schema_version: 1,
      title: 'Unsafe names',
      components: schemaToUIComponents(schema),
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    delete Object.prototype.polluted
    const wrapper = mount(PluginDeclarativeUI, { props: { document: unsafeDocument, config: {}, canConfigure: true } })
    expect(Object.prototype.polluted).toBeUndefined()
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    const config = wrapper.emitted('submit')[0][0].config
    expect(Object.hasOwn(config, '__proto__')).toBe(true)
    expect(config.__proto__).toEqual({ polluted: 'safe-value' })
    expect(Object.prototype.polluted).toBeUndefined()
  })

  it('round-trips numeric enum values through a select', async () => {
    const numericDocument = {
      schema_version: 1,
      title: 'Numeric',
      components: [
        { type: 'select', id: 'level', label: 'Level', binding: '/level', options: [{ value: 1, label: '1' }, { value: 2, label: '2' }] }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: numericDocument, config: { level: 1 }, canConfigure: true } })
    await selectOption(wrapper, '[data-test="declarative-select"]', '2')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ level: 2 })
  })

  it('round-trips scalar enum array items through BaseSelect', async () => {
    const scalarSelectDocument = {
      schema_version: 1,
      title: 'Scalar select array',
      components: [
        {
          type: 'array',
          id: 'levels',
          label: 'Levels',
          binding: '/levels',
          item_options: [{ value: 1, label: 'Low' }, { value: 2, label: 'High' }]
        }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: scalarSelectDocument, config: { levels: [1] }, canConfigure: true } })
    expect(wrapper.find('select').exists()).toBe(false)
    expect(getSelectValue(wrapper, '[data-test="declarative-array-select"]')).toBe('1')
    await selectOption(wrapper, '[data-test="declarative-array-select"]', '2')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ levels: [2] })
  })

  const extendedDocument = {
    schema_version: 1,
    title: 'Extended',
    components: [
      { type: 'section', id: 'advanced', label: 'Advanced', collapsible: true, default_collapsed: true, children: [
        { type: 'text', id: 'note', label: 'Note', binding: '/note' }
      ] },
      { type: 'grid', id: 'pair', columns: 2, children: [
        { type: 'radio', id: 'mode', label: 'Mode', binding: '/mode', options: [{ value: 'observe', label: 'Observe' }, { value: 'block', label: 'Block' }] },
        { type: 'multiselect', id: 'flags', label: 'Flags', binding: '/flags', options: [{ value: 'fast', label: 'Fast' }, { value: 'safe', label: 'Safe' }] }
      ] },
      { type: 'keyvalue', id: 'labels', label: 'Labels', binding: '/labels' }
    ],
    actions: [{ type: 'submit', id: 'save', label: 'Save' }]
  }

  it('renders grid children and submits radio selections', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { mode: 'observe' }, canConfigure: true } })
    expect(wrapper.get('.declarative-grid').exists()).toBe(true)
    const radios = wrapper.findAll('input[type="radio"]')
    expect(radios).toHaveLength(2)
    expect(radios[0].element.checked).toBe(true)
    await radios[1].setValue(true)
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.mode).toBe('block')
  })

  it('keeps radio groups isolated across sibling forms of the same document', async () => {
    const radioDocument = {
      schema_version: 1,
      title: 'Shared',
      components: [
        { type: 'radio', id: 'mode', label: 'Mode', binding: '/mode', options: [{ value: 'observe', label: 'Observe' }, { value: 'block', label: 'Block' }] }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const first = mount(PluginDeclarativeUI, { props: { document: radioDocument, config: { mode: 'observe' }, canConfigure: true } })
    const second = mount(PluginDeclarativeUI, { props: { document: radioDocument, config: { mode: 'observe' }, canConfigure: true } })
    const firstNames = first.findAll('input[type="radio"]').map((input) => input.attributes('name'))
    const secondNames = second.findAll('input[type="radio"]').map((input) => input.attributes('name'))
    expect(firstNames[0]).not.toBe(secondNames[0])
    await second.findAll('input[type="radio"]')[1].setValue(true)
    // Selecting in the second form must not clear the visual selection in the first.
    expect(first.findAll('input[type="radio"]')[0].element.checked).toBe(true)
    await first.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(first.emitted('submit')[0][0].config).toEqual({ mode: 'observe' })
  })

  it('toggles multiselect options and keeps declared option order', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { flags: ['safe'] }, canConfigure: true } })
    const boxes = wrapper.findAll('.declarative-multiselect-group input[type="checkbox"]')
    expect(boxes).toHaveLength(2)
    expect(boxes[0].element.checked).toBe(false)
    expect(boxes[1].element.checked).toBe(true)
    await boxes[0].setValue(true)
    await boxes[1].setValue(false)
    await boxes[0].setValue(false)
    await boxes[1].setValue(true)
    await boxes[0].setValue(true)
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.flags).toEqual(['fast', 'safe'])
  })

  it('edits keyvalue rows with add, rename, value change and remove', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { labels: { env: 'prod' } }, canConfigure: true } })
    expect(wrapper.findAll('.declarative-keyvalue__row')).toHaveLength(1)
    const addButton = wrapper.findAll('.declarative-keyvalue .btn').find((button) => button.text() === '+ 添加')
    await addButton.trigger('click')
    const rows = wrapper.findAll('.declarative-keyvalue__row')
    expect(rows).toHaveLength(2)
    await rows[1].findAll('input')[0].setValue('region')
    await rows[1].findAll('input')[1].setValue('cn')
    await rows[0].findAll('button').find((button) => button.text() === '移除').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.labels).toEqual({ region: 'cn' })
  })

  it('drops empty keyvalue keys from the submit payload', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { labels: { env: 'prod' } }, canConfigure: true } })
    await wrapper.findAll('.declarative-keyvalue .btn').find((button) => button.text() === '+ 添加').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.labels).toEqual({ env: 'prod' })
  })

  it('flags duplicate keyvalue keys and submits only the first occurrence', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { labels: { env: 'prod' } }, canConfigure: true } })
    await wrapper.findAll('.declarative-keyvalue .btn').find((button) => button.text() === '+ 添加').trigger('click')
    const rows = wrapper.findAll('.declarative-keyvalue__row')
    await rows[1].findAll('input')[0].setValue('env')
    await rows[1].findAll('input')[1].setValue('staging')
    // The later duplicate row stays visible with a hint; payload keeps the first.
    expect(wrapper.findAll('.declarative-keyvalue__row')).toHaveLength(2)
    expect(wrapper.text()).toContain('键重复，此行不会保存')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.labels).toEqual({ env: 'prod' })
  })

  it('round-trips a keyvalue __proto__ key as ordinary JSON data', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { labels: {} }, canConfigure: true } })
    await wrapper.findAll('.declarative-keyvalue .btn').find((button) => button.text() === '+ 添加').trigger('click')
    const row = wrapper.get('.declarative-keyvalue__row')
    await row.findAll('input')[0].setValue('__proto__')
    await row.findAll('input')[1].setValue('literal')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    const labels = wrapper.emitted('submit')[0][0].config.labels
    expect(Object.hasOwn(labels, '__proto__')).toBe(true)
    expect(labels.__proto__).toBe('literal')
    expect(Object.getPrototypeOf({})).toBe(Object.prototype)
  })

  it('expands a default-collapsed section when a failed submit forces validation', async () => {
    const requiredDocument = {
      schema_version: 1,
      title: 'Collapsed required',
      components: [
        { type: 'section', id: 'advanced', label: 'Advanced', collapsible: true, default_collapsed: true, children: [
          { type: 'text', id: 'note', label: 'Note', binding: '/note', required: true }
        ] }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: requiredDocument, config: {}, canConfigure: true } })
    expect(wrapper.get('.declarative-section__body').attributes('style')).toContain('display: none')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.get('.declarative-section__body').attributes('style') || '').not.toContain('display: none')
    expect(wrapper.text()).toContain('此项为必填')
  })

  it('collapses sections only when collapsible and keeps values mounted', async () => {
    const wrapper = mount(PluginDeclarativeUI, { props: { document: extendedDocument, config: { note: 'kept' }, canConfigure: true } })
    // jsdom caches computed visibility; assert the v-show inline style instead.
    expect(wrapper.get('.declarative-section__body').attributes('style')).toContain('display: none')
    expect(wrapper.get('.declarative-section__toggle').attributes('aria-expanded')).toBe('false')
    await wrapper.get('.declarative-section__toggle').trigger('click')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.declarative-section__body').attributes('style') || '').not.toContain('display: none')
    expect(wrapper.get('.declarative-section__toggle').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('input[type="text"]').element.value).toBe('kept')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config.note).toBe('kept')
  })

  it('seeds defaults for synthesized extended components', async () => {
    const defaultsDocument = {
      schema_version: 1,
      title: 'Extended defaults',
      components: [
        { type: 'radio', id: 'mode', label: 'Mode', binding: '/mode', options: [{ value: 'a', label: 'A' }], default: 'a' },
        { type: 'multiselect', id: 'flags', label: 'Flags', binding: '/flags', options: [{ value: 'x', label: 'X' }], default: ['x'] },
        { type: 'keyvalue', id: 'labels', label: 'Labels', binding: '/labels', default: { env: 'prod' } }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, { props: { document: defaultsDocument, config: {}, canConfigure: true } })
    expect(wrapper.get('input[type="radio"]').element.checked).toBe(true)
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({ mode: 'a', flags: ['x'], labels: { env: 'prod' } })
  })

  it('associates secret label, toggles secret visibility, and supports clear status with undo', async () => {
    const optionalDocument = structuredClone(baseDocument)
    optionalDocument.components[0].children[1].required = false
    const wrapper = mount(PluginDeclarativeUI, {
      props: {
        document: optionalDocument,
        config: { name: 'before' },
        secretFields: [{ pointer: '/token', present: true }],
        canConfigure: true
      }
    })

    const secretField = wrapper.get('.declarative-secret')
    const label = secretField.get('label.declarative-field__label')
    const input = secretField.get('input')
    expect(label.attributes('for')).toBeTruthy()
    expect(label.attributes('for')).toBe(input.attributes('id'))
    expect(input.attributes('type')).toBe('password')

    // Toggle visibility to text and back to password.
    const toggle = secretField.get('[data-test="declarative-secret-toggle"]')
    expect(toggle.text()).toBe('显示')
    expect(toggle.attributes('aria-pressed')).toBe('false')
    await toggle.trigger('click')
    expect(input.attributes('type')).toBe('text')
    expect(toggle.text()).toBe('隐藏')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    await toggle.trigger('click')
    expect(input.attributes('type')).toBe('password')

    // Mark for clear shows status badge and undo button; undo restores preserve behavior.
    await secretField.get('[data-test="declarative-secret-clear"]').trigger('click')
    expect(secretField.get('[data-test="declarative-secret-cleared-status"]').text()).toContain('已标记清除')
    expect(secretField.find('[data-test="declarative-secret-clear"]').exists()).toBe(false)
    expect(toggle.attributes('disabled')).toBeDefined()

    await secretField.get('[data-test="declarative-secret-undo-clear"]').trigger('click')
    expect(secretField.find('[data-test="declarative-secret-cleared-status"]').exists()).toBe(false)
    expect(secretField.find('[data-test="declarative-secret-clear"]').exists()).toBe(true)
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].secret_replacements).toEqual({})

    // Clear again and submit sends explicit null replacement.
    await secretField.get('[data-test="declarative-secret-clear"]').trigger('click')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[1][0].secret_replacements).toEqual({ '/token': null })
  })

  it('shows a friendly empty state for empty arrays and clears it once items are added', async () => {
    const wrapper = mount(PluginDeclarativeUI, {
      props: {
        document: richDocument,
        config: { port: 80, upstreams: [] },
        canConfigure: true
      }
    })

    expect(wrapper.get('[data-test="declarative-array-empty"]').text()).toContain('暂无配置项')
    await wrapper.get('.declarative-array__add').trigger('click')
    expect(wrapper.find('[data-test="declarative-array-empty"]').exists()).toBe(false)
    expect(wrapper.findAll('.declarative-array-item')).toHaveLength(1)

    await wrapper.findAll('.declarative-array-item button').find((button) => button.text() === '移除').trigger('click')
    expect(wrapper.find('[data-test="declarative-array-empty"]').exists()).toBe(true)
  })

  it('adds items reactively when the array property is initially absent from config', async () => {
    const wrapper = mount(PluginDeclarativeUI, {
      props: {
        document: {
          schema_version: 1,
          title: 'Absent array key',
          components: [
            {
              type: 'array',
              id: 'sources',
              label: 'sources',
              binding: '/sources',
              max_items: 16,
              children: [
                { type: 'text', id: 'name', label: 'name', binding: '/name', required: true },
                { type: 'text', id: 'endpoint', label: 'endpoint', binding: '/endpoint', required: true }
              ]
            }
          ],
          actions: [{ type: 'submit', id: 'save', label: 'Save' }]
        },
        config: {},
        canConfigure: true
      }
    })

    expect(wrapper.get('[data-test="declarative-array-empty"]').exists()).toBe(true)
    await wrapper.get('.declarative-array__add').trigger('click')
    expect(wrapper.find('[data-test="declarative-array-empty"]').exists()).toBe(false)
    expect(wrapper.findAll('.declarative-array-item')).toHaveLength(1)

    const inputs = wrapper.findAll('.declarative-array-item input')
    await inputs[0].setValue('docker')
    await inputs[1].setValue('https://registry.example.com')
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    expect(wrapper.emitted('submit')[0][0].config).toEqual({
      sources: [{ name: 'docker', endpoint: 'https://registry.example.com' }]
    })
  })

  it('expands a collapsed section, scrolls, and focuses the first invalid field on failed submit', async () => {
    const requiredDocument = {
      schema_version: 1,
      title: 'Collapsed focus',
      components: [
        {
          type: 'section',
          id: 'advanced',
          label: 'Advanced',
          collapsible: true,
          default_collapsed: true,
          children: [
            { type: 'text', id: 'note', label: 'Note', binding: '/note', required: true }
          ]
        }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, {
      attachTo: document.body,
      props: { document: requiredDocument, config: {}, canConfigure: true }
    })

    const fieldContainer = wrapper.get('[data-pointer="/note"]').element
    let scrolled = 0
    fieldContainer.scrollIntoView = () => { scrolled += 1 }

    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('submit')).toBeUndefined()
    expect(wrapper.get('.declarative-section__body').attributes('style') || '').not.toContain('display: none')
    expect(scrolled).toBe(1)
    expect(document.activeElement).toBe(wrapper.get('[data-pointer="/note"] input').element)

    // Re-collapse manually and submit again -> re-expands and re-focuses.
    await wrapper.get('.declarative-section__toggle').trigger('click')
    expect(wrapper.get('.declarative-section__body').attributes('style')).toContain('display: none')
    document.body.focus?.()
    await wrapper.findAll('button').find((button) => button.text() === 'Save').trigger('click')
    await wrapper.vm.$nextTick()
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.declarative-section__body').attributes('style') || '').not.toContain('display: none')
    expect(scrolled).toBe(2)
    expect(document.activeElement).toBe(wrapper.get('[data-pointer="/note"] input').element)
    wrapper.unmount()
  })

  it('does not render legacy btn-primary, btn-secondary, or btn-sm button classes', () => {
    const combinedDoc = {
      schema_version: 1,
      title: 'BEM buttons',
      components: [
        { type: 'secret', id: 'token', label: 'Token', binding: '/token' },
        { type: 'keyvalue', id: 'labels', label: 'Labels', binding: '/labels' },
        { type: 'array', id: 'upstreams', label: 'Upstreams', binding: '/upstreams', children: [
          { type: 'text', id: 'host', label: 'Host', binding: '/host' }
        ] }
      ],
      actions: [{ type: 'submit', id: 'save', label: 'Save' }]
    }
    const wrapper = mount(PluginDeclarativeUI, {
      props: {
        document: combinedDoc,
        config: { labels: { a: '1' }, upstreams: [{ host: 'h1' }] },
        secretFields: [{ pointer: '/token', present: true }],
        canConfigure: true
      }
    })

    expect(wrapper.findAll('.btn-primary, .btn-secondary, .btn-ghost, .btn-sm')).toHaveLength(0)
    expect(wrapper.findAll('.btn--secondary').length).toBeGreaterThan(0)
    expect(wrapper.findAll('.btn--primary')).toHaveLength(1)
  })
})
