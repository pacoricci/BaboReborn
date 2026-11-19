package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"baboreborn/backend/internal/persistence"
)

// pg_restore's archive listing identifies each dumped table's data separately
// from its definition. Central's baseline uses unquoted ASCII identifiers.
var tableDataEntry = regexp.MustCompile(`(?m)^[0-9]+; 0 [0-9]+ TABLE DATA public ([a-z_][a-z0-9_]*) `)

// Build a private reference schema from the same migrations used at startup.
// Record the old public tables by OID. A complete archive recreates each one,
// even when its restored schema and data match the old database exactly.
func restoreSQL(archiveTables string) (begin, finish string, err error) {
	baseline, err := migrations.ReadFile("migrations/postgres/001_initial.sql")
	if err != nil {
		return "", "", err
	}
	var pre strings.Builder
	pre.WriteString(`BEGIN;
CREATE TEMP TABLE schema_identity(application text PRIMARY KEY);
CREATE TEMP TABLE schema_migrations(version integer PRIMARY KEY CHECK(version > 0));
SET LOCAL search_path TO pg_temp;
`)
	pre.Write(baseline)
	pre.WriteByte('\n')
	// archiveTables contains only identifiers matched by tableDataEntry.
	fmt.Fprintf(&pre, `DO $check$
BEGIN
  IF EXISTS (SELECT FROM pg_class
             WHERE relnamespace = pg_my_temp_schema() AND relkind = 'r'
               AND relname::text <> ALL (string_to_array('%s', ','))) THEN
    RAISE EXCEPTION 'archive omitted central table data';
  END IF;
END $check$;
`, archiveTables)
	pre.WriteString(`CREATE TEMP TABLE central_before_restore ON COMMIT DROP AS
SELECT actual.oid FROM pg_class actual
JOIN pg_class expected ON expected.relname = actual.relname
WHERE actual.relnamespace = 'public'::regnamespace
  AND expected.relnamespace = pg_my_temp_schema() AND expected.relkind = 'r';
SET LOCAL search_path TO public, pg_temp;
`)
	post := fmt.Sprintf(`
DO $validate$
BEGIN
  IF EXISTS (SELECT FROM pg_temp.central_before_restore old JOIN pg_catalog.pg_class live ON live.oid = old.oid) THEN
    RAISE EXCEPTION 'archive omitted a central table';
  END IF;
  DROP TABLE pg_temp.central_before_restore;
  IF (SELECT array_agg(application) FROM public.schema_identity) IS DISTINCT FROM ARRAY['%s']
     OR (SELECT array_agg(version ORDER BY version) FROM public.schema_migrations)
        IS DISTINCT FROM ARRAY[%d] THEN
    RAISE EXCEPTION 'incompatible central schema';
  END IF;
END $validate$;
`, persistence.SchemaApplication, persistence.SchemaVersion)
	return pre.String(), post + validateRestoredSchema, nil
}

func (c *Central) Restore(ctx context.Context, source string) error {
	if err := c.Backup(ctx, filepath.Join(c.directory, fmt.Sprintf("before-restore-%d.dump", time.Now().UnixNano()))); err != nil {
		return err
	}
	contents := exec.CommandContext(ctx, "pg_restore", "--list", "--", source)
	contents.Env = c.clientEnv
	listing, err := contents.Output()
	if err != nil {
		return fmt.Errorf("cannot read PostgreSQL restore archive")
	}
	var dataTables []string
	for _, entry := range tableDataEntry.FindAllSubmatch(listing, -1) {
		dataTables = append(dataTables, string(entry[1]))
	}
	begin, finish, err := restoreSQL(strings.Join(dataTables, ","))
	if err != nil {
		return err
	}
	session := exec.CommandContext(ctx, "psql", "-X", "--no-password", "--set=ON_ERROR_STOP=on", "--file=-")
	session.Env = c.clientEnv
	input, err := session.StdinPipe()
	if err != nil {
		return err
	}
	if err = session.Start(); err != nil {
		return errors.Join(fmt.Errorf("cannot start psql for restore"), input.Close())
	}
	archive := exec.CommandContext(ctx, "pg_restore", "--file=-", "--clean", "--if-exists", "--no-owner", "--no-acl", "--", source)
	archive.Env = c.clientEnv
	archive.Stdout = input
	// EOF without COMMIT rolls everything back, including a partially emitted dump.
	if _, err = io.WriteString(input, begin); err == nil {
		err = archive.Run()
	}
	if err == nil {
		_, err = io.WriteString(input, finish)
	}
	if err = errors.Join(err, input.Close(), session.Wait()); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("PostgreSQL restore failed; check archive compatibility and client installation")
	}
	return nil
}
