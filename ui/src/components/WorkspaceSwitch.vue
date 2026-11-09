<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { agentId, assistants, loadAssistants, pickAgent, runningSession } from '@/chat/sessions'
import { t } from '@/i18n'

const route = useRoute()
const router = useRouter()
const current = computed(() => assistants.value.find((a) => a.id === agentId.value))

const menuOpen = ref(false)
const picker = ref<HTMLElement>()
const toggle = ref<HTMLButtonElement>()

onMounted(() => loadAssistants().catch(() => {}))

function pick(id: string) {
  menuOpen.value = false
  toggle.value?.focus()
  if (id === agentId.value) return
  pickAgent(id)
  // an open chat belongs to the workspace it was asked in
  if (route.name === 'session') void router.push({ name: 'chat' })
}

function onOutside(e: MouseEvent) {
  if (!picker.value?.contains(e.target as Node)) menuOpen.value = false
}

function onMenuKey(e: KeyboardEvent) {
  const items = [...(picker.value?.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]') ?? [])]
  const i = items.indexOf(document.activeElement as HTMLButtonElement)
  if (e.key === 'Escape') {
    menuOpen.value = false
    toggle.value?.focus()
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    items[(i + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus()
  }
}

watch(menuOpen, (open) => {
  if (open) {
    document.addEventListener('mousedown', onOutside)
    void nextTick(() => picker.value?.querySelector<HTMLButtonElement>('[aria-checked="true"]')?.focus())
  } else document.removeEventListener('mousedown', onOutside)
})
onBeforeUnmount(() => document.removeEventListener('mousedown', onOutside))
</script>

<template>
  <div v-if="assistants.length > 1" ref="picker" class="picker" @keydown="onMenuKey">
    <button
      ref="toggle"
      type="button"
      class="switch"
      aria-haspopup="menu"
      :aria-expanded="menuOpen"
      :aria-label="t('chat.wsSwitch', { name: current?.name ?? '' })"
      :disabled="!!runningSession"
      @click="menuOpen = !menuOpen"
    >
      <span class="logo" aria-hidden="true">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h11a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z" /></svg>
      </span>
      <span class="name">{{ current?.name }}</span>
      <svg class="chev" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
    </button>
    <div v-if="menuOpen" class="menu" role="menu" :aria-label="t('chat.pickWs')">
      <button
        v-for="a in assistants"
        :key="a.id"
        type="button"
        class="opt"
        :class="{ on: a.id === agentId }"
        role="menuitemradio"
        :aria-checked="a.id === agentId"
        @click="pick(a.id)"
      >
        <div>
          <b>{{ a.name }}</b>
          <span v-if="a.description">{{ a.description }}</span>
        </div>
        <svg v-if="a.id === agentId" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--accent)" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12 5 5 9-10" /></svg>
      </button>
    </div>
  </div>
  <div v-else class="switch" :title="current ? t('chat.ws', { name: current.name }) : undefined">
    <span class="logo" aria-hidden="true">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h11a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z" /></svg>
    </span>
    <span class="name">{{ current?.name ?? t('common.app') }}</span>
  </div>
</template>

<style scoped>
.picker {
  position: relative;
}

.switch {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 36px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--fg);
  font-size: 14px;
  font-weight: 600;
  text-align: left;
}

button.switch:hover:not(:disabled) {
  background: var(--hover);
}

.logo {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: var(--accent);
  color: #fff;
}

.name {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.chev {
  flex: none;
  color: var(--muted);
}

.menu {
  position: absolute;
  left: 0;
  top: calc(100% + 6px);
  width: 300px;
  padding: 6px;
  border: 1px solid var(--line-strong);
  border-radius: 10px;
  background: var(--surface);
  box-shadow: 0 8px 24px rgb(20 20 20 / 12%);
  display: flex;
  flex-direction: column;
  gap: 2px;
  z-index: 20;
}

.opt {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 16px;
  column-gap: 10px;
  align-items: center;
  width: 100%;
  min-height: 44px;
  padding: 8px 10px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  text-align: left;
}

.opt:hover:not(:disabled) {
  background: #f4f4f1;
}

.opt.on {
  background: var(--accent-soft);
}

.opt b {
  display: block;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--fg);
}

.opt span {
  display: block;
  font-size: 12px;
  color: var(--muted);
}
</style>
