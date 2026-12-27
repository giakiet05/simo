import { send } from './client.ts'

/** One server-sent event. */
export interface StreamEvent {
  name: string
  data: Record<string, unknown>
}

/** Splits a stream of text into server-sent events, whatever the chunk borders are. */
export async function* readEvents(chunks: AsyncIterable<string>): AsyncGenerator<StreamEvent> {
  let buffer = ''
  for await (const chunk of chunks) {
    buffer += chunk
    const blocks = buffer.split('\n\n')
    buffer = blocks.pop() ?? ''
    for (const block of blocks) {
      const lines = block.split('\n')
      const field = (name: string) => lines.filter((line) => line.startsWith(`${name}: `)).map((line) => line.slice(name.length + 2)).join('\n')
      const data = field('data')
      // Comments such as ": keep-alive" carry no data.
      if (data) yield { name: field('event'), data: JSON.parse(data) as Record<string, unknown> }
    }
  }
}

async function* decode(body: ReadableStream<Uint8Array>): AsyncGenerator<string> {
  const reader = body.pipeThrough(new TextDecoderStream() as ReadableWritablePair<string, Uint8Array>).getReader()
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) return
      yield value
    }
  } finally {
    await reader.cancel()
  }
}

/** Sends a question (and optional base64 JPEG photo) to the assistant and yields stream events. */
export async function* streamAnswer(id: string, content: string, signal: AbortSignal, image?: string): AsyncGenerator<StreamEvent> {
  const body = image ? { id, content, image } : { id, content }
  const response = await send('POST', '/ai/messages', body, signal)
  if (response.body) yield* readEvents(decode(response.body))
}
