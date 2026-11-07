<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { login } from '@/api/endpoints'

const route = useRoute()
const router = useRouter()
const email = ref('')
const password = ref('')
const error = ref('')
const pending = ref(false)

async function submit() {
  error.value = ''
  pending.value = true
  try {
    await login(email.value.trim(), password.value)
    const next = typeof route.query.next === 'string' && route.query.next.startsWith('/') ? route.query.next : '/'
    await router.replace(next)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <main class="login">
    <form @submit.prevent="submit">
      <h1>登录</h1>
      <label>
        邮箱
        <input v-model="email" type="email" autocomplete="username" required />
      </label>
      <label>
        密码
        <input v-model="password" type="password" autocomplete="current-password" required minlength="6" />
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <button class="primary" type="submit" :disabled="pending">{{ pending ? '登录中…' : '登录' }}</button>
    </form>
  </main>
</template>

<style scoped>
.login {
  min-height: 100vh;
  display: grid;
  place-items: center;
  background: var(--bg-soft);
}

form {
  width: 320px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 28px;
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 10px;
}

h1 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
}

label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: var(--muted);
}

.error {
  margin: 0;
  color: var(--danger);
}
</style>
