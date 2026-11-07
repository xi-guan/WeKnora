import { createRouter, createWebHistory } from 'vue-router'
import { tokens } from './api/http'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('./views/LoginView.vue') },
    { path: '/', name: 'chat', component: () => import('./views/ChatView.vue') },
    { path: '/c/:sessionId', name: 'session', component: () => import('./views/ChatView.vue') },
    { path: '/knowledge', name: 'knowledge', component: () => import('./views/KnowledgeView.vue') },
    { path: '/feedback', name: 'feedback', component: () => import('./views/FeedbackView.vue') },
  ],
})

router.beforeEach((to) => {
  if (to.name !== 'login' && !tokens().token) return { name: 'login', query: { next: to.fullPath } }
})
