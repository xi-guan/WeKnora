import { createRouter, createWebHistory } from 'vue-router'
import { tokens } from './api/http'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('./views/LoginView.vue') },
    { path: '/', name: 'chat', component: () => import('./views/ChatView.vue') },
    { path: '/c/:sessionId', name: 'session', component: () => import('./views/ChatView.vue') },
    // grouped so the nav's library and feedback links stay active on the pages below them
    {
      path: '/knowledge',
      children: [
        { path: '', name: 'knowledge', component: () => import('./views/KnowledgeView.vue') },
        // ?chunk=<chunk id> scrolls to that passage and marks it
        { path: ':knowledgeId', name: 'doc', component: () => import('./views/DocView.vue') },
      ],
    },
    {
      path: '/feedback',
      children: [
        { path: '', name: 'feedback', component: () => import('./views/FeedbackView.vue') },
        { path: ':feedbackId', name: 'feedback-detail', component: () => import('./views/FeedbackDetailView.vue') },
      ],
    },
  ],
})

router.beforeEach((to) => {
  if (to.name !== 'login' && !tokens().token) return { name: 'login', query: { next: to.fullPath } }
})
