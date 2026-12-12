// Authority clock mirrored from backend/gameconfig/timing.go; handshakes reject other rates.
export const TICK_HZ = 120; // [Hz]
export const TICK_SECONDS = 1 / TICK_HZ; // [s]
// Mirrors backend/server/match.SnapshotEvery, independent of delivery pacing.
export const SNAPSHOT_INTERVAL_TICKS = 4;
