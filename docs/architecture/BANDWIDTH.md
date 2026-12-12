# Gameplay bandwidth on protocol 2

On 12 December 2026 the active 16-client workload used **67.5% fewer WebSocket
bytes per player** than protocol 1 at `1b02373e5325fcfc96d5ef911ce0d8bbda27ffdd`.
The [protocol changes](NETWORKING.md#encoding-and-compatibility) preserve the
simulation, input batching, snapshot cadence, compression and pose precision.
The browser, central service and community servers need matching builds.

## Active clients

One Yard room on an Apple M4, with 16 separate connections and no bots. The
[driver](../../benchmarks/measure-replication.mjs) alternated the build order
in three pairs. Each run warmed up for 4 s and measured 20 s. The
[clients](../../benchmarks/measure-server-rooms.ts) used each revision's
OnlineSession, prediction, input batching, parser and encoder with scripted
movement, aim, firing and respawns. Both negotiated permessage-deflate
without context takeover and allowed compression of small uploads. One host
ran the Go server and Node clients over IPv4 loopback.

| Direction |   v1 bytes |   v2 bytes | v1 B/s per player | v2 B/s per player | Saved | Lowest seat saving |
| --------- | ---------: | ---------: | ----------------: | ----------------: | ----: | -----------------: |
| Upload    | 14,258,666 |  3,917,232 |            14,841 |             4,078 | 72.5% |              71.4% |
| Download  | 41,872,286 | 14,302,425 |            43,583 |            14,888 | 65.8% |              65.3% |
| Total     | 56,130,952 | 18,219,657 |            58,425 |            18,966 | 67.5% |              67.1% |

Byte totals sum actual changes in each TCP socket's `bytesWritten` and
`bytesRead` across [48 player windows per build](protocol-2-wire.csv). They include compressed
WebSocket frames, client masks, receipts, controls and probes. The HTTP upgrade,
initial join, TLS, TCP/IP and link headers are excluded. Rates average the
individual measured wall-clock rates. The last column takes the smallest
reduction among seats after averaging each seat over the three runs.
Even when evaluated separately, all 48 seat pairs saved at least 70.2% on
upload and 63.7% on download.

| Measure                                |            v1 |             v2 |
| -------------------------------------- | ------------: | -------------: |
| Input commands per second              |        115.98 |         115.62 |
| Send to acknowledging checkpoint, p95  |      66.02 ms |       64.55 ms |
| Snapshot delivery rate                 |      29.98 Hz |       30.00 Hz |
| Snapshot interval, p95                 |      36.98 ms |       37.50 ms |
| Estimated snapshot age on arrival, p95 |       5.73 ms |        4.92 ms |
| Position correction, p95               | 0.00374 cells | <0.00001 cells |
| Server tick time, p95                  |      0.307 ms |       0.380 ms |
| Snapshot capture and encoding, p95     |      0.295 ms |       0.369 ms |
| Server CPU, percentage of one core     |        23.75% |         16.41% |

Percentiles are means of the individual run or peer percentiles. Encoding
added about 74 µs at p95. Tick time stayed well within the 8.33 ms simulation
budget. Both builds sustained 120 Hz with zero dropped wall ticks, skipped
snapshots, starved frames, rejections, recoveries or disconnects. Live
trajectories vary with scheduling and respawns. Three pairs on loopback
cannot establish performance across networks or hardware.

## Browser checks

Playwright drove one Chromium WebGL client at 800 × 600 on Bastion with
15 bots, automatic respawn, continuous movement, rotating aim and firing.
A loopback TCP relay counted bytes read from each side of the native game
WebSocket. Chromium negotiated permessage-deflate without context takeover.
After 5 s of warmup, each build ran for two 20 s windows in v1, v2, v2, v1
order. The pooled browser diagnostics and measured socket bytes were as follows.

| Measure                           |                    v1 |                    v2 |
| --------------------------------- | --------------------: | --------------------: |
| Upload bytes                      |               560,257 |               180,238 |
| Download bytes                    |             2,159,732 |               844,942 |
| Combined B/s                      |                68,003 |                25,629 |
| Rendered frames/s                 |                 59.98 |                 60.02 |
| Frame interval p50 / p95 / p99    | 16.7 / 17.8 / 18.6 ms | 16.7 / 18.3 / 18.7 ms |
| Longest frame                     |               32.8 ms |               27.1 ms |
| Snapshot interval p95 / p99       |        38.5 / 40.1 ms |        41.1 / 51.7 ms |
| Snapshot age on arrival p95 / p99 |          7.4 / 8.5 ms |        7.8 / 21.75 ms |
| Snapshot parsing / processing p95 |          0.3 / 0.6 ms |          0.3 / 0.6 ms |
| Position correction p95           |               0 cells |               0 cells |

These runs saved 67.8% upstream and 60.9% downstream, or **62.3% combined**.
Both builds delivered 1,201 snapshots. Neither experienced interpolation
starvation, resyncs or disconnects. The longer tail in snapshot arrivals
warrants checking on more hardware. In an earlier v2 pilot that overlapped
CPU-intensive tests, one render interval reached 458.5 ms while snapshots
continued to arrive. It did not recur in the isolated runs. A separate 15 s
duel with one bot saved 68.3% upstream and 62.7% downstream.

One additional 20 s run per build with 15 bots delayed every TCP chunk by
20 ms in each direction. Median probe RTT was 47.1 ms on v1 and 42.4 ms on
v2. Upload fell from 271,493 to 88,156 bytes and download from 1,087,871
to 402,604 bytes, saving **63.9% combined**. Frame interval p95 was
18.5 / 17.4 ms and snapshot interval p95 was 36.6 / 35.3 ms for v1 / v2.
Estimated snapshot age p95 increased from 22.45 to 27.05 ms. Both reached
about 60 fps with no interpolation starvation, resyncs or disconnects.
These automated runs did not exercise WAN loss, TLS or human play.

## Deterministic accuracy

Nine seeded 30 s replays with 16 participants covered Yard, Crossing and
Cryo Lab, including CTF. All 8,100 decoded snapshots for the observed seat
were deeply equal after changing only the two protocol version fields.
The comparison retains signed zero and checks file hashes, authority hashes
and state, event and cue message counts. State, event and cue download bytes
fell 64.5–68.4% across these replays. Separate cross-language fixtures
exercise the input, receipt, event and cue fields and malformed frames.

## Reproduction

Use fresh output directories with project dependencies and generated assets
available. Build the baseline from the repository root.

```sh
rev=1b02373e5325fcfc96d5ef911ce0d8bbda27ffdd
base="$PWD/output/benchmarks/replication/baseline"
mkdir -p "$base/source"
git archive "$rev" | tar -x -C "$base/source"
ln -s "$PWD/node_modules" "$base/source/node_modules"
make -C "$base/source" build-dev
cp "$base/source/output/identity-dev/server" "$base/server"
sha=$(shasum -a 256 "$base/server" | cut -d ' ' -f 1)
printf '{"revision":"%s","serverSHA256":"%s"}\n' "$rev" "$sha" > "$base/manifest.json"
```

Serve the local central fixture in another terminal with
`BABOREBORN_DEV_PORT_OFFSET=500 make -C output/benchmarks/replication/baseline/source dev`.
Run the following sequentially with other workloads stopped.

```sh
make build-dev
make measure-replication MEASURE_ARGS='--pairs 3 --duration 20 --warmup 4 --scenarios yard-r1-c16-deflate --central http://127.0.0.1:18590'
make -C "$base/source" capture-snapshot-precision PRECISION_DIR="$base/precision"
make capture-snapshot-precision
node --import tsx benchmarks/compare-snapshot-precision.mjs
```

The live report in `output/benchmarks/replication/live/` includes the source
archive, build hashes, six raw reports and summary. Check `invalid`, the timing
metrics and `halvedBothDirections`. The latter requires a complete valid set
with at least 50% savings in both directions for every seat on average.
