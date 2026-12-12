import test from 'node:test';
import assert from 'node:assert/strict';
import { compatibilityProblem, gameProfile, parseServerInfo } from '../../src/network/discovery';
import { PROTOCOL } from '../../src/contracts/session';

void test('discovery checks versions and profiles and leaves full-room replacement to admission', async () => {
  const profile = await gameProfile();
  const info = parseServerInfo({
    schema: 1,
    name: 'Community',
    mode: 'dm',
    map: 'The Yard',
    protocol: PROTOCOL,
    profile,
    occupied: 1,
    capacity: 2,
    details: {
      players: 1,
      bots: 0,
      spectators: 0,
      mapId: 'yard',
      scoreLimit: 20,
      timeLimitSeconds: 600,
    },
  });
  assert.equal(compatibilityProblem(info, profile), null);
  const map = '🌍'.repeat(80);
  assert.equal(parseServerInfo({ ...info, map }).map, map);
  assert.throws(() => parseServerInfo({ ...info, map: map + 'x' }));
  assert.throws(() => parseServerInfo({ ...info, schema: 2 }));
  for (const details of [undefined, null, { ...info.details, players: 2 }])
    assert.throws(() => parseServerInfo({ ...info, details }));
  assert.match(compatibilityProblem({ ...info, protocol: PROTOCOL + 1 }, profile)!, /version/);
  assert.match(compatibilityProblem({ ...info, profile: '0'.repeat(64) }, profile)!, /settings/);
  const full = { ...info, occupied: 2 };
  assert.equal(compatibilityProblem(full, profile), null);
});
void test('untrusted discovery data is bounded before presentation', () => {
  for (const value of [null, {}, { schema: 2 }, { occupied: -1 }])
    assert.throws(() => parseServerInfo(value));
});
