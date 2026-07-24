package main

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
}

func NewApp() *App {
	store, err := vault.NewStore()
	if err != nil {
		panic(err)
	}
	return &App{
		store:   store,
		manager: core.NewManager(),
	}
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
