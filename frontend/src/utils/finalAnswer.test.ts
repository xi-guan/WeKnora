import assert from 'node:assert/strict'
import { test } from 'node:test'
import { thinkingEqualsAnswer } from './finalAnswer'

const draft = '赵玉真死于「神游剑气反噬」。\n\n他死前曾与姬千凡比剑, 打成平局后力竭而亡, 葬在青城山下。' +
  '后来雷无桀和萧瑟曾去山下祭拜, 唐莲也在场, 三人在墓前站了很久才离开, 第二天一早便动身前往雪月城。'

test('a draft that streamed as a step matches the answer that adds the check note', () => {
  const answer = draft + '\n\n> ⚠ 原文核对\n> - 没有附原文引用的段落 (1 段): "他死前曾与姬千凡比剑, 打成平局后力竭而…"'
  assert.equal(thinkingEqualsAnswer(draft, answer), true)
})

test('a rewritten answer does not match its draft', () => {
  assert.equal(thinkingEqualsAnswer(draft, '赵玉真死于「神游剑气反噬」。知识库没有写他和姬千凡比过剑。'), false)
})

test('a short opening line that the answer repeats is not the answer', () => {
  assert.equal(thinkingEqualsAnswer('赵玉真死于「神游剑气反噬」。', draft), false)
})
