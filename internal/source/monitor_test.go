// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

// The ways a call of the tests fails.
var (
	// errDown is the failure to connect to a service.
	errDown = errors.New("dial tcp: connection refused")
	// errGone is a service's answer that it does not have what was asked for.
	errGone = cause.New("not found", cause.NotFound)
	// errWithheld is a service's answer that it does not hand out what was asked for.
	errWithheld = cause.New("not available", cause.Unavailable)
)

// service is a source whose service answers each call over HTTP. Its calls find nothing.
type service struct {
	// marker is what the service says of its library.
	marker string
	// fail is returned by every call, or nil.
	fail error
	// url is the address of the service.
	url string
	// silent makes the source answer its calls without a request.
	silent bool
}

// AlbumTracks lists no tracks.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - []catalog.Track: always nil.
//   - error: the call's failure.
func (s *service) AlbumTracks(ctx context.Context, _ string) ([]catalog.Track, error) {
	return nil, s.request(ctx)
}

// Albums lists no albums.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - catalog.Page[catalog.Album]: always empty.
//   - error: the call's failure.
func (s *service) Albums(ctx context.Context, _ catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{}, s.request(ctx)
}

// Artists lists no artists.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - catalog.Page[catalog.Artist]: always empty.
//   - error: the call's failure.
func (s *service) Artists(ctx context.Context, _ catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	return catalog.Page[catalog.Artist]{}, s.request(ctx)
}

// DatedTracks lists no tracks.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - catalog.Page[catalog.DatedTrack]: always empty.
//   - error: the call's failure.
func (s *service) DatedTracks(ctx context.Context, _ catalog.ListQuery) (catalog.Page[catalog.DatedTrack], error) {
	return catalog.Page[catalog.DatedTrack]{}, s.request(ctx)
}

// Marker returns what the service says of its library.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - string: the marker the test set.
//   - error: the call's failure.
func (s *service) Marker(ctx context.Context) (string, error) {
	return s.marker, s.request(ctx)
}

// PlaylistTracks lists no tracks.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - []catalog.Track: always nil.
//   - error: the call's failure.
func (s *service) PlaylistTracks(ctx context.Context, _ string) ([]catalog.Track, error) {
	return nil, s.request(ctx)
}

// Playlists lists no playlists.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: always empty.
//   - error: the call's failure.
func (s *service) Playlists(ctx context.Context, _ catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	return catalog.Page[catalog.Playlist]{}, s.request(ctx)
}

// Search finds nothing.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - catalog.Results: always empty.
//   - error: the call's failure.
func (s *service) Search(ctx context.Context, _ string, _ catalog.Kind, _ int) (catalog.Results, error) {
	return catalog.Results{}, s.request(ctx)
}

// Tracks lists no tracks.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - catalog.Page[catalog.Track]: always empty.
//   - error: the call's failure.
func (s *service) Tracks(ctx context.Context, _ catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	return catalog.Page[catalog.Track]{}, s.request(ctx)
}

// monitored returns the source's monitored connection, which has every call.
//
// Returns:
//   - Connection: the connection.
func (s *service) monitored() Connection {
	return Monitored(&Connection{
		Browser: s, Artists: s, Tracks: s, Lists: s, Searcher: s, Mirror: s, Check: s.request,
		Genres:  func(ctx context.Context) ([]string, error) { return nil, s.request(ctx) },
		Decades: func(ctx context.Context) ([]int, error) { return nil, s.request(ctx) },
		Test:    func(ctx context.Context) (Tested, error) { return Tested{}, s.request(ctx) },
	})
}

// request sends a request to the service unless the source is silent.
//
// Parameters:
//   - ctx: the context of the call.
//
// Returns:
//   - error: the request's failure, or the one every call returns.
func (s *service) request(ctx context.Context) error {
	if s.silent {
		return s.fail
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}

	err = resp.Body.Close()
	if err != nil {
		return err
	}

	return s.fail
}

// failureOf returns a call of a connection as its failure alone.
//
// Parameters:
//   - call: makes the call.
//
// Returns:
//   - func(ctx context.Context, conn *Connection) error: the call.
func failureOf[T any](
	call func(ctx context.Context, conn *Connection) (T, error),
) func(ctx context.Context, conn *Connection) error {
	return func(ctx context.Context, conn *Connection) error {
		_, err := call(ctx, conn)

		return err
	}
}

// itemCalls returns the calls for one item, by name.
//
// Returns:
//   - map[string]func(ctx context.Context, conn *Connection) error: the calls.
func itemCalls() map[string]func(ctx context.Context, conn *Connection) error {
	return map[string]func(ctx context.Context, conn *Connection) error{
		"an album's tracks": failureOf(func(ctx context.Context, conn *Connection) ([]catalog.Track, error) {
			return conn.Browser.AlbumTracks(ctx, "al-1")
		}),
		"an artist's albums": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.Album], error) {
			return conn.Browser.Albums(ctx, catalog.AlbumQuery{Artist: "ar-1", Limit: 10})
		}),
		"a playlist's tracks": failureOf(func(ctx context.Context, conn *Connection) ([]catalog.Track, error) {
			return conn.Lists.PlaylistTracks(ctx, "pl-1")
		}),
	}
}

// wholeCalls returns the calls for all the source has, by name.
//
// Returns:
//   - map[string]func(ctx context.Context, conn *Connection) error: the calls.
func wholeCalls() map[string]func(ctx context.Context, conn *Connection) error {
	return map[string]func(ctx context.Context, conn *Connection) error{
		"check": func(ctx context.Context, conn *Connection) error { return conn.Check(ctx) },
		"test": failureOf(func(ctx context.Context, conn *Connection) (Tested, error) {
			return conn.Test(ctx)
		}),
		"genres": failureOf(func(ctx context.Context, conn *Connection) ([]string, error) {
			return conn.Genres(ctx)
		}),
		"decades": failureOf(func(ctx context.Context, conn *Connection) ([]int, error) {
			return conn.Decades(ctx)
		}),
		"search": failureOf(func(ctx context.Context, conn *Connection) (catalog.Results, error) {
			return conn.Searcher.Search(ctx, "night", catalog.KindAll, 10)
		}),
		"albums": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.Album], error) {
			return conn.Browser.Albums(ctx, catalog.AlbumQuery{Limit: 10})
		}),
		"artists": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.Artist], error) {
			return conn.Artists.Artists(ctx, catalog.ArtistQuery{Limit: 10})
		}),
		"tracks": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.Track], error) {
			return conn.Tracks.Tracks(ctx, catalog.TrackQuery{Limit: 10})
		}),
		"playlists": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.Playlist], error) {
			return conn.Lists.Playlists(ctx, catalog.PlaylistQuery{Limit: 10})
		}),
		"albums to copy": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.Album], error) {
			return conn.Mirror.Albums(ctx, catalog.AlbumQuery{Limit: 10})
		}),
		"tracks to copy": failureOf(func(ctx context.Context, conn *Connection) (catalog.Page[catalog.DatedTrack], error) {
			return conn.Mirror.DatedTracks(ctx, catalog.ListQuery{Limit: 10})
		}),
		"the library's marker": failureOf(func(ctx context.Context, conn *Connection) (string, error) {
			return conn.Mirror.Marker(ctx)
		}),
	}
}

// TestMonitored covers the status each way a call ends gives the service. A call the service answered
// connects it, also when it refused that one call. A call without a request leaves the status as it is,
// whatever it returns. The lack of one item leaves it too, while a listing of everything that is not there
// takes the service offline.
func TestMonitored(t *testing.T) {
	t.Parallel()

	// tests lists how the calls end.
	tests := []struct {
		// fail is what each call returns, or nil.
		fail error
		// name names the case.
		name string
		// want is the status after a call for all the source has.
		want Status
		// item is the status after a call for one item.
		item Status
		// silent is whether the source sends no request.
		silent bool
	}{
		{name: "answered", fail: nil, want: StatusConnected, item: StatusConnected},
		{name: "refused", fail: ErrNotAllowed, want: StatusConnected, item: StatusUnchecked},
		{name: "scanning", fail: ErrLibraryBusy, want: StatusConnected, item: StatusConnected},
		{name: "signed out", fail: ErrSignIn, want: StatusSignIn, item: StatusSignIn},
		{name: "not there", fail: errGone, want: StatusOffline, item: StatusUnchecked},
		{name: "withheld", fail: errWithheld, want: StatusOffline, item: StatusUnchecked},
		{name: "too slow", fail: context.DeadlineExceeded, want: StatusOffline, item: StatusOffline},
		{name: "down", fail: errDown, silent: true, want: StatusOffline, item: StatusOffline},
		{name: "from memory", fail: nil, silent: true, want: StatusUnchecked, item: StatusUnchecked},
		{name: "lacked", fail: ErrNoTrackListing, silent: true, want: StatusUnchecked, item: StatusUnchecked},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := &service{
				marker: "scan-1", fail: tt.fail, url: httpxtest.NewRecorder(t).URL(), silent: tt.silent,
			}

			for name, call := range wholeCalls() {
				conn := src.monitored()

				require.ErrorIs(t, call(t.Context(), &conn), tt.fail, name)
				assert.Equal(t, tt.want, conn.ServiceStatus(), name)
			}

			for name, call := range itemCalls() {
				conn := src.monitored()

				require.ErrorIs(t, call(t.Context(), &conn), tt.fail, name)
				assert.Equal(t, tt.item, conn.ServiceStatus(), name)
			}
		})
	}
}

// TestMonitoredGivenUp covers a call whose caller gives up on it, by canceling it or by a time limit such as
// a search has. Neither tells of the service, which may only be slow.
func TestMonitoredGivenUp(t *testing.T) {
	t.Parallel()

	conn := (&service{fail: nil, url: httpxtest.NewRecorder(t).URL(), silent: false}).monitored()

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, conn.Check(canceled), context.Canceled)
	assert.Equal(t, StatusUnchecked, conn.ServiceStatus())

	late, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()

	_, err := conn.Searcher.Search(late, "night", catalog.KindAll, 10)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, StatusUnchecked, conn.ServiceStatus())
}

// TestMonitoredKeepsStatus covers a service that goes down and comes back. A listing from memory leaves it
// offline until then.
func TestMonitoredKeepsStatus(t *testing.T) {
	t.Parallel()

	src := &service{fail: errDown, url: httpxtest.NewRecorder(t).URL(), silent: true}
	conn := src.monitored()

	require.ErrorIs(t, conn.Check(t.Context()), errDown)
	assert.Equal(t, StatusOffline, conn.ServiceStatus())

	src.fail = nil

	_, err := conn.Genres(t.Context())
	require.NoError(t, err)
	assert.Equal(t, StatusOffline, conn.ServiceStatus())

	src.silent = false

	_, err = conn.Genres(t.Context())
	require.NoError(t, err)
	assert.Equal(t, StatusConnected, conn.ServiceStatus())
}

// TestMonitoredEmptyMarker covers a server that says nothing of its library, which may be a proxy's answer
// while the server is down. The answer neither connects the server nor changes the status it had.
func TestMonitoredEmptyMarker(t *testing.T) {
	t.Parallel()

	src := &service{url: httpxtest.NewRecorder(t).URL()}
	conn := src.monitored()

	_, err := conn.Mirror.Marker(t.Context())
	require.NoError(t, err)
	assert.Equal(t, StatusUnchecked, conn.ServiceStatus())

	src.fail = errDown

	require.ErrorIs(t, conn.Check(t.Context()), errDown)

	src.fail = nil

	_, err = conn.Mirror.Marker(t.Context())
	require.NoError(t, err)
	assert.Equal(t, StatusOffline, conn.ServiceStatus())
}

// TestMonitoredLacks covers a connection that only lists albums. The monitored one lacks the same calls.
func TestMonitoredLacks(t *testing.T) {
	t.Parallel()

	conn := Monitored(&Connection{Browser: new(service)})

	assert.Nil(t, conn.Artists)
	assert.Nil(t, conn.Tracks)
	assert.Nil(t, conn.Lists)
	assert.Nil(t, conn.Searcher)
	assert.Nil(t, conn.Mirror)
	assert.Nil(t, conn.Genres)
	assert.Nil(t, conn.Decades)
	assert.Nil(t, conn.Check)
	assert.Nil(t, conn.Test)
}

// TestAnswered covers an answer a source gets without HTTP, which connects its service. Outside a monitored
// call, nothing happens.
func TestAnswered(t *testing.T) {
	t.Parallel()

	conn := Monitored(&Connection{Browser: new(service), Check: func(ctx context.Context) error {
		Answered(ctx)

		return nil
	}})

	require.NoError(t, conn.Check(t.Context()))
	assert.Equal(t, StatusConnected, conn.ServiceStatus())
	assert.NotPanics(t, func() { Answered(t.Context()) })
}
