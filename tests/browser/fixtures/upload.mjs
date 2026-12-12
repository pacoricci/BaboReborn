import { BinaryReader } from '@bufbuild/protobuf/wire';
import { PROTOCOL } from '../../../frontend/src/contracts/session.ts';

// Inspect the exact frames emitted by the browser for the shot and recovery tests.
export function parseUpload(payload) {
  if (typeof payload === 'string') return JSON.parse(payload);
  const reader = new BinaryReader(payload);
  if (reader.uint32() !== PROTOCOL) throw new Error('Unexpected upload version');
  const kind = reader.uint32();
  const generation = Number(reader.uint64());
  if (kind === 2) {
    const sequence = Number(reader.uint64());
    const eventThrough = Number(reader.uint64());
    const connection = reader.string();
    return { type: 'receipt', receipt: { generation, sequence, eventThrough, connection } };
  }
  if (kind !== 1) throw new Error('Unexpected upload kind');
  const count = reader.uint32();
  const inputs = [];
  for (let i = 0; i < count; i++) {
    const seq = reader.uint32();
    reader.uint64(); // life
    reader.uint32(); // pickup
    const flags = reader.uint32();
    for (let axis = 0; axis < 2; axis++) if (reader.uint32() === 3) reader.double();
    reader.double(); // aim.x
    reader.double(); // aim.y
    const view = flags & 16 && {
      round: reader.uint32(),
      from: reader.uint32(),
      to: reader.uint32(),
      latest: reader.uint32(),
      alpha: reader.double(),
    };
    inputs.push({ seq, fire: !!(flags & 1), view });
  }
  return { type: 'input', inputs };
}
