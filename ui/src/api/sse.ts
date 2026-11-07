// createSSEParser turns text read from an event-stream body into the data payload of each event.
export function createSSEParser(onData: (data: string) => void) {
  let buffer = ''
  let dataLines: string[] = []

  const line = (raw: string) => {
    const text = raw.endsWith('\r') ? raw.slice(0, -1) : raw
    if (text === '') {
      if (dataLines.length > 0) onData(dataLines.join('\n'))
      dataLines = []
      return
    }
    if (text.startsWith(':')) return
    const colon = text.indexOf(':')
    const field = colon === -1 ? text : text.slice(0, colon)
    if (field !== 'data') return
    let value = colon === -1 ? '' : text.slice(colon + 1)
    if (value.startsWith(' ')) value = value.slice(1)
    dataLines.push(value)
  }

  return {
    push(chunk: string) {
      buffer += chunk
      let nl = buffer.indexOf('\n')
      while (nl !== -1) {
        line(buffer.slice(0, nl))
        buffer = buffer.slice(nl + 1)
        nl = buffer.indexOf('\n')
      }
    },
    // a stream that closes without a trailing blank line still ends its last event
    end() {
      if (buffer !== '') line(buffer)
      buffer = ''
      line('')
    },
  }
}
