<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useSession } from '@/stores/session'

const session = useSession()
const route = useRoute()
const menu = ref<HTMLDialogElement>()
const toggle = ref<HTMLButtonElement>()
const main = ref<HTMLElement>()
const closing = ref(false)
const expanded = ref(false)

const links = [
  { name: 'Wallet', path: '/' },
  { name: 'Shop', path: '/shop' },
  { name: 'History', path: '/history' },
  { name: 'Batch Quotes', path: '/batch' },
  { name: 'Accounts', path: '/accounts' },
  { name: 'About', path: '/about' },
]

onMounted(session.refresh)

function openMenu() {
  if (menu.value?.open) return
  menu.value?.showModal()
  expanded.value = true
}

async function closeMenu(navigate = false) {
  const dialog = menu.value
  if (!dialog?.open || closing.value) return
  closing.value = true
  await nextTick()
  await Promise.allSettled(dialog.getAnimations().map((animation) => animation.finished))
  dialog.close()
  expanded.value = false
  closing.value = false
  if (navigate) main.value?.focus({ preventScroll: true })
  else toggle.value?.focus()
}

function closeOnBackdrop(event: MouseEvent) {
  if (event.target !== menu.value) return
  const bounds = menu.value.getBoundingClientRect()
  if (event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) {
    void closeMenu()
  }
}

watch(
  () => route.path,
  async () => {
    if (menu.value?.open) await closeMenu(true)
    else await nextTick(() => main.value?.focus({ preventScroll: true }))
  },
)
</script>

<template>
  <a class="skip-link" href="#content">Skip to content</a>
  <header class="site-header">
    <button
      ref="toggle"
      class="menu-toggle"
      type="button"
      aria-label="Open navigation"
      aria-controls="site-navigation"
      :aria-expanded="expanded"
      @click="openMenu"
    >
      <span class="rhombus" aria-hidden="true"></span>
    </button>
    <RouterLink class="brand" to="/">CKKS <span>Store</span></RouterLink>
    <RouterLink class="account-link" to="/accounts">
      <span
        class="account-dot"
        :class="{ active: session.active && !session.active.pending_activation }"
        aria-hidden="true"
      ></span>
      {{ session.active?.user_id ?? 'Select account' }}
    </RouterLink>
  </header>

  <dialog
    id="site-navigation"
    ref="menu"
    class="sidebar"
    :class="{ closing }"
    aria-label="Navigation"
    @cancel.prevent="closeMenu()"
    @click="closeOnBackdrop"
  >
    <div class="sidebar-heading">
      <button class="menu-toggle" type="button" aria-label="Close navigation" @click="closeMenu()">
        <span class="rhombus" aria-hidden="true"></span>
      </button>
      <span class="brand">CKKS <span>Store</span></span>
    </div>
    <nav aria-label="Main">
      <RouterLink
        v-for="link in links"
        :key="link.path"
        :to="link.path"
        @click="route.path === link.path && closeMenu()"
      >
        {{ link.name }} <span aria-hidden="true">↗</span>
      </RouterLink>
    </nav>
  </dialog>

  <main id="content" ref="main" tabindex="-1">
    <RouterView v-slot="{ Component, route: view }">
      <Transition name="page" mode="out-in">
        <component :is="Component" :key="view.path" />
      </Transition>
    </RouterView>
  </main>
</template>
