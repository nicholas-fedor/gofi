// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"net/http/httptrace"
	"sync"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// monitor passes the calls of a connection on and keeps the status they gave the source's service. It is
// safe for concurrent use.
type monitor struct {
	// next is the connection.
	next Connection
	// status is the status the last call gave the service.
	status Status
	// mu guards status.
	mu sync.Mutex
}

// mirrorMonitor passes on the calls that copy a server's listings, and keeps the status they gave the server.
type mirrorMonitor struct {
	// next is the server the listings come from.
	next Mirrored
	// monitor keeps the server's status.
	monitor *monitor
}

// answeredKey is the context key of whether the service answered a call.
type answeredKey struct{}

// A monitored connection lists, searches, and is copied like the connection behind it.
var (
	_ Browser         = (*monitor)(nil)
	_ ArtistBrowser   = (*monitor)(nil)
	_ TrackBrowser    = (*monitor)(nil)
	_ PlaylistBrowser = (*monitor)(nil)
	_ Searcher        = (*monitor)(nil)
	_ Mirrored        = (*mirrorMonitor)(nil)
)

// Answered marks a call as answered by the source's service. An HTTP response marks its call by itself. A
// source calls this for an answer it gets another way, such as from a program it runs.
//
// Parameters:
//   - ctx: the context of the call. Without a monitored call in it, nothing happens.
func Answered(ctx context.Context) {
	answered, ok := ctx.Value(answeredKey{}).(*atomic.Bool)
	if ok {
		answered.Store(true)
	}
}

// Monitored returns a copy of a connection whose ServiceStatus gives the status of the source's service. The
// status follows each listing, search, and check, and each call that copies the server's listings.
//
// A call the service answered connects it. A call that succeeds without an answer comes from what the source
// keeps, so it leaves the status as it is. A call whose caller gave up on it does too, and so does an empty
// marker of a server's library.
//
// Parameters:
//   - conn: the connection, which stays as it is.
//
// Returns:
//   - Connection: the copy.
func Monitored(conn *Connection) Connection {
	watch, copied := &monitor{next: *conn, status: StatusUnchecked, mu: sync.Mutex{}}, *conn

	copied.Browser, copied.ServiceStatus = watch, watch.serviceStatus
	copied.Genres, copied.Decades = followed(watch, conn.Genres), followed(watch, conn.Decades)
	copied.Test = followed(watch, conn.Test)

	if conn.Artists != nil {
		copied.Artists = watch
	}

	if conn.Tracks != nil {
		copied.Tracks = watch
	}

	if conn.Lists != nil {
		copied.Lists = watch
	}

	if conn.Searcher != nil {
		copied.Searcher = watch
	}

	if conn.Mirror != nil {
		copied.Mirror = &mirrorMonitor{next: conn.Mirror, monitor: watch}
	}

	if conn.Check != nil {
		copied.Check = watch.check
	}

	return copied
}

// AlbumTracks returns the tracks of an album.
//
// Parameters:
//   - ctx: bounds the call.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the source's failure.
func (m *monitor) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	return follow(ctx, m, itemStatusOf, func(ctx context.Context) ([]catalog.Track, error) {
		return m.next.Browser.AlbumTracks(ctx, album)
	})
}

// Albums returns one page of the albums.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: the source's failure.
func (m *monitor) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	statusOf := StatusOf
	if query.Artist != "" {
		statusOf = itemStatusOf
	}

	return follow(ctx, m, statusOf, func(ctx context.Context) (catalog.Page[catalog.Album], error) {
		return m.next.Browser.Albums(ctx, query)
	})
}

// Artists returns one page of the artists.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page.
//   - error: the source's failure.
func (m *monitor) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	return follow(ctx, m, StatusOf, func(ctx context.Context) (catalog.Page[catalog.Artist], error) {
		return m.next.Artists.Artists(ctx, query)
	})
}

// PlaylistTracks returns the tracks of a playlist.
//
// Parameters:
//   - ctx: bounds the call.
//   - playlist: the Ref of the playlist.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the source's failure.
func (m *monitor) PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error) {
	return follow(ctx, m, itemStatusOf, func(ctx context.Context) ([]catalog.Track, error) {
		return m.next.Lists.PlaylistTracks(ctx, playlist)
	})
}

// Playlists returns one page of the playlists.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: the page.
//   - error: the source's failure.
func (m *monitor) Playlists(ctx context.Context, query catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	return follow(ctx, m, StatusOf, func(ctx context.Context) (catalog.Page[catalog.Playlist], error) {
		return m.next.Lists.Playlists(ctx, query)
	})
}

// Search searches the source.
//
// Parameters:
//   - ctx: bounds the search.
//   - query: the words to match.
//   - kind: the kind of match asked for.
//   - limit: the most matches of each kind.
//
// Returns:
//   - catalog.Results: the matches by kind.
//   - error: the source's failure.
func (m *monitor) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	return follow(ctx, m, StatusOf, func(ctx context.Context) (catalog.Results, error) {
		return m.next.Searcher.Search(ctx, query, kind, limit)
	})
}

// Tracks returns one page of the tracks.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page.
//   - error: the source's failure.
func (m *monitor) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	return follow(ctx, m, StatusOf, func(ctx context.Context) (catalog.Page[catalog.Track], error) {
		return m.next.Tracks.Tracks(ctx, query)
	})
}

// check runs the connection's Check.
//
// Parameters:
//   - ctx: bounds the check.
//
// Returns:
//   - error: the check's failure.
func (m *monitor) check(ctx context.Context) error {
	_, err := follow(ctx, m, StatusOf, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, m.next.Check(ctx)
	})

	return err
}

// serviceStatus returns the status the last call gave the service.
//
// Returns:
//   - Status: the status, or [StatusUnchecked] before the first call that told one.
func (m *monitor) serviceStatus() Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.status
}

// Albums returns one page of the server's albums.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: the server's failure.
func (m *mirrorMonitor) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return follow(ctx, m.monitor, StatusOf, func(ctx context.Context) (catalog.Page[catalog.Album], error) {
		return m.next.Albums(ctx, query)
	})
}

// DatedTracks returns one page of the server's tracks, each with when the server added it.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page to return.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: the page.
//   - error: the server's failure.
func (m *mirrorMonitor) DatedTracks(
	ctx context.Context, query catalog.ListQuery,
) (catalog.Page[catalog.DatedTrack], error) {
	return follow(ctx, m.monitor, StatusOf, func(ctx context.Context) (catalog.Page[catalog.DatedTrack], error) {
		return m.next.DatedTracks(ctx, query)
	})
}

// Marker returns what the server says of its library now.
//
// An empty marker leaves the status as it is, since it may come from a proxy whose server is down.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - string: the marker.
//   - error: the server's failure.
func (m *mirrorMonitor) Marker(ctx context.Context) (string, error) {
	var marker string

	statusOf := func(err error) Status {
		if err == nil && marker == "" {
			return StatusUnchecked
		}

		return StatusOf(err)
	}

	return follow(ctx, m.monitor, statusOf, func(ctx context.Context) (string, error) {
		var err error

		marker, err = m.next.Marker(ctx)

		return marker, err //nolint:wrapcheck // The server says what failed.
	})
}

// follow makes a call to a source and keeps the status it gave the source's service.
//
// Parameters:
//   - ctx: bounds the call.
//   - watch: keeps the status.
//   - statusOf: returns the status an outcome of the call tells, or [StatusUnchecked] for none.
//   - call: makes the call.
//
// Returns:
//   - T: what the source returned.
//   - error: the source's failure.
//
//nolint:ireturn // T is the type of the call's answer, not an interface.
func follow[T any](
	ctx context.Context, watch *monitor, statusOf func(err error) Status, call func(ctx context.Context) (T, error),
) (T, error) {
	var (
		answered atomic.Bool
		trace    httptrace.ClientTrace
	)

	trace.GotFirstResponseByte = func() { answered.Store(true) }

	got, err := call(httptrace.WithClientTrace(context.WithValue(ctx, answeredKey{}, &answered), &trace))

	status := statusOf(err)

	switch {
	case status == StatusUnchecked:
		// The outcome does not tell of the service.
	case status == StatusConnected && !answered.Load():
		// The source had the answer already.
	case err != nil && ctx.Err() != nil:
		// The caller gave up, such as on a slow search.
	default:
		watch.mu.Lock()
		defer watch.mu.Unlock()

		watch.status = status
	}

	return got, err
}

// followed returns a call of a connection that keeps the status it gives the service.
//
// Parameters:
//   - watch: keeps the status.
//   - call: the connection's own call, or nil for a source that lacks it.
//
// Returns:
//   - func(ctx [context.Context]) (T, error): the call, or nil without one.
func followed[T any](
	watch *monitor, call func(ctx context.Context) (T, error),
) func(ctx context.Context) (T, error) {
	if call == nil {
		return nil
	}

	return func(ctx context.Context) (T, error) { return follow(ctx, watch, StatusOf, call) }
}
