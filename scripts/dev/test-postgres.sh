#!/bin/sh
# Own an isolated, temporary PostgreSQL cluster; never select a global context.
set -eu
if [ -n "${POSTGRES_BIN:-}" ]; then
  PATH="$POSTGRES_BIN:$PATH"
elif [ -d /opt/homebrew/opt/postgresql@18/bin ]; then
  PATH="/opt/homebrew/opt/postgresql@18/bin:$PATH"
fi
export PATH
command -v initdb >/dev/null
command -v pg_dump >/dev/null
log_directory=$(mktemp -d "${TMPDIR:-/tmp}/baboreborn-postgres.XXXXXX")
test_directory="$log_directory/work"
mkdir "$test_directory"
cleanup() {
  status=$?
  if [ -f "$test_directory/pg/postmaster.pid" ]; then
    pg_ctl -D "$test_directory/pg" -m fast -w stop || exit 1
  fi
  if [ "$status" = 0 ]; then rm -rf "$test_directory"; fi
  printf 'PostgreSQL verification logs: %s\n' "$log_directory"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
# Unix socket only, in a private directory, avoids public listeners and port races.
initdb -D "$test_directory/pg" --auth=trust --encoding=UTF8 --no-locale >"$log_directory/init.log"
# On macOS the postmaster exits during startup without a valid LC_ALL.
LC_ALL=C BABOREBORN_PG_SOCKET_DIR="$log_directory" pg_ctl -D "$test_directory/pg" -l "$log_directory/postgres.log" -o '-h "" -k "$BABOREBORN_PG_SOCKET_DIR"' -w start >/dev/null
createdb -h "$log_directory" baboreborn_identity_test
BABOREBORN_TEST_POSTGRES=$(node -p '"postgresql:///baboreborn_identity_test?host=" + encodeURIComponent(process.argv[1]) + "&sslmode=disable"' "$log_directory")
export BABOREBORN_TEST_POSTGRES
go test -race ./backend/central/storage -run TestPostgres -count=1
go test -race ./backend/central -count=1
mkdir "$test_directory/bin"
go build -o "$test_directory/bin/" ./backend/cmd/central ./backend/cmd/server
export CENTRAL_DATABASE_URL="$BABOREBORN_TEST_POSTGRES"
"$test_directory/bin/central" -data-dir "$test_directory/central" -storage initialize
"$test_directory/bin/central" -data-dir "$test_directory/central" -storage backup -backup-file "$test_directory/executable.dump"
"$test_directory/bin/central" -data-dir "$test_directory/central" -storage restore -backup-file "$test_directory/executable.dump"
"$test_directory/bin/central" -data-dir "$test_directory/central" -storage initialize
for instance in a b; do
  "$test_directory/bin/server" -data-dir "$test_directory/server-$instance" -storage initialize
  "$test_directory/bin/server" -data-dir "$test_directory/server-$instance" -storage backup -backup-file "$test_directory/server-$instance.sqlite"
  "$test_directory/bin/server" -data-dir "$test_directory/server-$instance" -storage restore -backup-file "$test_directory/server-$instance.sqlite"
  "$test_directory/bin/server" -data-dir "$test_directory/server-$instance" -storage initialize
done
