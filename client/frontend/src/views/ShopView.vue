<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { api } from '@/api/client'
import type { Catalog, OrderLine } from '@/api/types'
import { money } from '@/format'
import { useSession } from '@/stores/session'
import { useWrites } from '@/stores/writes'
import { useTask } from '@/composables/useTask'
import AmountView from '@/components/AmountView.vue'
import OrderFields from '@/components/OrderFields.vue'

const session = useSession()
const catalogTask = useTask()
const writes = useWrites()
const purchaseTask = computed(() => writes.forAccount(session.active?.user_id ?? '').purchase)
const catalog = ref<Catalog>()
const form = ref<HTMLElement>()
const order = ref<OrderLine>({ product_id: '', discount_code: 'NONE', quantity: 1 })
const receipt = computed(() => purchaseTask.value.result.value)
const selectedProduct = computed(() =>
  catalog.value?.products.find((item) => item.id === order.value.product_id),
)

async function loadCatalog() {
  const result = await catalogTask.run(api.catalog)
  if (result) {
    catalog.value = result
    order.value.discount_code =
      result.discounts.find((rule) => rule.code === 'NONE')?.code ?? result.discounts[0]?.code ?? ''
  }
}
onMounted(loadCatalog)

async function chooseProduct(id: string) {
  order.value.product_id = id
  if (!purchaseTask.value.state.uncertain) purchaseTask.value.state.error = ''
  await nextTick()
  form.value?.focus()
}

async function purchase() {
  const account = session.active
  if (account) await purchaseTask.value.run(() => api.purchase(account.user_id, order.value))
}
</script>

<template>
  <div class="page-shell">
    <div class="page-heading">
      <h1>Shop</h1>
      <p>
        Choose a product, quantity, and discount. The store calculates the bill on encrypted data.
      </p>
    </div>

    <div class="split-layout shop-layout">
      <section aria-label="Catalog">
        <p v-if="catalogTask.state.busy" class="panel notice" role="status">Loading the catalog…</p>
        <div v-else-if="catalogTask.state.error" class="panel notice" role="alert">
          <p>{{ catalogTask.state.error }}</p>
          <button class="button" @click="loadCatalog">Try again</button>
        </div>
        <p v-else-if="catalog?.products.length === 0" class="panel notice">The catalog is empty.</p>
        <div v-else class="product-grid">
          <article
            v-for="(item, index) in catalog?.products"
            :key="item.id"
            class="product-card"
            :class="{ selected: item.id === order.product_id }"
          >
            <div class="product-tile" :data-tone="index % 4" aria-hidden="true">
              <i></i><i></i><i></i>
            </div>
            <div class="product-info">
              <h2>{{ item.name }}</h2>
              <p>{{ money(item.price) }}</p>
              <button
                class="button compact"
                :aria-label="`Select ${item.name}`"
                :aria-pressed="item.id === order.product_id"
                @click="chooseProduct(item.id)"
              >
                {{ item.id === order.product_id ? 'Selected' : 'Select' }}
              </button>
            </div>
          </article>
        </div>
      </section>

      <section ref="form" class="panel purchase-panel" tabindex="-1">
        <h2>Purchase</h2>
        <template v-if="selectedProduct && catalog">
          <h3 class="purchase-product">{{ selectedProduct.name }}</h3>
          <form class="stack" @submit.prevent="purchase">
            <fieldset :disabled="purchaseTask.state.busy">
              <OrderFields v-model="order" :catalog="catalog" hide-product />
            </fieldset>
            <RouterLink v-if="!session.active" class="text-link" to="/accounts"
              >Select an account to purchase <span aria-hidden="true">↗</span></RouterLink
            >
            <RouterLink v-else-if="session.active.pending_activation" class="text-link" to="/"
              >Check the account’s activation <span aria-hidden="true">↗</span></RouterLink
            >
            <button
              v-else
              class="button"
              :disabled="
                purchaseTask.state.busy || purchaseTask.state.uncertain || !(order.quantity > 0)
              "
            >
              {{ purchaseTask.state.busy ? 'Submitting purchase…' : 'Submit purchase' }}
            </button>
            <p v-if="purchaseTask.state.error" class="feedback error" role="alert">
              {{ purchaseTask.state.error }}
            </p>
            <RouterLink v-if="purchaseTask.state.uncertain" class="text-link" to="/history"
              >Check transaction history <span aria-hidden="true">↗</span></RouterLink
            >
          </form>
        </template>
        <p v-else class="muted">Select a product to start an order.</p>
        <div v-if="receipt" class="result" role="status">
          <p class="success">Purchase recorded.</p>
          <p class="small muted">Transaction {{ receipt.transaction_id }}</p>
          <AmountView label="Decrypted bill" :amount="receipt.bill" />
          <AmountView label="Updated balance" :amount="receipt.balance" balance />
        </div>
      </section>
    </div>
  </div>
</template>
