import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { PROTOCOL } from '../../src/contracts/session';
import type { EventBatch } from '../../src/contracts/session';
import { parseDelivery } from '../../src/network/protocol';

void test('binary batches preserve every field of Go records and private coverage gaps', () => {
  const path = new URL(
    `../../../backend/server/transport/testdata/v${PROTOCOL}-batches.json`,
    import.meta.url,
  );
  const fixtures = JSON.parse(readFileSync(path, 'utf8')) as { data: string; body: EventBatch }[];
  assert.equal(fixtures.length, 3);
  for (const { data, body } of fixtures) {
    const bytes = Buffer.from(data, 'base64');
    assert.deepEqual(parseDelivery(bytes), {
      type: 'delivery',
      version: PROTOCOL,
      connection: 'batch',
      sequence: 128,
      generation: 1,
      eventThrough: body.through,
      sentAtMs: 123,
      kind: body.cues.length ? 'cues' : 'events',
      body,
    });
    for (let n = 0; n < bytes.length; n++) assert.throws(() => parseDelivery(bytes.subarray(0, n)));
    assert.throws(() => parseDelivery(Buffer.concat([bytes, Buffer.of(0)])));
    bytes[2] = 2;
    assert.throws(() => parseDelivery(bytes));
  }
});
