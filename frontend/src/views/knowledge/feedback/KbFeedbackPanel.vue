<template>
  <div class="kb-feedback">
    <div class="kb-feedback__summary">
      <button type="button" class="kb-feedback__chip" :class="{ active: statusFilter === '' }" @click="statusFilter = ''">
        {{ t(`${NS}.all`) }} {{ list.items.length }}
      </button>
      <button v-for="s in STATUSES" :key="s" type="button" class="kb-feedback__chip"
        :class="{ active: statusFilter === s }" @click="statusFilter = s">
        {{ t(`${NS}.status.${s}`) }} {{ list.by_status[s] || 0 }}
      </button>
      <span v-for="(n, type) in list.by_error_type" :key="type" class="kb-feedback__type">
        {{ errorTypeLabel(String(type)) }} {{ n }}
      </span>
      <t-button variant="text" shape="square" :title="t(`${NS}.refresh`)" :loading="loading" @click="load">
        <t-icon name="refresh" />
      </t-button>
    </div>

    <EmptyState v-if="!loading && shownItems.length === 0" icon="thumb-down" :title="t(`${NS}.empty`)"
      :description="t(`${NS}.emptyDesc`)" />
    <ul v-else class="kb-feedback__list">
      <li v-for="f in shownItems" :key="f.id">
        <button type="button" class="kb-feedback__row" @click="openDetail(f.id)">
          <t-icon :name="f.rating === -1 ? 'thumb-down' : 'thumb-up'"
            :class="f.rating === -1 ? 'is-bad' : 'is-good'"
            :aria-label="f.rating === -1 ? t(`${NS}.ratingBad`) : t(`${NS}.ratingGood`)" />
          <span class="kb-feedback__question">{{ f.question }}</span>
          <span class="kb-feedback__note">{{ f.comment }}</span>
          <span class="kb-feedback__meta">
            <t-tag v-if="f.regression" size="small" theme="primary" variant="light">{{ t(`${NS}.regression`) }}</t-tag>
            <t-tag v-if="f.error_type" size="small" variant="light">{{ errorTypeLabel(f.error_type) }}</t-tag>
            <t-tag size="small" :theme="f.status === 'open' ? 'warning' : 'default'" variant="light">
              {{ t(`${NS}.status.${f.status}`) }}
            </t-tag>
            <span class="kb-feedback__time">{{ formatTime(f.created_at) }}</span>
          </span>
        </button>
      </li>
    </ul>

    <t-drawer v-model:visible="drawerVisible" size="820px" :footer="false" :header="detail?.feedback.question || ''">
      <t-loading v-if="detailLoading" />
      <div v-else-if="detail" class="kb-feedback__detail">
        <section class="kb-feedback__triage">
          <t-select v-model="triage.error_type" :label="t(`${NS}.errorTypeLabel`)" clearable
            :placeholder="t(`${NS}.errorTypeNone`)" :disabled="!canEdit">
            <t-option v-for="type in FEEDBACK_ERROR_TYPES" :key="type" :value="type" :label="errorTypeLabel(type)" />
          </t-select>
          <t-select v-model="triage.status" :label="t(`${NS}.statusLabel`)" :disabled="!canEdit">
            <t-option v-for="s in STATUSES" :key="s" :value="s" :label="t(`${NS}.status.${s}`)" />
          </t-select>
          <t-tag-input v-model="triage.must_contain" :label="t(`${NS}.mustContain`)" clearable excess-tags-display-type="break-line"
            :placeholder="t(`${NS}.wordsPlaceholder`)" :disabled="!canEdit" />
          <t-tag-input v-model="triage.must_not_contain" :label="t(`${NS}.mustNotContain`)" clearable excess-tags-display-type="break-line"
            :placeholder="t(`${NS}.wordsPlaceholder`)" :disabled="!canEdit" />
          <div class="kb-feedback__triage-row">
            <t-switch v-model="triage.regression" :disabled="!canEdit" />
            <span :title="t(`${NS}.regressionTip`)">{{ t(`${NS}.regression`) }}</span>
            <t-button theme="primary" size="small" :loading="saving" :disabled="!canEdit" @click="saveTriage">
              {{ t(`${NS}.save`) }}
            </t-button>
          </div>
        </section>

        <section v-if="detail.feedback.comment || detail.feedback.expected_answer">
          <h4>{{ t(`${NS}.userNote`) }}</h4>
          <p v-if="detail.feedback.comment"><b>{{ t(`${NS}.comment`) }}:</b> {{ detail.feedback.comment }}</p>
          <p v-if="detail.feedback.expected_answer"><b>{{ t(`${NS}.expected`) }}:</b> {{ detail.feedback.expected_answer }}</p>
        </section>

        <section v-if="detail.history.length">
          <h4>{{ t(`${NS}.earlierTurns`) }}</h4>
          <details v-for="(turn, i) in detail.history" :key="i">
            <summary>{{ turn.role }}: {{ turn.content.slice(0, 80) }}</summary>
            <pre class="kb-feedback__text">{{ turn.content }}</pre>
          </details>
        </section>

        <section>
          <h4>{{ t(`${NS}.answer`) }}</h4>
          <pre class="kb-feedback__text">{{ detail.feedback.answer }}</pre>
        </section>

        <section>
          <h4>{{ t(`${NS}.toolCalls`) }}</h4>
          <p v-if="!detail.message" class="kb-feedback__hint">{{ t(`${NS}.chatDeleted`) }}</p>
          <p v-else-if="toolCalls.length === 0" class="kb-feedback__hint">{{ t(`${NS}.noToolCalls`) }}</p>
          <details v-for="(call, i) in toolCalls" :key="i">
            <summary>
              {{ call.name }}<template v-if="call.forced"> ({{ t(`${NS}.forced`) }})</template><template v-if="call.query">: {{ call.query }}</template>
              <template v-if="call.passages.length"> · {{ t(`${NS}.passages`, { count: call.passages.length }) }}</template>
            </summary>
            <pre v-if="call.args && !call.query" class="kb-feedback__text">{{ call.args }}</pre>
            <pre v-if="call.output && !call.passages.length" class="kb-feedback__text">{{ call.output }}</pre>
            <div v-for="(p, j) in call.passages" :key="j" class="kb-feedback__passage">
              <div class="kb-feedback__passage-title">{{ j + 1 }}. {{ p.title }}<template v-if="p.score !== undefined"> ({{ p.score.toFixed(3) }})</template></div>
              <pre class="kb-feedback__text">{{ p.content }}</pre>
            </div>
          </details>
        </section>

        <section>
          <h4>
            {{ t(`${NS}.modelCalls`) }}
            <a v-if="detail.langfuse_url" :href="detail.langfuse_url" target="_blank" rel="noopener noreferrer">{{ t(`${NS}.openInLangfuse`) }}</a>
          </h4>
          <p v-if="detail.langfuse_error" class="kb-feedback__hint is-error">{{ t(`${NS}.langfuseError`, { error: detail.langfuse_error }) }}</p>
          <p v-else-if="detail.model_calls.length === 0" class="kb-feedback__hint">{{ t(`${NS}.noModelCalls`) }}</p>
          <details v-for="(call, i) in detail.model_calls" :key="i" class="kb-feedback__call">
            <summary>{{ t(`${NS}.modelCallTitle`, { n: i + 1, name: call.name, seconds: call.latency_seconds.toFixed(1) }) }}</summary>
            <template v-if="parseModelInput(call.input)">
              <details v-for="(m, j) in parseModelInput(call.input)" :key="j" class="kb-feedback__message">
                <summary>{{ m.role }} · {{ m.content.length }}</summary>
                <pre class="kb-feedback__text">{{ m.content }}</pre>
                <pre v-if="m.toolCalls" class="kb-feedback__text">{{ m.toolCalls }}</pre>
              </details>
            </template>
            <pre v-else class="kb-feedback__text">{{ call.input }}</pre>
            <h5>{{ t(`${NS}.output`) }}</h5>
            <pre class="kb-feedback__text">{{ parseModelOutput(call.output) }}</pre>
          </details>
        </section>
      </div>
    </t-drawer>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'

import EmptyState from '@/components/EmptyState.vue'
import {
  FEEDBACK_ERROR_TYPES,
  getKnowledgeBaseFeedback,
  listKnowledgeBaseFeedback,
  triageFeedback,
  type AnswerFeedbackDetail,
  type AnswerFeedbackList,
  type FeedbackStatus,
} from '@/api/answer-feedback'
import { parseModelInput, parseModelOutput, toolCallsOf } from './feedbackContext'

const props = defineProps<{ knowledgeBaseId: string; canEdit: boolean }>()

const NS = 'knowledgeBase.feedback'
const STATUSES: FeedbackStatus[] = ['open', 'fixed', 'wont_fix']
const { t } = useI18n()

const loading = ref(false)
const list = ref<AnswerFeedbackList>({ items: [], by_status: {}, by_error_type: {} })
const statusFilter = ref<FeedbackStatus | ''>('')
const shownItems = computed(() =>
  statusFilter.value ? list.value.items.filter((f) => f.status === statusFilter.value) : list.value.items,
)

const drawerVisible = ref(false)
const detailLoading = ref(false)
const detail = ref<AnswerFeedbackDetail | null>(null)
const toolCalls = computed(() => toolCallsOf(detail.value?.message))
const saving = ref(false)
const triage = reactive({
  error_type: '' as string,
  status: 'open' as FeedbackStatus,
  must_contain: [] as string[],
  must_not_contain: [] as string[],
  regression: false,
})

const errorTypeLabel = (type: string) => t(`${NS}.errorType.${type}`)
const formatTime = (iso: string) => new Date(iso).toLocaleString()

async function load() {
  if (!props.knowledgeBaseId) return
  loading.value = true
  try {
    const res = await listKnowledgeBaseFeedback(props.knowledgeBaseId)
    if (res?.data) list.value = res.data
  } catch {
    MessagePlugin.error(t(`${NS}.loadFailed`))
  } finally {
    loading.value = false
  }
}

async function openDetail(id: string) {
  drawerVisible.value = true
  detailLoading.value = true
  detail.value = null
  try {
    const res = await getKnowledgeBaseFeedback(props.knowledgeBaseId, id)
    detail.value = res?.data ?? null
    const f = detail.value?.feedback
    if (f) {
      Object.assign(triage, {
        error_type: f.error_type || '',
        status: f.status,
        must_contain: [...(f.must_contain ?? [])],
        must_not_contain: [...(f.must_not_contain ?? [])],
        regression: f.regression,
      })
    }
  } catch {
    MessagePlugin.error(t(`${NS}.loadFailed`))
    drawerVisible.value = false
  } finally {
    detailLoading.value = false
  }
}

async function saveTriage() {
  const id = detail.value?.feedback.id
  if (!id) return
  saving.value = true
  try {
    const res = await triageFeedback(props.knowledgeBaseId, id, {
      ...triage,
      // t-select clears to undefined
      error_type: triage.error_type || '',
    })
    if (res?.data && detail.value) detail.value.feedback = res.data
    MessagePlugin.success(t(`${NS}.saved`))
    await load()
  } catch {
    MessagePlugin.error(t(`${NS}.saveFailed`))
  } finally {
    saving.value = false
  }
}

watch(() => props.knowledgeBaseId, load, { immediate: true })
</script>

<style scoped lang="less">
.kb-feedback {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  gap: 12px;
  padding: 4px 0;
}

.kb-feedback__summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.kb-feedback__chip {
  padding: 2px 10px;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-md);
  cursor: pointer;

  &.active {
    border-color: var(--td-brand-color);
    color: var(--td-brand-color);
  }
}

.kb-feedback__type {
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
}

.kb-feedback__list {
  margin: 0;
  padding: 0;
  list-style: none;
  overflow-y: auto;
}

.kb-feedback__row {
  display: grid;
  grid-template-columns: 20px minmax(0, 2fr) minmax(0, 1.5fr) auto;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 10px 8px;
  border: none;
  border-bottom: 1px solid var(--td-component-stroke);
  background: transparent;
  color: var(--td-text-color-primary);
  font-size: var(--app-text-base);
  text-align: left;
  cursor: pointer;

  &:hover {
    background: var(--td-bg-color-container-hover);
  }
}

.kb-feedback__question,
.kb-feedback__note {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kb-feedback__note,
.kb-feedback__time {
  color: var(--td-text-color-secondary);
}

.kb-feedback__meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--app-text-sm);
}

.is-bad {
  color: var(--td-error-color);
}

.is-good {
  color: var(--td-success-color);
}

.kb-feedback__detail {
  display: flex;
  flex-direction: column;
  gap: 16px;

  h4 {
    display: flex;
    gap: 12px;
    align-items: baseline;
    margin: 0 0 6px;
  }

  summary {
    cursor: pointer;
    padding: 4px 0;
  }
}

.kb-feedback__triage {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--td-component-stroke);
}

.kb-feedback__triage-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.kb-feedback__text {
  margin: 4px 0;
  padding: 8px;
  max-height: 360px;
  overflow: auto;
  border-radius: var(--app-radius-sm);
  background: var(--td-bg-color-secondarycontainer);
  font-size: var(--app-text-sm);
  white-space: pre-wrap;
  word-break: break-word;
}

.kb-feedback__passage-title {
  margin-top: 6px;
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
}

.kb-feedback__message {
  margin-left: 12px;
}

.kb-feedback__hint {
  color: var(--td-text-color-placeholder);

  &.is-error {
    color: var(--td-error-color);
  }
}
</style>
