import { BinaryWriter } from '@bufbuild/protobuf/wire';
import { PROTOCOL } from '../contracts/session';
import type { Command, Receipt } from '../contracts/session';

// Each WebSocket message is self-contained. Mirror transport/upload.go:
// positional unsigned varints, length-prefixed UTF-8 and little-endian doubles.
const INPUT = 1;
const RECEIPT = 2;

function axis(writer: BinaryWriter, value: number): void {
  // Keyboard axes fit in one byte. Preserve every other value, including -0.
  if (value === -1 || Object.is(value, 0) || value === 1) writer.uint32(value + 1);
  else writer.uint32(3).double(value);
}

export function encodeInput(inputs: Command[], generation: number): Uint8Array<ArrayBuffer> {
  const writer = new BinaryWriter().uint32(PROTOCOL).uint32(INPUT).uint64(generation);
  writer.uint32(inputs.length);
  for (const command of inputs) {
    const { seq, life, pickup, x, y, aim, view } = command;
    const flags =
      (command.fire ? 1 : 0) |
      (command.secondary ? 2 : 0) |
      (command.grenade ? 4 : 0) |
      (command.molotov ? 8 : 0) |
      (view ? 16 : 0);
    writer
      .uint32(seq)
      .uint64(life)
      .uint32(pickup ?? 0)
      .uint32(flags);
    axis(writer, x);
    axis(writer, y);
    writer.double(aim.x).double(aim.y);
    if (view) {
      writer.uint32(view.round).uint32(view.from).uint32(view.to).uint32(view.latest);
      writer.double(view.alpha);
    }
  }
  return writer.finish();
}

export function encodeReceipt(receipt: Receipt): Uint8Array<ArrayBuffer> {
  return new BinaryWriter()
    .uint32(PROTOCOL)
    .uint32(RECEIPT)
    .uint64(receipt.generation)
    .uint64(receipt.sequence)
    .uint64(receipt.eventThrough)
    .string(receipt.connection)
    .finish();
}
