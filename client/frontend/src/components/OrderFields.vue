<script setup lang="ts">
import type { Catalog, OrderLine } from '@/api/types'
import { discountLabel, money } from '@/format'

defineProps<{ catalog: Catalog; hideProduct?: boolean }>()
const line = defineModel<OrderLine>({ required: true })
</script>

<template>
  <div class="order-fields">
    <label v-if="!hideProduct">
      Product
      <select v-model="line.product_id" required>
        <option disabled value="">Choose a product</option>
        <option v-for="item in catalog.products" :key="item.id" :value="item.id">
          {{ item.name }} · {{ money(item.price) }}
        </option>
      </select>
    </label>
    <label>
      Quantity
      <input v-model.number="line.quantity" type="number" step="any" min="0" required />
    </label>
    <label>
      Discount
      <select v-model="line.discount_code" required>
        <option v-for="rule in catalog.discounts" :key="rule.code" :value="rule.code">
          {{ discountLabel(rule) }}
        </option>
      </select>
    </label>
  </div>
</template>
