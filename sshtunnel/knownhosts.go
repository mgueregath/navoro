package sshtunnel

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/ssh"
)

// knownHostsStore is a flat-file trust-on-first-use fingerprint store:
// ~/.condui/navoro/known_hosts.json, mapping "host:port" -> SHA256
// fingerprint. The first connection to a host is trusted automatically and
// recorded; any later mismatch is a hard failure. There is no interactive
// approval step (unlike ssh-gui's Wails-event-based prompt) since standalone
// navoro has no UI hook to block on during the SSH handshake.
type knownHostsStore struct {
	mu   sync.Mutex
	path string
	data map[string]string
}

func loadKnownHosts() (*knownHostsStore, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".condui", "navoro")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "known_hosts.json")

	data := map[string]string{}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &data)
	}
	return &knownHostsStore{path: path, data: data}, nil
}

func (k *knownHostsStore) callback(host string, port int) ssh.HostKeyCallback {
	key := fmt.Sprintf("%s:%d", host, port)
	return func(hostname string, remote net.Addr, pubKey ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(pubKey)

		k.mu.Lock()
		defer k.mu.Unlock()

		stored, ok := k.data[key]
		if !ok {
			// Trust on first use, then persist.
			k.data[key] = fingerprint
			return k.persistLocked()
		}
		if stored != fingerprint {
			return fmt.Errorf(
				"HOST KEY CHANGED for %s\nExpected: %s\nGot: %s\n\nConnection rejected to prevent a potential MITM attack. "+
					"Remove the entry from %s if this change was expected.",
				key, stored, fingerprint, k.path,
			)
		}
		return nil
	}
}

func (k *knownHostsStore) persistLocked() error {
	data, err := json.MarshalIndent(k.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(k.path, data, 0600)
}
