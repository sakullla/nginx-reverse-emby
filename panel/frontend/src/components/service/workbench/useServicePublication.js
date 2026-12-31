import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { credentialVersion } from '../../../api/authState'
import { newServiceIdempotencyKey } from '../../../api/serviceModel'
import { useCreateService } from '../../../hooks/useServices'
import { useI18n } from '../../../i18n'
import { rememberEntryAgent } from '../composer/serviceTemplates'
import { protectionError } from '../editor/serviceChanges'
import { isUncertainPublish } from './publishError'
import { notifyServicePublished } from './publishFeedback'

// Both /services/new and the drawer replay an uncertain write with its
// original body and key. Only a definitive rejection allows a new request.
export function useServicePublication({ onCreated, onViewService }) {
  const { t, isEnglish } = useI18n()
  const create = useCreateService({ notify: false })
  const saving = ref(false)
  const submitted = ref(false)
  const serverErrors = ref({})
  const submitError = ref('')
  const idempotencyKey = ref(newServiceIdempotencyKey())
  const unresolved = shallowRef(null)
  const uncertain = computed(() => Boolean(unresolved.value))
  let session = 0
  onScopeDispose(() => { session += 1 })

  function clearErrors() {
    serverErrors.value = {}
    submitError.value = ''
  }

  function resetPublication() {
    session += 1
    clearErrors()
    saving.value = false
    submitted.value = false
    unresolved.value = null
    idempotencyKey.value = newServiceIdempotencyKey()
  }

  async function publish(payload) {
    if (saving.value || submitted.value) return
    const current = session
    const identity = credentialVersion.value
    const isCurrent = () => current === session && identity === credentialVersion.value
    const request = unresolved.value || { input: payload.input, agents: payload.agents }
    const { input, agents } = request
    saving.value = true
    clearErrors()
    let result
    try {
      result = await create.mutateAsync({ input, idempotencyKey: idempotencyKey.value })
      if (!isCurrent()) return
      if (!result?.service?.id) {
        unresolved.value = request
        return
      }
    } catch (error) {
      if (!isCurrent()) return
      if (isUncertainPublish(error)) {
        unresolved.value = request
        return
      }
      unresolved.value = null
      idempotencyKey.value = newServiceIdempotencyKey()
      if (error?.fieldErrors && Object.keys(error.fieldErrors).length) {
        serverErrors.value = { ...error.fieldErrors }
      } else {
        submitError.value = error?.conflict
          ? protectionError(error, isEnglish.value)
          : error?.message || String(error)
      }
      return
    } finally {
      if (current === session) saving.value = false
    }

    // Navigation or rendering failures after acceptance are not write errors.
    submitted.value = true
    unresolved.value = null
    rememberEntryAgent(input.entry_agent_id)
    const service = result.service
    notifyServicePublished({ service, input, agents, t, onViewService })
    await onCreated({ service, result })
  }

  return {
    saving, submitted, serverErrors, submitError, uncertain,
    idempotencyKey, publish, clearErrors, resetPublication
  }
}
