// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// SearchPicker puts the sources in search or leaves them out as gofi source search asks the
// running gofi over its socket. It works through the manager. It calls changed after each change,
// so what shows the sources shows it at once. It makes no call to a server or to the secrets
// store.
type SearchPicker struct {
	// manager puts the sources in search or leaves them out.
	manager *Manager
	// changed hears of every change that went through, with the source's key and whether it is
	// in search.
	changed func(key string, on bool)
}

// StorePicker puts the sources of a database in search or leaves them out, as gofi source search
// does without a running gofi. It works under the instance lock. It makes no call to a server or
// to the secrets store.
type StorePicker struct {
	// db holds the sources.
	db *store.Store
	// cfg keeps the music folders in search or leaves them out.
	cfg *settings.Settings
}

// A database's picker puts the sources in search as the running gofi's does.
var _ Picker = StorePicker{db: nil, cfg: nil}

// NewSearchPicker returns a picker that changes the sources through manager.
//
// Parameters:
//   - manager: the manager of the running gofi's sources.
//   - changed: hears of every change that went through.
//
// Returns:
//   - *SearchPicker: the picker.
func NewSearchPicker(manager *Manager, changed func(key string, on bool)) *SearchPicker {
	return &SearchPicker{manager: manager, changed: changed}
}

// SetInSearch records whether a search of every source includes the source a name identifies.
// The name "local", in upper or lower case, means the music folders. The search uses the new
// members from its next query, as after the "i" key of the Sources view.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - name: local, or the source's name.
//   - on: whether the source is in search.
//
// Returns:
//   - string: local, or the source's name.
//   - error: [accounts.ErrNoAccount], or the settings or database failure.
func (p *SearchPicker) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	acct, local, err := searchTarget(ctx, p.manager.db, name)
	if err != nil {
		return "", err
	}

	key, shown := source.LocalKey, accounts.LocalName
	if !local {
		key, shown = acct.Key(), acct.Name
	}

	err = p.manager.SetInSearch(ctx, key, on)
	if err != nil {
		return "", err
	}

	p.changed(key, on)

	return shown, nil
}

// NewStorePicker returns a picker that changes the sources of a database and its settings.
//
// Parameters:
//   - db: the database, which holds the sources.
//   - cfg: the settings, which keep the music folders in search or leave them out.
//
// Returns:
//   - StorePicker: the picker.
func NewStorePicker(db *store.Store, cfg *settings.Settings) StorePicker {
	return StorePicker{db: db, cfg: cfg}
}

// SetInSearch records whether a search of every source includes the source a name identifies.
// The name "local", in upper or lower case, means the music folders.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - name: local, or the source's name.
//   - on: whether the source is in search.
//
// Returns:
//   - string: local, or the source's name.
//   - error: [accounts.ErrNoAccount], or the settings or database failure.
func (p StorePicker) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	acct, local, err := searchTarget(ctx, p.db, name)
	if err != nil {
		return "", err
	}

	if local {
		return accounts.LocalName, setLocalInSearch(ctx, p.cfg, on)
	}

	err = accounts.SetInSearch(ctx, p.db, acct.ID, on)
	if err != nil {
		return "", err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return acct.Name, nil
}

// searchTarget returns what a name passed to "gofi source search" means. The name "local", in
// upper or lower case, means the music folders. Any other name means the source the user gave
// that name.
//
// Parameters:
//   - ctx: bounds the lookup.
//   - db: the database, which holds the sources.
//   - name: local, or the source's name.
//
// Returns:
//   - Account: the source, or the zero Account for the music folders.
//   - bool: whether name means the music folders.
//   - error: [accounts.ErrNoAccount], or the lookup failure.
func searchTarget(ctx context.Context, db *store.Store, name string) (accounts.Account, bool, error) {
	if strings.EqualFold(name, accounts.LocalName) {
		return accounts.Account{}, true, nil
	}

	acct, err := accounts.Find(ctx, db, name)
	if err != nil {
		return accounts.Account{}, false, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return acct, false, nil
}

// setLocalInSearch records whether a search of every source includes the music folders.
//
// Parameters:
//   - ctx: bounds the write.
//   - cfg: the settings.
//   - on: whether the music folders are in search.
//
// Returns:
//   - error: the settings failure.
func setLocalInSearch(ctx context.Context, cfg *settings.Settings, on bool) error {
	err := settings.Put(ctx, cfg, settings.SearchLocal, on)
	if err != nil {
		return fmt.Errorf("set %s in search: %w", source.LocalKey, err)
	}

	return nil
}
