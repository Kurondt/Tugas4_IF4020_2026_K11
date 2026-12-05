<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '@/api/client'
import type { Account, Amount, Profiles } from '@/api/types'
import { useSession } from '@/stores/session'
import { useTask } from '@/composables/useTask'
import AmountView from '@/components/AmountView.vue'

const session = useSession()
const router = useRouter()
const profilesTask = useTask()
const activateTask = useTask()
const importTask = useTask()
const exportTask = useTask()
const profiles = ref<Profiles>()
const userId = ref('')
const profile = ref('')
const backup = ref<File>()
const imported = ref('')
const exported = ref('')
const activatedBalance = ref<Amount>()

async function loadProfiles() {
  const result = await profilesTask.run(api.profiles)
  if (result) {
    profiles.value = result
    profile.value = result.default_profile
  }
}
onMounted(loadProfiles)

async function activate(pending?: Account) {
  if (activateTask.state.busy) return
  activatedBalance.value = undefined
  const result = await activateTask.run(() =>
    api.activate(pending?.user_id ?? userId.value.trim(), pending?.profile ?? profile.value),
  )
  if (result) {
    session.save(result.account)
    session.select(result.account.user_id)
    activatedBalance.value = result.balance
    userId.value = ''
  } else {
    await session.refresh()
  }
}

function chooseFile(event: Event) {
  backup.value = (event.target as HTMLInputElement).files?.[0]
  imported.value = ''
}

async function importBackup(event: SubmitEvent) {
  if (!backup.value || importTask.state.busy) return
  const form = event.currentTarget as HTMLFormElement
  const file = backup.value
  const result = await importTask.run(() => api.importAccount(file))
  if (result) {
    session.save(result)
    session.select(result.user_id)
    imported.value = result.user_id
    form.reset()
    backup.value = undefined
    activatedBalance.value = undefined
  }
}

async function exportBackup(id: string) {
  exported.value = ''
  const data = await exportTask.run(() => api.exportAccount(id))
  if (!data) return
  const link = document.createElement('a')
  link.href = URL.createObjectURL(data)
  link.download = `ckks-${id.replace(/[^a-z0-9_-]/gi, '-')}.zip`
  link.click()
  const url = link.href
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  exported.value = id
}

function openWallet(id: string) {
  session.select(id)
  void router.push('/')
}
</script>

<template>
  <div class="page-shell">
    <div class="page-heading">
      <h1>Accounts</h1>
      <p>Open a saved account, activate a new one, or restore keys from a backup.</p>
    </div>

    <div class="split-layout accounts-layout">
      <section class="panel">
        <h2>On this device</h2>
        <p v-if="session.loading" class="muted" role="status">Loading local accounts…</p>
        <div v-else-if="session.error" role="alert" class="feedback error">
          {{ session.error }}
          <button class="button compact" @click="session.refresh">Try again</button>
        </div>
        <p v-else-if="!session.accounts.length" class="muted">No accounts saved yet.</p>
        <ul v-else class="account-list">
          <li v-for="account in session.accounts" :key="account.user_id">
            <div>
              <strong>{{ account.user_id }}</strong>
              <span class="muted"
                >{{ account.profile
                }}<template v-if="account.pending_activation"> · Pending activation</template></span
              >
            </div>
            <div class="button-row">
              <button class="button compact" @click="openWallet(account.user_id)">
                {{ account.pending_activation ? 'Check balance' : 'Open wallet' }}
              </button>
              <button
                v-if="account.pending_activation"
                class="button compact"
                :disabled="activateTask.state.busy"
                @click="activate(account)"
              >
                Retry activation
              </button>
              <button
                class="button compact quiet"
                :aria-label="`Export backup for ${account.user_id}`"
                :disabled="exportTask.state.busy"
                @click="exportBackup(account.user_id)"
              >
                Export
              </button>
            </div>
          </li>
        </ul>
        <p v-if="exportTask.state.error" class="feedback error" role="alert">
          {{ exportTask.state.error }}
        </p>
        <p v-if="exported" class="feedback success" role="status">
          Backup downloaded for {{ exported }}.
        </p>
        <p v-if="session.accounts.length" class="muted small">
          Backups contain the secret key. Keep them private.
        </p>
      </section>

      <div class="stack">
        <section class="panel">
          <h2>Activate account</h2>
          <form class="stack" @submit.prevent="activate()">
            <label
              >Account ID
              <input
                v-model="userId"
                maxlength="128"
                placeholder="e.g. alice"
                autocomplete="off"
                required
              />
            </label>
            <label
              >CKKS profile
              <select v-model="profile" :disabled="!profiles">
                <option v-for="item in profiles?.profiles" :key="item.name" :value="item.name">
                  {{ item.name }} · {{ item.slots.toLocaleString('en') }} slots
                </option>
              </select>
            </label>
            <div v-if="profilesTask.state.error" role="alert" class="feedback error">
              {{ profilesTask.state.error }}
              <button class="button compact" type="button" @click="loadProfiles">Try again</button>
            </div>
            <button
              class="button"
              :disabled="activateTask.state.busy || !profiles || !userId.trim()"
            >
              {{ activateTask.state.busy ? 'Activating…' : 'Activate account' }}
            </button>
          </form>
          <p v-if="activateTask.state.error" class="feedback error" role="alert">
            {{ activateTask.state.error }}
          </p>
          <div v-if="activatedBalance" class="result" role="status">
            <p class="success">Account activated.</p>
            <AmountView label="Initial balance" :amount="activatedBalance" />
            <RouterLink class="text-link" to="/"
              >Open wallet <span aria-hidden="true">↗</span></RouterLink
            >
          </div>
        </section>

        <section class="panel">
          <h2>Import backup</h2>
          <form class="stack" @submit.prevent="importBackup">
            <label
              >Account backup (.zip)
              <input type="file" accept=".zip,application/zip" required @change="chooseFile" />
            </label>
            <button class="button" :disabled="!backup || importTask.state.busy">
              {{ importTask.state.busy ? 'Validating backup…' : 'Import account' }}
            </button>
            <p v-if="importTask.state.error" class="feedback error" role="alert">
              {{ importTask.state.error }}
            </p>
            <p v-if="imported" class="feedback success" role="status">
              Imported {{ imported }}. <RouterLink to="/">Open wallet</RouterLink>
            </p>
          </form>
        </section>
      </div>
    </div>
  </div>
</template>
