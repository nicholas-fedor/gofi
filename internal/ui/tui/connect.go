// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"cmp"
	"context"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/cache"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// unavailable is the browser and searcher of a server that could not be connected. Every call
// fails with the reason, so its listing shows an error row and its search group an error.
type unavailable struct {
	// err is why the server could not be connected.
	err error
}

// localName is what the sidebar calls the local files.
const localName = "Local"

// errSecretsLocked is the failure to open the secrets file while the TUI runs, since its
// passphrase cannot be asked for on the terminal the TUI holds.
var errSecretsLocked = errors.New("the secrets file is locked")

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
	on, err := cfg.Bool(ctx, "search.local")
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
		Status: StatusConnected, InSearch: inSearch,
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
		Status: StatusUnchecked, InSearch: conn.Acct.InSearch, PlaylistsOnly: false,
	}

	if conn.Err != nil {
		down := unavailable{err: conn.Err}

		src.Browser, src.Lists, src.Searcher, src.Status = down, down, down, statusOf(conn.Err)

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

// statusOf returns the status the outcome of a call gives a source.
//
// Parameters:
//   - err: the call's error, or nil.
//
// Returns:
//   - Status: [StatusConnected] for nil or a listing the source lacks ([errors.ErrUnsupported]),
//     [StatusSignIn] for an error that signing in again fixes ([sources.ErrSignIn], or a keyring
//     that cannot be reached, [secrets.ErrUnavailable]), and
//     [StatusOffline] for any other error.
func statusOf(err error) Status {
	switch {
	case err == nil:
		return StatusConnected
	case errors.Is(err, sources.ErrSignIn), errors.Is(err, secrets.ErrUnavailable):
		// A keyring that cannot be reached holds the credentials, so signing in again keeps new
		// ones where they can be reached.
		return StatusSignIn
	case errors.Is(err, errors.ErrUnsupported):
		// The server answered and only lacks the listing, such as tracks on a plain Subsonic
		// server, so it stays connected.
		return StatusConnected
	default:
		return StatusOffline
	}
}

// registerServers registers the playback source of every server the user added, and opens the
// secrets store for them and for the YouTube sources of a Google account, whose client and
// sign-in it keeps. It runs before the TUI takes the screen, so the secrets file can ask for its
// passphrase on the terminal. Playback carries on with local files when the secrets store or a
// server is unavailable.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - sess: the session with the sources and the secrets settings.
//   - registry: receives the sources.
//   - connector: builds the servers.
//   - log: the logger for failures.
//
// Returns:
//   - []accounts.Connection: one connection for each server account. When the secrets store or the
//     servers cannot be opened, each account still comes back, with the reason as its error.
//     It is nil when the accounts cannot be listed.
//   - secrets.Store: the secrets store it opened, which the Sources view removes credentials
//     from and the YouTube sources read, or nil when no source keeps credentials or the store
//     could not be opened.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func registerServers(
	ctx context.Context, sess *session.Session, registry *sources.Registry, connector accounts.Connector,
	log *zerolog.Logger,
) ([]accounts.Connection, secrets.Store) {
	all, err := accounts.List(ctx, sess.Store)
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return nil, nil
	}

	// A YouTube source registers through registerYouTube. Only a Google account's keeps
	// credentials, so an instance with no server and no Google account never opens the store.
	keeps := slices.ContainsFunc(all, func(acct accounts.Account) bool {
		return acct.Kind != accounts.KindYouTube || len(acct.Fields) > 0
	})
	servers := slices.DeleteFunc(all, func(acct accounts.Account) bool { return accounts.IsService(acct.Kind) })

	if !keeps {
		return nil, nil
	}

	creds, err := sess.Secrets(ctx, secrets.TerminalAsker(os.Stdin, os.Stderr))
	if err != nil {
		log.Warn().Err(err).Msg("sources with credentials are off")

		return unreachable(servers, err), nil
	}

	conns, err := connector.Register(ctx, sess.Store, creds, registry, httpx.NewClient())
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return unreachable(servers, err), creds
	}

	errs := make([]error, 0, len(conns))
	for i := range conns {
		errs = append(errs, conns[i].Err)
	}

	err = errors.Join(errs...)
	if err != nil {
		log.Warn().Err(err).Msg("some music servers are off")
	}

	return conns, creds
}

// openSecretsLater returns how the Sources view and the add flows open the secrets store when
// startup did not, because no server was added yet: the store the settings name, opened
// without asking for anything, since the TUI holds the terminal. The secrets file, which needs
// its passphrase, fails closed with errSecretsLocked then.
//
// Parameters:
//   - sess: the session with the secrets settings.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): opens the store.
func openSecretsLater(sess *session.Session) func(ctx context.Context) (secrets.Store, error) {
	locked := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) { return secrets.Secret{}, errSecretsLocked }
	}

	return func(ctx context.Context) (secrets.Store, error) {
		return sess.Secrets(ctx, locked)
	}
}

// unreachable returns a connection for each account that carries err in place of a server.
//
// Parameters:
//   - all: the accounts.
//   - err: why no server could be built.
//
// Returns:
//   - []accounts.Connection: the connections, in the order of all.
func unreachable(all []accounts.Account, err error) []accounts.Connection {
	conns := make([]accounts.Connection, 0, len(all))
	for i := range all {
		conns = append(conns, accounts.Connection{Server: nil, Err: err, Acct: all[i]})
	}

	return conns
}
