<template>
  <span v-if="sessionId && messageId" class="answer-feedback">
    <t-button size="small" variant="outline" shape="round" :title="t('chat.feedback.good')"
      :class="{ 'is-active': rating === 1 }" :disabled="saving" @click.stop="rateGood">
      <t-icon :name="rating === 1 ? 'thumb-up-filled' : 'thumb-up'" />
    </t-button>
    <t-button size="small" variant="outline" shape="round" :title="t('chat.feedback.bad')"
      :class="{ 'is-active': rating === -1 }" :disabled="saving" @click.stop="openDialog">
      <t-icon :name="rating === -1 ? 'thumb-down-filled' : 'thumb-down'" />
    </t-button>
    <t-dialog v-model:visible="dialogVisible" attach="body" :header="t('chat.feedback.dialogTitle')" width="520px"
      :confirm-btn="{ content: t('chat.feedback.submit'), loading: saving }"
      :cancel-btn="t('chat.feedback.cancel')" @confirm="rateBad">
      <div class="answer-feedback__form">
        <label class="answer-feedback__label">{{ t('chat.feedback.commentLabel') }}</label>
        <t-textarea v-model="comment" :placeholder="t('chat.feedback.commentPlaceholder')"
          :maxlength="MAX_TEXT" :autosize="{ minRows: 3, maxRows: 8 }" />
        <label class="answer-feedback__label">{{ t('chat.feedback.expectedLabel') }}</label>
        <t-textarea v-model="expected" :placeholder="t('chat.feedback.expectedPlaceholder')"
          :maxlength="MAX_TEXT" :autosize="{ minRows: 2, maxRows: 8 }" />
      </div>
    </t-dialog>
  </span>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'

import { listSessionFeedback, rateAnswer, type AnswerFeedbackInput } from '@/api/answer-feedback'
import { feedbackFor, loadSessionFeedback, submitFeedback } from './answerFeedbackState'

// same cap as maxFeedbackTextRunes in the backend
const MAX_TEXT = 4000

const props = defineProps<{ sessionId: string; messageId: string }>()
const { t } = useI18n()

const saving = ref(false)
const dialogVisible = ref(false)
const comment = ref('')
const expected = ref('')
const rating = computed(() => feedbackFor(props.messageId)?.rating)

watch(() => props.sessionId, (id) => loadSessionFeedback(id, listSessionFeedback), { immediate: true })

async function send(input: AnswerFeedbackInput) {
  saving.value = true
  try {
    await submitFeedback(props.sessionId, props.messageId, input, rateAnswer)
    MessagePlugin.success(t('chat.feedback.saved'))
    return true
  } catch {
    MessagePlugin.error(t('chat.feedback.failed'))
    return false
  } finally {
    saving.value = false
  }
}

function rateGood() {
  if (rating.value !== 1) send({ rating: 1 })
}

function openDialog() {
  const saved = feedbackFor(props.messageId)
  comment.value = saved?.rating === -1 ? saved.comment : ''
  expected.value = saved?.rating === -1 ? saved.expected_answer : ''
  dialogVisible.value = true
}

async function rateBad() {
  if (await send({ rating: -1, comment: comment.value.trim(), expected_answer: expected.value.trim() })) {
    dialogVisible.value = false
  }
}
</script>

<style scoped lang="less">
// the toolbar's own gap, so the two buttons sit like the others
.answer-feedback {
  display: inline-flex;
  gap: 4px;
}

.answer-feedback .t-button.is-active {
  color: var(--td-brand-color);
}

.answer-feedback__form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.answer-feedback__label {
  font-size: var(--app-text-md);
  color: var(--td-text-color-secondary);
}
</style>
