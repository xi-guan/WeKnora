<script setup lang="ts">
import { nextTick, ref } from 'vue'
import type { Agent } from '@/api/types'

const props = defineProps<{ assistants: Agent[]; agentId: string; busy: boolean }>()
const emit = defineEmits<{ pick: [id: string]; send: [text: string]; stop: [] }>()

const text = ref('')
const box = ref<HTMLTextAreaElement>()

function grow() {
  const el = box.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.min(el.scrollHeight, 240)}px`
}

function submit() {
  if (!text.value.trim() || props.busy) return
  emit('send', text.value)
  text.value = ''
  void nextTick(grow)
}

function onKey(e: KeyboardEvent) {
  // Enter while an IME is composing picks a candidate, it must not send
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    submit()
  }
}

defineExpose({
  fill(q: string) {
    text.value = q
    void nextTick(() => {
      grow()
      box.value?.focus()
    })
  },
})
</script>

<template>
  <form class="composer" @submit.prevent="submit">
    <textarea
      ref="box"
      v-model="text"
      rows="2"
      placeholder="输入问题, Enter 发送, Shift+Enter 换行"
      aria-label="问题"
      @input="grow"
      @keydown="onKey"
    />
    <div class="bar">
      <select
        v-if="assistants.length > 1"
        :value="agentId"
        aria-label="助手"
        :disabled="busy"
        @change="emit('pick', ($event.target as HTMLSelectElement).value)"
      >
        <option v-for="a in assistants" :key="a.id" :value="a.id">{{ a.name }}</option>
      </select>
      <span v-else class="muted small">{{ assistants[0]?.name }}</span>
      <button v-if="busy" type="button" @click="emit('stop')">停止</button>
      <button v-else class="primary" type="submit" :disabled="!text.trim() || !agentId">发送</button>
    </div>
  </form>
</template>

<style scoped>
.composer {
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 10px 12px 8px;
  background: var(--bg);
  box-shadow: 0 1px 2px rgb(0 0 0 / 4%);
}

textarea {
  width: 100%;
  border: none;
  outline: none;
  resize: none;
  padding: 0;
  min-height: 44px;
}

textarea:focus {
  outline: none;
}

.bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 6px;
}

select {
  border-color: transparent;
  background: var(--bg-soft);
  padding: 3px 6px;
}
</style>
