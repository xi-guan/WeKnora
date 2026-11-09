// the quote check's note lines (internal/agent/quote_check.go), read back into what the answer card marks

export interface Notes {
  // the answer has no 「」 quote at all
  noQuotes: boolean
  // paragraphs without a quote: the total, and the first ones as the check previewed them (first 20 characters)
  unquoted: { count: number; previews: string[] }
  // quotes the check could not find in the passages
  missing: string[]
  // lines this page does not know, shown as they are
  other: string[]
}

const UNQUOTED = /^没有附原文引用的段落 \((\d+) 段\): (.*)$/
const MISSING = /^找不到出处的引用: (.*)$/

export function parseNotes(lines: string[]): Notes {
  const out: Notes = { noQuotes: false, unquoted: { count: 0, previews: [] }, missing: [], other: [] }
  for (const line of lines) {
    let m: RegExpExecArray | null
    if (line.startsWith('本回答没有附任何原文引用')) out.noQuotes = true
    else if ((m = UNQUOTED.exec(line))) {
      out.unquoted.count = Number(m[1])
      // previews are joined as "a…"、"b…"; split on the joint so a quote mark inside a paragraph survives
      out.unquoted.previews = m[2]!
        .replace(/^"|"$/g, '')
        .split('"、"')
        .map((x) => x.trim())
    } else if ((m = MISSING.exec(line))) out.missing = [...m[1]!.matchAll(/「([^」]*)」/g)].map((x) => x[1]!)
    else out.other.push(line)
  }
  return out
}
