# Development

Run commands from the repository root. See [architecture](../architecture/README.md)
for module responsibilities and [deployment](../deployment/DEPLOYMENT.md) for hosting.

## Prerequisites

- Node.js 24 or newer, as declared in [package.json](../../package.json).
  CI and Docker builds use Node 24; `@types/node` follows that minimum runtime.
- Go matching [go.mod](../../go.mod).
- Make, a POSIX shell, and `curl`.
- PostgreSQL tools on `PATH`: `initdb`, `pg_ctl`, `psql`, `createdb`, `pg_dump`,
  and `pg_restore`. Scripts also detect Homebrew PostgreSQL 18 at
  `/opt/homebrew/opt/postgresql@18/bin`; set `POSTGRES_BIN` for another installation.
  Run local clusters as a regular user.
- Docker Compose CLI for deployment configuration checks (no daemon required).
- Chromium for browser tests; a running Docker daemon for container tests.

## First run

```sh
make setup
npx playwright install chromium
make dev
```

`make setup` installs dependencies, quality tools, and Git hooks; use
`make dependencies` to omit hooks. Linux runners may also need Playwright's system
dependencies.

Dependabot checks weekly and groups patch and minor updates separately for each
configured ecosystem and npm directory. Security updates use their own groups.
Babylon core/loaders and the TypeScript protobuf runtime/generator also stay
together for major updates.

Verified Dependabot PRs containing only patch updates enable GitHub auto-merge.
The required `check` gate, branch freshness and review-thread rules still apply;
minor, major and unclassified updates require manual review. Every new PR revision
clears the previous auto-merge request before its metadata is verified again. The
privileged workflow never checks out or executes PR code. Repository auto-merge
must be enabled for this workflow to operate.

Node and Node type major upgrades are coordinated with CI and Docker. PostgreSQL
major upgrades require a migration plan. Lint tooling keeps TypeScript below 6.1
until its parser supports a newer version. These constraints are explicit in
[dependabot.yml](../../.github/dependabot.yml); review them when upgrading the
corresponding runtime or parser. Go tools pinned in `scripts/checks/go-tools.mjs`
remain a manual update, and floating Docker tags require refreshed image pulls.

Lint tooling overrides `minimatch` to 11.0.8 only for
`@typescript-eslint/typescript-estree@8.72.1` to address
[GHSA-g3hv-75wg-m249](https://github.com/advisories/GHSA-g3hv-75wg-m249).
Reassess this version-scoped override when updating the parser; remove it when
the parser declares a patched `minimatch` dependency.

The pre-commit hook checks the staged snapshot: formatting, lint, typecheck,
`npm test` for non-documentation changes, and Go tests without the race detector
for changes to `backend/`, `content/`, or Go modules. Go tests reuse assets from the
last `make build-embedded`. Run `make precommit` to check without committing.

`make dev` builds the embedded frontend and Go binaries, then starts PostgreSQL,
a test identity provider, central, and two community servers. Open
<http://127.0.0.1:18090>, use the test login page, and select **Owner** to manage
both servers.

| Service        | Default address          |
| -------------- | ------------------------ |
| Central portal | `http://127.0.0.1:18090` |
| Community A    | `http://127.0.0.1:18080` |
| Community B    | `http://127.0.0.1:18081` |

Enter matches through the portal; community endpoints serve game APIs and
WebSockets. The test identity provider exists only in `devcentral`.
`Ctrl+C` stops the stack and preserves data.

## Edit and rebuild

After frontend or Go edits, stop and rerun `make dev` to rebuild embedded assets
and binaries. `make build-dev` rebuilds without restarting processes.

`npm run dev` starts Vite on port 5173; `npm run dev:tools` opens the workshop.
Neither starts backend services. Use `make dev` to verify login and multiplayer.

`make build` produces `output/central` and `output/server` with release assets.
To pass flags to one executable through Make, use `SERVER_ARGS` or `CENTRAL_ARGS`,
for example `make server SERVER_ARGS='-help'`.
Generated files live in `dist/`, `backend/web/dist/`, `backend/web/portal/`, and
`output/`.

Local builds, including Docker images, identify as `dev`. To embed an explicit
version, pass `RELEASE_VERSION` to Make (for example,
`make build RELEASE_VERSION=0.1.0`) or as a Docker build argument.

## Releases

The annotated Git tag `vMAJOR.MINOR.PATCH` is the sole source of the published
product version. The npm manifest versions are independent and do not need to
change for a release.

## Local data and logs

The [launcher](../../scripts/dev/dev-stack.sh) cleans up processes and stores data
and logs in `.data/portal-dev/`. To run a separate fixture:

```sh
BABOREBORN_DEV_DIRECTORY="$PWD/.data/portal-dev-alt" BABOREBORN_DEV_PORT_OFFSET=100 make dev
```

This shifts all four loopback ports by 100, including the test identity
provider on 18093. Stop processes using a data directory
before maintenance. New fixtures initialize empty PostgreSQL and SQLite stores,
local identities, and server associations. Startup rejects incompatible schemas;
preserve the old directory and start with a fresh one.

## Verification

| Command              | Scope and prerequisites                                                                                                                                                                                                       |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `make check`         | `make check-ci` plus browser tests; needs Chromium.                                                                                                                                                                           |
| `make check-ci`      | Build, formatting check, typecheck, lint, frontend/release/deployment tests, Go race tests, PostgreSQL integration, movement/prediction parity, Go vulnerability check. Needs quality tools, PostgreSQL, and the Compose CLI. |
| `make format`        | Format source files, Markdown, Go, and protobuf.                                                                                                                                                                              |
| `npm test`           | Frontend unit and architecture/contract tests.                                                                                                                                                                                |
| `make test-go`       | Go race tests; run `make build-embedded` first.                                                                                                                                                                               |
| `make test-postgres` | Temporary PostgreSQL cluster, storage/service tests, and backup/restore checks; run `make build-embedded` first.                                                                                                              |
| `make test-parity`   | Cross-language movement and prediction conformance.                                                                                                                                                                           |
| `make test-browser`  | Rebuild binaries and test a disposable stack in Chromium.                                                                                                                                                                     |
| `make test-deploy`   | Validate local/external database and community Compose configurations. Needs the Compose CLI only.                                                                                                                            |
| `make test-docker`   | Build images and test both database modes, browser play, persistence, and backup/restore. Needs Docker and Chromium.                                                                                                          |
| `make test-release`  | Release guards in temporary Git repositories. Needs Node.js and Git.                                                                                                                                                          |

GitHub Actions runs `make check-ci` alongside three browser shards on pull requests
and pushes to `main`. Each shard builds and starts its own disposable stack and
runs one browser worker; all browser tests remain covered. The final `check` job
requires every job to succeed. New commits cancel obsolete checks for the same
pull request or `main`. Releases reuse that gate and also run `make test-docker`
before publishing.

Browser tests use disposable data under `/tmp` and port offset 10000, overridden
by `BABOREBORN_BROWSER_PORT_OFFSET`. Reports, traces, screenshots, and stack logs
remain in `output/playwright/`.

Run a CI shard locally with
`make test-browser BROWSER_ARGS='--fully-parallel --shard=1/3'` (use `2/3` or `3/3`
for the other shards). Test-level sharding splits large spec files too; the worker
count stays at one. `make check` and `make test-browser` still run the whole suite.

Linux CI runs full Chromium under Xvfb with Mesa software WebGL and the game's
Low graphics preset. This keeps rendering from stalling the live networking and
audio checks on runners without a GPU. Reproduce that profile with
`BABOREBORN_SOFTWARE_GL=1 xvfb-run -a make test-browser` after installing
`libegl-mesa0 libgl1-mesa-dri xvfb xauth` and Chromium. On macOS, headless
Chromium uses the GPU by default. To run with SwiftShader and the Low preset,
use `BABOREBORN_SOFTWARE_GL=1 make test-browser`. SwiftShader can delay live
audio beyond its playback deadline. The software
profile keeps DOM snapshots, explicit screenshots and failure screenshots, and
disables continuous trace screenshots.
Failed GitHub browser shards retain `output/playwright/` as separate downloadable
artifacts for seven days. Product tests capture open pages before closing their
test rooms.

Choose checks for the affected behavior. Report automated results, browser
observations, and human playtesting separately; conformance does not establish
combat feel or public-network performance.

## Common failures

| Symptom                                    | First check                                                                        |
| ------------------------------------------ | ---------------------------------------------------------------------------------- |
| Startup exits before opening the portal    | PostgreSQL tools, `POSTGRES_BIN`, and `.data/portal-dev/*.log`.                    |
| Address already in use                     | Stop the owner or use a separate data directory and port offset.                   |
| UI does not reflect source edits           | Restart `make dev` to rebuild embedded assets.                                     |
| Go reports missing embedded frontend files | Run `make build-embedded`.                                                         |
| Browser executable missing                 | Run `npx playwright install chromium`.                                             |
| Database already in use                    | Stop the owner; leases and central's database lock prevent concurrent maintenance. |
| Protocol/profile mismatch                  | Rebuild matching components; see [networking](../architecture/NETWORKING.md).      |

## Contracts and generated assets

Edit [snapshot.proto](../../protocol/snapshot.proto), then run
`make generate-protocol` to update Go and TypeScript bindings. Review the generated
diff and run wire/contract tests.

Update gameplay tuning in both [Go](../../backend/gameconfig/rules.go) and
[TypeScript](../../frontend/src/gameconfig/tuning.ts), then run alignment and parity
checks. Protobuf does not generate these values.

Session close codes/reasons in [closure.go](../../backend/server/transport/closure.go)
and administration notice actions are mirrored in
[session.ts](../../frontend/src/contracts/session.ts). Update both languages, then
regenerate and check the fixture:

```sh
UPDATE_PROTOCOL_FIXTURES=1 go test ./backend/server/transport -run TestSessionContract
make format
npm test
```

`npm run assets:build` rebuilds visual-kit assets. Authoring tools live in
`devtools/assets/`; browser workshops live in `devtools/browser/`.

## Naming

Use "BaboReborn" for the product, `BaboReborn` for PascalCase, `baboReborn` for
camelCase, and `baboreborn` for lowercase technical identifiers, including storage
keys and database identity. Environment variables use `BABOREBORN_`. "Babo" names
the player character.
