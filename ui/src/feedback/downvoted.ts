import { ref } from 'vue'
import { kbFeedback, listKnowledgeBases } from '@/api/endpoints'
import type { AnswerFeedback } from '@/api/types'
import { dayName, dayOf, when } from '@/format'

export interface Row extends AnswerFeedback {
  kbId: string
}

// down-voted answers, newest first; null until loaded. Shared by the nav count and the feedback page
export const downvoted = ref<Row[] | null>(null)

export async function loadDownvoted(): Promise<Row[]> {
  const kbs = await listKnowledgeBases()
  // a feedback row is listed under every KB the answer searched, so keep one per message
  const seen = new Set<string>()
  const lists = await Promise.all(kbs.map(async (kb) => (await kbFeedback(kb.id).catch(() => [])).map((f) => ({ ...f, kbId: kb.id }))))
  const rows = lists
    .flat()
    .filter((f) => f.rating === -1 && !seen.has(f.message_id) && seen.add(f.message_id))
    .sort((a, b) => b.created_at.localeCompare(a.created_at))
  downvoted.value = rows
  return rows
}

// feedbackTime reads "Today 14:34", "Yesterday 16:50" or "19 Oct 10:22" in the chosen language
export function feedbackTime(iso: string, now = new Date()): string {
  const day = dayOf(iso, now)
  const clock = when(iso, new Date(iso))
  return `${day === 'earlier' ? when(iso, now) : dayName(day)} ${clock}`
}
