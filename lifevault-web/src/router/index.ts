import { createRouter, createWebHistory } from 'vue-router'
import { registerUnauthorizedHandler } from '../api/http'
import { useAuthStore } from '../stores/auth'
import AppLayout from '../layouts/AppLayout.vue'
import AuthLayout from '../layouts/AuthLayout.vue'
import LoginView from '../views/LoginView.vue'
import NotFoundView from '../views/NotFoundView.vue'
import PlansView from '../views/PlansView.vue'
import PlanDetailView from '../views/PlanDetailView.vue'
import EventEditorView from '../views/EventEditorView.vue'
import EventDetailView from '../views/EventDetailView.vue'
import TrashView from '../views/TrashView.vue'
import SettingsView from '../views/SettingsView.vue'
import UploadsView from '../views/UploadsView.vue'
import { safeRedirect } from './redirect'

declare module 'vue-router' {
  interface RouteMeta {
    requiresAuth?: boolean
  }
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      component: AuthLayout,
      children: [{ path: '', name: 'login', component: LoginView }]
    },
    {
      path: '/',
      component: AppLayout,
      meta: { requiresAuth: true },
      children: [
        { path: '', redirect: '/plans' },
        { path: 'plans', name: 'plans', component: PlansView },
        { path: 'plans/:planId', name: 'plan-detail', component: PlanDetailView },
        { path: 'plans/:planId/events/new', name: 'event-new', component: EventEditorView },
        { path: 'events/:eventId', name: 'event-detail', component: EventDetailView },
        { path: 'events/:eventId/edit', name: 'event-edit', component: EventEditorView },
        { path: 'trash', name: 'trash', component: TrashView },
        { path: 'uploads', name: 'uploads', component: UploadsView },
        { path: 'settings', name: 'settings', component: SettingsView }
      ]
    },
    { path: '/:pathMatch(.*)*', name: 'not-found', component: NotFoundView }
  ]
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  try {
    await auth.bootstrap()
  } catch {
    // Network failures must not abort navigation and leave the application blank.
  }

  if (to.meta.requiresAuth && !auth.user) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }

  if (to.name === 'login' && auth.user) {
    return safeRedirect(to.query.redirect) || '/plans'
  }

  return true
})

let unauthorizedNavigation: Promise<void> | undefined

registerUnauthorizedHandler(async () => {
  const auth = useAuthStore()
  const wasInitialized = auth.initialized
  auth.invalidate()

  const current = router.currentRoute.value
  if (!wasInitialized || current.name === 'login' || !current.name) return
  if (unauthorizedNavigation) return unauthorizedNavigation

  const redirect = safeRedirect(current.fullPath)
  unauthorizedNavigation = router
    .replace({ name: 'login', query: redirect ? { redirect } : undefined })
    .then(() => undefined)
    .finally(() => {
      unauthorizedNavigation = undefined
    })
  return unauthorizedNavigation
})

export default router
