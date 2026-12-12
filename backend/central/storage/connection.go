package storage

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgservicefile"
	"github.com/jackc/pgx/v5"
)

// Keep authentication and TLS options in the same precedence order as pgx.
// Routing comes from the connection that actually acquired the database lease.
func clientOptions(dsn string) (map[string]string, error) {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return nil, fmt.Errorf("CENTRAL_DATABASE_URL must be a PostgreSQL URL")
	}
	options := make(map[string]string)
	for _, key := range []string{
		"sslmode", "sslrootcert", "sslcert", "sslkey", "sslpassword", "sslsni", "sslnegotiation",
		"sslcertmode", "channel_binding", "require_auth", "passfile", "connect_timeout", "min_protocol_version", "max_protocol_version",
	} {
		options[key] = os.Getenv(libpqVariable(key))
	}
	if name := os.Getenv("PGSERVICE"); name != "" {
		path := os.Getenv("PGSERVICEFILE")
		if path == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, fmt.Errorf("cannot locate PostgreSQL service file")
			}
			path = filepath.Join(home, ".pg_service.conf")
		}
		file, err := pgservicefile.ReadServicefile(path)
		if err != nil {
			return nil, fmt.Errorf("cannot read PostgreSQL service file")
		}
		service, err := file.GetService(name)
		if err != nil {
			return nil, fmt.Errorf("unknown PostgreSQL service")
		}
		for key := range options {
			if value, ok := service.Settings[key]; ok {
				options[key] = value
			}
		}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("invalid PostgreSQL URL option")
	}
	for key, values := range query {
		if len(values) != 1 {
			return nil, fmt.Errorf("repeated PostgreSQL URL option")
		}
		switch key {
		case "host", "port": // resolved by pgx
		case "sslmode", "sslrootcert", "sslcert", "sslkey", "connect_timeout":
			options[key] = values[0]
		default:
			return nil, fmt.Errorf("unsupported PostgreSQL URL option")
		}
	}
	return options, nil
}

func libpqVariable(key string) string {
	if key == "connect_timeout" {
		return "PGCONNECT_TIMEOUT"
	}
	return "PG" + strings.ToUpper(strings.ReplaceAll(key, "_", ""))
}

func maintenanceEnvironment(conn *pgx.Conn, options map[string]string, database, username, leaseAddress string) ([]string, error) {
	options["database"], options["user"] = database, username
	config := conn.Config()
	options["password"] = config.Password
	socket := conn.PgConn().Conn()
	switch addr := socket.RemoteAddr().(type) {
	case *net.UnixAddr:
		dir, name := filepath.Split(leaseAddress)
		port, ok := strings.CutPrefix(name, ".s.PGSQL.")
		if !ok {
			return nil, fmt.Errorf("unrecognized PostgreSQL socket")
		}
		options["host"], options["port"] = filepath.Clean(dir), port
	case *net.TCPAddr:
		// libpq connects to hostaddr while retaining host for TLS verification.
		options["host"], options["port"] = config.Host, strconv.Itoa(addr.Port)
		options["hostaddr"] = addr.AddrPort().Addr().String()
		if encrypted, ok := socket.(*tls.Conn); ok {
			if name := encrypted.ConnectionState().ServerName; name != "" {
				options["host"] = name
			}
			if options["sslrootcert"] == "system" {
				options["sslmode"] = "verify-full"
			} else if mode := options["sslmode"]; mode == "" || mode == "prefer" || mode == "allow" {
				options["sslmode"] = "require"
			}
		}
	default:
		return nil, fmt.Errorf("unrecognized PostgreSQL connection")
	}
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PG") {
			env = append(env, entry)
		}
	}
	for key, value := range options {
		if value != "" {
			env = append(env, libpqVariable(key)+"="+value)
		}
	}
	return env, nil
}
