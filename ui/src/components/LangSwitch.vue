<script setup lang="ts">
import { locale, LOCALES, setLocale, t } from '@/i18n'

// long shows the full names (login page), otherwise the short ones (nav)
defineProps<{ long?: boolean }>()
</script>

<template>
  <div class="lang" role="group" :aria-label="t('common.language')">
    <button
      v-for="l in LOCALES"
      :key="l.id"
      type="button"
      :lang="l.tag"
      :class="{ on: l.id === locale }"
      :aria-pressed="l.id === locale"
      :title="l.name"
      @click="setLocale(l.id)"
    >
      {{ long ? l.name : l.short }}
    </button>
  </div>
</template>

<style scoped>
.lang {
  display: flex;
  flex: 1;
  padding: 2px;
  border-radius: 7px;
  background: var(--hover);
  gap: 2px;
}

.lang button {
  flex: 1;
  height: 28px;
  padding: 0 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  font-size: 12.5px;
  color: #45494f;
}

.lang button:hover:not(:disabled) {
  background: transparent;
  color: var(--fg);
}

.lang button.on {
  background: var(--surface);
  color: var(--fg);
  font-weight: 500;
  box-shadow: 0 1px 2px rgb(0 0 0 / 8%);
}
</style>
