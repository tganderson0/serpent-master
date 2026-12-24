import { createPinia } from 'pinia'
import { createApp } from 'vue'
import { createRouter, createWebHistory, RouterView } from 'vue-router'
import Home from './Home.vue'
import './style.css'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: Home },
    { path: '/settings', name: 'settings', component: () => import('./Settings.vue') },
    { path: '/editor/:pageId?', name: 'workspace', component: () => import('./Workspace.vue') },
  ],
})

createApp(RouterView).use(createPinia()).use(router).mount('#app')
