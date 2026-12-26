import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { t } from '../i18n'
import * as api from '../api'
import { messageStore } from '../stores/messages'

function invalidateEgressProfiles(qc) {
  qc.invalidateQueries({ queryKey: ['egress-profiles'] })
  qc.invalidateQueries({ queryKey: ['agents'] })
}

export function useEgressProfiles() {
  return useQuery({
    queryKey: ['egress-profiles'],
    queryFn: () => api.fetchEgressProfiles()
  })
}

export function useCreateEgressProfile() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload) => api.createEgressProfile(payload),
    onSuccess: () => {
      invalidateEgressProfiles(qc)
      messageStore.success(t('infra.egress.created'))
    }
  })
}

export function useUpdateEgressProfile() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...payload }) => api.updateEgressProfile(id, payload),
    onSuccess: () => {
      invalidateEgressProfiles(qc)
      messageStore.success(t('infra.egress.saved'))
    }
  })
}

export function useDeleteEgressProfile() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id) => api.deleteEgressProfile(id),
    onSuccess: () => {
      invalidateEgressProfiles(qc)
      messageStore.success(t('infra.egress.deleted'))
    }
  })
}
