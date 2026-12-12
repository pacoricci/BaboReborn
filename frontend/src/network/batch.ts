import { BinaryReader } from '@bufbuild/protobuf/wire';
import type { ShotCue } from '../contracts/session';
import { SHOTGUN } from '../gameconfig/tuning';

// Mirror backend/server/wire/batch.go. Limit counts before expanding untrusted
// records, then use the same semantic checks as all other server deliveries.
export const MAX_EVENTS = 256;
export const MAX_CUES = 160;

function integer(reader: BinaryReader, max = Number.MAX_SAFE_INTEGER): number {
  const n = Number(reader.uint64());
  if (n > max) throw new Error('Invalid batch integer.');
  return n;
}

function vector(reader: BinaryReader, base: ShotCue['from']) {
  const mask = integer(reader, 7);
  return {
    x: mask & 1 ? reader.double() : base.x,
    y: mask & 2 ? reader.double() : base.y,
    z: mask & 4 ? reader.double() : base.z,
  };
}

function shot(reader: BinaryReader, origin: ShotCue['from'], pellet = false): ShotCue {
  const flags = integer(reader, 3);
  const kind = reader.string(true);
  const from = vector(reader, origin);
  const result: ShotCue = { from, to: vector(reader, from), killed: !!(flags & 2) };
  if (flags & 1) result.surface = true;
  if (kind) result.kind = kind;
  const count = integer(reader, pellet ? 0 : SHOTGUN.pellets);
  if (count) result.pellets = Array.from({ length: count }, () => shot(reader, from, true));
  return result;
}

function record(reader: BinaryReader, cue: boolean): Record<string, unknown> {
  const header = {
    occurredAtMs: integer(reader),
    id: integer(reader),
    tick: integer(reader),
    round: integer(reader),
    kind: reader.string(true),
    ownerId: integer(reader),
    life: integer(reader),
    position: vector(reader, { x: 0, y: 0, z: 0 }),
  };
  const result: Record<string, unknown> = header;
  if (cue) {
    const flags = integer(reader, 3);
    if (flags & 1) result.radius = reader.double();
    if (flags & 2) result.shot = shot(reader, header.position);
  } else {
    const sourceId = integer(reader);
    const action = integer(reader);
    const signal = reader.string(true);
    const phase = reader.string(true);
    const weapon = reader.string(true);
    const amount = reader.double();
    const activity = reader.string(true);
    if (sourceId) result.sourceId = sourceId;
    if (action) result.action = action;
    if (signal) result.signal = signal;
    if (phase) result.phase = phase;
    if (weapon) result.weapon = weapon;
    if (amount !== 0) result.amount = amount;
    if (activity) result.activity = JSON.parse(activity);
  }
  return result;
}

export function decodeBatchDelivery(bytes: Uint8Array) {
  const reader = new BinaryReader(bytes);
  reader.pos = 1; // Zero prefix distinguishes the batch from a Protobuf snapshot.
  const version = integer(reader);
  const cue = integer(reader, 1) === 1;
  const connection = reader.string(true);
  const sequence = integer(reader);
  const generation = integer(reader);
  const eventThrough = integer(reader);
  const sentAtMs = integer(reader);
  const tick = integer(reader);
  const after = integer(reader);
  const count = integer(reader, cue ? MAX_CUES : MAX_EVENTS);
  const records = Array.from({ length: count }, () => record(reader, cue));
  if (reader.pos !== reader.len) throw new Error('Trailing batch bytes.');
  return {
    type: 'delivery',
    version,
    connection,
    sequence,
    generation,
    eventThrough,
    sentAtMs,
    kind: cue ? 'cues' : 'events',
    body: {
      type: 'events',
      version,
      tick,
      after,
      through: eventThrough,
      events: cue ? [] : records,
      cues: cue ? records : [],
    },
  };
}
