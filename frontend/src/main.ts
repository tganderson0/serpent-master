import { createPinia } from 'pinia'
import { createApp, h } from 'vue'
import { createRouter, createWebHistory, RouterView } from 'vue-router'
import Home from './Home.vue'
import { desktopWebsitePlatform } from './desktopDownloads'
import { useAuth } from './stores/auth'
import { installTooltips } from './tooltips'
import './style.css'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: { render: () => h(Home) } },
    { path: '/profile', alias: '/settings', name: 'profile', component: Home },
    { path: '/download', name: 'desktop-download', component: () => import('./DesktopDownload.vue') },
    { path: '/editor/:pageId?', name: 'workspace', component: () => import('./Workspace.vue') },
    { path: '/ios/reference', name: 'mobile-reference', component: () => import('./MobileBeyondCard.vue') },
    { path: '/ios/editor/:pageId', name: 'mobile-editor', component: () => import('./MobileEditor.vue') },
    { path: '/share/:token', name: 'share-link', component: () => import('./ShareLink.vue') },
    { path: '/help/markdown', name: 'markdown-help', component: () => import('./EditorHelp.vue'),
      props: { topic: 'markdown' } },
    { path: '/help/keyboard-shortcuts', name: 'keyboard-shortcuts-help', component: () => import('./EditorHelp.vue'),
      props: { topic: 'shortcuts' } },
  ],
})

const pinia = createPinia()

router.beforeEach(async (to) => {
  if (to.name === 'desktop-download') {
    return desktopWebsitePlatform() ? true : { name: 'home', replace: true }
  }
  if (to.name === 'home' || to.name === 'profile' || to.name === 'mobile-reference') return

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
