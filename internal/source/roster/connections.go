// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Connections are the sources startup connected from the user's accounts, which the TUI lists
// after the local files.
type Connections struct {
	// DB is the index of the local files.
	DB *store.Store
	// Servers are the music servers, as [accounts.Connector.Start] returns them.
	Servers []source.Connection
	// YouTube are the YouTube sources, as [youtube.Register] returns them.
	YouTube []youtube.Connection
	// SoundCloud are the SoundCloud sources, as [soundcloud.Register] returns them.
	SoundCloud []soundcloud.Connection
}

// localName is what the sidebar calls the local files.
const localName = "Local"

// Sources returns the sources the TUI lists: the local files first, then the servers, the
// YouTube and the SoundCloud sources by name, ignoring case. The local files are in search as the
// search.local setting says.
//
// Parameters:
//   - ctx: bounds the settings read.
//   - cfg: the settings.
//   - log: the logger for a setting that cannot be read.
//
// Returns:
//   - []Source: the sources, in display order.
func (c *Connections) Sources(ctx context.Context, cfg *settings.Settings, log *zerolog.Logger) []source.Connection {
	services := append(youtubeSources(c.YouTube), soundcloudSources(c.SoundCloud)...)

	return withServices(connectSources(c.DB, c.Servers, localInSearch(ctx, cfg, log)), services)
}

// connectSources returns the local files first, then every server alphabetically by name,
// ignoring case. It sends no request to any server, and no query to db.
//
// Parameters:
//   - db: the index of the local files.
//   - servers: the servers, as [accounts.Connector.Register] returns them.
//   - searchLocal: whether a search of every source asks the local files, from
//     [localInSearch].
//
// Returns:
//   - []Source: the sources, in display order.
func connectSources(db *store.Store, servers []source.Connection, searchLocal bool) []source.Connection {
	sorted := slices.Clone(servers)

	slices.SortFunc(sorted, CompareServers)

	return append([]source.Connection{Local(db, searchLocal)}, sorted...)
}

// CompareServers orders servers as the TUI lists them: alphabetically by name, ignoring case.
//
// Parameters:
//   - a: one server.
//   - b: the other.
//
// Returns:
//   - int: negative when a comes first, positive when b does, and zero for the same source.
//
//nolint:gocritic // slices.SortFunc hands the comparison its elements by value.
func CompareServers(a, b source.Connection) int {
	return cmp.Or(
		strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
		strings.Compare(a.Name, b.Name),
		strings.Compare(a.Key, b.Key),
	)
}

// localInSearch reads whether a search of every source asks the local files. A setting that
// cannot be read keeps them in search, the default, and the reason goes to the log.
//
// Parameters:
//   - ctx: bounds the settings read.
//   - cfg: the settings.
//   - log: the logger for a failed read.
//
// Returns:
//   - bool: the search.local setting, or true when it cannot be read.
func localInSearch(ctx context.Context, cfg *settings.Settings, log *zerolog.Logger) bool {
	on, err := cfg.Bool(ctx, settings.SearchLocalKey)
	if err != nil {
		log.Warn().Err(err).Msg("the music folders stay in search")

		return true
	}

	return on
}

// Local returns the source of the local files, which browses and searches the index,
// lists albums in the orders the index supports, and fetches the covers the files hold.
//
// Parameters:
//   - db: the index.
//   - inSearch: whether a search of every source asks the local files.
//
// Returns:
//   - Source: the source, registered under [source.LocalKey].
func Local(db *store.Store, inSearch bool) source.Connection {
	catalog := local.NewCatalog(db, source.LocalKey)

	return source.Connection{
		Browser: catalog, Lists: nil, Searcher: catalog, Art: catalog, Artists: catalog, Tracks: catalog, Warm: nil,
		Avail: nil, Refresh: nil, Err: nil, Sorts: local.AlbumSorts(),
		Key: source.LocalKey, Name: localName, Kind: source.LocalKey, Host: "",
		Status: source.StatusConnected, InSearch: inSearch,
		PlaylistsOnly: false,
	}
}
