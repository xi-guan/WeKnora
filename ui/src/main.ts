import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'
import { configureAuth } from './api/http'
import './styles.css'

configureAuth({ onLoggedOut: () => void router.push({ name: 'login', query: { next: router.currentRoute.value.fullPath } }) })

createApp(App).use(router).mount('#app')
