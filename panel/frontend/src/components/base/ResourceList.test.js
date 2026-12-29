import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { parse } from '@vue/compiler-sfc'
import ResourceList from './ResourceList.vue'
import ResourceRow from './ResourceRow.vue'
import SkeletonList from './SkeletonList.vue'
import resourceListSource from './ResourceList.vue?raw'
import skeletonListSource from './SkeletonList.vue?raw'
import resourceRowSource from './ResourceRow.vue?raw'

let wrapper
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

const RouterLinkStub = {
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : to.path" data-router-link><slot /></a>',
}

function mountList(rows = []) {
  wrapper = mount({
    components: { ResourceList, ResourceRow },
    data: () => ({ rows, selected: [] }),
    template: `
      <ResourceList aria-label="服务列表">
        <template #header><span>名称</span></template>
        <ResourceRow
          v-for="row in rows"
          :key="row.id"
          :data-testid="'row-' + row.id"
          v-bind="row.props"
          :selected="selected.includes(row.id)"
          @update:selected="(value) => (selected = value ? [...selected, row.id] : selected.filter((id) => id !== row.id))"
          @open="$emit('open-row', row.id)"
        >
          <template v-if="row.leading" #leading><span class="icon" /></template>
          <template #meta><span class="meta">{{ row.meta }}</span></template>
          <template #actions><button type="button" class="row-menu">⋯</button></template>
        </ResourceRow>
      </ResourceList>
    `,
  }, { attachTo: document.body, global: { components: { RouterLink: RouterLinkStub } } })
  return wrapper
}

describe('ResourceList / ResourceRow', () => {
  it('renders a labelled list of compact rows with title, subtitle, meta, status and actions', () => {
    mountList([
      { id: 1, meta: '本机', props: { title: 'Emby', subtitle: 'https://media.example.com', status: 'active', to: '/services/1' } },
      { id: 2, meta: 'edge-1', props: { title: 'Jellyfin', subtitle: 'https://jf.example.com', status: 'failed' } },
    ])

    const list = wrapper.get('ul')
    expect(list.attributes('role')).toBe('list')
    expect(list.attributes('aria-label')).toBe('服务列表')
    expect(wrapper.find('.resource-list__header').text()).toBe('名称')

    const rows = wrapper.findAll('li.resource-row')
    expect(rows).toHaveLength(2)
    const first = wrapper.get('[data-testid="row-1"]')
    expect(first.get('[data-router-link]').attributes('href')).toBe('/services/1')
    expect(first.text()).toContain('https://media.example.com')
    expect(first.find('.meta').text()).toBe('本机')
    expect(first.find('.status-pill').attributes('data-status')).toBe('active')
    expect(first.find('[data-testid="resource-row-actions"] .row-menu').exists()).toBe(true)
    // Without `to`/`href` the title is plain text.
    expect(wrapper.get('[data-testid="row-2"] [data-testid="resource-row-title"]').element.tagName).toBe('SPAN')
  })

  it('supports selection with an accessible checkbox label', async () => {
    mountList([{ id: 7, meta: '', props: { title: 'Minecraft', selectable: true } }])
    const box = wrapper.get('[data-testid="resource-row-select"]')
    expect(box.attributes('aria-label')).toBe('选择 Minecraft')
    await box.setValue(true)
    expect(wrapper.vm.selected).toEqual([7])
    expect(wrapper.get('[data-testid="row-7"]').classes()).toContain('resource-row--selected')
    await box.setValue(false)
    expect(wrapper.vm.selected).toEqual([])
  })

  it('emits open for whole-row clicks only when clickable and not from interactive children', async () => {
    mountList([{ id: 3, meta: '', props: { title: 'Plex', clickable: true, selectable: true } }])
    const row = wrapper.get('[data-testid="row-3"]')
    await row.get('.resource-row__main').trigger('click')
    expect(wrapper.emitted('open-row')).toEqual([[3]])
    await row.get('.row-menu').trigger('click')
    await row.get('[data-testid="resource-row-select"]').trigger('click')
    expect(wrapper.emitted('open-row')).toHaveLength(1)
  })

  it('makes clickable rows keyboard operable: focusable, Enter/Space on the row emit open', async () => {
    mountList([{ id: 6, meta: '', props: { title: 'Relay A', clickable: true, selectable: true } }])
    const row = wrapper.get('[data-testid="row-6"]')
    expect(row.attributes('tabindex')).toBe('0')

    row.element.focus()
    expect(document.activeElement).toBe(row.element)
    await row.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('open-row')).toEqual([[6]])
    const space = new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true })
    row.element.dispatchEvent(space)
    expect(space.defaultPrevented).toBe(true)
    expect(wrapper.emitted('open-row')).toEqual([[6], [6]])

    // Enter/Space inside row controls keep their own meaning.
    await row.get('.row-menu').trigger('keydown', { key: 'Enter' })
    await row.get('.row-menu').trigger('keydown', { key: ' ' })
    await row.get('[data-testid="resource-row-select"]').trigger('keydown', { key: ' ' })
    expect(wrapper.emitted('open-row')).toHaveLength(2)
  })

  it('keeps non-clickable rows out of the tab order and ignores Enter', async () => {
    mountList([{ id: 9, meta: '', props: { title: 'Static' } }])
    const row = wrapper.get('[data-testid="row-9"]')
    expect(row.attributes('tabindex')).toBeUndefined()
    await row.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('open-row')).toBeUndefined()
  })

  it('does not emit open when the row is not clickable', async () => {
    mountList([{ id: 4, meta: '', props: { title: 'Static' } }])
    await wrapper.get('[data-testid="row-4"] .resource-row__main').trigger('click')
    expect(wrapper.emitted('open-row')).toBeUndefined()
  })

  it('marks rows with leading icons and muted state for the phone fold layout', () => {
    mountList([{ id: 5, meta: 'x', leading: true, props: { title: 'Paused', muted: true, selectable: true } }])
    const row = wrapper.get('[data-testid="row-5"]')
    expect(row.classes()).toEqual(expect.arrayContaining(['resource-row--muted', 'resource-row--has-leading', 'resource-row--selectable']))
    expect(row.find('.resource-row__leading').attributes('aria-hidden')).toBe('true')
  })

  it('renders rows and loading placeholders inside a refined surface container and flattens inside overlays', () => {
    const styles = (source) => parse(source).descriptor.styles.map((style) => style.content).join('\n')
    const list = styles(resourceListSource)
    const listBase = list.match(/\.resource-list \{[^}]*\}/)[0]
    expect(listBase).toContain('background: var(--color-bg-surface)')
    expect(listBase).toContain('border: 1px solid var(--color-border-default)')
    expect(listBase).toContain('border-radius: var(--radius-xl)')
    expect(listBase).toContain('box-shadow: var(--shadow-surface)')
    expect(list).toMatch(/:is\([^)]*\[role="dialog"\][^)]*\) \.resource-list\.resource-list[\s\S]*?background: transparent;[\s\S]*?box-shadow: none;/)

    const row = styles(resourceRowSource).match(/\.resource-row \{[^}]*\}/)[0]
    expect(row).toContain('padding: var(--space-2) var(--resource-row-px, var(--space-4));')

    const skeleton = styles(skeletonListSource)
    expect(skeleton).toContain('background: var(--color-bg-surface)')
    expect(skeleton).toContain('box-shadow: var(--shadow-surface)')
    expect(skeleton).toMatch(/:is\([^)]*\[role="dialog"\][^)]*\) \.skeleton-list--rows\.skeleton-list--rows[\s\S]*?background: transparent;/)
    wrapper = mount(SkeletonList, { props: { count: 2, label: '加载服务' } })
    expect(wrapper.get('[role="status"]').attributes('aria-label')).toBe('加载服务')
    expect(wrapper.findAll('.skeleton-list__item')).toHaveLength(2)
  })

  it('folds into multiple lines at phone widths without hiding content', () => {
    const { descriptor } = parse(resourceRowSource)
    const css = descriptor.styles.map((style) => style.content).join('\n')
    const phone = css.slice(css.indexOf('@media (max-width: 640px)'))
    expect(phone).toContain('flex-wrap: wrap')
    expect(phone).toMatch(/\.resource-row__meta \{[^}]*flex: 1 0 100%/)
    expect(phone).toMatch(/\.resource-row__subtitle \{[^}]*white-space: normal/)
    expect(phone).not.toMatch(/display: none/)
  })
})
