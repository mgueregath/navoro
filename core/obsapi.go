package dbexplorer

import (
	"context"
	"fmt"
)

// Explain runs a query through the connection's engine-native query-plan
// facility instead of executing it for results. Returns ErrUnsupported if
// the connected engine's adapter doesn't implement Explainer.
func (m *Manager) Explain(connID, database, query string, analyze bool) (QueryResult, error) {
	return m.ExplainContext(context.Background(), connID, database, query, analyze)
}

func (m *Manager) ExplainContext(ctx context.Context, connID, database, query string, analyze bool) (QueryResult, error) {
	driver, ok := m.driverFor(connID)
	if !ok {
		return QueryResult{}, fmt.Errorf("connection not found")
	}
	e, ok := driver.(Explainer)
	if !ok {
		return QueryResult{}, ErrUnsupported
	}
	return e.Explain(ctx, database, query, analyze)
}

// Stats reports a snapshot of the connected engine's resource/activity
// metrics. Returns ErrUnsupported if the adapter doesn't implement
// StatsProvider.
func (m *Manager) Stats(connID string) (EngineStats, error) {
	driver, ok := m.driverFor(connID)
	if !ok {
		return EngineStats{}, fmt.Errorf("connection not found")
	}
	s, ok := driver.(StatsProvider)
	if !ok {
		return EngineStats{}, ErrUnsupported
	}
	return s.Stats(context.Background())
}

// ListSessions lists active sessions/processes on the connected engine's
// own server. Returns ErrUnsupported if the adapter doesn't implement
// SessionManager.
func (m *Manager) ListSessions(connID string) ([]SessionInfo, error) {
	driver, ok := m.driverFor(connID)
	if !ok {
		return nil, fmt.Errorf("connection not found")
	}
	s, ok := driver.(SessionManager)
	if !ok {
		return nil, ErrUnsupported
	}
	return s.ListSessions(context.Background())
}

// KillSession terminates a session/process on the connected engine's own
// server — a destructive action against possibly-unrelated client work, the
// caller is expected to have confirmed with the user first.
func (m *Manager) KillSession(connID, sessionID string) error {
	driver, ok := m.driverFor(connID)
	if !ok {
		return fmt.Errorf("connection not found")
	}
	s, ok := driver.(SessionManager)
	if !ok {
		return ErrUnsupported
	}
	return s.KillSession(context.Background(), sessionID)
}

// ListUsers lists database-engine-level user/role accounts. Returns
// ErrUnsupported if the adapter doesn't implement UserManager.
func (m *Manager) ListUsers(connID string) ([]UserInfo, error) {
	driver, ok := m.driverFor(connID)
	if !ok {
		return nil, fmt.Errorf("connection not found")
	}
	u, ok := driver.(UserManager)
	if !ok {
		return nil, ErrUnsupported
	}
	return u.ListUsers(context.Background())
}

// CreateUser creates a database-engine-level user account.
func (m *Manager) CreateUser(connID, username, password string) error {
	driver, ok := m.driverFor(connID)
	if !ok {
		return fmt.Errorf("connection not found")
	}
	u, ok := driver.(UserManager)
	if !ok {
		return ErrUnsupported
	}
	return u.CreateUser(context.Background(), username, password)
}

// DropUser drops a database-engine-level user account.
func (m *Manager) DropUser(connID, username string) error {
	driver, ok := m.driverFor(connID)
	if !ok {
		return fmt.Errorf("connection not found")
	}
	u, ok := driver.(UserManager)
	if !ok {
		return ErrUnsupported
	}
	return u.DropUser(context.Background(), username)
}

// GrantPrivilege grants privilege to username, scoped to database/schema/
// table where the engine distinguishes those levels (empty = not scoped at
// that level).
func (m *Manager) GrantPrivilege(connID, username, privilege, database, schema, table string) error {
	driver, ok := m.driverFor(connID)
	if !ok {
		return fmt.Errorf("connection not found")
	}
	u, ok := driver.(UserManager)
	if !ok {
		return ErrUnsupported
	}
	return u.GrantPrivilege(context.Background(), username, privilege, database, schema, table)
}

// ListGrants reports which privileges username currently holds. Returns
// ErrUnsupported if the adapter doesn't implement PrivilegeLister.
func (m *Manager) ListGrants(connID, username string) ([]GrantInfo, error) {
	driver, ok := m.driverFor(connID)
	if !ok {
		return nil, fmt.Errorf("connection not found")
	}
	l, ok := driver.(PrivilegeLister)
	if !ok {
		return nil, ErrUnsupported
	}
	return l.ListGrants(context.Background(), username)
}

// RevokePrivilege revokes privilege from username, scoped like GrantPrivilege.
func (m *Manager) RevokePrivilege(connID, username, privilege, database, schema, table string) error {
	driver, ok := m.driverFor(connID)
	if !ok {
		return fmt.Errorf("connection not found")
	}
	u, ok := driver.(UserManager)
	if !ok {
		return ErrUnsupported
	}
	return u.RevokePrivilege(context.Background(), username, privilege, database, schema, table)
}
