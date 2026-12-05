<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '@/api/client'
import type { Catalog, OrderLine } from '@/api/types'
import { money } from '@/format'
import { useSession } from '@/stores/session'
import { useTask } from '@/composables/useTask'
import AccountRequired from '@/components/AccountRequired.vue'
import OrderFields from '@/components/OrderFields.vue'

const session = useSession()
const catalogTask = useTask()
const quoteTask = useTask()
const catalog = ref<Catalog>()
let nextKey = 0

function newRow() {
  return {
    key: nextKey++,
    line: {
      product_id: '',
      discount_code:
        catalog.value?.discounts.find((rule) => rule.code === 'NONE')?.code ??
        catalog.value?.discounts[0]?.code ??
        '',
      quantity: 1,
    } satisfies OrderLine,
  }
}

const rows = ref<ReturnType<typeof newRow>[]>([])
const quotes = ref<{ lines: { product: string; bill: number }[]; preview: string }>()
const capacity = computed(() => session.active?.slots ?? 0)
const valid = computed(() =>
  rows.value.every(({ line }) => line.product_id && line.discount_code && line.quantity > 0),
)

watch(
  rows,
  () => {
    quotes.value = undefined
  },
  { deep: true },
)

async function loadCatalog() {
  const result = await catalogTask.run(api.catalog)
  if (result) {
    catalog.value = result
    if (!rows.value.length) rows.value = [newRow(), newRow()]
  }
}

watch(
  () => session.active?.user_id,
  (id) => {
    quotes.value = undefined
    if (id && !catalog.value) void loadCatalog()
  },
  { immediate: true },
)

async function quote() {
  const account = session.active
  if (!account || quoteTask.state.busy) return
  const items = rows.value.map(({ line }) => ({ ...line }))
  const result = await quoteTask.run(() => api.quote(account.user_id, items))
  if (result) {
    quotes.value = {
      preview: result.preview,
      lines: result.bills.map((bill, index) => ({
        product:
          catalog.value?.products.find((item) => item.id === items[index]?.product_id)?.name ?? '',
        bill,
      })),
    }
  }
}
</script>

<template>
  <div class="page-shell">
    <div class="page-heading">
      <h1>Batch quotes</h1>
      <p>Get several bill estimates in one encrypted request. Quotes do not charge your wallet.</p>
    </div>

    <AccountRequired v-if="!session.active" />
    <div v-else-if="session.active.pending_activation" class="panel notice">
      <p>Finish activating this account before requesting a quote.</p>
      <RouterLink class="button" to="/">Check wallet</RouterLink>
    </div>
    <p v-else-if="catalogTask.state.busy" class="panel notice" role="status">
      Loading the catalog…
    </p>
    <div v-else-if="catalogTask.state.error" class="panel notice" role="alert">
      <p>{{ catalogTask.state.error }}</p>
      <button class="button" @click="loadCatalog">Try again</button>
    </div>
    <div v-else-if="catalog" class="split-layout batch-layout">
      <section class="panel">
        <div class="section-heading">
          <h2>Quote items</h2>
          <span class="small muted"
            >{{ rows.length }} / {{ capacity.toLocaleString('en') }} slots</span
          >
        </div>
        <form class="stack" @submit.prevent="quote">
          <fieldset :disabled="quoteTask.state.busy">
            <div
              v-for="(row, i) in rows"
              :key="row.key"
              class="quote-row"
              :aria-label="`Item ${i + 1}`"
            >
              <OrderFields v-model="row.line" :catalog="catalog" />
              <button
                class="button quiet compact"
                type="button"
                :aria-label="`Remove item ${i + 1}`"
                :disabled="rows.length === 1"
                @click="rows.splice(i, 1)"
              >
                Remove
              </button>
            </div>
          </fieldset>
          <div class="button-row">
            <button
              class="button quiet"
              type="button"
              :disabled="rows.length >= capacity || quoteTask.state.busy"
              @click="rows.push(newRow())"
            >
              + Add item
            </button>
            <button
              class="button"
              :disabled="!valid || !rows.length || quoteTask.state.busy || rows.length > capacity"
            >
              {{ quoteTask.state.busy ? 'Calculating…' : 'Calculate quotes' }}
            </button>
          </div>
          <p v-if="quoteTask.state.error" class="feedback error" role="alert">
            {{ quoteTask.state.error }}
          </p>
        </form>
      </section>

      <section class="panel" aria-live="polite">
        <h2>Quotes</h2>
        <p v-if="!quotes" class="muted">Calculated bills will appear here in the order entered.</p>
        <template v-else>
          <ol class="quote-results">
            <li v-for="(line, i) in quotes.lines" :key="i">
              <span>{{ line.product }}</span
              ><strong>{{ money(line.bill) }}</strong>
            </li>
          </ol>
          <div class="ciphertext">
            <span class="field-label">Shared ciphertext · Base64</span>
            <code>{{ quotes.preview }}</code>
          </div>
        </template>
      </section>
    </div>
  </div>
</template>
