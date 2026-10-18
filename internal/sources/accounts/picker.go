// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// SearchPicker puts the sources in search or leaves them out as gofi source search asks the
// running gofi over its socket, through the manager, and calls changed after each change, so
// what shows the sources shows it at once. Nothing reaches a server or the secrets store.
type SearchPicker struct {
	// manager puts the sources in search or leaves them out.
	manager *Manager
	// changed hears of every change that went through, with the source's key and whether it is
	// in search.
	changed func(key string, on bool)
}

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

// SetInSearch records whether a search of every source asks the music folders, for local in any
// case, or the source called name, and the search asks the new members from its next query, as
// after the Sources view's i.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - name: local, or the source's name.
//   - on: whether the source is in search.
//
// Returns:
//   - string: local, or the source's name.
//   - error: [ErrNoAccount], or the settings or database failure.
func (p *SearchPicker) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	key, shown := sources.LocalKey, LocalName

	if !strings.EqualFold(name, LocalName) {
		acct, err := Find(ctx, p.manager.db, name)
		if err != nil {
			return "", err
		}

		key, shown = acct.Key(), acct.Name
	}

	err := p.manager.SetInSearch(ctx, key, on)
	if err != nil {
		return "", err
	}

	p.changed(key, on)

	return shown, nil
}
