import { ref } from 'vue'
import { serviceReadBlocked } from '../../api/serviceModel.js'

// A missing alert feed or CA list must not hide the endpoint inventory.
// A late refresh must not replace a later retry.
export function usePkiSection(fetchItems) {
  const items = ref([])
  const loading = ref(false)
  const failed = ref(false)
  let sequence = 0

  async function load() {
    const request = ++sequence
    loading.value = true
    try {
      const result = await fetchItems()
      if (request !== sequence) return
      items.value = result
      failed.value = false
    } catch (error) {
      if (request !== sequence) return
      if (serviceReadBlocked(error)) items.value = []
      failed.value = true
    } finally {
      if (request === sequence) loading.value = false
    }
  }

  function reset() {
    sequence += 1
    loading.value = false
    failed.value = false
    items.value = []
  }

  return { items, loading, failed, load, reset }
}
