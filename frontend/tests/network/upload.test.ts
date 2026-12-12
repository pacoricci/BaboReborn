import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { PROTOCOL } from '../../src/contracts/session';
import type { Command, Receipt } from '../../src/contracts/session';
import { encodeInput, encodeReceipt } from '../../src/network/upload';

void test('binary player messages match the exact frames read by Go', () => {
  const path = new URL(
    `../../../backend/server/transport/testdata/v${PROTOCOL}-upload.json`,
    import.meta.url,
  );
  const fixtures = JSON.parse(readFileSync(path, 'utf8')) as {
    message:
      | { type: 'input'; generation: number; inputs: Command[] }
      | { type: 'receipt'; receipt: Receipt };
    wire: string;
  }[];
  assert.deepEqual(
    fixtures.map((v) => v.message.type),
    ['input', 'receipt'],
  );
  for (const { message, wire } of fixtures) {
    const data =
      message.type === 'input'
        ? encodeInput(message.inputs, message.generation)
        : encodeReceipt(message.receipt);
    assert.equal(Buffer.from(data).toString('base64'), wire);
    assert.ok(data.byteLength < Buffer.byteLength(JSON.stringify(message)) / 2);
  }
});
