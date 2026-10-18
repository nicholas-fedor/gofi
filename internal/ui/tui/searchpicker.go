// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// searchPicker puts the sources in search or leaves them out as gofi source search asks the
// running gofi over its socket, through the admin the Sources view uses, and tells the TUI of
// each change, so it shows at once. Nothing reaches a server or the secrets store.
type searchPicker struct {
	// accounts puts the sources in search or leaves them out.
	accounts *accountAdmin
	// db is the open store, which holds the servers.
	db *store.Store
	// send hands a message to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
}

// The running gofi puts the sources its socket names in search.
var _ ipc.SourcePicker = searchPicker{accounts: nil, db: nil, send: nil}

// SetInSearch records whether a search of every source asks the music folders, for local in any
// case, or the server called name, and the search asks the new members from its next query, as
// after the Sources view's i.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - name: local, or the server's name.
//   - on: whether the source is in search.
//
// Returns:
//   - string: local, or the server's name.
//   - error: [accounts.ErrNoAccount], or the settings or database failure.
func (p searchPicker) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	key, shown := sources.LocalKey, accounts.LocalName

	if !strings.EqualFold(name, accounts.LocalName) {
		acct, err := accounts.Find(ctx, p.db, name)
		if err != nil {
			return "", err //nolint:wrapcheck // accounts errors already say what failed.
		}

		key, shown = acct.Key(), acct.Name
	}

	err := p.accounts.SetInSearch(ctx, key, on)
	if err != nil {
		return "", err
	}

	p.send(sourcesview.SearchMsg{Err: nil, Key: key, On: on})

	return shown, nil
}
