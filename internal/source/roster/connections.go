// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/cache"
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
	Servers []accounts.Connection
	// YouTube are the YouTube sources, as [youtube.Register] returns them.
	YouTube []youtube.Connection
	// SoundCloud are the SoundCloud sources, as [soundcloud.Register] returns them.
	SoundCloud []soundcloud.Connection
}

// Unreachable is the browser and searcher of a server that could not be connected. Every call
// fails with Err, so its listing shows an error row and its search group an error.
type Unreachable struct {
	// Err is why the server could not be connected.
	Err error
}

// localName is what the sidebar calls the local files.
const localName = "Local"

// A server that could not be connected still browses, lists playlists and searches, by failing.
var (
	_ source.Browser         = Unreachable{Err: nil}
	_ source.PlaylistBrowser = Unreachable{Err: nil}
	_ source.Searcher        = Unreachable{Err: nil}
)

// AlbumTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []media.Track: nil.
//   - error: the reason.
func (u Unreachable) AlbumTracks(context.Context, string) ([]media.Track, error) {
	return nil, u.Err
}

// Albums fails with the reason the server could not be connected.
//
// Returns:
//   - media.Page[media.Album]: an empty page.
//   - error: the reason.
func (u Unreachable) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{Items: nil, Total: 0}, u.Err
}

// PlaylistTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []media.Track: nil.
//   - error: the reason.
func (u Unreachable) PlaylistTracks(context.Context, string) ([]media.Track, error) {
	return nil, u.Err
}

// Playlists fails with the reason the server could not be connected.
//
// Returns:
//   - media.Page[media.Playlist]: an empty page.
//   - error: the reason.
func (u Unreachable) Playlists(context.Context, media.ListQuery) (media.Page[media.Playlist], error) {
	return media.Page[media.Playlist]{Items: nil, Total: 0}, u.Err
}

// Search fails with the reason the server could not be connected.
//
// Returns:
//   - media.Results: no matches.
//   - error: the reason.
func (u Unreachable) Search(context.Context, string, int) (media.Results, error) {
	return media.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, u.Err
}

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
// ignoring case. A server that could not be connected stays listed with its error. Each server is
// in search as its account says. It sends no request to any server, and no query to db.
//
// Parameters:
//   - db: the index of the local files.
//   - conns: the servers, as [accounts.Connector.Register] returns them.
//   - searchLocal: whether a search of every source asks the local files, from
//     [localInSearch].
//
// Returns:
//   - []Source: the sources, in display order.
func connectSources(db *store.Store, conns []accounts.Connection, searchLocal bool) []source.Connection {
	servers := make([]source.Connection, 0, len(conns))
	for i := range conns {
		servers = append(servers, Server(&conns[i]))
	}

	slices.SortFunc(servers, CompareServers)

	return append([]source.Connection{Local(db, searchLocal)}, servers...)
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

// Server returns the source of one server. A connected server browses and lists its playlists
// through a cache, and searches and fetches its covers live, and its status waits for its first
// call. A server that could not be connected fails every call with its error, has no covers, and
// its status says why. Either way it is in search as its account says, offers the album orders every
// server supports, and names the host of its address.
//
// Parameters:
//   - conn: the server's connection.
//
// Returns:
//   - Source: the source, registered under the account's [accounts.Account.Key].
func Server(conn *accounts.Connection) source.Connection {
	src := source.Connection{
		Browser: nil, Lists: nil, Searcher: nil, Art: nil, Artists: nil, Tracks: nil, Warm: nil, Avail: nil,
		Refresh: nil, Err: conn.Err, Sorts: media.AlbumSorts(),
		Key: conn.Acct.Key(), Name: conn.Acct.Name, Kind: conn.Acct.Kind, Host: serverHost(conn.Acct.URL),
		Status: source.StatusUnchecked, InSearch: conn.Acct.InSearch, PlaylistsOnly: false,
	}

	if conn.Err != nil {
		down := Unreachable{Err: conn.Err}

		src.Browser, src.Lists, src.Searcher, src.Status = down, down, down, source.StatusOf(conn.Err)

		return src
	}

	src.Browser, src.Artists, src.Tracks, src.Lists = conn.Server, conn.Server, conn.Server, conn.Server
	src.Searcher, src.Art = conn.Server, conn.Server

	return cache.Wrap(&src, cache.DefaultTTL, cache.DefaultSize)
}
