// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
)

// SoundCloudManager starts the sign-ins the SoundCloud dialogs ask for, adds the SoundCloud
// sources they approve, signs in to a source again, and renames one, handing back the
// connection of each source it adds or signs in to again, as [soundcloud.Manager] does.
type SoundCloudManager interface {
	// StartSoundCloud starts a sign-in with the user's app, listening for the browser.
	StartSoundCloud(ctx context.Context, id, secret secrets.Secret) (*soundcloud.Link, error)
	// AddSoundCloud waits for the sign-in's approval, by the browser or a pasted address, then
	// adds the source of the account.
	AddSoundCloud(ctx context.Context, link *soundcloud.Link) (soundcloud.Connection, error)
	// StartSoundCloudAgain starts a new sign-in for the source with key, with the app it keeps.
	StartSoundCloudAgain(ctx context.Context, key string) (*soundcloud.Link, error)
	// RelinkSoundCloud waits for the sign-in's approval, then keeps it for the source with key.
	RelinkSoundCloud(ctx context.Context, key string, link *soundcloud.Link) (soundcloud.Connection, error)
	// RenameSoundCloud gives the source with key a new name.
	RenameSoundCloud(ctx context.Context, key, name string) (accounts.Account, error)
}

// SoundCloudAdmin hands the SoundCloud dialogs the sources the TUI lists, from the connections
// the SoundCloud manager makes as it adds the SoundCloud sources and signs in to them again.
type SoundCloudAdmin struct {
	SoundCloudManager
}

// soundcloudHost is what the sidebar names a SoundCloud source's host.
const soundcloudHost = "soundcloud.com"

// The manager makes the connections the adapter turns into sources.
var _ SoundCloudManager = (*soundcloud.Manager)(nil)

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
func (a SoundCloudAdmin) AddSoundCloud(ctx context.Context, link *soundcloud.Link) (source.Connection, error) {
	return listedSoundCloud(a.SoundCloudManager.AddSoundCloud(ctx, link))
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
func (a SoundCloudAdmin) RelinkSoundCloud(
	ctx context.Context, key string, link *soundcloud.Link,
) (source.Connection, error) {
	return listedSoundCloud(a.SoundCloudManager.RelinkSoundCloud(ctx, key, link))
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
func listedSoundCloud(conn soundcloud.Connection, err error) (source.Connection, error) {
	if err != nil {
		return source.Connection{}, err
	}

	return soundcloudSource(&conn), nil
}

// SoundCloudName returns what the TUI calls a SoundCloud source: SoundCloud for a source named
// after its kind in any case, as gofi source add soundcloud names it, and a name the user chose
// as it is.
//
// Parameters:
//   - name: the account's name.
//
// Returns:
//   - string: the display name.
func SoundCloudName(name string) string {
	if strings.EqualFold(name, accounts.KindSoundCloud) {
		return soundcloud.Name
	}

	return name
}

// soundcloudSource returns the source the TUI lists for a SoundCloud account, keyed by the
// account's [accounts.Account.Key] and named as [SoundCloudName] names it. A source that could not
// be built fails every call with the reason, and its status follows the reason, so a sign-in the
// store does not hold asks to sign in again.
//
// Parameters:
//   - conn: the account's connection.
//
// Returns:
//   - Source: the source the TUI lists.
func soundcloudSource(conn *soundcloud.Connection) source.Connection {
	src := source.Connection{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Artists: nil, Tracks: nil, Warm: nil, Avail: nil,
		Refresh: nil, Err: conn.Err, Sorts: []media.AlbumSort{media.SortAdded},
		Key: conn.Acct.Key(), Name: SoundCloudName(conn.Acct.Name), Kind: conn.Acct.Kind, Host: soundcloudHost,
		Status: source.StatusUnchecked, InSearch: conn.Acct.InSearch, PlaylistsOnly: true,
	}

	if conn.Err != nil {
		down := source.Unreachable{Err: conn.Err}

		src.Status = source.StatusOf(conn.Err)
		src.Browser, src.Lists, src.Searcher = down, down, down

		return src
	}

	src.Browser, src.Lists, src.Searcher, src.Art = conn.Source, conn.Source, conn.Source, conn.Source
	src.Avail = conn.Source

	return src
}

// soundcloudSources returns the sources the TUI lists for the SoundCloud accounts' connections.
//
// Parameters:
//   - conns: the connections.
//
// Returns:
//   - []Source: the sources, in the order of conns.
func soundcloudSources(conns []soundcloud.Connection) []source.Connection {
	list := make([]source.Connection, 0, len(conns))
	for i := range conns {
		list = append(list, soundcloudSource(&conns[i]))
	}

	return list
}
