<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '@/api/client'
import type { Amount } from '@/api/types'
import { useSession } from '@/stores/session'
import { useWrites } from '@/stores/writes'
import { useTask } from '@/composables/useTask'
import AccountRequired from '@/components/AccountRequired.vue'
import AmountView from '@/components/AmountView.vue'

const session = useSession()
const check = useTask()
const writes = useWrites()
const topup = computed(() => writes.forAccount(session.active?.user_id ?? '').topup)
const topupResult = computed(() => topup.value.result.value)
const balance = ref<Amount>()
const amount = ref<number | string>('')

async function refresh() {
  const account = session.active
  if (!account || check.state.busy) return
  const uncertain = topup.value.state.uncertain
  const result = await check.run(() => api.balance(account.user_id))
  if (result && session.active?.user_id === account.user_id) {
    session.save(result.account)
    balance.value = result.balance
    if (uncertain) topup.value.reconcile()
  }
}

async function addFunds() {
  const account = session.active
  if (account) await topup.value.run(() => api.topup(account.user_id, Number(amount.value)))
}

watch(topupResult, (result) => {
  if (result) {
    balance.value = result.balance
    amount.value = ''
  }
})

watch(
  () => session.active?.user_id,
  () => {
    balance.value = undefined
    void refresh()
  },
  { immediate: true },
)
</script>

<template>
  <div class="page-shell">
    <div class="page-heading">
      <h1>Wallet</h1>
      <p>Check your encrypted balance and add funds for purchases.</p>
    </div>

    <AccountRequired v-if="!session.active" />
    <div v-else class="split-layout">
      <section class="panel balance-panel">
        <div class="section-heading">
          <h2>Balance</h2>
          <button
            class="button compact"
            type="button"
            :disabled="check.state.busy || topup.state.busy"
            @click="refresh"
          >
            {{ check.state.busy ? 'Checking…' : 'Refresh' }}
          </button>
        </div>
        <AmountView v-if="balance" label="Decrypted balance" :amount="balance" balance />
        <p v-else-if="check.state.busy" class="muted" role="status">Checking your balance…</p>
        <p v-else-if="!check.state.error" class="muted">Refresh to check your balance.</p>
        <p v-if="check.state.error" class="feedback error" role="alert">{{ check.state.error }}</p>
        <p v-if="session.active.pending_activation" class="feedback" role="status">
          Activation is pending. Your keys are saved on this device.
          <RouterLink to="/accounts">Manage account</RouterLink>
        </p>
      </section>

      <section class="panel">
        <h2>Top up</h2>
        <form class="stack" @submit.prevent="addFunds">
          <label
            >Amount (IDR)
            <input
              v-model.number="amount"
              type="number"
              min="0"
              step="any"
              placeholder="0.00"
              required
            />
          </label>
          <button
            class="button"
            :disabled="
              topup.state.busy ||
              check.state.busy ||
              topup.state.uncertain ||
              session.active.pending_activation ||
              !(Number(amount) > 0)
            "
          >
            {{ topup.state.busy ? 'Adding funds…' : 'Add funds' }}
          </button>
          <p v-if="topup.state.error" class="feedback error" role="alert">
            {{ topup.state.error }}
          </p>
          <p v-if="topupResult" class="feedback success" role="status">Funds added.</p>
        </form>
      </section>
    </div>
    <div class="page-actions">
      <RouterLink class="text-link" to="/shop"
        >Browse the shop <span aria-hidden="true">↗</span></RouterLink
      >
      <RouterLink class="text-link" to="/history"
        >Transaction history <span aria-hidden="true">↗</span></RouterLink
      >
    </div>
  </div>
</template>
