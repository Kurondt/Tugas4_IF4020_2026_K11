<script setup lang="ts">
import { computed } from 'vue'
import type { Amount } from '@/api/types'
import { money } from '@/format'

const props = defineProps<{ label: string; amount: Amount; balance?: boolean }>()
const negative = computed(() => props.balance && props.amount.value <= -0.005)
</script>

<template>
  <div class="amount-view">
    <div>
      <div class="field-label">{{ label }}</div>
      <strong class="amount-value" :class="{ negative }">{{ money(amount.value) }}</strong>
      <span v-if="negative" class="negative-note" role="status">Negative balance</span>
    </div>
    <div class="ciphertext">
      <span class="field-label">Ciphertext · Base64</span>
      <code>{{ amount.preview }}</code>
    </div>
  </div>
</template>
