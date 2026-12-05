import { reactive } from 'vue'
import { ClientError } from '@/api/client'

export function useTask() {
  const state = reactive({ busy: false, error: '', uncertain: false })

  async function run<T>(action: () => Promise<T>): Promise<T | undefined> {
    if (state.busy) return
    state.busy = true
    state.error = ''
    state.uncertain = false
    try {
      return await action()
    } catch (error) {
      state.error = error instanceof Error ? error.message : 'Something went wrong. Try again.'
      state.uncertain = error instanceof ClientError && error.uncertain
    } finally {
      state.busy = false
    }
  }

  return { state, run }
}
