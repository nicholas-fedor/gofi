// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Registrar receives playback sources by key.
type Registrar interface {
	Register(name string, src sources.Source)
}

// Server is a library server gofi browses, searches and plays from live, whatever its kind.
// Every artist, album, playlist and track it lists carries the server's [Key] as its Source.
// Every kind of server keeps cover art and hears of the plays of its own tracks, so fetching
// art and reporting plays are part of the contract rather than optional interfaces the sign-in
// wrapper would have to mirror.
type Server interface {
	sources.Browser
	sources.ArtFetcher
	Reporter

	// Describe checks the server and returns the software it runs, such as navidrome, or "".
	Describe(ctx context.Context) (string, error)
	// Search finds the artists, albums and tracks that match query, in the server's order of
	// relevance. A blank query or a limit below 1 finds nothing.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - limit: the most artists, the most albums and the most tracks to return.
	//
	// Returns:
	//   - sources.Results: the matches by kind, leaving out tracks the server cannot play.
	//   - error: the failure to search.
	Search(ctx context.Context, query string, limit int) (sources.Results, error)
	// Source returns the playback source for the server's songs.
	Source() sources.Source
}

// Connection is an account and the server built from its stored credentials, or the reason the
// server could not be built.
type Connection struct {
	// Server is the account's server, or nil when Err is set.
	Server Server
	// Err is why the server could not be built, or nil. It matches [ErrSignIn] when signing in
	// again fixes it.
	Err error
	// Acct is the account.
	Acct accounts.Account
}

// Source kinds.
const (
	// KindSubsonic names Subsonic-compatible sources, such as Navidrome.
	KindSubsonic = "subsonic"
	// KindJellyfin names Jellyfin servers.
	KindJellyfin = "jellyfin"
)

var (
	// ErrUnknownKind is returned for a source kind gofi cannot connect to.
	ErrUnknownKind = errors.New("unknown source kind")
	// ErrBadAlbumQuery is returned by a server's Albums for a negative offset or a limit below 1.
	ErrBadAlbumQuery = errors.New("invalid album query")
	// ErrBadListQuery is returned by a server's Artists and Tracks for a negative offset or a
	// limit below 1.
	ErrBadListQuery = errors.New("invalid list query")
	// ErrNoTrackListing is returned by a server's Tracks when the server cannot list every
	// track, such as a Subsonic server without the OpenSubsonic extensions. It matches
	// [errors.ErrUnsupported].
	ErrNoTrackListing = fmt.Errorf("%w: listing every track needs an OpenSubsonic server", errors.ErrUnsupported)
)

// Kinds returns every source kind gofi can connect to.
//
// Returns:
//   - []string: the kinds.
func Kinds() []string {
	return []string{KindSubsonic, KindJellyfin, KindPlex}
}

// Key names an account's songs in queue items and the interface, such as "navidrome:3": the
// server software recorded when the account was added, or its kind when the server did not say,
// then a colon and the account's ID. Only adding an account records the software, and account
// IDs are never reused, so a key stays the same while the account exists and never names
// another account.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the key.
func Key(acct *accounts.Account) string {
	label := acct.Server
	if label == "" {
		label = acct.Kind
	}

	return label + ":" + strconv.FormatInt(acct.ID, 10)
}

// Connect builds the server of an account from its stored credentials. It reads the
// credentials but sends no request to the server. The failures of the server and of its
// playback source that signing in again fixes match [ErrSignIn].
//
// Parameters:
//   - ctx: bounds reading the credentials.
//   - creds: the secrets store.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - Server: the server, whose items carry the account's [Key]. It is also a
//     [sources.ArtistBrowser], a [sources.TrackBrowser] or a [sources.PlaylistBrowser] exactly
//     when the server of its kind is.
//   - error: [ErrUnknownKind], or the credentials failure, which matches [ErrSignIn] for
//     credentials missing from the store.
//
//nolint:ireturn // Callers get the Server contract, not the wrapper around each kind's server.
func Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client,
) (Server, error) {
	if !slices.Contains(Kinds(), acct.Kind) {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	fields, err := accounts.Credentials(ctx, creds, acct)
	if err != nil {
		return nil, signIn(err)
	}

	var server Server

	switch acct.Kind {
	case KindSubsonic:
		server, err = newSubsonicServer(acct, fields, client)
	case KindJellyfin:
		server, err = newJellyfinServer(acct, fields, client)
	case KindPlex:
		server, err = newPlexServer(acct, fields, creds, client)
	default:
		err = fmt.Errorf("%w: %q", ErrUnknownKind, acct.Kind)
	}

	if err != nil {
		return nil, signIn(err)
	}

	return withSignIn(server), nil
}

// Register builds the server of every account and adds its playback source to registrar under
// the account's [Key]. Building a server sends it no request. An account whose server cannot be
// built is still returned, with the reason, and the others still register. A YouTube or
// SoundCloud account ([accounts.IsService]) is no server, so it is left out, and its own source
// package registers it.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database.
//   - creds: the secrets store.
//   - registrar: receives the sources.
//   - client: the HTTP client.
//
// Returns:
//   - []Connection: one connection for each server account, in the order [accounts.List] gives,
//     whose Err matches [ErrSignIn] when signing in again fixes it.
//   - error: the failure to list the accounts.
func Register(
	ctx context.Context, db *store.Store, creds secrets.Store, registrar Registrar, client *http.Client,
) ([]Connection, error) {
	all, err := accounts.List(ctx, db)
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	conns := make([]Connection, 0, len(all))

	for i := range all {
		if accounts.IsService(all[i].Kind) {
			continue
		}

		conns = append(conns, Enlist(ctx, creds, &all[i], registrar, client))
	}

	return conns, nil
}

// Enlist builds the server of one account and adds its playback source to registrar under the
// account's [Key], as [Register] does for each account at startup and as adding a server while
// gofi runs does for the new one. Building the server sends it no request.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store.
//   - acct: the account.
//   - registrar: receives the source.
//   - client: the HTTP client.
//
// Returns:
//   - Connection: the account's connection, whose Err says why its server could not be built
//     and matches [ErrSignIn] when signing in again fixes it. Nothing registers then.
func Enlist(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, registrar Registrar, client *http.Client,
) Connection {
	server, err := Connect(ctx, creds, acct, client)
	if err != nil {
		return Connection{Server: nil, Err: fmt.Errorf("connect %s: %w", acct.Name, err), Acct: *acct}
	}

	registrar.Register(Key(acct), server.Source())

	return Connection{Server: server, Err: nil, Acct: *acct}
}

// checkAlbumQuery refuses an album page that starts before the first album or holds none, and
// an order outside [AlbumSorts], so neither costs a request.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadAlbumQuery], [sources.ErrUnsupportedSort], or nil.
func checkAlbumQuery(query sources.AlbumQuery) error {
	if query.Offset < 0 || query.Limit < 1 {
		return fmt.Errorf("%w: offset %d, limit %d", ErrBadAlbumQuery, query.Offset, query.Limit)
	}

	if !slices.Contains(AlbumSorts(), query.Sort) {
		return fmt.Errorf("%w: %s", sources.ErrUnsupportedSort, query.Sort)
	}

	return nil
}

// checkListQuery refuses a listing page that starts before the first entry or holds none.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - error: [ErrBadListQuery], or nil.
func checkListQuery(query sources.ListQuery) error {
	if query.Offset < 0 || query.Limit < 1 {
		return fmt.Errorf("%w: offset %d, limit %d", ErrBadListQuery, query.Offset, query.Limit)
	}

	return nil
}

// each converts every item, in order.
//
// Parameters:
//   - items: the items as the server sent them.
//   - convert: turns one item into its counterpart.
//
// Returns:
//   - []To: the converted items, in a new slice.
func each[From, To any](items []From, convert func(*From) To) []To {
	converted := make([]To, 0, len(items))

	for i := range items {
		converted = append(converted, convert(&items[i]))
	}

	return converted
}

// playable converts the tracks the server can play, in order, and leaves out the rest.
//
// Parameters:
//   - items: the tracks as the server sent them.
//   - convert: turns one track into a [sources.Track], and reports whether it can be played.
//
// Returns:
//   - []sources.Track: the playable tracks, in a new slice.
func playable[From any](items []From, convert func(*From) (sources.Track, bool)) []sources.Track {
	tracks := make([]sources.Track, 0, len(items))

	for i := range items {
		track, ok := convert(&items[i])
		if ok {
			tracks = append(tracks, track)
		}
	}

	return tracks
}

// window returns the part of a whole listing that one page holds, such as a page of the list a
// server sends all at once. Callers check the bounds first.
//
// Parameters:
//   - items: the whole listing.
//   - offset: how many items come before the page, at least 0.
//   - limit: the most items the page holds, at least 0.
//
// Returns:
//   - []T: the page's items, none when offset lies at or past the end.
func window[T any](items []T, offset, limit int) []T {
	from := min(offset, len(items))

	return items[from : from+min(limit, len(items)-from)]
}
