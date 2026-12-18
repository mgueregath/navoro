package backend

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"

	core "github.com/mgueregath/navoro/core"
	"github.com/mgueregath/navoro/vault"
)

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, err error, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// StartServer serves the UI and API on a local port shared by Wails and Vite.
func (a *App) StartServer() (int, error) {
	mux, err := a.buildMux()
	if err != nil {
		return 0, err
	}
	return servePort(mux)
}

func (a *App) buildMux() (*http.ServeMux, error) {
	assets, err := core.AssetsFS()
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServer(http.FS(assets))

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			fileServer.ServeHTTP(w, r)
			return
		}
		html, err := core.RenderIndexHTML("", "", "", "", "")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(html)
	})

	// ── Vault ──────────────────────────────────────────────────────────
	mux.HandleFunc("/vault-api/status", func(w http.ResponseWriter, r *http.Request) {
		jsonOK(w, map[string]bool{"setup": a.IsVaultSetup(), "locked": a.IsVaultLocked()})
	})
	mux.HandleFunc("/vault-api/setup", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.SetupMasterPassword(req.Password); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/vault-api/unlock", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.UnlockVault(req.Password); err != nil {
			jsonErr(w, err, 401)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/vault-api/lock", func(w http.ResponseWriter, r *http.Request) {
		a.LockVault()
		jsonOK(w, map[string]bool{"ok": true})
	})

	// ── Connections ────────────────────────────────────────────────────
	mux.HandleFunc("/connections-api/list", func(w http.ResponseWriter, r *http.Request) {
		conns, err := a.ListConnections()
		if err != nil {
			jsonErr(w, err, 500)
			return
		}
		jsonOK(w, conns)
	})
	mux.HandleFunc("/connections-api/create", func(w http.ResponseWriter, r *http.Request) {
		var conn vault.DBConnection
		if err := json.NewDecoder(r.Body).Decode(&conn); err != nil {
			jsonErr(w, err, 400)
			return
		}
		saved, err := a.CreateConnection(conn)
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, saved)
	})
	mux.HandleFunc("/connections-api/update", func(w http.ResponseWriter, r *http.Request) {
		var conn vault.DBConnection
		if err := json.NewDecoder(r.Body).Decode(&conn); err != nil {
			jsonErr(w, err, 400)
			return
		}
		saved, err := a.UpdateConnection(conn)
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, saved)
	})
	mux.HandleFunc("/connections-api/delete", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if err := a.DeleteConnection(id); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/connections-api/test", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if err := a.TestConnection(id); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/connections-api/test-params", func(w http.ResponseWriter, r *http.Request) {
		var conn vault.DBConnection
		if err := json.NewDecoder(r.Body).Decode(&conn); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.TestConnectionParams(conn); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/connections-api/open", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		connID, err := a.OpenConnection(id)
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]string{"connId": connID})
	})

	// ── DB queries (same shape as condui/ssh-gui's db_handlers.go) ──────
	mux.HandleFunc("/db-api/disconnect", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ConnID string `json:"connId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.DbDisconnect(req.ConnID)
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/db-api/databases", func(w http.ResponseWriter, r *http.Request) {
		dbs, err := a.DbListDatabases(r.URL.Query().Get("connId"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, dbs)
	})
	mux.HandleFunc("/db-api/postgres-catalog", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		catalog, err := a.manager.PostgresCatalog(r.Context(), q.Get("connId"), q.Get("db"))
		if err != nil {
			jsonErr(w, err, 500)
			return
		}
		jsonOK(w, catalog)
	})
	mux.HandleFunc("/db-api/schemas", func(w http.ResponseWriter, r *http.Request) {
		schemas, err := a.DbListSchemas(r.URL.Query().Get("connId"), r.URL.Query().Get("db"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, schemas)
	})
	mux.HandleFunc("/db-api/tables", func(w http.ResponseWriter, r *http.Request) {
		tables, err := a.DbListTables(r.URL.Query().Get("connId"), r.URL.Query().Get("db"), r.URL.Query().Get("schema"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, tables)
	})
	mux.HandleFunc("/db-api/columns", func(w http.ResponseWriter, r *http.Request) {
		cols, err := a.DbGetColumns(r.URL.Query().Get("connId"), r.URL.Query().Get("db"), r.URL.Query().Get("schema"), r.URL.Query().Get("table"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, cols)
	})
	mux.HandleFunc("/db-api/indexes", func(w http.ResponseWriter, r *http.Request) {
		idx, err := a.DbGetIndexes(r.URL.Query().Get("connId"), r.URL.Query().Get("db"), r.URL.Query().Get("schema"), r.URL.Query().Get("table"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, idx)
	})
	mux.HandleFunc("/db-api/foreignkeys", func(w http.ResponseWriter, r *http.Request) {
		fks, err := a.DbGetForeignKeys(r.URL.Query().Get("connId"), r.URL.Query().Get("db"), r.URL.Query().Get("schema"), r.URL.Query().Get("table"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, fks)
	})
	mux.HandleFunc("/db-api/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ConnID string `json:"connId"`
			DB     string `json:"db"`
			SQL    string `json:"sql"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		result, _ := a.manager.QueryContext(r.Context(), req.ConnID, req.DB, req.SQL)
		jsonOK(w, result)
	})

	// ── Key-value engines (Redis) ───────────────────────────────────────
	mux.HandleFunc("/kv-api/databases", func(w http.ResponseWriter, r *http.Request) {
		dbs, err := a.KVListDatabases(r.URL.Query().Get("connId"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, dbs)
	})
	mux.HandleFunc("/kv-api/keys", func(w http.ResponseWriter, r *http.Request) {
		keys, err := a.KVListKeys(r.URL.Query().Get("connId"), r.URL.Query().Get("db"), r.URL.Query().Get("pattern"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, keys)
	})
	mux.HandleFunc("/kv-api/value", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			v, err := a.KVGetValue(r.URL.Query().Get("connId"), r.URL.Query().Get("db"), r.URL.Query().Get("key"))
			if err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, v)
		case http.MethodPost:
			var req struct{ ConnID, DB, Key, Value string }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				jsonErr(w, err, 400)
				return
			}
			if err := a.KVSetValue(req.ConnID, req.DB, req.Key, req.Value); err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, map[string]bool{"ok": true})
		case http.MethodDelete:
			var req struct{ ConnID, DB, Key string }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				jsonErr(w, err, 400)
				return
			}
			if err := a.KVDeleteKey(req.ConnID, req.DB, req.Key); err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, map[string]bool{"ok": true})
		default:
			jsonErr(w, fmt.Errorf("method not allowed"), 405)
		}
	})

	// ── DDL / backup-restore (relational + KV) ──────────────────────────
	mux.HandleFunc("/ddl-api/capabilities", func(w http.ResponseWriter, r *http.Request) {
		caps, err := a.DbCapabilities(r.URL.Query().Get("connId"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, caps)
	})
	mux.HandleFunc("/ddl-api/create-database", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, Name string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbCreateDatabase(req.ConnID, req.Name); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/drop-database", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, Name string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbDropDatabase(req.ConnID, req.Name); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/create-schema", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Schema string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbCreateSchema(req.ConnID, req.DB, req.Schema); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/drop-schema", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Schema string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbDropSchema(req.ConnID, req.DB, req.Schema); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/create-table", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ConnID, DB, Schema, Table string
			Columns                   []core.ColumnDef
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbCreateTable(req.ConnID, req.DB, req.Schema, req.Table, req.Columns); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/drop-table", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Schema, Table string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbDropTable(req.ConnID, req.DB, req.Schema, req.Table); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/backup", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		script, err := a.DbBackup(q.Get("connId"), q.Get("db"), q.Get("schema"), q.Get("table"), q.Get("scope"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]string{"script": script})
	})
	mux.HandleFunc("/ddl-api/restore", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Script string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbRestore(req.ConnID, req.DB, req.Script); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})

	// ── KV DDL / backup-restore (Mongo/Redis/Elasticsearch) ─────────────
	mux.HandleFunc("/ddl-api/kv-create-database", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, Name string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.KVCreateDatabase(req.ConnID, req.Name); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/kv-drop-database", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, Name string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.KVDropDatabase(req.ConnID, req.Name); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/kv-create-container", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Container string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.KVCreateContainer(req.ConnID, req.DB, req.Container); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/kv-drop-container", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Container string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.KVDropContainer(req.ConnID, req.DB, req.Container); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/ddl-api/kv-backup", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		script, err := a.KVBackup(q.Get("connId"), q.Get("db"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]string{"script": script})
	})
	mux.HandleFunc("/ddl-api/kv-restore", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, DB, Script string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.KVRestore(req.ConnID, req.DB, req.Script); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})

	// ── Observability: explain / stats / sessions / users ───────────────
	mux.HandleFunc("/obs-api/explain", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ConnID, DB, Query string
			Analyze           bool
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		result, err := a.manager.ExplainContext(r.Context(), req.ConnID, req.DB, req.Query, req.Analyze)
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, result)
	})
	mux.HandleFunc("/obs-api/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, err := a.DbStats(r.URL.Query().Get("connId"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, stats)
	})
	mux.HandleFunc("/obs-api/sessions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			sessions, err := a.DbListSessions(r.URL.Query().Get("connId"))
			if err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, sessions)
		case http.MethodDelete:
			if err := a.DbKillSession(r.URL.Query().Get("connId"), r.URL.Query().Get("id")); err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, map[string]bool{"ok": true})
		default:
			jsonErr(w, fmt.Errorf("method not allowed"), 405)
		}
	})
	mux.HandleFunc("/obs-api/users", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			users, err := a.DbListUsers(r.URL.Query().Get("connId"))
			if err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, users)
		case http.MethodPost:
			var req struct{ ConnID, Username, Password string }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				jsonErr(w, err, 400)
				return
			}
			if err := a.DbCreateUser(req.ConnID, req.Username, req.Password); err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, map[string]bool{"ok": true})
		case http.MethodDelete:
			if err := a.DbDropUser(r.URL.Query().Get("connId"), r.URL.Query().Get("username")); err != nil {
				jsonErr(w, err, 400)
				return
			}
			jsonOK(w, map[string]bool{"ok": true})
		default:
			jsonErr(w, fmt.Errorf("method not allowed"), 405)
		}
	})
	mux.HandleFunc("/obs-api/grants", func(w http.ResponseWriter, r *http.Request) {
		grants, err := a.DbListGrants(r.URL.Query().Get("connId"), r.URL.Query().Get("username"))
		if err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, grants)
	})
	mux.HandleFunc("/obs-api/grant", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, Username, Privilege, DB, Schema, Table string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbGrantPrivilege(req.ConnID, req.Username, req.Privilege, req.DB, req.Schema, req.Table); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/obs-api/revoke", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ConnID, Username, Privilege, DB, Schema, Table string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, err, 400)
			return
		}
		if err := a.DbRevokePrivilege(req.ConnID, req.Username, req.Privilege, req.DB, req.Schema, req.Table); err != nil {
			jsonErr(w, err, 400)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})

	// ── Updates ────────────────────────────────────────────────────────
	mux.HandleFunc("/update-api/version", func(w http.ResponseWriter, r *http.Request) {
		jsonOK(w, map[string]string{"version": a.GetAppVersion()})
	})
	mux.HandleFunc("/update-api/check", func(w http.ResponseWriter, r *http.Request) {
		if err := a.CheckForUpdates(); err != nil {
			jsonErr(w, err, 500)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})

	return mux, nil
}

// servePort binds mux to the first free port in navoro's range and serves it
// in the background, returning the bound port. In production this backs the
// window directly (see main.go's fallback path); in `wails3 dev` it's what
// the Vite dev server proxies /vault-api, /connections-api and /db-api to
// (frontend/vite.config.js assumes 9401, the first port tried here).
func servePort(mux *http.ServeMux) (int, error) {
	for port := 9401; port <= 9420; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}
		go http.Serve(ln, mux)
		return port, nil
	}
	return 0, fmt.Errorf("no free port available for navoro's local server")
}
