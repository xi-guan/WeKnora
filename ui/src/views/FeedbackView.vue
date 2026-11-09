<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'
import { listAgents } from '@/api/endpoints'
import { downvoted, feedbackTime, loadDownvoted } from '@/feedback/downvoted'
import { t } from '@/i18n'

const agentNames = shallowRef(new Map<string, string>())
const error = ref('')

onMounted(async () => {
  try {
    const [agents] = await Promise.all([listAgents(), loadDownvoted()])
    agentNames.value = new Map(agents.map((a) => [a.id, a.name]))
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
})

const agentName = (id?: string) => (id ? agentNames.value.get(id) ?? '' : '')
</script>

<template>
  <main class="fb">
    <header class="top">
      <h1>{{ t('feedback.title') }}</h1>
      <span class="meta">{{ t('feedback.subtitle', { n: downvoted?.length ?? 0 }) }}</span>
    </header>
    <div class="scroll">
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-else-if="!downvoted" class="muted"><span class="spinner" /> {{ t('feedback.loading') }}</p>
      <p v-else-if="!downvoted.length" class="muted">{{ t('feedback.none') }}</p>
      <div v-else class="card">
        <table class="tbl">
          <thead>
            <tr>
              <th scope="col" class="q">{{ t('feedback.colQuestion') }}</th>
              <th scope="col">{{ t('feedback.colTime') }}</th>
              <th scope="col">{{ t('feedback.colWorkspace') }}</th>
              <th scope="col" class="c">{{ t('feedback.colComment') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in downvoted" :key="r.id">
              <td>
                <RouterLink :to="{ name: 'feedback-detail', params: { feedbackId: r.id } }">{{ r.question || t('feedback.noQuestion') }}</RouterLink>
              </td>
              <td class="nowrap">{{ feedbackTime(r.created_at) }}</td>
              <td class="nowrap">{{ agentName(r.agent_id) }}</td>
              <td :class="{ empty: !r.comment }">{{ r.comment || t('feedback.noComment') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </main>
</template>

<style scoped>
.fb {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100vh;
}

.top {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 64px;
  padding: 0 24px;
  border-bottom: 1px solid var(--line);
  flex: none;
}

h1 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 20px 24px 32px;
}

.card {
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  overflow-x: auto;
}

.tbl {
  width: 100%;
  border-collapse: collapse;
  font-size: 13.5px;
}

.tbl th {
  text-align: left;
  font-weight: 500;
  font-size: 12px;
  color: var(--muted);
  padding: 0 16px;
  height: 36px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-2);
  white-space: nowrap;
}

.tbl th.q {
  width: 38%;
}

.tbl th.c {
  width: 34%;
}

.tbl td {
  padding: 12px 16px;
  border-bottom: 1px solid #ededea;
  vertical-align: top;
  font-variant-numeric: tabular-nums;
}

.tbl tr:last-child td {
  border-bottom: 0;
}

.tbl tr:hover td {
  background: var(--surface-2);
}

.tbl a {
  color: var(--fg);
  font-weight: 500;
}

.tbl a:hover {
  color: var(--accent-hover);
  text-decoration: underline;
}

.nowrap {
  white-space: nowrap;
}

.empty {
  color: #8a8e94;
}

.error {
  color: var(--danger);
}
</style>
