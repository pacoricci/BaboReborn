// Protocol remote-pose units. Local checkpoints and other scalars are binary64.
export const POSITION_UNITS_PER_WORLD_UNIT = 4096;
export const ANGLE_STEPS_PER_TURN = 65536;

export function decodePosition(value: number): number {
  return value / POSITION_UNITS_PER_WORLD_UNIT;
}

// Deltas are differences of quantized endpoints, with the angle wrapped
// to the shortest signed 16-bit displacement. Recover integer units first.
export function applyPositionDelta(previous: number, delta: number): number {
  const units = previous * POSITION_UNITS_PER_WORLD_UNIT + delta;
  if (units < -0x80000000 || units > 0x7fffffff) throw new Error('Invalid pose displacement.');
  return decodePosition(units);
}

export function applyAngleDelta(previous: number, delta: number): number {
  if (delta < -32768 || delta > 32767) throw new Error('Invalid angle displacement.');
  const units = Math.round(previous * (ANGLE_STEPS_PER_TURN / (2 * Math.PI)));
  return decodeAngle((units + delta + ANGLE_STEPS_PER_TURN) % ANGLE_STEPS_PER_TURN);
}

export function decodeAngle(value: number): number {
  if (!Number.isInteger(value) || value < 0 || value >= ANGLE_STEPS_PER_TURN)
    throw new Error('Invalid quantized angle.');
  // Keep the gameplay convention [-pi, pi); interpolation uses circular distance.
  const signed = value >= ANGLE_STEPS_PER_TURN / 2 ? value - ANGLE_STEPS_PER_TURN : value;
  return signed * ((2 * Math.PI) / ANGLE_STEPS_PER_TURN);
}
