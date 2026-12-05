import { shallowRef } from 'vue'
import { defineStore } from 'pinia'
import type { Amount, Receipt } from '@/api/types'
import { useTask } from '@/composables/useTask'

function accountWrite<Result>(key: string, recoveryMessage: string) {
  const task = useTask()
  const result = shallowRef<Result>()
  if (sessionStorage.getItem(key)) {
    task.state.uncertain = true
    task.state.error = recoveryMessage
  }

  async function run(action: () => Promise<Result>) {
    if (task.state.busy || task.state.uncertain) return
    sessionStorage.setItem(key, '1')
    result.value = undefined
    const response = await task.run(action)
    if (response !== undefined) result.value = response
    if (!task.state.uncertain) sessionStorage.removeItem(key)
  }

  function reconcile() {
    if (!task.state.uncertain) return
    task.state.uncertain = false
    task.state.error = ''
    sessionStorage.removeItem(key)
  }

  return { state: task.state, result, run, reconcile }
}

function newAccountWrites(id: string) {
  const prefix = `ckks-store.write.${encodeURIComponent(id)}`
  return {
    topup: accountWrite<{ balance: Amount }>(
      `${prefix}.topup`,
      'Check the wallet balance before retrying the last top-up.',
    ),
    purchase: accountWrite<Receipt>(
      `${prefix}.purchase`,
      'Check transaction history before retrying the last purchase.',
    ),
  }
}

export const useWrites = defineStore('writes', () => {
  const accounts = new Map<string, ReturnType<typeof newAccountWrites>>()
  function forAccount(id: string) {
    const existing = accounts.get(id)
    if (existing) return existing
    const writes = newAccountWrites(id)
    accounts.set(id, writes)
    return writes
  }
  return { forAccount }
})
