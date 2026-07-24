// Package sshtunnel is navoro's own minimal SSH client/tunnel builder for
// standalone mode, adapted from condui/ssh-gui's app_terminal.go
// (buildSSHConfig + createSSHClientWithJump) so navoro doesn't depend on
// ssh-gui's session manager. The resulting *ssh.Client is a plain
// golang.org/x/crypto/ssh client — a drop-in for core.Manager.Connect, which
// only ever calls client.Dial("tcp", addr) on it.
package sshtunnel

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
)

// Config describes how to reach a host over SSH, directly or through one
// jump host.
type Config struct {
	Host           string
	Port           int
	Username       string
	AuthType       string // "password" | "private_key"
	Password       string // already decrypted
	PrivateKeyPath string

	Jump *Config // optional single bastion hop
}

// Dial opens an *ssh.Client to cfg.Host:cfg.Port, optionally tunneled
// through cfg.Jump. Host key verification is TOFU via a local known_hosts
// file (see knownhosts.go) — there is no interactive prompt, unlike
// ssh-gui's Wails-event-based approval flow, since standalone navoro has no
// equivalent UI hook to block on.
func Dial(cfg Config) (*ssh.Client, error) {
	knownHosts, err := loadKnownHosts()
	if err != nil {
		return nil, err
	}

	targetConfig, err := buildSSHConfig(cfg, knownHosts)
	if err != nil {
		return nil, err
	}
	targetAddr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	if cfg.Jump == nil {
		return ssh.Dial("tcp", targetAddr, targetConfig)
	}

	jumpConfig, err := buildSSHConfig(*cfg.Jump, knownHosts)
	if err != nil {
		return nil, err
	}
	jumpAddr := fmt.Sprintf("%s:%d", cfg.Jump.Host, cfg.Jump.Port)

	jumpClient, err := ssh.Dial("tcp", jumpAddr, jumpConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to jump host %s: %w", cfg.Jump.Host, err)
	}

	netConn, err := jumpClient.Dial("tcp", targetAddr)
	if err != nil {
		jumpClient.Close()
		return nil, fmt.Errorf("failed to reach %s through jump host: %w", cfg.Host, err)
	}

	conn, chans, reqs, err := ssh.NewClientConn(netConn, targetAddr, targetConfig)
	if err != nil {
		netConn.Close()
		jumpClient.Close()
		return nil, fmt.Errorf("SSH handshake with %s failed: %w", cfg.Host, err)
	}

	client := ssh.NewClient(conn, chans, reqs)
	go func() {
		client.Conn.Wait()
		jumpClient.Close()
	}()
	return client, nil
}

func buildSSHConfig(cfg Config, knownHosts *knownHostsStore) (*ssh.ClientConfig, error) {
	var authMethods []ssh.AuthMethod
	if cfg.AuthType == "private_key" && cfg.PrivateKeyPath != "" {
		signer, err := loadPrivateKey(cfg.PrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("failed to load private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	} else {
		authMethods = append(authMethods, ssh.Password(cfg.Password))
	}
	return &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            authMethods,
		HostKeyCallback: knownHosts.callback(cfg.Host, cfg.Port),
		Timeout:         15 * time.Second,
	}, nil
}

func loadPrivateKey(path string) (ssh.Signer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read private key %s: %w", path, err)
	}
	signer, err := ssh.ParsePrivateKey(data)
	if err != nil {
		return nil, fmt.Errorf("cannot parse private key %s: %w", path, err)
	}
	return signer, nil
}
