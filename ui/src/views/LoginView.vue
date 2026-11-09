<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { login } from '@/api/endpoints'
import LangSwitch from '@/components/LangSwitch.vue'
import { t } from '@/i18n'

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
    <div class="corner">
      <LangSwitch long />
    </div>
    <div class="col">
      <div class="brand">
        <span class="logo" aria-hidden="true">
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h11a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z" /></svg>
        </span>
        {{ t('common.app') }}
      </div>
      <form @submit.prevent="submit">
        <h1>{{ t('common.loginTitle') }}</h1>
        <label>
          {{ t('common.email') }}
          <input v-model="email" type="email" autocomplete="username" required />
        </label>
        <label>
          {{ t('common.password') }}
          <input v-model="password" type="password" autocomplete="current-password" required minlength="6" />
        </label>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <button class="primary submit" type="submit" :disabled="pending">{{ pending ? t('common.signingIn') : t('common.signIn') }}</button>
      </form>
    </div>
  </main>
</template>

<style scoped>
.login {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding-bottom: 20vh;
  background: var(--bg);
}

.corner {
  position: fixed;
  top: 16px;
  right: 20px;
  display: flex;
}

.col {
  width: 340px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.brand {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-weight: 600;
}

.logo {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: var(--accent);
  color: #fff;
}

form {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 28px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 12px;
  box-shadow:
    0 1px 2px rgb(0 0 0 / 4%),
    0 6px 20px rgb(20 20 20 / 4%);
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
  font-size: 13px;
  color: var(--muted);
}

input {
  height: 38px;
  color: var(--fg);
}

.submit {
  height: 38px;
  border-radius: 8px;
}

.error {
  margin: 0;
  color: var(--danger);
  font-size: 13px;
}
</style>
