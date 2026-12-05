<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '@/api/client'
import type { HistoryEntry } from '@/api/types'
import { useSession } from '@/stores/session'
import { useWrites } from '@/stores/writes'
import { useTask } from '@/composables/useTask'
import AccountRequired from '@/components/AccountRequired.vue'
import AmountView from '@/components/AmountView.vue'

const session = useSession()
const task = useTask()
const writes = useWrites()
const history = ref<HistoryEntry[]>()
const quantity = new Intl.NumberFormat('en', { maximumFractionDigits: 6 })

async function refresh() {
  const account = session.active
  if (!account || task.state.busy) return
  const purchase = writes.forAccount(account.user_id).purchase
  const uncertain = purchase.state.uncertain
  const entries = await task.run(() => api.history(account.user_id))
  if (entries && session.active?.user_id === account.user_id) {
    history.value = entries
    if (uncertain && entries.every((entry) => entry.bill && entry.details)) purchase.reconcile()
  }
}

watch(
  () => session.active?.user_id,
  () => {
    history.value = undefined
    void refresh()
  },
  { immediate: true },
)
</script>

<template>
  <div class="page-shell">
    <div class="page-heading">
      <h1>Transaction history</h1>
      <p>Review bills and purchase details decrypted from your account’s saved records.</p>
    </div>

    <AccountRequired v-if="!session.active" />
    <section v-else class="panel history-panel">
      <div class="section-heading">
        <h2>Purchases</h2>
        <button class="button compact" :disabled="task.state.busy" @click="refresh">
          {{ task.state.busy ? 'Loading…' : 'Refresh' }}
        </button>
      </div>
      <p v-if="task.state.error" class="feedback error" role="alert">{{ task.state.error }}</p>
      <p v-else-if="task.state.busy && !history" class="muted" role="status">
        Checking transaction history…
      </p>
      <p v-else-if="history?.length === 0" class="muted">No purchases recorded yet.</p>
      <ol v-if="history?.length" class="history-list">
        <li v-for="(record, index) in history" :key="`${record.transaction_id}-${index}`">
          <div class="history-details">
            <h3>{{ record.details?.product ?? 'Unreadable purchase details' }}</h3>
            <p v-if="record.details" class="muted">
              Quantity {{ quantity.format(record.details.quantity) }} ·
              {{ record.details.discount }}
            </p>
            <p class="small muted">Transaction {{ record.transaction_id }}</p>
            <div class="ciphertext">
              <span class="field-label">Encrypted details · Base64</span>
              <code>{{ record.metadata_preview || 'Unavailable' }}</code>
            </div>
          </div>
          <AmountView v-if="record.bill" label="Decrypted bill" :amount="record.bill" />
          <p v-else class="muted">The bill could not be decrypted.</p>
        </li>
      </ol>
    </section>
  </div>
</template>
