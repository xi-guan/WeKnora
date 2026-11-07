<script setup lang="ts">
import type { Session } from '@/api/types'
import { when } from '@/format'

defineProps<{ sessions: Session[]; currentId: string | null }>()
defineEmits<{ new: []; open: [id: string] }>()
</script>

<template>
  <aside class="sidebar">
    <button class="new" @click="$emit('new')">新对话</button>
    <nav class="list" aria-label="历史对话">
      <button
        v-for="s in sessions"
        :key="s.id"
        class="item"
        :class="{ current: s.id === currentId }"
        :aria-current="s.id === currentId ? 'page' : undefined"
        @click="$emit('open', s.id)"
      >
        <span class="title">{{ s.title || '新对话' }}</span>
        <span class="time small">{{ when(s.updated_at) }}</span>
      </button>
      <p v-if="!sessions.length" class="muted small empty">还没有对话</p>
    </nav>
    <footer>
      <RouterLink to="/knowledge">资料</RouterLink>
      <RouterLink to="/feedback">反馈</RouterLink>
    </footer>
  </aside>
</template>

<style scoped>
.sidebar {
  width: 248px;
  flex: none;
  display: flex;
  flex-direction: column;
  border-right: 1px solid var(--line);
  background: var(--bg-soft);
  height: 100vh;
}

.new {
  margin: 14px;
}

.list {
  flex: 1;
  overflow-y: auto;
  padding: 0 8px;
}

.item {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  border: none;
  background: none;
  padding: 7px 8px;
  text-align: left;
}

.item:hover,
.item.current {
  background: var(--bg);
}

.item.current {
  box-shadow: inset 2px 0 0 var(--accent);
}

.title {
  width: 100%;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.time,
.empty {
  color: var(--faint);
  padding: 0 8px;
}

footer {
  display: flex;
  gap: 18px;
  padding: 12px 22px;
  border-top: 1px solid var(--line);
}

footer a {
  color: var(--muted);
  text-decoration: none;
}

footer a:hover,
footer a.router-link-active {
  color: var(--fg);
}
</style>
