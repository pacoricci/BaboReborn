package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"baboreborn/backend/internal/persistence"
)

const centralLeaseKey int64 = 728436901

type Central struct {
	DB        *sql.DB
	conn      *pgx.Conn
	lease     *persistence.Lease
	directory string
	clientEnv []string
}

// A session advisory lock also excludes central processes using a different local
// directory against the same database. Keep its connection reserved for the lease.
func OpenCentral(ctx context.Context, directory, dsn string, initializeSchema bool) (_ *Central, err error) {
	options, err := clientOptions(dsn)
	if err != nil {
		return nil, err
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid PostgreSQL configuration")
	}
	lease, err := persistence.Acquire(directory)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, lease.Close())
		}
	}()
	// The OS may return the server's relative bind path for a Unix socket.
	// Keep the actual address dialed, including when pgx picks a fallback.
	dial := config.DialFunc
	var dialNetwork, dialAddress string
	leaseConfig := config.Copy()
	leaseConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		dialNetwork, dialAddress = network, address
		return dial(ctx, network, address)
	}
	conn, err := pgx.ConnectConfig(ctx, leaseConfig)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to PostgreSQL")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, conn.Close(context.Background()))
		}
	}()
	var acquired bool
	var database, username string
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1), current_database(), session_user", centralLeaseKey).Scan(&acquired, &database, &username); err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("central database is in use; stop the central service first")
	}
	leaseNetwork, leaseAddress := dialNetwork, dialAddress
	clientEnv, err := maintenanceEnvironment(conn, options, database, username, leaseAddress)
	if err != nil {
		return nil, err
	}
	// A pooled connection may resolve a different DNS address or failover host.
	// Only the peer with our advisory lock can serve this central instance.
	config.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != leaseNetwork || address != leaseAddress {
			return nil, fmt.Errorf("PostgreSQL endpoint differs from the leased database")
		}
		return dial(ctx, network, address)
	}
	db := stdlib.OpenDB(*config)
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()
	c := &Central{DB: db, conn: conn, lease: lease, directory: directory, clientEnv: clientEnv}
	if initializeSchema {
		var source fs.FS
		source, err = fs.Sub(migrations, "migrations/postgres")
		if err != nil {
			return nil, err
		}
		err = persistence.Initialize(ctx, db, "postgres", source, func() error {
			return c.Backup(ctx, filepath.Join(directory, fmt.Sprintf("before-initialize-%d.dump", time.Now().UnixNano())))
		})
		if err != nil {
			return nil, err
		}
	}
	return c, nil
}
func (c *Central) Close() error {
	dbErr := c.DB.Close()
	// Socket close can return before PostgreSQL releases the session lock.
	// Wait for an explicit unlock so the next owner can open immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var unlockErr error
	if !c.conn.IsClosed() {
		_, unlockErr = c.conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", centralLeaseKey)
	}
	return errors.Join(dbErr, unlockErr, c.conn.Close(ctx), c.lease.Close())
}

// WaitForLeaseLoss watches the reserved session, never a reconnecting pool
// connection. No notifications are subscribed, so this is an idle socket read.
// The serving process must join this call before closing storage.
func (c *Central) WaitForLeaseLoss(ctx context.Context) error {
	for ctx.Err() == nil {
		if _, err := c.conn.WaitForNotification(ctx); err != nil {
			if ctx.Err() != nil {
				break
			}
			return errors.New("central lost its PostgreSQL database lease")
		}
	}
	return nil
}

func (c *Central) Backup(ctx context.Context, destination string) (err error) {
	f, err := os.CreateTemp(filepath.Dir(destination), ".postgres-backup-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() {
		if e := os.Remove(name); e != nil && !os.IsNotExist(e) {
			err = errors.Join(err, e)
		}
	}()
	cmd := exec.CommandContext(ctx, "pg_dump", "--no-password", "--format=custom", "--no-owner", "--no-acl")
	// Pass connection fields through libpq environment variables, never argv or logs.
	cmd.Env = c.clientEnv
	cmd.Stdout = f
	runErr := cmd.Run()
	err = errors.Join(f.Sync(), f.Close())
	if runErr != nil {
		return errors.Join(fmt.Errorf("pg_dump failed; check PostgreSQL client installation and connection"), err)
	}
	if err != nil {
		return err
	}
	if err = os.Link(name, destination); err != nil {
		return err
	}
	return persistence.SyncDirectory(filepath.Dir(destination))
}
