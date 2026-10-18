// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/cache"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Connections are the sources startup connected from the user's accounts, which the TUI lists
// after the local files.
type Connections struct {
	// Servers are the music servers, as [accounts.Connector.Start] returns them.
	Servers []accounts.Connection
	// YouTube are the YouTube sources, as [youtube.Register] returns them.
	YouTube []youtube.Connection
	// SoundCloud are the SoundCloud sources, as [soundcloud.Register] returns them.
	SoundCloud []soundcloud.Connection
}

// unavailable is the browser and searcher of a server that could not be connected. Every call
// fails with the reason, so its listing shows an error row and its search group an error.
type unavailable struct {
	// err is why the server could not be connected.
	err error
}

// localName is what the sidebar calls the local files.
const localName = "Local"

// A server that could not be connected still browses, lists playlists and searches, by failing.
var (
	_ sources.Browser         = unavailable{err: nil}
	_ sources.PlaylistBrowser = unavailable{err: nil}
	_ search.Searcher         = unavailable{err: nil}
)

// AlbumTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []sources.Track: nil.
//   - error: the reason.
func (u unavailable) AlbumTracks(context.Context, string) ([]sources.Track, error) {
	return nil, u.err
}

// Albums fails with the reason the server could not be connected.
//
// Returns:
//   - sources.Page[sources.Album]: an empty page.
//   - error: the reason.
func (u unavailable) Albums(context.Context, sources.AlbumQuery) (sources.Page[sources.Album], error) {
	return sources.Page[sources.Album]{Items: nil, Total: 0}, u.err
}

// PlaylistTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []sources.Track: nil.
//   - error: the reason.
func (u unavailable) PlaylistTracks(context.Context, string) ([]sources.Track, error) {
	return nil, u.err
}

// Playlists fails with the reason the server could not be connected.
//
// Returns:
//   - sources.Page[sources.Playlist]: an empty page.
//   - error: the reason.
func (u unavailable) Playlists(context.Context, sources.ListQuery) (sources.Page[sources.Playlist], error) {
	return sources.Page[sources.Playlist]{Items: nil, Total: 0}, u.err
}

// Search fails with the reason the server could not be connected.
//
// Returns:
//   - sources.Results: no matches.
//   - error: the reason.
func (u unavailable) Search(context.Context, string, int) (sources.Results, error) {
	return sources.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, u.err
}

// sources returns the sources the TUI lists: the local files first, then the servers, the
// YouTube and the SoundCloud sources by name, ignoring case. The local files are in search as the
// search.local setting says.
//
// Parameters:
//   - ctx: bounds the settings read.
//   - db: the index of the local files.
//   - cfg: the settings.
//   - log: the logger for a setting that cannot be read.
//
// Returns:
//   - []Source: the sources, in display order.
func (c *Connections) sources(
	ctx context.Context, db *store.Store, cfg *settings.Settings, log *zerolog.Logger,
) []Source {
	services := append(youtubeSources(c.YouTube), soundcloudSources(c.SoundCloud)...)

	return withServices(connectSources(db, c.Servers, localInSearch(ctx, cfg, log)), services)
}

// connectSources returns the sources the TUI lists: the local files first, then every server
// alphabetically by name, ignoring case. A server that could not be connected stays listed
// with its error. Each server is in search as its account says. It sends no request to any
// server, and no query to db.
//
// Parameters:
//   - db: the index of the local files.
//   - conns: the servers, as [accounts.Connector.Register] returns them.
//   - searchLocal: whether a search of every source asks the local files, from
//     [localInSearch].
//
// Returns:
//   - []Source: the sources, in display order.
func connectSources(db *store.Store, conns []accounts.Connection, searchLocal bool) []Source {
	servers := make([]Source, 0, len(conns))
	for i := range conns {
		servers = append(servers, serverSource(&conns[i]))
	}

	slices.SortFunc(servers, compareServers)

	return append([]Source{localSource(db, searchLocal)}, servers...)
}

// compareServers orders servers as the TUI lists them: alphabetically by name, ignoring case.
//
// Parameters:
//   - a: one server.
//   - b: the other.
//
// Returns:
//   - int: negative when a comes first, positive when b does, and zero for the same source.
func compareServers(a, b Source) int {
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

// localSource returns the source of the local files, which browses and searches the index,
// lists albums in the orders the index supports, and fetches the covers the files hold.
//
// Parameters:
//   - db: the index.
//   - inSearch: whether a search of every source asks the local files.
//
// Returns:
//   - Source: the source, registered under [sources.LocalKey].
func localSource(db *store.Store, inSearch bool) Source {
	catalog := local.NewCatalog(db, sources.LocalKey)

	return Source{
		Browser: catalog, Lists: nil, Searcher: catalog, Art: catalog, Err: nil, Sorts: local.AlbumSorts(),
		Key: sources.LocalKey, Name: localName, Kind: sources.LocalKey, Host: "",
		Status: accounts.StatusConnected, InSearch: inSearch,
		PlaylistsOnly: false,
	}
}

// serverSource returns the source of one server. A connected server browses and lists its
// playlists through a cache, and searches and fetches its covers live, and its status waits for
// its first call. A server
// that could not be connected fails every call with its error, has no covers, and its status
// says why. Either way it is in search as its account says, offers the album orders every
// server supports, and names the host of its address.
//
// Parameters:
//   - conn: the server's connection.
//
// Returns:
//   - Source: the source, registered under the account's [accounts.Account.Key].
func serverSource(conn *accounts.Connection) Source {
	src := Source{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Err: conn.Err, Sorts: listing.AlbumSorts(),
		Key: conn.Acct.Key(), Name: conn.Acct.Name, Kind: conn.Acct.Kind, Host: serverHost(conn.Acct.URL),
		Status: accounts.StatusUnchecked, InSearch: conn.Acct.InSearch, PlaylistsOnly: false,
	}

	if conn.Err != nil {
		down := unavailable{err: conn.Err}

		src.Browser, src.Lists, src.Searcher, src.Status = down, down, down, accounts.StatusOf(conn.Err)

		return src
	}

	src.Browser = cache.Wrap(conn.Server, cache.DefaultTTL, cache.DefaultSize)

	if lists, ok := src.Browser.(sources.PlaylistBrowser); ok {
		src.Lists = lists
	}

	src.Searcher = conn.Server
	src.Art = conn.Server

	return src
}
