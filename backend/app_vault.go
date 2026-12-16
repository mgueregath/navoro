package backend

import "errors"

var errVaultLocked = errors.New("vault is locked: please unlock before connecting")

func (a *App) IsVaultSetup() bool {
	return a.store.IsSetup()
}

func (a *App) IsVaultLocked() bool {
	return a.getMasterKey() == nil
}

func (a *App) SetupMasterPassword(password string) error {
	key, err := a.store.Setup(password)
	if err != nil {
		return err
	}
	a.setMasterKey(key)
	return nil
}

func (a *App) UnlockVault(password string) error {
	key, err := a.store.Unlock(password)
	if err != nil {
		return err
	}
	a.setMasterKey(key)
	return nil
}

func (a *App) LockVault() {
	a.clearMasterKey()
}
