import { computed, ref } from 'vue'

let nextModalId = 0
const modalStack = ref([])

export function createModalId(prefix = 'modal') {
  nextModalId += 1
  return `${prefix}-${nextModalId}`
}

export function pushModal(id) {
  if (!id) return
  const index = modalStack.value.indexOf(id)
  if (index !== -1) {
    modalStack.value = [
      ...modalStack.value.slice(0, index),
      ...modalStack.value.slice(index + 1),
      id,
    ]
    return
  }
  modalStack.value = [...modalStack.value, id]
}

export function removeModal(id) {
  if (!id) return
  const index = modalStack.value.indexOf(id)
  if (index === -1) return
  modalStack.value = [
    ...modalStack.value.slice(0, index),
    ...modalStack.value.slice(index + 1),
  ]
}

export function isTopModal(id) {
  return modalStack.value.length > 0 && modalStack.value[modalStack.value.length - 1] === id
}

export function hasOpenModal() {
  return modalStack.value.length > 0
}

export function getModalStackDepth(id) {
  const index = modalStack.value.indexOf(id)
  return index === -1 ? 0 : index
}

export function resetModalStack() {
  modalStack.value = []
}

export function useModalStack(prefix = 'modal') {
  const id = createModalId(prefix)
  const isTop = computed(() => isTopModal(id))
  const depth = computed(() => getModalStackDepth(id))
  const hasAnyOpen = computed(() => modalStack.value.length > 0)

  function register() {
    pushModal(id)
  }

  function unregister() {
    removeModal(id)
  }

  return {
    id,
    isTop,
    depth,
    hasAnyOpen,
    register,
    unregister,
    isTopModal: () => isTopModal(id),
    hasOpenModal,
  }
}
