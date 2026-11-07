import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createSSEParser } from './sse'

const collect = (chunks: string[], end = true) => {
  const out: string[] = []
  const p = createSSEParser((d) => out.push(d))
  chunks.forEach((c) => p.push(c))
  if (end) p.end()
  return out
}

test('event split across reads arrives once, whole', () => {
  const out = collect(['event:message\nda', 'ta:{"response_type":"ans', 'wer"}\n', '\n'], false)
  assert.deepEqual(out, ['{"response_type":"answer"}'])
})

test('gin frames without a space after the colon and CRLF endings', () => {
  const out = collect(['event:message\r\ndata:{"a":1}\r\n\r\nevent:message\r\ndata:{"a":2}\r\n\r\n'], false)
  assert.deepEqual(out, ['{"a":1}', '{"a":2}'])
})

test('comments and other fields are skipped, multi-line data is joined', () => {
  const out = collect([': ping\nid: 7\ndata: one\ndata: two\n\n'], false)
  assert.deepEqual(out, ['one\ntwo'])
})

test('last event without a trailing blank line is delivered on end', () => {
  assert.deepEqual(collect(['data: {"response_type":"complete"}']), ['{"response_type":"complete"}'])
})

test('blank lines with no data deliver nothing', () => {
  assert.deepEqual(collect(['\n\n\n']), [])
})
