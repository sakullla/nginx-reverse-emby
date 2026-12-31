import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { nextTick } from 'vue'
import { setLocale, t } from '../../../i18n'
import { setAuthToken, clearAuthToken } from '../../../api/authState'
import { messageStore } from '../../../stores/messages'
import { copyText } from '../../../utils/clipboard'
import { fetchService } from '../../../api'
import RecentServicePublish from './RecentServicePublish.vue'
import { dismissRecentPublish, notifyServicePublished, publishProgress, recentPublish, resolvePublishedAddress } from './publishFeedback'

vi.mock('../../../api', () => ({ fetchService: vi.fn() }))
vi.mock('../../../utils/clipboard', async (load) => ({ ...await load(), copyText: vi.fn() }))

const pending = {
  id: 42, name: 'Cinema', kind: 'web', status: 'pending', entry_agent_id: 'edge',
  entry: { frontend_url: 'https://cinema.example.com' }, backends: [{ url: 'http://10.0.0.5:8080' }],
  nodes: [{ agent_id: 'edge', state: 'pending' }]
}
const synced = {
  ...pending, status: 'active', nodes: [{ agent_id: 'edge', state: 'applied' }],
  certificate: { state: 'ready' }
}
let client
let wrapper

function showList(items) {
  wrapper = mount(RecentServicePublish, {
    attachTo: document.body,
    props: { items },
    global: { plugins: [[VueQueryPlugin, { queryClient: client }]] }
  })
}

beforeEach(() => {
  setLocale('zh-CN', { persist: false })
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] })
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  fetchService.mockReset()
  copyText.mockReset()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  client.clear()
  clearAuthToken()
  dismissRecentPublish()
  messageStore.clearAll()
  vi.restoreAllMocks()
  vi.useRealTimers()
  setLocale('zh-CN', { persist: false })
})

describe('recent publication', () => {
  it('announces the receipt once when visible and keeps the fallback actions above a scrolled list', async () => {
    showList([pending])
    const rect = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect')
    rect.mockReturnValue({ top: 94, height: 80, bottom: 174 })
    messageStore.success('Other notification')
    notifyServicePublished({ service: pending, t })
    await flushPromises()
    expect(messageStore.state.messages.map(item => item.text)).toEqual(['Other notification'])
    expect(wrapper.get('[role="status"]').text()).toContain('等待节点同步')
    copyText.mockResolvedValueOnce({ ok: true })
    await wrapper.get('[data-testid="recent-publish-copy"]').trigger('click')
    expect(copyText).toHaveBeenCalledWith(pending.entry.frontend_url)
    rect.mockReturnValue({ top: -120, height: 80, bottom: -40 })
    notifyServicePublished({ service: pending, t })
    await flushPromises()
    const fallback = messageStore.state.messages.find(item => item.id === recentPublish.value.toastId)
    expect(fallback.actions.map(item => item.id)).toEqual(['copy-address', 'view-detail'])
  })

  it('tracks only the recent ID outside the current filter and stops fetching after sync', async () => {
    const filtered = [{ id: 100, name: 'Match' }]
    showList(filtered)
    expect(fetchService).not.toHaveBeenCalled()
    fetchService.mockResolvedValueOnce(pending).mockResolvedValue(synced)
    notifyServicePublished({ service: pending, t })
    await flushPromises()
    expect(fetchService).toHaveBeenCalledWith('42')
    expect(messageStore.state.messages[0].title).toBe('已保存，等待节点同步')
    expect(wrapper.text()).toContain('Cinema')
    expect(wrapper.text()).toContain('等待节点同步')
    expect(filtered).toEqual([{ id: 100, name: 'Match' }])
    await vi.advanceTimersByTimeAsync(9500)
    expect(fetchService).toHaveBeenCalledTimes(2)
    expect(messageStore.state.messages).toHaveLength(0)
    expect(wrapper.text()).toContain('节点已同步')
    expect(wrapper.text()).toContain('外部访问尚未验证')
    expect(wrapper.text()).not.toContain('外部访问已确认')
    await wrapper.get('[data-testid="recent-publish-open"]').trigger('click')
    expect(wrapper.emitted('open')[0][0].id).toBe(42)
    await vi.advanceTimersByTimeAsync(45000)
    expect(wrapper.find('section').exists()).toBe(false)
    expect(fetchService).toHaveBeenCalledTimes(2)
  })

  it.each([[true, 200], [false, 503]])('watches only the new publication while the initial monitor is waiting (visible %s, HTTP %i)', async (onPage, code) => {
    const waiting = { ...synced, health: { unknown: 1, targets: [{ backend: 0, state: 'unknown', reason: 'pending' }] } }
    const ok = code === 200
    const completed = {
      ...synced, health: { targets: [{ backend: 0, state: ok ? 'healthy' : 'unhealthy', status_code: code }] }
    }
    const invalidate = vi.spyOn(client, 'invalidateQueries')
    fetchService.mockResolvedValueOnce(waiting).mockResolvedValue(completed)
    notifyServicePublished({ service: waiting, t })
    showList(onPage ? [waiting] : [])
    await flushPromises()
    expect(wrapper.text()).toContain('等待首次检查')
    expect(invalidate).not.toHaveBeenCalled()
    expect(fetchService).toHaveBeenCalledWith('42')
    await vi.advanceTimersByTimeAsync(3200)
    expect(invalidate).toHaveBeenCalledExactlyOnceWith({ queryKey: ['services'] })
    expect(wrapper.text()).toContain(ok ? '节点已同步' : 'HTTP 503')
    expect(wrapper.text()).not.toContain('等待首次检查')
    await vi.advanceTimersByTimeAsync(30000)
    expect(fetchService).toHaveBeenCalledTimes(2)
  })

  it('reconciles a first HTTP 503 from another observer once even if the authorized list lags', async () => {
    const waiting = { ...synced, revision: 2, health: { targets: [{ backend: 0, state: 'unknown', reason: 'pending' }] } }
    const done = { ...waiting, status: 'degraded', health: { targets: [{ backend: 0, state: 'unhealthy', status_code: 503 }] } }
    const invalidate = vi.spyOn(client, 'invalidateQueries')
    fetchService.mockResolvedValueOnce(waiting).mockResolvedValue(done)
    notifyServicePublished({ service: waiting, t })
    showList([waiting])
    await flushPromises()
    expect(invalidate).not.toHaveBeenCalled()
    client.setQueryData(['service', '42'], done)
    await flushPromises()
    expect(wrapper.text()).toContain('HTTP 503')
    expect(invalidate).toHaveBeenCalledExactlyOnceWith({ queryKey: ['services'] })
    for (let i = 0; i < 5; i++) {
      await wrapper.setProps({ items: [done] })
      await wrapper.setProps({ items: [waiting] })
      await flushPromises()
    }
    await vi.advanceTimersByTimeAsync(1000)
    expect(fetchService).toHaveBeenCalledTimes(1)
    expect(invalidate).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(30000)
    expect(invalidate.mock.calls.length).toBeLessThanOrEqual(4)
    expect(fetchService).toHaveBeenCalledTimes(1)
  })

  it('stops waiting automatically and lets a user recheck a first sample', async () => {
    const waiting = { ...synced, health: { unknown: 1, targets: [{ backend: 0, state: 'unknown', reason: 'pending' }] } }
    fetchService.mockResolvedValue(waiting)
    notifyServicePublished({ service: waiting, t })
    showList([])
    await flushPromises()
    await vi.advanceTimersByTimeAsync(96000)
    const calls = fetchService.mock.calls.length
    expect(calls).toBeGreaterThan(1)
    expect(calls).toBeLessThanOrEqual(32)
    await vi.advanceTimersByTimeAsync(60000)
    expect(fetchService).toHaveBeenCalledTimes(calls)
    fetchService.mockResolvedValueOnce(synced)
    await wrapper.get('[data-testid="recent-publish-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('节点已同步')
    expect(fetchService).toHaveBeenCalledTimes(calls + 1)
  })

  it('uses list evidence for a certificate failure, partial health and explicit client confirmation', async () => {
    notifyServicePublished({ service: pending, t })
    showList([pending])
    const failed = { ...synced, certificate: { state: 'error', last_error: 'DNS' } }
    await wrapper.setProps({ items: [failed] })
    expect(wrapper.text()).toContain('HTTPS 证书异常')
    expect(wrapper.text()).toContain('重新签发')
    expect(messageStore.state.messages).toHaveLength(0)
    const health = { unhealthy: 1, targets: [{ backend: 0, state: 'healthy' }, { backend: 1, state: 'unhealthy', status_code: 503 }] }
    await wrapper.setProps({ items: [{ ...synced, backends: [...synced.backends, { url: 'http://10.0.0.6' }], health }] })
    expect(wrapper.text()).toContain('2 个后端中 1 个异常')
    await wrapper.setProps({ items: [{ ...synced, client_check: { confirmed: true, stale: true } }] })
    expect(wrapper.text()).toContain('外部验证已过期')
    await wrapper.setProps({ items: [{ ...synced, client_check: { confirmed: true, stale: false } }] })
    setLocale('en-US', { persist: false })
    await nextTick()
    expect(wrapper.text()).toContain('External access confirmed')
    expect(fetchService).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="recent-publish-close"]').trigger('click')
    expect(recentPublish.value).toBeNull()
    expect(wrapper.find('section').exists()).toBe(false)
  })

  it('offers a selectable fallback only when clipboard access fails', async () => {
    copyText.mockRejectedValueOnce(new Error('denied')).mockResolvedValueOnce({ ok: true })
    notifyServicePublished({ service: pending, t })
    showList([pending])
    const action = messageStore.state.messages[0].actions.find(item => item.id === 'copy-address')
    await action.onClick()
    await flushPromises()
    const field = wrapper.get('[data-testid="recent-publish-manual"]').element
    expect(field.value).toBe(pending.entry.frontend_url)
    expect(field.selectionEnd - field.selectionStart).toBe(field.value.length)
    expect(messageStore.state.messages.some(item => item.text === t('ui.copy.copied'))).toBe(false)
    await wrapper.get('[data-testid="recent-publish-copy"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="recent-publish-manual"]').exists()).toBe(false)
    expect(messageStore.state.messages.some(item => item.text === t('ui.copy.copied'))).toBe(true)
  })

  it('avoids a fake endpoint when the advertised host, protocol or port is missing', () => {
    const port = { id: 7, kind: 'port', entry_agent_id: 'a', entry: { listen_host: '0.0.0.0', listen_port: 27383 } }
    notifyServicePublished({ service: port, t })
    expect(messageStore.state.messages[0].actions.map(item => item.id)).toEqual(['view-detail'])
    expect(resolvePublishedAddress(port).copy).toBe('')
    const agents = [{ id: 'a', public_host: '2001:db8::99' }]
    expect(resolvePublishedAddress(port, null, agents).copy).toBe('[2001:db8::99]:27383')
    expect(resolvePublishedAddress({ ...port, entry: { ...port.entry, listen_port_end: 27390 } }, null, agents).copy).toBe('[2001:db8::99]:27383')
    expect(resolvePublishedAddress({ ...port, entry: { listen_host: 'nas', listen_port: 70000 } }).copy).toBe('')
    expect(resolvePublishedAddress({ ...pending, entry: { frontend_url: 'other.example.com' } }).copy).toBe('')
    expect(publishProgress({ ...pending, status: '', nodes: [] }, t).title).toBe('已保存，进度待确认')
  })

  it.each([
    'http://0.0.0.0:8080', 'http://[::]:8000', 'https://[0:0:0:0:0:0:0:0]/app',
    'http://[::ffff:0.0.0.0]:8098', 'https://[::ffff:0:0]/media'
  ])(
    'omits a wildcard Web address %s from both copy actions until corrected', async frontend_url => {
      const service = { ...pending, entry: { frontend_url } }
      notifyServicePublished({ service, input: pending, t })
      showList([service])
      expect(recentPublish.value.address).toEqual({ display: '', copy: '' })
      expect(messageStore.state.messages[0].actions.map(action => action.id)).toEqual(['view-detail'])
      expect(wrapper.find('[data-testid="recent-publish-copy"]').exists()).toBe(false)
      expect(wrapper.text()).toContain(t('serviceWizard.workbench.publishedWithoutAddress'))
      const updated = { ...pending, entry: { frontend_url: 'https://[2001:db8::9]:8043/app' } }
      await wrapper.setProps({ items: [updated] })
      expect(wrapper.get('[data-testid="recent-publish-copy"]').attributes('title')).toBe(updated.entry.frontend_url)
    }
  )

  it.each(['[::ffff:0.0.0.0]', '::ffff:0:0', '0:0:0:0:0:FFFF:0000:0000'])(
    'requires a concrete advertised host for mapped wildcard port binding %s', listen_host => {
      const service = { kind: 'port', entry_agent_id: 'edge', entry: { listen_host, listen_port: 8098 } }
      const address = public_host => resolvePublishedAddress(service, null, [{ id: 'edge', public_host }]).copy
      expect(address()).toBe('')
      expect(address(listen_host)).toBe('')
      expect(address('::ffff:127.0.0.1')).toBe('')
      expect(address('::ffff:192.0.2.8')).toBe('[::ffff:c000:208]:8098')
      expect(address('edge.example.com')).toBe('edge.example.com:8098')
    }
  )

  it('does not keep disclosing data when a lookup is denied or credentials change', async () => {
    fetchService.mockRejectedValueOnce({ status: 403 })
    notifyServicePublished({ service: pending, t })
    showList([])
    await flushPromises()
    expect(wrapper.text()).toContain('已无权查看')
    expect(wrapper.text()).not.toContain(pending.name)
    expect(wrapper.find('[data-testid="recent-publish-copy"]').exists()).toBe(false)
    expect(messageStore.state.messages).toHaveLength(0)
    fetchService.mockRejectedValueOnce({ status: 503 })
    await client.refetchQueries({ queryKey: ['service', '42'] })
    await flushPromises()
    expect(wrapper.text()).not.toContain(pending.name)
    expect(wrapper.find('[data-testid="recent-publish-copy"]').exists()).toBe(false)
    setAuthToken('fixture')
    await nextTick()
    expect(recentPublish.value).toBeNull()
    expect(wrapper.find('section').exists()).toBe(false)
  })

  it('ignores old client confirmation during rollout and a late clipboard rejection after dismissal', async () => {
    const stale = { ...pending, client_check: { confirmed: true } }
    notifyServicePublished({ service: stale, t })
    showList([stale])
    expect(wrapper.text()).toContain('等待节点同步')
    expect(wrapper.text()).not.toContain('外部访问已确认')
    let failCopy
    copyText.mockReturnValueOnce(new Promise((_, reject) => { failCopy = reject }))
    await wrapper.get('[data-testid="recent-publish-copy"]').trigger('click')
    await wrapper.get('[data-testid="recent-publish-close"]').trigger('click')
    failCopy(new Error('denied'))
    await flushPromises()
    expect(messageStore.state.messages).toHaveLength(0)
    expect(wrapper.find('[data-testid="recent-publish-manual"]').exists()).toBe(false)
  })

  it('keeps only the accepted target if an off-page refresh returns another ID', async () => {
    fetchService.mockResolvedValueOnce({ ...synced, id: 88, name: 'Unrelated' })
    notifyServicePublished({ service: pending, t })
    showList([])
    await flushPromises()
    expect(wrapper.text()).toContain('进度更新失败')
    expect(wrapper.text()).not.toContain('Unrelated')
    await wrapper.get('[data-testid="recent-publish-open"]').trigger('click')
    expect(wrapper.emitted('open')[0][0].id).toBe(42)
  })
})
