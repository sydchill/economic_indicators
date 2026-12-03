import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const routes: RouteRecordRaw[] = [
  { path: '/', redirect: '/dashboard' },
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { guestOnly: true },
  },
  {
    path: '/register',
    name: 'register',
    component: () => import('@/views/RegisterView.vue'),
    meta: { guestOnly: true },
  },
  {
    path: '/forgot-password',
    name: 'forgot-password',
    component: () => import('@/views/ForgotPasswordView.vue'),
    meta: { guestOnly: true },
  },
  {
    path: '/reset-password',
    name: 'reset-password',
    component: () => import('@/views/ResetPasswordView.vue'),
    // No guestOnly — a reset link should work even if the browser
    // happens to be logged in on a different account.
  },
  {
    path: '/dashboard',
    name: 'dashboard',
    component: () => import('@/views/DashboardView.vue'),
    meta: { requiresAuth: true },
  },
  { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
  {
  path: '/scores',
  name: 'scores',
  component: () => import('@/views/AssetScoresView.vue'),
  meta: { requiresAuth: true },
},
{ 
  path: '/history', 
  name: 'history', 
  component: () => import('@/views/ScoreHistoryView.vue'), 
  meta: { requiresAuth: true }, 
}, 
{
  path: '/pair-history',
  name: 'pair-history',
  component: () => import('@/views/PairHistoryView.vue'),
  meta: { requiresAuth: true },
},
{
  path: '/setups',
  name: 'setups',
  component: () => import('@/views/SetupsView.vue'),
  meta: { requiresAuth: true },
}
]

export const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.ready) await auth.bootstrap()

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.meta.guestOnly && auth.isAuthenticated) {
    return { name: 'dashboard' }
  }
  return true
})