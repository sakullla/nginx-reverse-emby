// NodePicker stand-in for component tests that cannot run vue-query: renders
// the test fleet as checkbox (multiple) or radio inputs carrying the
// `data-item-test` id given to the real picker, disables rows the picker's
// `disabledItem` / `requireOnline` rules reject, and emits update:modelValue
// like NodePicker does (an id string, or an id array when multiple).
import { defineComponent, h } from 'vue'

export function createNodePickerStub(getFleet) {
  return defineComponent({
    name: 'NodePicker',
    inheritAttrs: false,
    props: {
      modelValue: { type: [String, Array], default: '' },
      multiple: { type: Boolean, default: false },
      requireOnline: { type: Boolean, default: false },
      disabledItem: { type: Function, default: null },
      disabled: { type: Boolean, default: false },
      kind: { type: String, default: 'node' },
      placeholder: { type: String, default: '' },
      ariaLabel: { type: String, default: '' }
    },
    emits: ['update:modelValue', 'change'],
    setup(props, { emit, attrs }) {
      const selected = () => (Array.isArray(props.modelValue) ? props.modelValue : (props.modelValue ? [props.modelValue] : []))
      const reasonFor = (node) => {
        if (props.requireOnline && (node.status === 'offline' || node.online === false)) return 'offline'
        return props.disabledItem ? props.disabledItem(node) || '' : ''
      }
      const toggle = (id, checked) => {
        let next
        if (props.multiple) {
          const current = selected()
          next = checked ? [...new Set([...current, id])] : current.filter((value) => value !== id)
        } else {
          next = checked ? id : ''
        }
        emit('update:modelValue', next)
        emit('change', next)
      }
      return () => h('div', {
        class: 'node-picker-stub',
        'data-test': attrs['data-test'],
        'data-testid': attrs['data-testid'],
        'data-multiple': String(props.multiple),
        'aria-label': props.ariaLabel || undefined
      }, (getFleet() || []).map((node) => h('label', { key: node.id }, [
        h('input', {
          type: props.multiple ? 'checkbox' : 'radio',
          value: node.id,
          checked: selected().includes(node.id),
          disabled: props.disabled || Boolean(reasonFor(node)),
          'data-test': attrs['data-item-test'] || 'node-picker-option',
          onChange: (event) => toggle(node.id, event.target.checked)
        }),
        node.name || node.id
      ])))
    }
  })
}

/** /agents/options stand-in over the same fleet (ids, status, paging). */
export function serveAgentOptions(getFleet) {
  return async (params = {}) => {
    let rows = [...(getFleet() || [])]
    if (Array.isArray(params.ids)) rows = rows.filter((node) => params.ids.includes(node.id))
    if (params.status === 'online') rows = rows.filter((node) => node.status !== 'offline' && node.online !== false)
    if (params.status === 'offline') rows = rows.filter((node) => node.status === 'offline' || node.online === false)
    const pageSize = Number(params.pageSize) || 50
    const page = Number(params.page) || 1
    return {
      items: rows.slice((page - 1) * pageSize, page * pageSize).map((node) => ({
        id: node.id,
        name: node.name || node.id,
        status: node.status || 'online',
        online: node.status !== 'offline',
        tags: node.tags || []
      })),
      total: rows.length,
      page,
      page_size: pageSize
    }
  }
}

/**
 * Pickable choices of a stubbed NodePicker: [{ value, label }] of its enabled
 * inputs (rows the picker's disabledItem rule accepts).
 */
export function enabledPickerChoices(wrapper, itemTest) {
  return wrapper.findAll(`input[data-test="${itemTest}"]`)
    .filter((input) => !input.element.disabled)
    .map((input) => ({ value: input.element.value, label: input.element.parentElement.textContent.trim() }))
}

/** Picks a node in a stubbed NodePicker (checks its input). */
export async function pickStubNode(wrapper, itemTest, id) {
  await wrapper.get(`input[data-test="${itemTest}"][value="${id}"]`).setValue(true)
}
