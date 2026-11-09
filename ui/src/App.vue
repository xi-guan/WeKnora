<script setup lang="ts">
import { useRoute } from 'vue-router'
import AppNav from '@/components/AppNav.vue'

const route = useRoute()
</script>

<template>
  <!-- nothing until the first navigation resolves, so the nav never loads data before the login check -->
  <template v-if="!route.name" />
  <RouterView v-else-if="route.name === 'login'" />
  <div v-else class="shell">
    <AppNav />
    <div class="view">
      <RouterView />
    </div>
  </div>
</template>

<style scoped>
.shell {
  display: flex;
  height: 100vh;
  min-height: 640px;
  overflow: hidden;
}

.view {
  flex: 1;
  min-width: 0;
  height: 100vh;
  display: flex;
}

.view > :deep(*) {
  flex: 1;
  min-width: 0;
}
</style>
