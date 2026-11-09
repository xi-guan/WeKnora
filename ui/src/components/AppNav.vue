<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { agentId, refreshSessions, runningSession, sessions } from '@/chat/sessions'
import LangSwitch from '@/components/LangSwitch.vue'
import WorkspaceSwitch from '@/components/WorkspaceSwitch.vue'
import { downvoted, loadDownvoted } from '@/feedback/downvoted'
import { byDay, dayName } from '@/format'
import { t } from '@/i18n'

const route = useRoute()
const current = computed(() => (typeof route.params.sessionId === 'string' ? route.params.sessionId : null))
// a session belongs to the workspace it was last asked in
const mine = computed(() => sessions.value.filter((s) => s.last_request_state?.agent_id === agentId.value))
const groups = computed(() => byDay(mine.value, (s) => s.updated_at))

onMounted(() => {
  refreshSessions().catch(() => {})
  loadDownvoted().catch(() => {})
})
</script>

<template>
  <nav class="nav" :aria-label="t('common.mainNav')">
    <WorkspaceSwitch />
    <RouterLink to="/" class="new" :class="{ on: route.name === 'chat' }">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
      {{ t('common.newChat') }}
    </RouterLink>
    <div class="history">
      <template v-for="g in groups" :key="g.day">
        <div class="label">{{ dayName(g.day) }}</div>
        <RouterLink
          v-for="{ item: s, label } in g.items"
          :key="s.id"
          :to="{ name: 'session', params: { sessionId: s.id } }"
          class="hist"
          :class="{ on: s.id === current }"
          :aria-current="s.id === current ? 'page' : undefined"
        >
          <span class="t">{{ s.title || t('common.newChat') }}</span>
          <span v-if="s.id === runningSession" class="d live">{{ t('common.answering') }}</span>
          <span v-else class="d">{{ label }}</span>
        </RouterLink>
      </template>
      <p v-if="!mine.length" class="label">{{ t('common.noChats') }}</p>
    </div>
    <div class="links">
      <RouterLink to="/knowledge" class="link">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4h11a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z" /><path d="M8 8h6" /></svg>
        {{ t('common.library') }}
      </RouterLink>
      <RouterLink to="/feedback" class="link">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 21V4h12l-2 4 2 4H5" /></svg>
        {{ t('common.feedback') }}
        <span v-if="downvoted?.length" class="count">{{ downvoted.length }}</span>
      </RouterLink>
      <div class="lang-row">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--icon)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" /></svg>
        <LangSwitch />
      </div>
    </div>
  </nav>
</template>

<style scoped>
.nav {
  /* a fixed width, or a long title's min-content widens the nav */
  flex: none;
  width: 248px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 14px 12px;
  background: var(--nav-bg);
  border-right: 1px solid var(--line);
  height: 100vh;
}

.new {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 12px;
  border: 1px solid var(--line-strong);
  border-radius: 8px;
  background: var(--surface);
  color: var(--fg);
  font-size: 13.5px;
  font-weight: 500;
}

.new:hover {
  background: var(--surface-2);
  color: var(--fg);
}

.new.on {
  box-shadow: 0 0 0 1px var(--accent-line);
}

.history {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.label {
  font-size: 12px;
  color: var(--muted);
  padding: 10px 10px 4px;
  margin: 0;
}

.hist {
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 7px 10px;
  border-radius: 6px;
  color: var(--fg-2);
}

.hist:hover {
  background: var(--hover);
  color: var(--fg);
}

.hist.on {
  background: var(--surface);
  box-shadow: 0 0 0 1px var(--line);
}

.t {
  font-size: 13.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.d {
  font-size: 12px;
  color: var(--muted);
}

.d.live {
  color: var(--accent-hover);
}

.links {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.link {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 10px;
  border-radius: 6px;
  color: var(--fg-3);
  font-size: 13.5px;
}

.link:hover {
  background: var(--hover);
  color: var(--fg);
}

.link.router-link-active {
  background: var(--surface);
  box-shadow: 0 0 0 1px var(--line);
  color: var(--fg);
}

.count {
  margin-left: auto;
  font-size: 12px;
  color: var(--muted);
}

.lang-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 4px 0 10px;
}
</style>
