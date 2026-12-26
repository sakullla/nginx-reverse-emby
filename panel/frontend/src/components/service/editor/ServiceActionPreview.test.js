import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { previewService } from '../../../api'
import ServiceActionPreview from './ServiceActionPreview.vue'

vi.mock('../../../api', () => ({ previewService: vi.fn() }))

const services = Array.from({ length: 5 }, (_, i) => ({ id: i + 1, name: 'Service ' + (i + 1), version: 'v' + (i + 1) }))
let wrapper

function control(id) {
  return document.querySelector(`[data-testid="${id}"]`)
}

function plan(id) {
  return { valid: true, plan_token: 'plan-' + id, impact: { affected_agents: ['node-' + id] } }
}

beforeEach(() => {
  previewService.mockReset()
  wrapper = mount(ServiceActionPreview, { attachTo: document.body })
})

afterEach(() => {
  wrapper.unmount()
  document.body.innerHTML = ''
})

describe('Service action review', () => {
  it('bounds concurrent previews, keeps selection order and binds out-of-order results to their own services', async () => {
    const jobs = new Map()
    previewService.mockImplementation((_, { id }) => new Promise(resolve => jobs.set(id, () => resolve(plan(id)))))
    const decision = wrapper.vm.review(services, 'disable')
    await flushPromises()
    expect([...jobs.keys()]).toEqual([1, 2, 3])
    expect(control('apply-service-action').disabled).toBe(true)
    jobs.get(3)()
    jobs.get(1)()
    await flushPromises()
    expect([...jobs.keys()]).toEqual([1, 2, 3, 4, 5])
    expect(document.querySelector('progress').value).toBe(2)
    jobs.get(5)()
    jobs.get(2)()
    jobs.get(4)()
    await flushPromises()
    const ids = Array.from(document.querySelectorAll('[data-testid^="service-review-"]'), row => row.dataset.testid)
    expect(ids).toEqual(services.map(item => 'service-review-' + item.id))
    control('apply-service-action').click()
    expect(await decision).toEqual({ 1: 'plan-1', 2: 'plan-2', 3: 'plan-3', 4: 'plan-4', 5: 'plan-5' })
  })

  it('blocks partial submission and retries just the failed preview without rendering raw responses', async () => {
    previewService.mockResolvedValueOnce(plan(1))
      .mockResolvedValueOnce({ valid: false, errors: [{ field: 'backends', message: 'untrusted-backend-data' }] })
      .mockResolvedValueOnce(plan(2))
    const decision = wrapper.vm.review(services.slice(0, 2), 'retry')
    await flushPromises()
    expect(control('apply-service-action')).toBeNull()
    expect(document.body.textContent).not.toContain('untrusted-backend-data')
    document.querySelector('[aria-pressed="false"]').click()
    await flushPromises()
    expect(control('service-review-1')).toBeNull()
    expect(control('service-review-2')).toBeTruthy()
    control('retry-service-review').click()
    await flushPromises()
    expect(previewService.mock.calls.map(([, opts]) => opts.id)).toEqual([1, 2, 2])
    expect(control('service-review-1')).toBeTruthy()
    control('apply-service-action').click()
    expect(await decision).toEqual({ 1: 'plan-1', 2: 'plan-2' })
  })

  it('aborts requests on cancel, skips queued services and keeps late results out of the next review', async () => {
    const finish = []
    previewService.mockImplementation((_, { id }) => new Promise(done => finish.push(() => done(plan(id)))))
    const first = wrapper.vm.review(services, 'disable')
    await flushPromises()
    document.querySelector('.modal__close').click()
    expect(await first).toBeNull()
    expect(previewService.mock.calls.every(([, opts]) => opts.signal.aborted)).toBe(true)
    await flushPromises()
    previewService.mockResolvedValueOnce(plan(5))
    const next = wrapper.vm.review(services[4], 'enable')
    finish.forEach(done => done())
    await flushPromises()
    expect(previewService.mock.calls.map(([, opts]) => opts.id)).toEqual([1, 2, 3, 5])
    expect(control('service-review-1')).toBeNull()
    control('apply-service-action').click()
    expect(await next).toBe('plan-5')
  })
})
