package backend

import core "github.com/mgueregath/navoro/core"

// DbExplain runs a query through the engine's own query-plan facility.
func (a *App) DbExplain(connID, database, query string, analyze bool) (core.QueryResult, error) {
	return a.manager.Explain(connID, database, query, analyze)
}

// DbStats reports a snapshot of the connected engine's resource/activity metrics.
func (a *App) DbStats(connID string) (core.EngineStats, error) {
	return a.manager.Stats(connID)
}

// DbListSessions lists active sessions on the connected engine's own server.
func (a *App) DbListSessions(connID string) ([]core.SessionInfo, error) {
	return a.manager.ListSessions(connID)
}

// DbKillSession terminates a session on the connected engine's own server.
func (a *App) DbKillSession(connID, sessionID string) error {
	return a.manager.KillSession(connID, sessionID)
}

// DbListUsers lists database-engine-level user/role accounts.
func (a *App) DbListUsers(connID string) ([]core.UserInfo, error) {
	return a.manager.ListUsers(connID)
}

// DbCreateUser creates a database-engine-level user account.
func (a *App) DbCreateUser(connID, username, password string) error {
	return a.manager.CreateUser(connID, username, password)
}

// DbDropUser drops a database-engine-level user account.
func (a *App) DbDropUser(connID, username string) error {
	return a.manager.DropUser(connID, username)
}

// DbListGrants reports which privileges username currently holds.
func (a *App) DbListGrants(connID, username string) ([]core.GrantInfo, error) {
	return a.manager.ListGrants(connID, username)
}

// DbGrantPrivilege grants privilege to username.
func (a *App) DbGrantPrivilege(connID, username, privilege, database, schema, table string) error {
	return a.manager.GrantPrivilege(connID, username, privilege, database, schema, table)
}

// DbRevokePrivilege revokes privilege from username.
func (a *App) DbRevokePrivilege(connID, username, privilege, database, schema, table string) error {
	return a.manager.RevokePrivilege(connID, username, privilege, database, schema, table)
}
