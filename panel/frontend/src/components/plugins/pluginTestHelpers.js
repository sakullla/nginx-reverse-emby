// Shared steps for plugin component tests: menus render in <body>, or inside
// the wrapper when a test stubs Teleport.
import { flushPromises } from '@vue/test-utils'

function findRendered(wrapper, selector) {
  const inside = wrapper.find(selector)
  return inside.exists() ? inside.element : document.body.querySelector(selector)
}

async function openMenu(trigger) {
  if (trigger.attributes('aria-expanded') !== 'true') await trigger.trigger('click')
}

async function clickRendered(wrapper, selector) {
  const element = findRendered(wrapper, selector)
  if (!element) throw new Error(`${selector} was not rendered`)
  element.click()
  await flushPromises()
}

/** Entry of the toolbar "More" menu, e.g. 'view-card', 'sort-name', 'item-refresh'. */
export async function listMoreEntry(wrapper, key) {
  await openMenu(wrapper.get('[data-testid="list-more-trigger"]'))
  return findRendered(wrapper, `[data-testid="list-more-${key}"]`)
}

export async function chooseListMore(wrapper, key) {
  await openMenu(wrapper.get('[data-testid="list-more-trigger"]'))
  await clickRendered(wrapper, `[data-testid="list-more-${key}"]`)
}

/** Entry of a row or header action menu; `menu` is the menu's data-test. */
export async function actionMenuEntry(wrapper, menu, id) {
  await openMenu(wrapper.get(`[data-test="${menu}"] button`))
  return findRendered(wrapper, `[data-testid="base-action-menu-item-${id}"]`)
}

export async function chooseMenuAction(wrapper, menu, id) {
  await openMenu(wrapper.get(`[data-test="${menu}"] button`))
  await clickRendered(wrapper, `[data-testid="base-action-menu-item-${id}"]`)
}

export async function openFilterPanel(wrapper) {
  await openMenu(wrapper.get('[data-testid="filter-toolbar-trigger"]'))
}
