import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { Account } from '@/api/types'

const sessionKey = 'ckks-store.selected-account'

export const useSession = defineStore('session', () => {
  const accounts = ref<Account[]>([])
  const selected = ref(sessionStorage.getItem(sessionKey) ?? '')
  const active = computed(() =>
    accounts.value.find((account) => account.user_id === selected.value),
  )
  const loading = ref(true)
  const error = ref('')

  function select(id: string) {
    selected.value = id
    if (id) sessionStorage.setItem(sessionKey, id)
    else sessionStorage.removeItem(sessionKey)
  }

  function save(account: Account) {
    accounts.value = [
      ...accounts.value.filter((item) => item.user_id !== account.user_id),
      account,
    ].sort((a, b) => a.user_id.localeCompare(b.user_id))
  }

  async function refresh() {
    error.value = ''
    loading.value = true
    try {
      accounts.value = await api.accounts()
      if (selected.value && !active.value) select('')
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : 'Could not read local accounts.'
    } finally {
      loading.value = false
    }
  }

  return { accounts, selected, active, loading, error, select, save, refresh }
})
