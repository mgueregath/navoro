package backend

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/pkg/sftp"

	core "github.com/mgueregath/navoro/core"
	"github.com/mgueregath/navoro/sshtunnel"
	"github.com/mgueregath/navoro/vault"
)

func (a *App) ListConnections() ([]vault.DBConnection, error) {
	return a.store.List()
}

func (a *App) CreateConnection(conn vault.DBConnection) (vault.DBConnection, error) {
	key := a.getMasterKey()
	if key == nil {
		return vault.DBConnection{}, errVaultLocked
	}
	return a.store.Create(conn, key)
}

func (a *App) UpdateConnection(conn vault.DBConnection) (vault.DBConnection, error) {
	key := a.getMasterKey()
	if key == nil {
		return vault.DBConnection{}, errVaultLocked
	}
	return a.store.Update(conn, key)
}

func (a *App) DeleteConnection(id string) error {
	return a.store.Delete(id)
}

// OpenConnection resolves a saved connection — tunneling through SSH first
// if configured — and returns a core.Manager connection ID usable with
// ListDatabases/ListSchemas/ListTables/GetColumns/Query/Disconnect.
func (a *App) OpenConnection(id string) (string, error) {
	key := a.getMasterKey()
	if key == nil {
		return "", errVaultLocked
	}
	conn, err := a.store.Get(id)
	if err != nil {
		return "", err
	}

	password := ""
	if conn.Password != nil {
		password, err = vault.DecryptPassword(*conn.Password, key)
		if err != nil {
			return "", fmt.Errorf("vault error: %w", err)
		}
	}

	isKV := core.IsKVEngine(core.NormalizeDbType(conn.DBType))

	if conn.SSHTunnel == nil {
		if conn.DBType == "sqlite" {
			return a.manager.ConnectLocalSQLite(id, conn.Path)
		}
		if isKV {
			return a.manager.ConnectKVDirect(id, conn.DBType, conn.Host, conn.Port, conn.Username, password)
		}
		return a.manager.ConnectDirect(id, conn.DBType, conn.Host, conn.Port, conn.Username, password, conn.Path)
	}

	tunnelPassword := ""
	if conn.SSHTunnel.Password != nil {
		tunnelPassword, err = vault.DecryptPassword(*conn.SSHTunnel.Password, key)
		if err != nil {
			return "", fmt.Errorf("vault error (ssh tunnel): %w", err)
		}
	}
	client, err := sshtunnel.Dial(sshtunnel.Config{
		Host:           conn.SSHTunnel.Host,
		Port:           conn.SSHTunnel.Port,
		Username:       conn.SSHTunnel.Username,
		AuthType:       conn.SSHTunnel.AuthType,
		Password:       tunnelPassword,
		PrivateKeyPath: strVal(conn.SSHTunnel.PrivateKeyPath),
	})
	if err != nil {
		return "", err
	}

	if conn.DBType == "sqlite" {
		sftpClient, err := sftp.NewClient(client)
		if err != nil {
			client.Close()
			return "", err
		}
		return a.manager.ConnectSQLite(sftpClient, id, conn.Path)
	}
	if isKV {
		return a.manager.ConnectKV(client, id, conn.DBType, conn.Port, conn.Username, password)
	}
	return a.manager.Connect(client, id, conn.DBType, conn.Port, conn.Username, password, conn.Path)
}

// TestConnection opens and immediately closes a connection, surfacing any
// error without leaving the connection registered.
func (a *App) TestConnection(id string) error {
	connID, err := a.OpenConnection(id)
	if err != nil {
		return err
	}
	a.manager.Disconnect(connID)
	return nil
}

// TestConnectionParams mirrors TestConnection but works on unsaved form
// values (used by the "Probar conexión" button in ConnectionModal before —
// or without — clicking Guardar): passwords arrive as plaintext, not the
// vault-encrypted ciphertext OpenConnection expects from a.store.Get, so
// this bypasses the store entirely instead of requiring a save first.
func (a *App) TestConnectionParams(conn vault.DBConnection) error {
	testID := "test-" + uuid.NewString()
	password := ""
	if conn.Password != nil {
		password = *conn.Password
	}
	isKV := core.IsKVEngine(core.NormalizeDbType(conn.DBType))

	var connID string
	var err error

	if conn.SSHTunnel == nil {
		switch {
		case conn.DBType == "sqlite":
			connID, err = a.manager.ConnectLocalSQLite(testID, conn.Path)
		case isKV:
			connID, err = a.manager.ConnectKVDirect(testID, conn.DBType, conn.Host, conn.Port, conn.Username, password)
		default:
			connID, err = a.manager.ConnectDirect(testID, conn.DBType, conn.Host, conn.Port, conn.Username, password, conn.Path)
		}
	} else {
		tunnelPassword := ""
		if conn.SSHTunnel.Password != nil {
			tunnelPassword = *conn.SSHTunnel.Password
		}
		client, dialErr := sshtunnel.Dial(sshtunnel.Config{
			Host:           conn.SSHTunnel.Host,
			Port:           conn.SSHTunnel.Port,
			Username:       conn.SSHTunnel.Username,
			AuthType:       conn.SSHTunnel.AuthType,
			Password:       tunnelPassword,
			PrivateKeyPath: strVal(conn.SSHTunnel.PrivateKeyPath),
		})
		if dialErr != nil {
			return dialErr
		}
		switch {
		case conn.DBType == "sqlite":
			var sftpClient *sftp.Client
			sftpClient, err = sftp.NewClient(client)
			if err != nil {
				client.Close()
				return err
			}
			connID, err = a.manager.ConnectSQLite(sftpClient, testID, conn.Path)
		case isKV:
			connID, err = a.manager.ConnectKV(client, testID, conn.DBType, conn.Port, conn.Username, password)
		default:
			connID, err = a.manager.Connect(client, testID, conn.DBType, conn.Port, conn.Username, password, conn.Path)
		}
		if err != nil {
			client.Close()
		}
	}

	if err != nil {
		return err
	}
	a.manager.Disconnect(connID)
	return nil
}
