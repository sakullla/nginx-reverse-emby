import { getCurrentInstance, inject } from 'vue'
import * as VueRouter from 'vue-router'

// Dialogs can also run in standalone hosts without Vue Router.
export function useOptionalRouter() {
  if (Object.prototype.hasOwnProperty.call(VueRouter, 'routerKey') && VueRouter.routerKey) {
    const router = inject(VueRouter.routerKey, null)
    if (router) return router
  } else if (typeof VueRouter.useRouter === 'function') {
    return VueRouter.useRouter()
  }
  return getCurrentInstance()?.appContext?.config?.globalProperties?.$router || null
}
