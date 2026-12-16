package backend

import (
	"sync"

	core "github.com/mgueregath/navoro/core"
	"github.com/mgueregath/navoro/vault"
)

// App is navoro's standalone application: a local vault-backed connection
// registry plus the same core.Manager the integrated (condui) mode uses.
type App struct {
	store   *vault.Store
	manager *core.Manager

	masterKeyMu sync.RWMutex
	masterKey   []byte

	// appVersion is set from main.currentVersion once at startup, so the
	// frontend can display it without hardcoding it.
	appVersion string
}

func NewApp(currentVersion string) *App {
	store, err := vault.NewStore(dataDirName(currentVersion))
	if err != nil {
		panic(err)
	}
	return &App{
		appVersion: currentVersion,
		store:      store,
		manager:    core.NewManager(),
	}
}

// dataDirName picks the ~/.condui subdirectory the vault/connections live
// in: "navoro-dev" for dev builds (currentVersion left at its "dev"
// default, see main.go), "navoro" for release builds. Keeps a `go run .`
// session from reading or corrupting the data a packaged install already
// has on disk when both run side by side.
func dataDirName(currentVersion string) string {
	if currentVersion == "dev" {
		return "navoro-dev"
	}
	return "navoro"
}

func (a *App) getMasterKey() []byte {
	a.masterKeyMu.RLock()
	defer a.masterKeyMu.RUnlock()
	return a.masterKey
}

func (a *App) setMasterKey(key []byte) {
	a.masterKeyMu.Lock()
	a.masterKey = key
	a.masterKeyMu.Unlock()
}

func (a *App) clearMasterKey() {
	a.masterKeyMu.Lock()
	for i := range a.masterKey {
		a.masterKey[i] = 0
	}
	a.masterKey = nil
	a.masterKeyMu.Unlock()
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
