package storage

import (
	"context"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"baboreborn/backend/internal/persistence"
)

func TestPostgresInitialBaselineBackupRestore(t *testing.T) {
	dsn := os.Getenv("BABOREBORN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("run make test-postgres for the isolated PostgreSQL gate")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Path != "/baboreborn_identity_test" || !filepath.IsAbs(u.Query().Get("host")) {
		t.Fatal("test requires the isolated identity test database")
	}
	ctx := context.Background()
	dir := t.TempDir()
	// Exercise pgx's environment fallback on the leased database. The pool and
	// backup tools must retain that choice even if the environment later changes.
	u.Path = "/"
	t.Setenv("PGDATABASE", "baboreborn_identity_test")
	c, err := OpenCentral(ctx, dir, u.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := OpenCentral(ctx, t.TempDir(), dsn, false); err == nil {
		t.Fatal("second database owner admitted")
	}
	t.Setenv("PGDATABASE", "wrong_database")
	t.Setenv("PGPORT", "1")
	if _, err := c.DB.Exec("CREATE TABLE retained_data(value TEXT); INSERT INTO retained_data VALUES ('keep')"); err != nil {
		t.Fatal(err)
	}
	source := fstest.MapFS{"001_initial.sql": &fstest.MapFile{Data: []byte("CREATE TABLE rolled_back(id INTEGER); INVALID SQL")}}
	if err := persistence.Initialize(ctx, c.DB, "postgres", source, func() error { t.Fatal("unrecognized database modified"); return nil }); err == nil || !strings.Contains(err.Error(), "unrecognized database schema") {
		t.Fatalf("unrecognized database admitted: %v", err)
	}
	var retained string
	if err := c.DB.QueryRow("SELECT value FROM retained_data").Scan(&retained); err != nil || retained != "keep" {
		t.Fatal("unrecognized data changed", retained, err)
	}
	if _, err := c.DB.Exec("DROP TABLE retained_data"); err != nil {
		t.Fatal(err)
	}
	if err := persistence.Initialize(ctx, c.DB, "postgres", source, func() error { return c.Backup(ctx, filepath.Join(t.TempDir(), "before.dump")) }); err == nil {
		t.Fatal("invalid initial schema succeeded")
	}
	var exists bool
	if err := c.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p','v','m','S','f'))").Scan(&exists); err != nil || exists {
		t.Fatalf("partial initial schema: %v %v", exists, err)
	}
	entries, err := fs.ReadDir(migrations, "migrations/postgres")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "001_initial.sql" {
		t.Fatalf("initial baseline: %v", entries)
	}
	baseline, err := fs.Sub(migrations, "migrations/postgres")
	if err != nil {
		t.Fatal(err)
	}
	if err := persistence.Initialize(ctx, c.DB, "postgres", baseline, func() error { return c.Backup(ctx, filepath.Join(t.TempDir(), "initial.dump")) }); err != nil {
		t.Fatal(err)
	}
	if err := persistence.Initialize(ctx, c.DB, "postgres", baseline, func() error { t.Fatal("initialized current schema again"); return nil }); err != nil {
		t.Fatal(err)
	}
	var application string
	var version, count int
	if err := c.DB.QueryRow("SELECT application FROM schema_identity").Scan(&application); err != nil || application != persistence.SchemaApplication {
		t.Fatalf("application identity: %q %v", application, err)
	}
	if err := c.DB.QueryRow("SELECT MAX(version), COUNT(*) FROM schema_migrations").Scan(&version, &count); err != nil || version != 1 || count != 1 {
		t.Fatalf("initial schema: version=%d count=%d %v", version, count, err)
	}
	for _, query := range []string{
		"SELECT last_seen_at,last_verified_at,transfer_expires_at FROM registered_servers LIMIT 0",
		"SELECT nonce_key FROM pairing_codes LIMIT 0",
		"SELECT server_id,purpose,request_id,expires_at,consumed_at FROM registry_nonces LIMIT 0",
	} {
		rows, err := c.DB.Query(query)
		if err != nil {
			t.Fatalf("current schema: %v", err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.DB.Exec("INSERT INTO accounts VALUES ('test-account', CURRENT_TIMESTAMP)"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "central.dump")
	if err := c.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DB.Exec("DELETE FROM accounts"); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(t.TempDir(), "broken.dump")
	if err := os.WriteFile(corrupt, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.Restore(ctx, corrupt); err == nil {
		t.Fatal("corrupt restore succeeded")
	}
	if err := c.DB.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed restore changed data: %d %v", count, err)
	}
	if err := c.Restore(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if err := c.DB.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&count); err != nil || count != 1 {
		t.Fatalf("restored accounts: %d %v", count, err)
	}
	var future int
	if err := c.DB.QueryRow("SELECT MAX(version)+1 FROM schema_migrations").Scan(&future); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DB.Exec("INSERT INTO schema_migrations VALUES ($1)", future); err != nil {
		t.Fatal(err)
	}
	if err := persistence.Initialize(ctx, c.DB, "postgres", fstest.MapFS{"001_initial.sql": &fstest.MapFile{Data: []byte("SELECT 1")}}, func() error { t.Fatal("backed up unsupported schema"); return nil }); err == nil || !strings.Contains(err.Error(), "unsupported database schema") {
		t.Fatalf("unsupported schema: %v", err)
	}
	if _, err := c.DB.Exec("DELETE FROM schema_migrations WHERE version=$1", future); err != nil {
		t.Fatal(err)
	}

	if _, err = c.DB.Exec("UPDATE schema_identity SET application='unsupported'"); err != nil {
		t.Fatal(err)
	}
	if err = persistence.Initialize(ctx, c.DB, "postgres", baseline, func() error { t.Fatal("unrecognized database modified"); return nil }); err == nil || !strings.Contains(err.Error(), "unrecognized database schema") {
		t.Fatal(err)
	}
	if _, err = c.DB.Exec("DROP TABLE schema_identity"); err != nil {
		t.Fatal(err)
	}
	if err = persistence.Initialize(ctx, c.DB, "postgres", baseline, func() error { t.Fatal("unrecognized database modified"); return nil }); err == nil || !strings.Contains(err.Error(), "unrecognized database schema") {
		t.Fatal(err)
	}
	if err = c.DB.QueryRow("SELECT count(*) FROM accounts").Scan(&count); err != nil || count != 1 {
		t.Fatal("unrecognized data changed", count, err)
	}
	// Restore the isolated test database for subsequent central integration tests.
	if err = c.Restore(ctx, backup); err != nil {
		t.Fatal(err)
	}
	t.Run("incompatible archives preserve live data", func(t *testing.T) {
		testIncompatibleArchives(t, c)
	})
	t.Run("lease loss stops a serving owner even when the pool works", func(t *testing.T) {
		cancelled, stop := context.WithCancel(t.Context())
		stop()
		if err := c.WaitForLeaseLoss(cancelled); err != nil {
			t.Fatal("normal shutdown reported lost lease", err)
		}
		// End only this fixture's dedicated lease session in the temporary cluster.
		pid := c.conn.PgConn().PID()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- c.WaitForLeaseLoss(ctx) }()
		var terminated bool
		if err := c.DB.QueryRowContext(ctx, "SELECT pg_terminate_backend($1)", pid).Scan(&terminated); err != nil || !terminated {
			cancel()
			<-done
			t.Fatal("terminate test lease", err)
		}
		if err := <-done; err == nil || ctx.Err() != nil {
			t.Fatal("lease loss was not detected", err)
		}
		if err := c.DB.PingContext(ctx); err != nil {
			t.Fatal("fixture unexpectedly lost its pool as well", err)
		}
	})
}

func TestPostgresClientOptionsPrecedence(t *testing.T) {
	serviceFile := filepath.Join(t.TempDir(), "pg_service.conf")
	if err := os.WriteFile(serviceFile, []byte("[central]\nsslmode=verify-ca\nconnect_timeout=10\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PGSSLMODE", "disable")
	t.Setenv("PGCONNECT_TIMEOUT", "3")
	t.Setenv("PGCHANNELBINDING", "require")
	t.Setenv("PGSERVICE", "central")
	t.Setenv("PGSERVICEFILE", serviceFile)
	options, err := clientOptions("postgresql:///db?sslmode=verify-full")
	if err != nil {
		t.Fatal(err)
	}
	if options["sslmode"] != "verify-full" || options["connect_timeout"] != "10" || options["channel_binding"] != "require" {
		t.Fatal("maintenance lost an explicit, inherited, or service-file setting")
	}
}

func testIncompatibleArchives(t *testing.T, c *Central) {
	ctx := context.Background()
	// pg_restore must be free to drop and recreate dependencies in archive order.
	if _, err := c.DB.Exec("CREATE TABLE operator_notes(account_id text REFERENCES accounts(id))"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.DB.Exec("DROP TABLE operator_notes"); err != nil {
			t.Error(err)
		}
	}()
	good := filepath.Join(t.TempDir(), "good.dump")
	if err := c.Backup(ctx, good); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, change string
		exclude      []string
	}{
		{"wrong application", "UPDATE schema_identity SET application='obsolete'", nil},
		{"newer version", "INSERT INTO schema_migrations(version) VALUES(2)", nil},
		{"missing marker", "", []string{"--exclude-table", "public.schema_identity"}},
		{"missing domain table", "", []string{"--exclude-table", "public.oidc_flows"}},
		{"missing domain data", "", []string{"--exclude-table-data", "public.oidc_flows"}},
		{"missing domain column", "ALTER TABLE oidc_flows DROP COLUMN verifier", nil},
		{"missing uniqueness", "DROP INDEX one_pairing_code", nil},
		{"missing foreign key", "ALTER TABLE external_identities DROP CONSTRAINT external_identities_account_id_fkey", nil},
		{"wrong default", "ALTER TABLE registered_servers ALTER COLUMN compatible SET DEFAULT true", nil},
		{"unexpected constraint", "ALTER TABLE oidc_flows ADD CHECK (return_path <> '/')", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.change != "" {
				if _, err := c.DB.Exec(tc.change); err != nil {
					t.Fatal(err)
				}
			}
			archive := filepath.Join(t.TempDir(), "bad.dump")
			args := []string{"--format=custom", "--no-acl", "--no-owner", "--file", archive}
			args = append(args, tc.exclude...)
			dump := exec.CommandContext(ctx, "pg_dump", args...)
			dump.Env = c.clientEnv
			if err := dump.Run(); err != nil {
				t.Fatal(err)
			}
			if err := c.Restore(ctx, good); err != nil {
				t.Fatal(err)
			}
			if _, err := c.DB.Exec("INSERT INTO accounts VALUES('only-in-live-database',now())"); err != nil {
				t.Fatal(err)
			}
			if err := c.Restore(ctx, archive); err == nil {
				t.Fatal("incompatible archive committed")
			}
			var present bool
			if err := c.DB.QueryRow("SELECT EXISTS(SELECT FROM accounts WHERE id='only-in-live-database')").Scan(&present); err != nil || !present {
				t.Fatalf("restore changed live data: %v, %v", present, err)
			}
			if _, err := c.DB.Exec("DELETE FROM accounts WHERE id='only-in-live-database'"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
