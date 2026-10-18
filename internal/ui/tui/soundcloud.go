// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"
)

// soundcloudManager starts the sign-ins the SoundCloud dialogs ask for, adds the SoundCloud
// sources they approve, signs in to a source again, and renames one, handing back the
// connection of each source it adds or signs in to again, as [soundcloud.Manager] does.
type soundcloudManager interface {
	soundclouddialog.Adder[soundcloud.Connection]
	soundclouddialog.Renamer
}

// soundcloudAdmin hands the SoundCloud dialogs the sources the TUI lists, from the connections
// the SoundCloud manager makes as it adds the SoundCloud sources and signs in to them again.
type soundcloudAdmin struct {
	soundcloudManager
}

// soundcloudHost is what the sidebar names a SoundCloud source's host.
const soundcloudHost = "soundcloud.com"

// The manager makes the connections, and the adapter serves the SoundCloud dialogs.
var (
	_ soundcloudManager = (*soundcloud.Manager)(nil)
	_ soundcloudAdder   = soundcloudAdmin{soundcloudManager: nil}
)

// AddSoundCloud waits for the sign-in's approval, then adds the source of the account, as
// [soundcloud.Manager.AddSoundCloud] does.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's or the add's failure.
func (a soundcloudAdmin) AddSoundCloud(ctx context.Context, link *soundcloud.Link) (Source, error) {
	return listedSoundCloud(a.soundcloudManager.AddSoundCloud(ctx, link))
}

// RelinkSoundCloud waits for the sign-in's approval, then keeps it for the source with key, as
// [soundcloud.Manager.RelinkSoundCloud] does.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - link: the sign-in.
//
// Returns:
//   - Source: the source the TUI lists.
//   - error: the wait's or the relink's failure.
func (a soundcloudAdmin) RelinkSoundCloud(ctx context.Context, key string, link *soundcloud.Link) (Source, error) {
	return listedSoundCloud(a.soundcloudManager.RelinkSoundCloud(ctx, key, link))
}

// listedSoundCloud returns the source the TUI lists for the connection a SoundCloud manager call
// made.
//
// Parameters:
//   - conn: the connection.
//   - err: the call's failure, or nil.
//
// Returns:
//   - Source: the source, or the zero Source when err is set.
//   - error: err.
func listedSoundCloud(conn soundcloud.Connection, err error) (Source, error) {
	if err != nil {
		return Source{}, err
	}

	return soundcloudSource(&conn), nil
}

// soundcloudName returns what the TUI calls a SoundCloud source: SoundCloud for a source named
// after its kind in any case, as gofi source add soundcloud names it, and a name the user chose
// as it is.
//
// Parameters:
//   - name: the account's name.
//
// Returns:
//   - string: the display name.
func soundcloudName(name string) string {
	if strings.EqualFold(name, accounts.KindSoundCloud) {
		return soundcloud.Name
	}

	return name
}

// soundcloudSource returns the source the TUI lists for a SoundCloud account, keyed by the
// account's [accounts.Account.Key] and named as soundcloudName names it. A source that could not
// be built fails every call with the reason, and its status follows the reason, so a sign-in the
// store does not hold asks to sign in again.
//
// Parameters:
//   - conn: the account's connection.
//
// Returns:
//   - Source: the source the TUI lists.
func soundcloudSource(conn *soundcloud.Connection) Source {
	src := Source{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Err: conn.Err, Sorts: []sources.AlbumSort{sources.SortAdded},
		Key: conn.Acct.Key(), Name: soundcloudName(conn.Acct.Name), Kind: conn.Acct.Kind, Host: soundcloudHost,
		Status: accounts.StatusUnchecked, InSearch: conn.Acct.InSearch, PlaylistsOnly: true,
	}

	if conn.Err != nil {
		down := unavailable{err: conn.Err}

		src.Status = accounts.StatusOf(conn.Err)
		src.Browser, src.Lists, src.Searcher = down, down, down

		return src
	}

	src.Browser, src.Lists, src.Searcher, src.Art = conn.Source, conn.Source, conn.Source, conn.Source

	return src
}

// soundcloudSources returns the sources the TUI lists for the SoundCloud accounts' connections.
//
// Parameters:
//   - conns: the connections.
//
// Returns:
//   - []Source: the sources, in the order of conns.
func soundcloudSources(conns []soundcloud.Connection) []Source {
	list := make([]Source, 0, len(conns))
	for i := range conns {
		list = append(list, soundcloudSource(&conns[i]))
	}

	return list
}
