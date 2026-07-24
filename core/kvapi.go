package dbexplorer

import (
	"context"
	"fmt"
	"net"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

// KVConn holds an active key-value connection (Redis today).
type KVConn struct {
	ID        string
	SessionID string
	DbType    string
	driver    KVDriver
}

func (m *Manager) getKV(id string) *KVConn {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.kvConns[id]
}

func (m *Manager) registerKV(conn *KVConn) {
	m.mu.Lock()
	m.kvConns[conn.ID] = conn
	m.mu.Unlock()
}

func (m *Manager) connectKV(sessionID, dbType string, params ConnParams) (string, error) {
	normalized := NormalizeDbType(dbType)
	factory, err := lookupKVDriver(normalized)
	if err != nil {
		return "", err
	}
	id := uuid.New().String()
	driver, err := factory(context.Background(), id, params)
	if err != nil {
		return "", err
	}
	m.registerKV(&KVConn{ID: id, SessionID: sessionID, DbType: normalized, driver: driver})
	return id, nil
}

// ConnectKV opens an SSH-tunneled key-value connection (Redis).
func (m *Manager) ConnectKV(client *ssh.Client, sessionID, dbType string, port int, user, password string) (string, error) {
	return m.connectKV(sessionID, dbType, ConnParams{
		Port: port, User: user, Password: password,
		Dial: func(network, addr string) (net.Conn, error) { return client.Dial(network, addr) },
	})
}

// ConnectKVDirect opens a key-value connection straight to host:port, no
// SSH tunnel — for navoro standalone's "no SSH" connections.
func (m *Manager) ConnectKVDirect(sessionID, dbType, host string, port int, user, password string) (string, error) {
	return m.connectKV(sessionID, dbType, ConnParams{Host: host, Port: port, User: user, Password: password})
}

// KVListDatabases returns the key-value engine's databases (Redis: numbered
// DBs that have keys).
func (m *Manager) KVListDatabases(connID string) ([]string, error) {
	conn := m.getKV(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.ListDatabases(context.Background())
}

// KVListKeys returns keys matching pattern ("" = "*") in a database.
func (m *Manager) KVListKeys(connID, database, pattern string) ([]string, error) {
	conn := m.getKV(connID)
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}
	return conn.driver.ListKeys(context.Background(), database, pattern)
}

// KVGetValue returns a single key's type/TTL/value.
func (m *Manager) KVGetValue(connID, database, key string) (KVValue, error) {
	conn := m.getKV(connID)
	if conn == nil {
		return KVValue{}, fmt.Errorf("connection not found")
	}
	return conn.driver.GetValue(context.Background(), database, key)
}

// KVSetValue sets a string key's value (string type only, v1).
func (m *Manager) KVSetValue(connID, database, key, value string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.SetValue(context.Background(), database, key, value)
}

// KVDeleteKey deletes a key.
func (m *Manager) KVDeleteKey(connID, database, key string) error {
	conn := m.getKV(connID)
	if conn == nil {
		return fmt.Errorf("connection not found")
	}
	return conn.driver.DeleteKey(context.Background(), database, key)
}
