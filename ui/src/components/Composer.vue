<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { t } from '@/i18n'

const props = defineProps<{ agentId: string; busy: boolean; placeholder: string; rows?: number }>()
const emit = defineEmits<{ send: [text: string] }>()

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
    <label for="ask" class="sr">{{ t('chat.question') }}</label>
    <textarea id="ask" ref="box" v-model="text" :rows="rows ?? 2" :placeholder="placeholder" @input="grow" @keydown="onKey" />
    <div class="bar">
      <button class="send" type="submit" :disabled="busy || !text.trim() || !agentId" :aria-label="busy ? t('chat.sendBusy') : t('chat.send')">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 19V5M6 11l6-6 6 6" /></svg>
      </button>
    </div>
  </form>
</template>

<style scoped>
.composer {
  border: 1px solid var(--line-strong);
  border-radius: 12px;
  background: var(--surface);
  box-shadow:
    0 1px 2px rgb(0 0 0 / 4%),
    0 6px 20px rgb(20 20 20 / 4%);
}

.composer:focus-within {
  border-color: var(--accent-line);
}

textarea {
  display: block;
  width: 100%;
  border: 0;
  resize: none;
  padding: 14px 16px 4px;
  font-size: 15px;
  background: transparent;
  outline: none;
}

textarea:focus {
  outline: none;
}

.bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  padding: 6px 10px 10px;
}

.send {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  padding: 0;
  border: 0;
  border-radius: 8px;
  background: var(--accent);
  color: #fff;
}

.send:hover:not(:disabled) {
  background: var(--accent-hover);
}

.send:disabled {
  background: #c9d3dd;
  opacity: 1;
}
</style>
