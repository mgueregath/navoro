package dbexplorer

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// DbConn holds an active database connection. It's engine-agnostic (all
// query logic lives behind driver, see driver.go) aside from a couple of
// SQLite-remote-file bookkeeping fields, which are a transport concern
// (SFTP sync) unrelated to SQL access and deliberately kept out of Driver.
type DbConn struct {
	ID        string
	SessionID string
	DbType    string
	driver    Driver

	sqliteLocalPath  string
	sqliteRemotePath string      // empty for local (non-SFTP) SQLite files
	sftpClient       *sftp.Client // nil for local SQLite files
}

// syncSQLite writes the local scratch copy back to the remote file over
// SFTP. No-op for local (non-remote) SQLite connections.
func (conn *DbConn) syncSQLite() error {
	if conn.sftpClient == nil {
		return nil
	}
	local, err := os.Open(conn.sqliteLocalPath)
	if err != nil {
		return err
	}
	defer local.Close()
	remote, err := conn.sftpClient.OpenFile(conn.sqliteRemotePath, os.O_WRONLY|os.O_TRUNC)
	if err != nil {
		return err
	}
	defer remote.Close()
	_, err = io.Copy(remote, local)
	return err
}

// NormalizeDbType maps a free-form database type string to a registered
// driver name (see RegisterDriver in driver.go).
func NormalizeDbType(t string) string {
	l := strings.ToLower(t)
	// CockroachDB speaks the Postgres wire protocol — no driver of its own,
	// it just rides the postgresql one.
	if strings.Contains(l, "postgres") || strings.Contains(l, "timescale") || strings.Contains(l, "cockroach") || strings.Contains(l, "questdb") {
		return "postgresql"
	}
	if strings.Contains(l, "mysql") || strings.Contains(l, "mariadb") {
		return "mysql"
	}
	if strings.Contains(l, "sqlserver") || strings.Contains(l, "mssql") || strings.Contains(l, "azuresql") {
		return "sqlserver"
	}
	if strings.Contains(l, "oracle") {
		return "oracle"
	}
	if strings.Contains(l, "clickhouse") {
		return "clickhouse"
	}
	if strings.Contains(l, "snowflake") {
		return "snowflake"
	}
	if strings.Contains(l, "firebird") {
		return "firebird"
	}
	if strings.Contains(l, "redis") {
		return "redis"
	}
	if strings.Contains(l, "cassandra") {
		return "cassandra"
	}
	if strings.Contains(l, "influxdb2") || strings.Contains(l, "influx2") {
		return "influxdb2"
	}
	if strings.Contains(l, "influxdb3") || strings.Contains(l, "influx3") || strings.Contains(l, "influxdb") || strings.Contains(l, "influx") {
		return "influxdb3"
	}
	if strings.Contains(l, "neo4j") {
		return "neo4j"
	}
	if strings.Contains(l, "elastic") {
		return "elasticsearch"
	}
	if strings.Contains(l, "mongo") {
		return "mongodb"
	}
	return l
}

// Manager tracks active database connections across all engines — both
// relational (conns, driven by Driver) and key-value (kvConns, driven by
// KVDriver; see kvdriver.go/kvapi.go).
type Manager struct {
	mu      sync.Mutex
	conns   map[string]*DbConn
	kvConns map[string]*KVConn
}

// NewManager creates an empty connection manager.
func NewManager() *Manager {
	return &Manager{conns: make(map[string]*DbConn), kvConns: make(map[string]*KVConn)}
}

func (m *Manager) get(id string) *DbConn {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.conns[id]
}

func (m *Manager) register(conn *DbConn) {
	m.mu.Lock()
	m.conns[conn.ID] = conn
	m.mu.Unlock()
}

// connect looks up the registered driver for dbType and opens a connection
// with it — this is the only place that touches the driver registry, so
// adding a new engine never requires touching this function.
func (m *Manager) connect(sessionID, dbType string, params ConnParams) (string, error) {
	normalized := NormalizeDbType(dbType)
	factory, err := lookupDriver(normalized)
	if err != nil {
		return "", err
	}
	id := uuid.New().String()
	driver, err := factory(context.Background(), id, params)
	if err != nil {
		return "", err
	}
	m.register(&DbConn{ID: id, SessionID: sessionID, DbType: normalized, driver: driver})
	return id, nil
}

// Connect opens an SSH-tunneled database connection using native Go drivers.
// database is only meaningful for engines with a single fixed
// database/service per connection (Oracle's service name, Firebird's
// database path) — see ConnParams.Database; other engines ignore it.
func (m *Manager) Connect(client *ssh.Client, sessionID, dbType string, port int, user, password, database string) (string, error) {
	return m.connect(sessionID, dbType, ConnParams{
		Port: port, User: user, Password: password, Database: database,
		Dial: func(network, addr string) (net.Conn, error) { return client.Dial(network, addr) },
	})
}

// ConnectDirect opens a connection straight to host:port, with no SSH
// tunnel involved — for navoro standalone's "no SSH" connections. database
// is only meaningful for engines with a single fixed database/service per
// connection (see ConnParams.Database).
func (m *Manager) ConnectDirect(sessionID, dbType, host string, port int, user, password, database string) (string, error) {
	return m.connect(sessionID, dbType, ConnParams{Host: host, Port: port, User: user, Password: password, Database: database})
}

// ConnectSQLite downloads a remote SQLite database to a private temporary
// file over SFTP and opens it.
func (m *Manager) ConnectSQLite(client *sftp.Client, sessionID, remotePath string) (string, error) {
	if remotePath == "" {
		return "", fmt.Errorf("SQLite path is required")
	}
	remote, err := client.Open(remotePath)
	if err != nil {
		return "", err
	}
	defer remote.Close()
	tmp, err := os.CreateTemp("", "condui-sqlite-*.db")
	if err != nil {
		return "", err
	}
	localPath := tmp.Name()
	if _, err = io.Copy(tmp, remote); err != nil {
		tmp.Close()
		os.Remove(localPath)
		return "", err
	}
	if err = tmp.Close(); err != nil {
		os.Remove(localPath)
		return "", err
	}
	driver, err := openSQLite(localPath)
	if err != nil {
		os.Remove(localPath)
		return "", err
	}
	id := uuid.New().String()
	m.register(&DbConn{
		ID: id, SessionID: sessionID, DbType: "sqlite", driver: driver,
		sqliteLocalPath: localPath, sqliteRemotePath: remotePath, sftpClient: client,
	})
	return id, nil
}

// ConnectLocalSQLite opens a local SQLite file directly (no SFTP), for
// navoro standalone's "SQLite / Local" connections.
func (m *Manager) ConnectLocalSQLite(sessionID, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("SQLite path is required")
	}
	// modernc.org/sqlite happily creates a new empty database file if path
	// doesn't exist, which would make connecting/testing a typo'd path
	// silently "succeed" against a brand-new empty file instead of erroring.
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("SQLite file not found: %s", path)
	}
	driver, err := openSQLite(path)
	if err != nil {
		return "", err
	}
	id := uuid.New().String()
	m.register(&DbConn{ID: id, SessionID: sessionID, DbType: "sqlite", driver: driver, sqliteLocalPath: path})
	return id, nil
}

// Disconnect closes the driver and cleans up any transport resources.
func (m *Manager) Disconnect(connID string) {
	m.mu.Lock()
	conn := m.conns[connID]
	delete(m.conns, connID)
	kvConn := m.kvConns[connID]
	delete(m.kvConns, connID)
	m.mu.Unlock()

	if kvConn != nil {
		kvConn.driver.Close()
	}
	if conn == nil {
		return
	}
	conn.driver.Close()
	if conn.DbType == "sqlite" && conn.sftpClient != nil {
		// Remote file: sync the local scratch copy back, then discard it.
		_ = conn.syncSQLite()
		_ = os.Remove(conn.sqliteLocalPath)
	}
	// Local SQLite file (ConnectLocalSQLite): sqliteLocalPath is the user's
	// own file, never delete it.
}
