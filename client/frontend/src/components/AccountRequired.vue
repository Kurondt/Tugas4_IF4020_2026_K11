<script setup lang="ts">
import { useSession } from '@/stores/session'

const session = useSession()
</script>

<template>
  <div v-if="session.loading" class="panel notice" role="status">Loading local accounts…</div>
  <div v-else-if="session.error" class="panel notice" role="alert">
    <p>{{ session.error }}</p>
    <button class="button" type="button" @click="session.refresh">Try again</button>
  </div>
  <div v-else class="panel notice">
    <p>Select an account or set one up on this device to continue.</p>
    <RouterLink class="button" to="/accounts"
      >Open accounts <span aria-hidden="true">↗</span></RouterLink
    >
  </div>
</template>
