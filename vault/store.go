package vault

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/google/uuid"
)

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func unb64(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

// SSHTunnelConfig describes an optional SSH tunnel a DBConnection connects
// through. A nil *SSHTunnelConfig on a DBConnection means a direct (no SSH)
// connection.
type SSHTunnelConfig struct {
	Host           string  `json:"host"`
	Port           int     `json:"port"`
	Username       string  `json:"username"`
	AuthType       string  `json:"authType"` // "password" | "private_key"
	Password       *string `json:"password,omitempty"` // encrypted at rest
	PrivateKeyPath *string `json:"privateKeyPath,omitempty"`
}

// DBConnection is a saved standalone navoro connection.
type DBConnection struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	DBType    string           `json:"dbType"` // "postgresql" | "mysql" | "sqlite"
	Host      string           `json:"host,omitempty"`
	Port      int              `json:"port,omitempty"`
	Username  string           `json:"username,omitempty"`
	Password  *string          `json:"password,omitempty"` // encrypted at rest
	Path      string           `json:"path,omitempty"`     // sqlite local file path
	SSHTunnel *SSHTunnelConfig `json:"sshTunnel,omitempty"`
}

type vaultFile struct {
	SaltB64   string `json:"salt"`
	VaultTest string `json:"vaultTest"`
}

// Store persists the vault salt/test and the encrypted connection list under
// a config directory (~/.condui/<dirName>).
type Store struct {
	mu      sync.Mutex
	dir     string
}

// NewStore creates a Store rooted at ~/.condui/<dirName>. Callers pass a
// different dirName for dev builds (see main.dataDirName) so a `go run .`
// session never touches the vault/connections a packaged install already
// has on disk.
func NewStore(dirName string) (*Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".condui", dirName)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) vaultPath() string       { return filepath.Join(s.dir, "vault.json") }
func (s *Store) connectionsPath() string { return filepath.Join(s.dir, "connections.json") }

// IsSetup reports whether a master password has already been configured.
func (s *Store) IsSetup() bool {
	_, err := os.Stat(s.vaultPath())
	return err == nil
}

// Setup configures the master password for the first time and returns the
// derived encryption key (kept in memory by the caller, never persisted).
func (s *Store) Setup(password string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.IsSetup() {
		return nil, errors.New("vault already set up")
	}
	if password == "" {
		return nil, errors.New("password is required")
	}
	salt, err := GenerateSalt()
	if err != nil {
		return nil, err
	}
	key := DeriveKey(password, salt)
	test, err := MakeVaultTest(key)
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(vaultFile{
		SaltB64:   b64(salt),
		VaultTest: test,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(s.vaultPath(), data, 0600); err != nil {
		return nil, err
	}
	return key, nil
}

// Unlock derives the key from password and verifies it against the stored
// vault test, returning the key on success.
func (s *Store) Unlock(password string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.vaultPath())
	if err != nil {
		return nil, errors.New("vault not set up")
	}
	var vf vaultFile
	if err := json.Unmarshal(data, &vf); err != nil {
		return nil, err
	}
	salt, err := unb64(vf.SaltB64)
	if err != nil {
		return nil, err
	}
	key := DeriveKey(password, salt)
	if !VerifyVaultTest(key, vf.VaultTest) {
		return nil, errors.New("incorrect master password")
	}
	return key, nil
}

// List returns all saved connections with passwords redacted (never sent to
// the frontend in cleartext or ciphertext).
func (s *Store) List() ([]DBConnection, error) {
	conns, err := s.load()
	if err != nil {
		return nil, err
	}
	out := make([]DBConnection, len(conns))
	for i, c := range conns {
		out[i] = c
		out[i].Password = nil
		if out[i].SSHTunnel != nil {
			tunnel := *out[i].SSHTunnel
			tunnel.Password = nil
			out[i].SSHTunnel = &tunnel
		}
	}
	return out, nil
}

// Get returns the raw stored record (encrypted password fields intact), for
// internal use when resolving a connection to actually open it.
func (s *Store) Get(id string) (*DBConnection, error) {
	conns, err := s.load()
	if err != nil {
		return nil, err
	}
	for _, c := range conns {
		if c.ID == id {
			cc := c
			return &cc, nil
		}
	}
	return nil, errors.New("connection not found")
}

// Create encrypts any plaintext password fields with key, assigns an ID if
// missing, persists the connection and returns the redacted saved record.
func (s *Store) Create(conn DBConnection, key []byte) (DBConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if conn.ID == "" {
		conn.ID = uuid.NewString()
	}
	if err := encryptConnection(&conn, key); err != nil {
		return DBConnection{}, err
	}

	conns, err := s.load()
	if err != nil {
		return DBConnection{}, err
	}
	conns = append(conns, conn)
	if err := s.save(conns); err != nil {
		return DBConnection{}, err
	}
	conn.Password = nil
	if conn.SSHTunnel != nil {
		tunnel := *conn.SSHTunnel
		tunnel.Password = nil
		conn.SSHTunnel = &tunnel
	}
	return conn, nil
}

// Update replaces a saved connection. A nil Password/SSHTunnel.Password in
// the incoming value preserves the previously stored (encrypted) value,
// mirroring ssh-gui's UpdateConnection behavior.
func (s *Store) Update(conn DBConnection, key []byte) (DBConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	conns, err := s.load()
	if err != nil {
		return DBConnection{}, err
	}
	idx := -1
	for i, c := range conns {
		if c.ID == conn.ID {
			idx = i
			break
		}
	}
	if idx == -1 {
		return DBConnection{}, errors.New("connection not found")
	}
	existing := conns[idx]

	if conn.Password == nil {
		conn.Password = existing.Password
	} else if err := encryptPasswordField(conn.Password, key); err != nil {
		return DBConnection{}, err
	}
	if conn.SSHTunnel != nil {
		if conn.SSHTunnel.Password == nil && existing.SSHTunnel != nil {
			conn.SSHTunnel.Password = existing.SSHTunnel.Password
		} else if conn.SSHTunnel.Password != nil {
			if err := encryptPasswordField(conn.SSHTunnel.Password, key); err != nil {
				return DBConnection{}, err
			}
		}
	}

	conns[idx] = conn
	if err := s.save(conns); err != nil {
		return DBConnection{}, err
	}
	conn.Password = nil
	if conn.SSHTunnel != nil {
		tunnel := *conn.SSHTunnel
		tunnel.Password = nil
		conn.SSHTunnel = &tunnel
	}
	return conn, nil
}

// Delete removes a saved connection by ID.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	conns, err := s.load()
	if err != nil {
		return err
	}
	out := conns[:0]
	for _, c := range conns {
		if c.ID != id {
			out = append(out, c)
		}
	}
	return s.save(out)
}

// DecryptPassword decrypts a DBConnection.Password/SSHTunnelConfig.Password
// field previously encrypted by Create/Update.
func DecryptPassword(encrypted string, key []byte) (string, error) {
	if !strings.Contains(encrypted, ":") {
		return encrypted, nil // legacy/plaintext fallback, same as ssh-gui
	}
	return DecryptField(key, encrypted)
}

func encryptConnection(conn *DBConnection, key []byte) error {
	if err := encryptPasswordField(conn.Password, key); err != nil {
		return err
	}
	if conn.SSHTunnel != nil {
		if err := encryptPasswordField(conn.SSHTunnel.Password, key); err != nil {
			return err
		}
	}
	return nil
}

func encryptPasswordField(field *string, key []byte) error {
	if field == nil || *field == "" {
		return nil
	}
	enc, err := EncryptField(key, *field)
	if err != nil {
		return err
	}
	*field = enc
	return nil
}

func (s *Store) load() ([]DBConnection, error) {
	data, err := os.ReadFile(s.connectionsPath())
	if os.IsNotExist(err) {
		return []DBConnection{}, nil
	}
	if err != nil {
		return nil, err
	}
	var conns []DBConnection
	if err := json.Unmarshal(data, &conns); err != nil {
		return nil, err
	}
	return conns, nil
}

func (s *Store) save(conns []DBConnection) error {
	data, err := json.MarshalIndent(conns, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.connectionsPath(), data, 0600)
}
