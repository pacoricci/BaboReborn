// Run with node --import tsx. Each revision decodes its own captured bytes.
// No normalizing, rounding or rebuilding via JSON, which would lose signed zero.
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { BinaryReader } from '@bufbuild/protobuf/wire';
import { createDeliveryParser } from '../frontend/src/network/protocol.ts';

const [
  baseline = 'output/benchmarks/replication/baseline',
  candidate = 'output/benchmarks/precision/corpus',
] = process.argv.slice(2);
const reference = resolve(baseline, 'precision/corpus');
const original = await import(
  pathToFileURL(resolve(baseline, 'source/frontend/src/network/protocol.ts')).href
);
const manifest = (dir) => JSON.parse(readFileSync(resolve(dir, 'manifest.json'), 'utf8'));
const before = manifest(reference);
const after = manifest(candidate);
for (const key of ['players', 'recipient', 'simulatedSeconds'])
  assert.equal(after[key], before[key]);
assert.ok(before.results.length && before.results.length === after.results.length);

function stream(dir, row) {
  const data = readFileSync(resolve(dir, row.file));
  assert.equal(createHash('sha256').update(data).digest('hex'), row.sha256);
  return new BinaryReader(data);
}
function gameplayBytes(row) {
  const { state, events, cues } = row.replay.traffic;
  return state.wireBytes + events.wireBytes + cues.wireBytes;
}
const results = [];
for (const prior of before.results) {
  const current = after.results.find((r) => r.file === prior.file);
  assert.equal(current.frames, prior.frames);
  assert.equal(current.replay.authoritySHA256, prior.replay.authoritySHA256, prior.file);
  for (const kind of ['state', 'events', 'cues'])
    assert.equal(current.replay.traffic[kind].messages, prior.replay.traffic[kind].messages);
  const a = stream(reference, prior),
    b = stream(candidate, current);
  const readBefore = original.createDeliveryParser?.() ?? original.parseDelivery;
  const readAfter = createDeliveryParser();
  for (let i = 0; i < prior.frames; i++) {
    const expected = readBefore(a.bytes()),
      actual = readAfter(b.bytes());
    assert.equal(expected.version, before.protocol);
    assert.equal(actual.version, after.protocol);
    expected.version = expected.body.version = after.protocol;
    assert.deepEqual(actual, expected, prior.file + ' frame ' + i);
  }
  assert.equal(a.pos, a.len);
  assert.equal(b.pos, b.len);
  const oldBytes = gameplayBytes(prior),
    newBytes = gameplayBytes(current);
  results.push({
    file: prior.file,
    identicalFrames: prior.frames,
    oldBytes,
    newBytes,
    savedPercent: 100 * (1 - newBytes / oldBytes),
  });
}
console.log(JSON.stringify(results, null, 2));
