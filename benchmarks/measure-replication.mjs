// Sequential A/B measurements: compile/test before running so competing work
// does not contaminate process CPU and scheduling samples.
import assert from 'node:assert/strict';
import { spawn, execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync, mkdirSync, existsSync } from 'node:fs';
import { resolve, join } from 'node:path';
import { parseArgs, promisify } from 'node:util';
const exec = promisify(execFile);
const { values } = parseArgs({
  options: {
    baseline: { type: 'string', default: 'output/benchmarks/replication/baseline' },
    central: { type: 'string', default: 'http://127.0.0.1:18090' },
    out: { type: 'string', default: 'output/benchmarks/replication/live' },
    summarize: { type: 'boolean', default: false },
    pairs: { type: 'string', default: '5' },
    scenarios: { type: 'string' },
    duration: { type: 'string', default: '30' },
    warmup: { type: 'string', default: '5' },
  },
});
const root = process.cwd(),
  baseline = resolve(values.baseline),
  out = resolve(values.out);
mkdirSync(out, { recursive: true });
const pairCount = Number(values.pairs);
const measuredSeconds = Number(values.duration),
  warmupSeconds = Number(values.warmup);
assert.ok(Number.isInteger(measuredSeconds) && measuredSeconds >= 3 && measuredSeconds <= 50);
assert.ok(Number.isInteger(warmupSeconds) && warmupSeconds >= 1 && warmupSeconds <= 30);
assert.ok(Number.isInteger(pairCount) && pairCount >= 3 && pairCount <= 5);
let configurations = [];
for (const rooms of [1, 4])
  for (const clients of [1, 8, 16])
    configurations.push({ rooms, clients, map: 'yard', compression: 'deflate' });
configurations.push(
  { rooms: 4, clients: 16, map: 'crossing', compression: 'deflate' },
  { rooms: 1, clients: 16, map: 'yard', compression: 'none' },
);
const label = (c) => `${c.map}-r${c.rooms}-c${c.clients}-${c.compression}`;
if (values.scenarios) {
  const requested = values.scenarios.split(',');
  assert.ok(
    requested.every((name) => configurations.some((c) => label(c) === name)),
    'Unknown scenario',
  );
  configurations = configurations.filter((c) => requested.includes(label(c)));
}
const filename = (c, pair, variant) => join(out, `${label(c)}-p${pair}-${variant}.json`);
const sha = (path) => createHash('sha256').update(readFileSync(path)).digest('hex');
const candidate = join(out, 'candidate-server');
async function run(c, pair, variant) {
  const path = filename(c, pair, variant),
    log = path.replace(/\.json$/, '.log');
  const args = [
    '--import',
    'tsx',
    'benchmarks/measure-server-rooms.ts',
    '--source',
    variant === 'baseline' ? join(baseline, 'source') : root,
    '--binary',
    variant === 'baseline' ? join(baseline, 'server') : candidate,
    '--central',
    values.central,
    '--rooms',
    String(c.rooms),
    '--clients',
    String(c.clients),
    '--map',
    c.map,
    '--compression',
    c.compression,
    '--active',
    '--runs',
    '1',
    '--warmup',
    values.warmup,
    '--duration',
    values.duration,
    '--out',
    path,
  ];
  let output = '';
  await new Promise((done, fail) => {
    const child = spawn(process.execPath, args, {
      cwd: root,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    const append = (chunk) => {
      output += chunk.toString();
    };
    child.stdout.on('data', append);
    child.stderr.on('data', append);
    child.once('error', fail);
    child.once('exit', (code) => {
      writeFileSync(log, output);
      if (code === 0) done();
      else fail(new Error(`${variant} ${label(c)} failed: ${output}`));
    });
  });
  const report = JSON.parse(readFileSync(path, 'utf8'));
  return metrics(report);
}
const mean = (samples) => samples.reduce((a, b) => a + b, 0) / samples.length;
function metrics(report) {
  const run = report.runs[0];
  assert.ok(run);
  const peers = run.rooms.flatMap((r) => r.observers);
  const state = peers.reduce((sum, p) => sum + (p.traffic.state?.wireMbitPerSecond ?? 0), 0);
  // Both counters use the same timed socket window. This also counts the
  // WebSocket headers, masks and control frames, regardless of decode timing.
  const wire = peers.map((p) => ({
    download: p.wireBytesIn,
    upload: p.wireBytesOut,
    combined: p.wireBytesIn + p.wireBytesOut,
    seconds: p.observedWallSeconds,
  }));
  const invalid = [];
  if (!Number.isFinite(run.serverCPU.percentOfOneCore) || !run.serverRSSBytes.n)
    invalid.push('missing process measurements');
  for (const r of run.rooms) {
    if (r.droppedWallTicks || r.disconnects || r.recoveries || r.rejected)
      invalid.push(`room ${r.id}: drop/disconnect/recovery/rejected`);
    if (
      r.effectiveTickHz < 119 ||
      r.effectiveTickHz > 121 ||
      r.effectiveSnapshotHz < 29.5 ||
      r.effectiveSnapshotHz > 30.5
    )
      invalid.push(`room ${r.id}: cadence`);
  }
  for (const p of peers) {
    if (p.errors.length || p.unexpectedDisconnect) invalid.push('peer errors/disconnect');
    if (
      !p.inputCommands ||
      !p.inputAckMs.n ||
      !p.sourceAgeMs.n ||
      !p.wireBytesOut ||
      !p.wireBytesIn
    )
      invalid.push('missing active traffic or clock samples');
    const hz = p.snapshots / p.observedWallSeconds;
    if (hz <= 0 || hz > 30.5) invalid.push('peer snapshot cadence');
    if (!p.playerCounts.length || p.playerCounts.some((n) => n !== 16))
      invalid.push('participant count');
    if (
      p.webSocketExtensions.includes('permessage-deflate') !==
      (report.conditions.compression === 'deflate')
    )
      invalid.push('compression negotiation');
  }
  return {
    state,
    wire,
    duration: report.conditions.requestedDurationSeconds,
    inputHz: mean(peers.map((p) => p.inputCommands / p.observedWallSeconds)),
    inputAckP95Ms: mean(peers.map((p) => p.inputAckMs.p95)),
    sourceAgeP95Ms: mean(peers.map((p) => p.sourceAgeMs.p95)),
    intervalP95Ms: mean(peers.map((p) => p.snapshotIntervalsMs.p95)),
    correctionP95: mean(peers.map((p) => p.correction.p95)),
    starvedFrames: peers.reduce((sum, p) => sum + p.starvedFrames, 0),
    cpu: run.serverCPU.percentOfOneCore,
    rss: run.serverRSSBytes.mean,
    snapshotHz:
      peers.reduce((sum, p) => sum + p.snapshots / p.observedWallSeconds, 0) / peers.length,
    minPeerHz: Math.min(...peers.map((p) => p.snapshots / p.observedWallSeconds)),
    skippedStates: peers.reduce((sum, p) => sum + p.missingSnapshots, 0),
    tickP95Micros: run.rooms.reduce((sum, r) => sum + r.tickMicros.p95, 0) / run.rooms.length,
    encodeP95Micros:
      run.rooms.reduce((sum, r) => sum + r.snapshotCaptureEncodeMicros.p95, 0) / run.rooms.length,
    invalid,
  };
}
function pairInvalid(before, after) {
  const invalid = [...before.invalid, ...after.invalid];
  // Preserve the selected baseline, report any coalesced publications, and
  // require at least its cadence. Two frames cover independent window boundaries.
  if (before.duration !== after.duration || before.wire.length !== after.wire.length)
    invalid.push('different measurement windows or client counts');
  if (after.minPeerHz < 29.5 || after.snapshotHz + 2 / before.duration < before.snapshotHz)
    invalid.push('candidate delivered fewer updates');
  return invalid;
}
function confidence(values) {
  let seed = 0x173910;
  const random = () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return seed / 2 ** 32;
  };
  const samples = [];
  for (let n = 0; n < 10000; n++) {
    let sum = 0;
    for (let i = 0; i < values.length; i++) sum += values[Math.floor(random() * values.length)];
    samples.push(sum / values.length);
  }
  samples.sort((a, b) => a - b);
  return {
    mean: values.reduce((a, b) => a + b, 0) / values.length,
    low: samples[249],
    high: samples[9749],
  };
}
function bandwidth(pairs, direction) {
  const rate = (peer) => peer[direction] / peer.seconds;
  const perPlayer = (run) => mean(run.wire.map(rate));
  const totals = (side) =>
    pairs.reduce(
      (sum, p) => sum + p[side].wire.reduce((bytes, peer) => bytes + peer[direction], 0),
      0,
    );
  const before = mean(pairs.map((p) => perPlayer(p.before)));
  const after = mean(pairs.map((p) => perPlayer(p.after)));
  const perSeat = pairs[0].before.wire.map((_, i) => {
    const average = (side) => mean(pairs.map((p) => rate(p[side].wire[i])));
    return 100 * (1 - average('after') / average('before'));
  });
  return {
    beforeWireBytes: totals('before'),
    afterWireBytes: totals('after'),
    beforeBytesPerSecond: before,
    afterBytesPerSecond: after,
    savedBytesPerSecond: confidence(pairs.map((p) => perPlayer(p.before) - perPlayer(p.after))),
    percentSaved: 100 * (1 - after / before),
    minSeatPercentSaved: Math.min(...perSeat),
  };
}
function summarize() {
  const rows = [];
  for (const c of configurations) {
    const pairs = [];
    for (let pair = 1; pair <= pairCount; pair++) {
      const a = filename(c, pair, 'baseline'),
        b = filename(c, pair, 'candidate');
      if (!existsSync(a) || !existsSync(b)) continue;
      pairs.push({
        before: metrics(JSON.parse(readFileSync(a, 'utf8'))),
        after: metrics(JSON.parse(readFileSync(b, 'utf8'))),
      });
    }
    if (!pairs.length) continue;
    const average = (key, side) => pairs.reduce((sum, p) => sum + p[side][key], 0) / pairs.length;
    const state = confidence(pairs.map((p) => p.before.state - p.after.state));
    const download = bandwidth(pairs, 'download');
    const upload = bandwidth(pairs, 'upload');
    const combined = bandwidth(pairs, 'combined');
    const quality = (side) => ({
      inputHz: average('inputHz', side),
      inputAckP95Ms: average('inputAckP95Ms', side),
      sourceAgeP95Ms: average('sourceAgeP95Ms', side),
      intervalP95Ms: average('intervalP95Ms', side),
      correctionP95: average('correctionP95', side),
      starvedFrames: pairs.reduce((sum, p) => sum + p[side].starvedFrames, 0),
    });
    const invalid = pairs.flatMap((p) => pairInvalid(p.before, p.after));
    rows.push({
      ...c,
      pairs: pairs.length,
      beforeMbit: average('state', 'before'),
      afterMbit: average('state', 'after'),
      beforePerClientMbit: average('state', 'before') / (c.rooms * c.clients),
      afterPerClientMbit: average('state', 'after') / (c.rooms * c.clients),
      beforePerRoomMbit: average('state', 'before') / c.rooms,
      afterPerRoomMbit: average('state', 'after') / c.rooms,
      snapshotSaving: state,
      snapshotPercentSaved: (100 * state.mean) / average('state', 'before'),
      upload,
      download,
      combined,
      halvedBothDirections:
        pairs.length === pairCount &&
        !invalid.length &&
        upload.minSeatPercentSaved >= 50 &&
        download.minSeatPercentSaved >= 50,
      beforeQuality: quality('before'),
      afterQuality: quality('after'),
      beforeCPU: average('cpu', 'before'),
      afterCPU: average('cpu', 'after'),
      beforeRSS: average('rss', 'before'),
      afterRSS: average('rss', 'after'),
      beforeSnapshotHz: average('snapshotHz', 'before'),
      afterSnapshotHz: average('snapshotHz', 'after'),
      beforeSkippedStates: average('skippedStates', 'before'),
      afterSkippedStates: average('skippedStates', 'after'),
      cpuDifference: confidence(pairs.map((p) => p.after.cpu - p.before.cpu)),
      rssDifference: confidence(pairs.map((p) => p.after.rss - p.before.rss)),
      tickP95DifferenceMicros: confidence(
        pairs.map((p) => p.after.tickP95Micros - p.before.tickP95Micros),
      ),
      encodeP95DifferenceMicros: confidence(
        pairs.map((p) => p.after.encodeP95Micros - p.before.encodeP95Micros),
      ),
      invalid,
      status:
        pairs.length < pairCount
          ? 'incomplete'
          : invalid.length
            ? 'invalid'
            : combined.savedBytesPerSecond.low > 0
              ? 'combined saving'
              : 'inconclusive',
    });
  }
  const summary = {
    unit: 'Per-player B/s from socket counters including WebSocket frames and masking. Wire byte totals sum all peers and pairs. Snapshot metrics use decimal Mbit/s. Excludes HTTP upgrade, TCP/IP headers and TLS.',
    quality:
      'Means of per-peer rates and percentiles. Starved frames sum across players and runs. Input lag is send to first checkpoint acknowledging a command.',
    bootstrap: { resamples: 10000, seed: 0x173910, confidence: 0.95, paired: true },
    rows,
  };
  writeFileSync(join(out, 'summary.json'), JSON.stringify(summary, null, 2) + '\n');
  const table = [
    summary.unit,
    '',
    '| Scenario | Pairs | Direction | Before B/s | After B/s | Saved B/s [95% CI] | Saved % | Lowest seat saving % | Both directions halved on every seat |',
    '|---|---:|---|---:|---:|---:|---:|---:|---|',
    ...rows.flatMap((r) =>
      ['upload', 'download', 'combined'].map((direction) => {
        const d = r[direction],
          ci = d.savedBytesPerSecond;
        return `| ${label(r)} (${r.status}) | ${r.pairs} | ${direction} | ${d.beforeBytesPerSecond.toFixed(0)} | ${d.afterBytesPerSecond.toFixed(0)} | ${ci.mean.toFixed(0)} [${ci.low.toFixed(0)}, ${ci.high.toFixed(0)}] | ${d.percentSaved.toFixed(1)} | ${d.minSeatPercentSaved.toFixed(1)} | ${r.halvedBothDirections ? 'yes' : 'unproven'} |`;
      }),
    ),
  ];
  writeFileSync(join(out, 'summary.md'), table.join('\n') + '\n');
  return rows;
}
if (!values.summarize) {
  assert.ok(
    existsSync(join(baseline, 'manifest.json')) && existsSync(join(baseline, 'source')),
    'The --baseline directory must contain manifest.json and source/',
  );
  const manifest = JSON.parse(readFileSync(join(baseline, 'manifest.json'), 'utf8'));
  assert.equal(sha(join(baseline, 'server')), manifest.serverSHA256, 'Baseline binary changed');
  await exec('go', ['build', '-o', candidate, './backend/cmd/server'], {
    cwd: root,
  });
  const tracked = await exec(
    'git',
    ['ls-files', '--cached', '--others', '--exclude-standard', '-z'],
    { cwd: root },
  );
  const paths = [
    ...new Set(tracked.stdout.split('\0').filter((p) => p && existsSync(join(root, p)))),
  ].sort();
  const inventory = join(out, 'candidate-files.txt'),
    archive = join(out, 'candidate-source.tar.gz');
  writeFileSync(inventory, paths.join('\0') + '\0');
  await exec('tar', ['-czf', archive, '--null', '-T', inventory], { cwd: root });
  const revision = await exec('git', ['rev-parse', 'HEAD'], { cwd: root });
  const status = await exec('git', ['status', '--short'], { cwd: root });
  writeFileSync(
    join(out, 'manifest.json'),
    JSON.stringify(
      {
        baseline: manifest,
        candidateSHA256: sha(candidate),
        candidateSourceArchive: archive,
        candidateSourceSHA256: sha(archive),
        candidateBaseRevision: revision.stdout.trim(),
        candidateWorkingTree: status.stdout,
        harnessSHA256: sha('benchmarks/measure-server-rooms.ts'),
        driverSHA256: sha('benchmarks/measure-replication.mjs'),
        startedAt: new Date().toISOString(),
        conditions: { pairs: pairCount, warmupSeconds, measuredSeconds, configurations },
      },
      null,
      2,
    ) + '\n',
  );
  for (const c of configurations)
    for (let pair = 1; pair <= pairCount; pair++) {
      const results = {};
      for (const variant of pair % 2 ? ['baseline', 'candidate'] : ['candidate', 'baseline'])
        results[variant] = await run(c, pair, variant);
      const row = summarize().find((r) => label(r) === label(c));
      console.log(
        JSON.stringify({
          configuration: label(c),
          pair,
          snapshotMbit: [results.baseline.state, results.candidate.state],
          percentSaved: {
            upload: row.upload.percentSaved,
            download: row.download.percentSaved,
            combined: row.combined.percentSaved,
          },
          invalid: pairInvalid(results.baseline, results.candidate),
        }),
      );
    }
}
const rows = summarize();
console.log(`Reports: ${out}`);
if (
  rows.length !== configurations.length ||
  rows.some((r) => r.status === 'incomplete' || r.status === 'invalid') ||
  rows
    .filter((r) => r.clients === 16 && r.compression === 'deflate')
    .some((r) => r.status !== 'combined saving')
)
  process.exitCode = 1;
