import { createRouter, createWebHistory } from 'vue-router'
import { captureAccessToken } from '@/api/client'
import HomeView from '../views/HomeView.vue'

captureAccessToken()

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  scrollBehavior(_to, _from, savedPosition) {
    return savedPosition ?? { top: 0 }
  },
  routes: [
    { path: '/', name: 'Wallet', component: HomeView },
    { path: '/shop', name: 'Shop', component: () => import('../views/ShopView.vue') },
    { path: '/history', name: 'History', component: () => import('../views/HistoryView.vue') },
    { path: '/batch', name: 'Batch Quotes', component: () => import('../views/BatchView.vue') },
    { path: '/accounts', name: 'Accounts', component: () => import('../views/AccountsView.vue') },
    { path: '/about', name: 'About', component: () => import('../views/AboutView.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.afterEach((to) => {
  document.title = `${String(to.name)} · CKKS Store`
})

export default router
