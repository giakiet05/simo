import { expect, test } from 'vitest'
import { readEvents, type StreamEvent } from './stream.ts'

async function* pieces(...parts: string[]) {
  yield* parts
}

test('reads events split anywhere and skips comments', async () => {
  const events: StreamEvent[] = []
  for await (const event of readEvents(pieces('event: started\nda', 'ta: {"message_id":"1"}\n', '\n: keep-alive\n\nevent: text_', 'delta\ndata: {"text":"a\\n\\nb"}\n\n', 'event: done\ndata: {'))) {
    events.push(event)
  }
  expect(events).toEqual([
    { name: 'started', data: { message_id: '1' } },
    { name: 'text_delta', data: { text: 'a\n\nb' } },
  ])
})
