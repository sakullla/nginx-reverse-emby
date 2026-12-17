// Shared state helpers for the data-driven first-run onboarding checklist.
// Keeps the storage key (`onboarding.checklist.v1`) and shape in sync with
// SettingsAbout.vue so both the Help drawer and About page can reopen it.
import { usePreference } from '../../hooks/usePreference'

export const ONBOARDING_CHECKLIST_KEY = 'onboarding.checklist.v1'

export const DEFAULT_ONBOARDING_STATE = Object.freeze({
  started: false,
  dismissed: false,
  verifyDone: false,
  httpsDone: false,
  reopened: false
})

export function normalizeOnboardingState(raw) {
  const source = raw && typeof raw === 'object' ? raw : {}
  return {
    started: source.started === true,
    dismissed: source.dismissed === true,
    verifyDone: source.verifyDone === true,
    httpsDone: source.httpsDone === true,
    reopened: source.reopened === true
  }
}

export function useOnboardingPreference() {
  return usePreference(ONBOARDING_CHECKLIST_KEY, DEFAULT_ONBOARDING_STATE)
}

export function reopenOnboardingChecklist(pref = useOnboardingPreference()) {
  pref.value = {
    started: true,
    dismissed: false,
    verifyDone: false,
    httpsDone: false,
    reopened: true
  }
}

export function dismissOnboardingChecklist(pref = useOnboardingPreference()) {
  const current = normalizeOnboardingState(pref.value)
  pref.value = {
    ...current,
    dismissed: true,
    reopened: false
  }
}
