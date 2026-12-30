import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import BaseModal from '../base/BaseModal.vue'
import RepositorySourceForm from './RepositorySourceForm.vue'
import { resetModalStack } from '../../composables/useModalStack'

const mounted = []
function track(wrapper) {
  mounted.push(wrapper)
  return wrapper
}

function mountForm(props = {}, options = {}) {
  return track(mount(RepositorySourceForm, {
    attachTo: document.body,
    props,
    global: {
      stubs: {
        Teleport: true,
        ...(options.stubs || {})
      }
    }
  }))
}

afterEach(() => {
  while (mounted.length) mounted.pop().unmount()
  resetModalStack()
  document.body.innerHTML = ''
})

describe('RepositorySourceForm', () => {
  it('creates a plugin source pinned to a tag with optional credential references', async () => {
    const wrapper = mountForm()

    await wrapper.get('#repository-id').setValue('team-waf')
    await wrapper.get('#repository-name').setValue('Team WAF')
    await wrapper.get('#repository-url').setValue('https://git.example.com/team/waf.git')
    await wrapper.get('[data-field="purpose"] input[value="plugin"]').setValue()
    await wrapper.get('[data-field="ref-kind"]').setValue('tag')
    await wrapper.get('#repository-ref').setValue('v1.4.0')
    await wrapper.get('#repository-credential').setValue('secret://git/team')
    await wrapper.get('#repository-signer-key').setValue('release-key')
    await wrapper.get('#repository-signer-secret').setValue('secret://signing/team')
    await wrapper.get('#repository-refresh').setValue('30m')
    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('save')).toEqual([[
      {
        id: 'team-waf',
        name: 'Team WAF',
        url: 'https://git.example.com/team/waf.git',
        purpose: 'plugin',
        ref_kind: 'tag',
        ref_name: 'v1.4.0',
        credential_ref: 'secret://git/team',
        signer_key_id: 'release-key',
        signer_secret_ref: 'secret://signing/team',
        refresh_interval: '30m'
      }
    ]])
  })

  it('suggests an identity from HTTPS URLs but preserves manual edits and separate tag and branch drafts', async () => {
    const wrapper = mountForm()
    const url = wrapper.get('#repository-url')
    await url.setValue('https://git.example.com/team/my_plugin.git')
    await url.trigger('blur')
    expect(wrapper.get('#repository-name').element.value).toBe('my_plugin')
    expect(wrapper.get('#repository-id').element.value).toBe('my-plugin')
    await wrapper.get('#repository-name').setValue('Team Plugin')
    await url.setValue('https://git.example.com/team/plugin-v2.git')
    await url.trigger('blur')
    expect(wrapper.get('#repository-name').element.value).toBe('Team Plugin')
    expect(wrapper.get('#repository-id').element.value).toBe('plugin-v2')

    await wrapper.get('#repository-ref').setValue('development')
    const kind = wrapper.get('[data-field="ref-kind"]')
    await kind.setValue('tag')
    expect(wrapper.get('#repository-ref').element.value).toBe('')
    await wrapper.get('#repository-ref').setValue('v3')
    await kind.setValue('branch')
    expect(wrapper.get('#repository-ref').element.value).toBe('development')
    await kind.setValue('tag')
    expect(wrapper.get('#repository-ref').element.value).toBe('v3')
  })

  it('rejects URL credentials, reserved IDs and invalid Git references before sending', async () => {
    const wrapper = mountForm()
    await wrapper.get('#repository-url').setValue('https://user:example@git.example.com/market.git')
    await wrapper.get('#repository-id').setValue('official')
    await wrapper.get('#repository-name').setValue('Team')
    await wrapper.get('#repository-ref').setValue('refs/heads/main')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.get('#repository-url-error').text()).toContain('HTTPS')
    expect(wrapper.get('#repository-id-error').text()).toContain('official')
    expect(wrapper.get('#repository-ref-error').text()).toContain('refs/')
    expect(document.activeElement).toBe(wrapper.get('#repository-url').element)
  })

  it('uses interval presets and sends a credential removal only while checked', async () => {
    const wrapper = mountForm({ source: {
      id: 'team', name: 'Team', url: 'https://git.example.com/team.git', ref_name: 'main',
      config_revision: 4, refresh_interval_ns: 3600000000000, credential_configured: true, signer_key_id: 'team-release'
    } })
    await wrapper.get('#repository-refresh').setValue('oops')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('[data-test="refresh-preset-15m"]').trigger('click')
    expect(wrapper.find('#repository-refresh-error').exists()).toBe(false)
    await wrapper.get('.repository-form__check input').setValue(true)
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('save')[0][0]).toMatchObject({ config_revision: 4, credential_ref: '', refresh_interval: '15m' })
    expect(wrapper.emitted('save')[0][0]).not.toHaveProperty('signer_secret_ref')
    await wrapper.get('.repository-form__check input').setValue(false)
    await wrapper.get('[data-test="refresh-preset-manual"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('save')[1][0].refresh_interval).toBe('0s')
    expect(wrapper.emitted('save')[1][0]).not.toHaveProperty('credential_ref')
  })

  it('opens optional settings to focus a bad duration and submits zero when disabling automatic refresh', async () => {
    const wrapper = mountForm({ source: {
      id: 'team', name: 'Team', url: 'https://git.example.com/team.git',
      ref_name: 'main', config_revision: 3, refresh_interval_ns: 3600000000000
    } })
    await wrapper.get('#repository-refresh').setValue('10')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.get('details').element.open).toBe(true)
    expect(document.activeElement).toBe(wrapper.get('#repository-refresh').element)
    await wrapper.get('#repository-refresh').setValue('')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('save')[0][0].refresh_interval).toBe('0s')
    await wrapper.get('#repository-refresh').setValue('1h15m')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.emitted('save')[1][0].refresh_interval).toBe('1h15m')
  })

  it('never hydrates write-only credentials and omits them when an edit leaves them blank', async () => {
    const source = {
      id: 'market',
      name: 'Market',
      url: 'https://git.example.com/market.git',
      purpose: 'market',
      ref_kind: 'branch',
      ref_name: 'main',
      credential_configured: true,
      signer_key_id: 'market-key',
      signer_fingerprint: 'SHA256:abc',
      refresh_interval_ns: 3600000000000,
      current_resolved_oid: 'a'.repeat(40),
      config_revision: 7
    }
    const wrapper = mountForm({ source })

    expect(wrapper.get('#repository-credential').element.value).toBe('')
    expect(wrapper.get('#repository-signer-secret').element.value).toBe('')
    await wrapper.get('form').trigger('submit')

    const payload = wrapper.emitted('save')[0][0]
    expect(payload).not.toHaveProperty('id')
    expect(payload).not.toHaveProperty('credential_ref')
    expect(payload).not.toHaveProperty('signer_key_id')
    expect(payload).not.toHaveProperty('signer_secret_ref')
    expect(payload).not.toHaveProperty('current_resolved_oid')
    expect(payload.config_revision).toBe(7)
    expect(payload.refresh_interval).toBe('1h')
  })

  it('uses an explicit checkbox to clear the configured Git credential', async () => {
    const wrapper = mountForm({
      source: {
        id: 'market',
        name: 'Market',
        url: 'https://git.example.com/market.git',
        purpose: 'market',
        ref_kind: 'branch',
        ref_name: 'main',
        credential_configured: true,
        signer_key_id: 'market-key',
        signer_fingerprint: 'SHA256:abc',
        config_revision: 4
      }
    })

    const checks = wrapper.findAll('input[type="checkbox"]')
    await checks[0].setValue(true)
    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('save')[0][0]).toMatchObject({
      credential_ref: ''
    })
    expect(wrapper.emitted('save')[0][0]).not.toHaveProperty('signer_secret_ref')
  })

  it('shows inline FieldError and focuses signer secret when changing the signer key', async () => {
    const wrapper = mountForm({
      source: {
        id: 'market',
        name: 'Market',
        url: 'https://git.example.com/market.git',
        purpose: 'market',
        ref_kind: 'branch',
        ref_name: 'main',
        signer_key_id: 'old-key',
        signer_fingerprint: 'SHA256:abc',
        config_revision: 4
      }
    })

    await wrapper.get('#repository-signer-key').setValue('new-key')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.emitted('save')).toBeUndefined()
    const errorEl = wrapper.get('#repository-signer-secret-error')
    expect(errorEl.text()).toContain('更换签名密钥 ID 时必须同时提供签名密钥引用')
    const secretInput = wrapper.get('#repository-signer-secret')
    expect(secretInput.attributes('aria-invalid')).toBe('true')
    expect(secretInput.attributes('aria-describedby')).toBe(errorEl.attributes('id'))
    expect(document.activeElement).toBe(secretInput.element)
  })

  it('shows inline FieldError for signer key and secret on create and focuses first invalid field', async () => {
    const wrapper = mountForm()
    await wrapper.get('#repository-id').setValue('team-market')
    await wrapper.get('#repository-name').setValue('Team Market')
    await wrapper.get('#repository-url').setValue('https://git.example.com/team/market.git')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.emitted('save')).toBeUndefined()
    const keyError = wrapper.get('#repository-signer-key-error')
    const secretError = wrapper.get('#repository-signer-secret-error')
    expect(keyError.text()).toContain('请输入签名密钥 ID')
    expect(secretError.text()).toContain('请输入签名密钥引用')
    expect(wrapper.get('#repository-signer-key').attributes('aria-invalid')).toBe('true')
    expect(wrapper.get('#repository-signer-key').attributes('aria-describedby')).toBe(keyError.attributes('id'))
    expect(wrapper.get('#repository-signer-secret').attributes('aria-invalid')).toBe('true')
    expect(wrapper.get('#repository-signer-secret').attributes('aria-describedby')).toBe(secretError.attributes('id'))
    expect(document.activeElement).toBe(wrapper.get('#repository-signer-key').element)

    // Typing into the field clears its inline error.
    await wrapper.get('#repository-signer-key').setValue('release-key')
    expect(wrapper.find('#repository-signer-key-error').exists()).toBe(false)
  })

  it('auto-focuses the first invalid field across required inputs in visual order', async () => {
    const wrapper = mountForm()
    await wrapper.get('[data-test="repository-form-submit"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('#repository-id-error').text()).toContain('请输入仓库源标识')
    expect(wrapper.get('#repository-name-error').text()).toContain('请输入仓库源名称')
    expect(wrapper.get('#repository-url-error').text()).toContain('请输入 Git URL')
    expect(document.activeElement).toBe(wrapper.get('#repository-url').element)

    await wrapper.get('#repository-url').setValue('https://git.example.com')
    await wrapper.get('[data-test="repository-form-submit"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('#repository-id').element)
    await wrapper.get('#repository-id').setValue('team-a')
    await wrapper.get('[data-test="repository-form-submit"]').trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('#repository-name').element)
  })

  it('fails closed when an edit source has no observed config revision', async () => {
    const wrapper = mountForm({
      source: {
        id: 'market',
        name: 'Market',
        url: 'https://git.example.com/market.git',
        purpose: 'market',
        ref_kind: 'branch',
        ref_name: 'main',
        signer_key_id: 'market-key'
      }
    })

    await wrapper.get('form').trigger('submit')

    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.get('[data-test="repository-error-submit"]').text()).toContain('仓库源版本信息无效')
  })

  it('uses BaseButton Nova classes without legacy btn-* classes and closes immediately when clean', async () => {
    const wrapper = mountForm()
    expect(wrapper.find('.btn-primary').exists()).toBe(false)
    expect(wrapper.find('.btn-secondary').exists()).toBe(false)
    expect(wrapper.get('[data-test="repository-form-submit"]').classes()).toContain('btn--primary')
    expect(wrapper.get('[data-test="repository-form-cancel"]').classes()).toContain('btn--secondary')

    await wrapper.get('[data-test="repository-form-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('cancel')).toHaveLength(1)
    expect(wrapper.find('[data-test="repository-form-unsaved-confirm"]').exists()).toBe(false)
  })

  it('protects unsaved edits via ConfirmDialog on cancel and Escape and blocks closing while saving', async () => {
    const wrapper = mountForm()
    await wrapper.get('#repository-name').setValue('Draft Name')

    // Escape opens unsaved confirm dialog instead of immediately closing.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(wrapper.find('[data-test="repository-form-unsaved-confirm"]').exists()).toBe(true)
    expect(wrapper.emitted('cancel')).toBeUndefined()

    // Continuing editing keeps the form open.
    await wrapper.get('[data-test="confirm-dialog-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="repository-form-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('cancel')).toBeUndefined()

    // While saving, Escape and close are blocked.
    await wrapper.setProps({ saving: true })
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()
    expect(wrapper.find('[data-test="repository-form-unsaved-confirm"]').exists()).toBe(false)
    expect(wrapper.emitted('cancel')).toBeUndefined()

    // Once not saving, cancelling dirty form asks for confirmation and closes on confirm.
    await wrapper.setProps({ saving: false })
    await wrapper.get('[data-test="repository-form-cancel"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="repository-form-unsaved-confirm"]').exists()).toBe(true)
    await wrapper.get('[data-test="confirm-dialog-confirm"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('cancel')).toHaveLength(1)
  })

  it('participates in nested BaseModal stack so Escape only targets the top modal', async () => {
    const wrapper = track(mount({
      components: { BaseModal, RepositorySourceForm },
      data() {
        return { parentOpen: true, formOpen: true }
      },
      template: `
        <BaseModal v-model="parentOpen" title="父弹窗" data-test="parent-modal">
          <p>列表</p>
          <RepositorySourceForm
            v-if="formOpen"
            :model-value="formOpen"
            @cancel="formOpen = false"
          />
        </BaseModal>
      `
    }, { attachTo: document.body }))
    await nextTick()

    expect(document.querySelector('[data-test="parent-modal"]')).not.toBeNull()
    expect(document.querySelector('[data-test="repository-source-form"]')).not.toBeNull()

    // Escape closes the clean child form modal while keeping the parent modal open.
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()

    expect(wrapper.vm.formOpen).toBe(false)
    expect(wrapper.vm.parentOpen).toBe(true)
    expect(document.querySelector('[data-test="parent-modal"]')).not.toBeNull()
  })
})
