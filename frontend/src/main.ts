import { createPinia } from 'pinia'
import { createApp, h } from 'vue'
import { createRouter, createWebHistory, RouterView } from 'vue-router'
import Home from './Home.vue'
import { useAuth } from './stores/auth'
import { installTooltips } from './tooltips'
import './style.css'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: { render: () => h(Home) } },
    { path: '/profile', name: 'profile', component: Home },
    { path: '/settings', name: 'settings', component: () => import('./Settings.vue') },
    { path: '/editor/:pageId?', name: 'workspace', component: () => import('./Workspace.vue') },
  ],
})

const pinia = createPinia()

router.beforeEach(async (to) => {
  if (to.name === 'home' || to.name === 'profile') return

  try {
    const user = await useAuth(pinia).refreshSession()
    if (!user) {
      return {
        name: 'profile',
        query: to.matched.length ? { redirect: to.fullPath } : {},
        replace: true,
      }
    }
  } catch {
    // Let the requested page handle account service failures.
  }
})

installTooltips()
createApp(RouterView).use(pinia).use(router).mount('#app')
